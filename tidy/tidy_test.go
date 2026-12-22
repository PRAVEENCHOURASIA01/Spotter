package tidy

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func setup(t *testing.T, files ...string) Tidier {
	t.Helper()
	tidier := Tidier{Dir: t.TempDir(), History: filepath.Join(t.TempDir(), "history")}
	for _, name := range files {
		write(t, tidier, name, name)
	}
	return tidier
}

func write(t *testing.T, tidier Tidier, name, content string) {
	t.Helper()
	path := filepath.Join(tidier.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		name = filepath.ToSlash(name)
		if d.IsDir() {
			found[name] = "folder"
			return nil
		}
		content, err := os.ReadFile(path)
		found[name] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func names(t *testing.T, tidier Tidier) []string {
	t.Helper()
	items, err := tidier.Scan()
	if err != nil {
		t.Fatal(err)
	}
	list := []string{}
	for _, item := range items {
		list = append(list, item.Name)
	}
	return list
}

func apply(t *testing.T, tidier Tidier, list []string, moved, problems int) {
	t.Helper()
	result, err := tidier.Apply(list)
	if err != nil || result.Moved != moved || len(result.Problems) != problems {
		t.Fatalf("apply: %+v, %v", result, err)
	}
}

func undo(t *testing.T, tidier Tidier, moved, problems int) {
	t.Helper()
	result, err := tidier.Undo()
	if err != nil || result.Moved != moved || len(result.Problems) != problems {
		t.Fatalf("undo: %+v, %v", result, err)
	}
}

func TestApplyThenUndoRestoresEverything(t *testing.T) {
	tidier := setup(t, "photo.JPG", "bill.pdf", "clip.mp4", "song.mp3", "a.tar.gz", "app.dmg", "no extension", "नमस्ते.png", "Work/keep.pdf")
	before := snapshot(t, tidier.Dir)
	apply(t, tidier, names(t, tidier), 8, 0)
	after := snapshot(t, tidier.Dir)
	for _, name := range []string{"Images/photo.JPG", "Images/नमस्ते.png", "Documents/bill.pdf", "Videos/clip.mp4", "Audio/song.mp3", "Archives/a.tar.gz", "Installers/app.dmg", "Other/no extension", "Work/keep.pdf"} {
		if after[name] == "" {
			t.Errorf("%s is missing", name)
		}
	}
	reopened := Tidier{Dir: tidier.Dir, History: tidier.History}
	undo(t, reopened, 8, 0)
	if got := snapshot(t, tidier.Dir); !reflect.DeepEqual(got, before) {
		t.Fatalf("got %v, want %v", got, before)
	}
	if reopened.CanUndo() {
		t.Fatal("undo is still offered")
	}
}

func TestSkipsHiddenAndUnfinishedFiles(t *testing.T) {
	tidier := setup(t, ".DS_Store", "desktop.ini", "big.zip.crdownload", "film.mp4", "film.mp4.part", "ready.pdf", "Folder/x.txt")
	if got := names(t, tidier); !reflect.DeepEqual(got, []string{"ready.pdf"}) {
		t.Fatalf("got %v", got)
	}
}

func TestOnlyTickedFilesMove(t *testing.T) {
	tidier := setup(t, "a.pdf", "b.pdf")
	apply(t, tidier, []string{"a.pdf"}, 1, 0)
	if got := names(t, tidier); !reflect.DeepEqual(got, []string{"b.pdf"}) {
		t.Fatalf("got %v", got)
	}
}

func TestNeverOverwrites(t *testing.T) {
	tidier := setup(t)
	write(t, tidier, "Documents/a.pdf", "old")
	write(t, tidier, "a.pdf", "new")
	apply(t, tidier, []string{"a.pdf"}, 1, 0)
	write(t, tidier, "a.pdf", "newest")
	undo(t, tidier, 1, 0)
	want := map[string]string{"Documents": "folder", "Documents/a.pdf": "old", "a.pdf": "newest", "a (2).pdf": "new"}
	if got := snapshot(t, tidier.Dir); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestRenameRefusesToReplace(t *testing.T) {
	tidier := setup(t, "a", "b")
	err := renameWithoutReplacing(filepath.Join(tidier.Dir, "a"), filepath.Join(tidier.Dir, "b"))
	if !os.IsExist(err) {
		t.Fatalf("got %v", err)
	}
	if got := snapshot(t, tidier.Dir); got["a"] != "a" || got["b"] != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestUndoGoesBackOneApplyAtATime(t *testing.T) {
	tidier := setup(t, "a.pdf")
	apply(t, tidier, []string{"a.pdf"}, 1, 0)
	write(t, tidier, "b.pdf", "b")
	apply(t, tidier, []string{"b.pdf"}, 1, 0)
	undo(t, tidier, 1, 0)
	if got := names(t, tidier); !reflect.DeepEqual(got, []string{"b.pdf"}) {
		t.Fatalf("got %v", got)
	}
	undo(t, tidier, 1, 0)
	if got := names(t, tidier); !reflect.DeepEqual(got, []string{"a.pdf", "b.pdf"}) {
		t.Fatalf("got %v", got)
	}
}

func TestMissingFilesAreReported(t *testing.T) {
	tidier := setup(t, "a.pdf", "b.pdf")
	apply(t, tidier, []string{"a.pdf", "b.pdf", "gone.pdf", "../outside.pdf"}, 2, 2)
	os.Remove(filepath.Join(tidier.Dir, "Documents", "a.pdf"))
	undo(t, tidier, 1, 1)
}

func TestInterruptedApplyCanBeUndone(t *testing.T) {
	tidier := setup(t, "a.pdf", "b.pdf")
	apply(t, tidier, []string{"a.pdf"}, 1, 0)
	log, err := os.OpenFile(tidier.latest(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	record(log, entry{Op: "move", From: filepath.Join(tidier.Dir, "b.pdf"), To: filepath.Join(tidier.Dir, "Documents", "b.pdf")})
	log.WriteString(`{"op":"mo`)
	log.Close()
	undo(t, tidier, 1, 0)
	if got := names(t, tidier); !reflect.DeepEqual(got, []string{"a.pdf", "b.pdf"}) {
		t.Fatalf("got %v", got)
	}
}

func TestFolderNameTakenByAFile(t *testing.T) {
	tidier := setup(t, "Documents", "a.pdf")
	apply(t, tidier, []string{"a.pdf"}, 0, 1)
	if tidier.CanUndo() {
		t.Fatal("undo offered when nothing moved")
	}
}

func TestFiveThousandFilesAreQuick(t *testing.T) {
	tidier := setup(t)
	for i := range 5000 {
		write(t, tidier, fmt.Sprintf("%d.pdf", i), "x")
	}
	list := names(t, tidier)
	start := time.Now()
	apply(t, tidier, list, 5000, 0)
	undo(t, tidier, 5000, 0)
	t.Logf("apply and undo took %s", time.Since(start))
	if time.Since(start) > time.Minute {
		t.Fatal("too slow")
	}
}
