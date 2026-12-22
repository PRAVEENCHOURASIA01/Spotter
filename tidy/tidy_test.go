package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func setup(t *testing.T, files ...string) (Library, string) {
	t.Helper()
	root := t.TempDir()
	l := Library{Downloads: filepath.Join(root, "Downloads"), History: filepath.Join(root, "settings", "copies.json")}
	pictures := filepath.Join(root, "Pictures")
	for _, dir := range []string{l.Downloads, pictures} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		write(t, filepath.Join(l.Downloads, name), name)
	}
	return l, pictures
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, e := range entries {
		data, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		found[e.Name()] = string(data)
	}
	return found
}

func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func send(t *testing.T, l Library, folder string, copied, already, problems int, names ...string) Result {
	t.Helper()
	r, err := l.Copy(names, folder)
	if err != nil || r.Copied != copied || r.Already != already || len(r.Problems) != problems {
		t.Fatalf("copy: %+v, %v", r, err)
	}
	return r
}

func find(t *testing.T, l Library, name string) File {
	t.Helper()
	files, err := l.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("%s is not listed", name)
	return File{}
}

func TestCopyLeavesOriginalsAndUndoRemovesCopies(t *testing.T) {
	l, pictures := setup(t, "a.png", "छुट्टी.jpg", "card.jpeg")
	before := contents(t, l.Downloads)
	r := send(t, l, pictures, 2, 0, 0, "a.png", "छुट्टी.jpg")
	same(t, contents(t, l.Downloads), before)
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png", "छुट्टी.jpg": "छुट्टी.jpg"})
	same(t, find(t, l, "a.png").CopiedTo, []string{pictures})
	same(t, find(t, l, "card.jpeg").CopiedTo, []string{})
	send(t, l, pictures, 0, 1, 0, "a.png")
	undone, err := l.Undo(r.ID)
	if err != nil || undone.Copied != 2 {
		t.Fatalf("undo: %+v, %v", undone, err)
	}
	same(t, contents(t, pictures), map[string]string{})
	same(t, contents(t, l.Downloads), before)
}

func TestCopyNeverReplacesAFile(t *testing.T) {
	l, pictures := setup(t, "a.png")
	write(t, filepath.Join(pictures, "a.png"), "a different picture")
	send(t, l, pictures, 1, 0, 0, "a.png")
	same(t, contents(t, pictures), map[string]string{"a.png": "a different picture", "a (2).png": "a.png"})
}

func TestUndoKeepsACopyThatMayBeTheOnlyOne(t *testing.T) {
	l, pictures := setup(t, "gone.png", "edited.png")
	r := send(t, l, pictures, 2, 0, 0, "gone.png", "edited.png")
	os.Remove(filepath.Join(l.Downloads, "gone.png"))
	write(t, filepath.Join(pictures, "edited.png"), "edited by hand")
	undone, err := l.Undo(r.ID)
	if err != nil || undone.Copied != 0 || len(undone.Problems) != 2 {
		t.Fatalf("undo: %+v, %v", undone, err)
	}
	same(t, contents(t, pictures), map[string]string{"gone.png": "gone.png", "edited.png": "edited by hand"})
}

func TestFormats(t *testing.T) {
	for name, want := range map[string][2]string{
		"a.PDF": {"pdf", "pdf"}, "a.jpg": {"jpeg", "image"}, "a.jpeg": {"jpeg", "image"}, "a.docx": {"docx", "document"},
		"README": {"", "other"}, "a.xyz": {"xyz", "other"}, "Invoice No. 12 (final)": {"", "other"},
	} {
		format, kind := classify(name)
		same(t, [2]string{format, kind}, want)
	}
}

func TestListSkipsFoldersHiddenAndUnfinished(t *testing.T) {
	l, _ := setup(t, ".DS_Store", "desktop.ini", "big.zip.crdownload", "film.mp4", "film.mp4.part", "ready.pdf", "Folder/x.txt")
	files, err := l.Files()
	if err != nil || len(files) != 1 || files[0].Name != "ready.pdf" {
		t.Fatalf("got %+v, %v", files, err)
	}
}

func TestBadRequests(t *testing.T) {
	l, pictures := setup(t, "a.png")
	write(t, filepath.Join(filepath.Dir(l.Downloads), "secret.txt"), "x")
	send(t, l, pictures, 0, 0, 3, "missing.png", "../secret.txt", "")
	if _, err := l.Copy([]string{"a.png"}, l.Downloads); err == nil {
		t.Fatal("copied into Downloads")
	}
	if _, err := l.Copy([]string{"a.png"}, filepath.Join(pictures, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestPlainCopyKeepsDateAndRefusesToReplace(t *testing.T) {
	l, pictures := setup(t, "a.png")
	from := filepath.Join(l.Downloads, "a.png")
	old := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	os.Chtimes(from, old, old)
	info, _ := os.Stat(from)
	temp := filepath.Join(pictures, "temp")
	write(t, temp, "new")
	write(t, filepath.Join(pictures, "taken.png"), "taken")
	if err := renameWithoutReplacing(temp, filepath.Join(pictures, "taken.png")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("got %v", err)
	}
	os.Remove(temp)
	if err := copyFile(from, filepath.Join(pictures, "a.png"), info); err != nil {
		t.Fatal(err)
	}
	copied, _ := os.Stat(filepath.Join(pictures, "a.png"))
	same(t, copied.ModTime().Unix(), old.Unix())
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png", "taken.png": "taken"})
}

func TestDamagedHistoryIsIgnored(t *testing.T) {
	l, pictures := setup(t, "a.png")
	write(t, l.History, "{broken")
	send(t, l, pictures, 1, 0, 0, "a.png")
	same(t, find(t, l, "a.png").CopiedTo, []string{pictures})
}

func TestTwoThousandFilesAreQuick(t *testing.T) {
	l, pictures := setup(t)
	names := []string{}
	for i := range 2000 {
		names = append(names, fmt.Sprintf("%d.png", i))
		write(t, filepath.Join(l.Downloads, names[i]), "x")
	}
	start := time.Now()
	send(t, l, pictures, 2000, 0, 0, names...)
	find(t, l, "7.png")
	t.Logf("copy and list took %s", time.Since(start))
	if time.Since(start) > 30*time.Second {
		t.Fatal("too slow")
	}
}

func TestDeleteOnlyMovesChosenDownloadsToTheTrash(t *testing.T) {
	l, pictures := setup(t, "a.pdf", "b.png", "keep.txt")
	outside := filepath.Join(filepath.Dir(l.Downloads), "outside.txt")
	write(t, outside, "outside")
	if err := os.Mkdir(filepath.Join(l.Downloads, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	sent := send(t, l, pictures, 1, 0, 0, "b.png")
	bin := t.TempDir()
	trash = func(path string) error { return os.Rename(path, filepath.Join(bin, filepath.Base(path))) }
	defer func() { trash = moveToTrash }()

	result := l.Delete([]string{"a.pdf", "b.png", "missing.txt", "../outside.txt", "folder", ""})
	same(t, []int{result.Deleted, len(result.Problems)}, []int{2, 4})
	same(t, contents(t, bin), map[string]string{"a.pdf": "a.pdf", "b.png": "b.png"})
	same(t, contents(t, pictures), map[string]string{"b.png": "b.png"})
	same(t, contents(t, l.Downloads), map[string]string{"keep.txt": "keep.txt", "folder": ""})
	same(t, exists(outside), true)

	undone, err := l.Undo(sent.ID)
	if err != nil {
		t.Fatal(err)
	}
	same(t, []int{undone.Copied, len(undone.Problems)}, []int{0, 1})
	same(t, contents(t, pictures), map[string]string{"b.png": "b.png"})
}

func TestDeleteReportsAFileThatWillNotMove(t *testing.T) {
	l, _ := setup(t, "a.pdf")
	trash = func(string) error { return errors.New("It is open.") }
	defer func() { trash = moveToTrash }()
	same(t, l.Delete([]string{"a.pdf"}).Problems, []Problem{{"a.pdf", "It is open."}})
	same(t, contents(t, l.Downloads), map[string]string{"a.pdf": "a.pdf"})
}

func TestRealTrash(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("puts a file in the real Trash")
	}
	l, _ := setup(t, "tidy test é.pdf", "keep.txt")
	same(t, l.Delete([]string{"tidy test é.pdf"}), Result{Deleted: 1, Problems: []Problem{}})
	same(t, contents(t, l.Downloads), map[string]string{"keep.txt": "keep.txt"})
	if runtime.GOOS != "windows" {
		return
	}
	found, _ := filepath.Glob(filepath.VolumeName(l.Downloads) + `\$Recycle.Bin\*\$R*.pdf`)
	same(t, len(found) > 0, true)
}
