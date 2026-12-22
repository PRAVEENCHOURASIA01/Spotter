package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"
)

func setup(t *testing.T, files ...string) (*Library, string) {
	t.Helper()
	root := t.TempDir()
	l := &Library{Downloads: filepath.Join(root, "Downloads")}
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

// fakeTrash keeps tests away from the real Trash.
func fakeTrash(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	trash = func(path string) error { return os.Rename(path, filepath.Join(bin, filepath.Base(path))) }
	t.Cleanup(func() { trash = moveToTrash })
	return bin
}

// pretendOtherDrive makes every move behave as if the destination were on another drive.
func pretendOtherDrive(t *testing.T) {
	t.Helper()
	rename = func(from, to string) error { return &os.LinkError{Op: "rename", Old: from, New: to, Err: otherDrive} }
	t.Cleanup(func() { rename = renameWithoutReplacing })
}

func send(t *testing.T, l *Library, folder string, moved, already, problems int, names ...string) Result {
	t.Helper()
	r, err := l.Move(names, folder)
	if err != nil || r.Moved != moved || r.Already != already || len(r.Problems) != problems {
		t.Fatalf("move: %+v, %v", r, err)
	}
	return r
}

func undo(t *testing.T, l *Library, id int64, moved, problems int) {
	t.Helper()
	if r := l.Undo(id); r.Moved != moved || len(r.Problems) != problems {
		t.Fatalf("undo: %+v", r)
	}
}

func find(t *testing.T, l *Library, name string) File {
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

func TestMoveLeavesDownloadsAndUndoBringsItBack(t *testing.T) {
	l, pictures := setup(t, "a.png", "छुट्टी.jpg", "card.jpeg", "Trip/day 1/x.jpg")
	before := contents(t, l.Downloads)
	r := send(t, l, pictures, 3, 0, 0, "a.png", "छुट्टी.jpg", "Trip")
	same(t, contents(t, l.Downloads), map[string]string{"card.jpeg": "card.jpeg"})
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png", "छुट्टी.jpg": "छुट्टी.jpg", "Trip": ""})
	same(t, contents(t, filepath.Join(pictures, "Trip", "day 1")), map[string]string{"x.jpg": "Trip/day 1/x.jpg"})
	undo(t, l, r.ID, 3, 0)
	same(t, contents(t, pictures), map[string]string{})
	same(t, contents(t, l.Downloads), before)
	undo(t, l, r.ID, 0, 0)
	undo(t, l, 12345, 0, 0)
}

func TestMoveNeverReplacesAFile(t *testing.T) {
	l, pictures := setup(t, "a.png", "v1.2/x.txt")
	write(t, filepath.Join(pictures, "a.png"), "a different picture")
	write(t, filepath.Join(pictures, "v1.2", "mine.txt"), "mine")
	send(t, l, pictures, 2, 0, 0, "a.png", "v1.2")
	same(t, contents(t, pictures), map[string]string{"a.png": "a different picture", "a (2).png": "a.png", "v1.2": "", "v1.2 (2)": ""})
	same(t, contents(t, filepath.Join(pictures, "v1.2")), map[string]string{"mine.txt": "mine"})
}

func TestMovingAFileThatIsAlreadyThere(t *testing.T) {
	l, pictures := setup(t, "a.png")
	bin := fakeTrash(t)
	write(t, filepath.Join(pictures, "a.png"), "a.png")
	r := send(t, l, pictures, 0, 1, 0, "a.png")
	same(t, contents(t, l.Downloads), map[string]string{})
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png"})
	same(t, contents(t, bin), map[string]string{"a.png": "a.png"})
	undo(t, l, r.ID, 1, 0)
	same(t, contents(t, l.Downloads), map[string]string{"a.png": "a.png"})
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png"})
}

func TestUndoNeverReplacesANewDownload(t *testing.T) {
	l, pictures := setup(t, "a.png", "gone.png")
	r := send(t, l, pictures, 2, 0, 0, "a.png", "gone.png")
	write(t, filepath.Join(l.Downloads, "a.png"), "a new download")
	os.Remove(filepath.Join(pictures, "gone.png"))
	undo(t, l, r.ID, 0, 2)
	same(t, contents(t, l.Downloads), map[string]string{"a.png": "a new download"})
	same(t, contents(t, pictures), map[string]string{"a.png": "a.png"})
	os.Remove(filepath.Join(l.Downloads, "a.png"))
	undo(t, l, r.ID, 1, 1)
	same(t, contents(t, l.Downloads), map[string]string{"a.png": "a.png"})
}

func TestMoveToAnotherDrive(t *testing.T) {
	l, usb := setup(t, "setup.exe", "taken.txt", "Trip/day 1/x.jpg")
	bin := fakeTrash(t)
	pretendOtherDrive(t)
	from := filepath.Join(l.Downloads, "setup.exe")
	markFromInternet(t, from)
	old := time.Now().Add(-72 * time.Hour).Truncate(time.Second)
	os.Chtimes(from, old, old)
	write(t, filepath.Join(usb, "taken.txt"), "someone else's")

	r := send(t, l, usb, 3, 0, 0, "setup.exe", "taken.txt", "Trip")
	same(t, contents(t, l.Downloads), map[string]string{})
	same(t, contents(t, usb), map[string]string{"setup.exe": "setup.exe", "taken.txt": "someone else's", "taken (2).txt": "taken.txt", "Trip": ""})
	same(t, contents(t, filepath.Join(usb, "Trip", "day 1")), map[string]string{"x.jpg": "Trip/day 1/x.jpg"})
	same(t, len(contents(t, bin)), 3)
	same(t, isFromInternet(filepath.Join(usb, "setup.exe")), true)
	moved, _ := os.Stat(filepath.Join(usb, "setup.exe"))
	same(t, moved.ModTime().Unix(), old.Unix())

	os.RemoveAll(filepath.Join(bin, "Trip"))
	undo(t, l, r.ID, 3, 0)
	same(t, contents(t, l.Downloads), map[string]string{"setup.exe": "setup.exe", "taken.txt": "taken.txt", "Trip": ""})
	same(t, contents(t, usb), map[string]string{"taken.txt": "someone else's"})
}

func TestAFailedMoveKeepsTheOriginal(t *testing.T) {
	l, usb := setup(t, "a.png")
	pretendOtherDrive(t)
	trash = func(string) error { return errors.New("It is open.") }
	t.Cleanup(func() { trash = moveToTrash })
	send(t, l, usb, 0, 0, 1, "a.png")
	same(t, contents(t, l.Downloads), map[string]string{"a.png": "a.png"})
	same(t, contents(t, usb), map[string]string{})
}

func TestFormats(t *testing.T) {
	for name, want := range map[string][2]string{
		"a.PDF": {"pdf", "pdf"}, "a.jpg": {"jpeg", "image"}, "a.jpeg": {"jpeg", "image"}, "a.docx": {"docx", "document"},
		"README": {"", "other"}, "a.xyz": {"xyz", "other"}, "Invoice No. 12 (final)": {"", "other"},
	} {
		format, kind := classify(name, false)
		same(t, [2]string{format, kind}, want)
	}
	for name, want := range map[string][2]string{"Trip": {"", "folder"}, "old.zip": {"", "folder"}, "Zoom.app": {"app", "installer"}, "Talk.key": {"key", "slides"}} {
		format, kind := classify(name, true)
		same(t, [2]string{format, kind}, want)
	}
}

func TestListShowsFoldersButNotHiddenOrUnfinished(t *testing.T) {
	l, _ := setup(t, ".DS_Store", "desktop.ini", "big.zip.crdownload", "film.mp4", "film.mp4.part", "ready.pdf", "Trip/x.txt", "Trip/more/y.txt", "safari.zip.download/x")
	files, err := l.Files()
	if err != nil || len(files) != 2 {
		t.Fatalf("got %+v, %v", files, err)
	}
	trip := find(t, l, "Trip")
	same(t, []any{trip.Folder, trip.Kind, trip.Size}, []any{true, "folder", int64(-1)})
	same(t, find(t, l, "ready.pdf").Folder, false)
	same(t, l.FolderSize("Trip"), int64(len("Trip/x.txt")+len("Trip/more/y.txt")))
	same(t, l.FolderSize(".."), int64(0))
}

func TestBadRequests(t *testing.T) {
	l, pictures := setup(t, "a.png", "Trip/inner/x.txt")
	write(t, filepath.Join(filepath.Dir(l.Downloads), "secret.txt"), "x")
	send(t, l, pictures, 0, 0, 5, "missing.png", "../secret.txt", "", ".", "..")
	send(t, l, filepath.Join(l.Downloads, "Trip"), 0, 0, 1, "Trip")
	send(t, l, filepath.Join(l.Downloads, "Trip", "inner"), 1, 0, 1, "Trip", "a.png")
	if _, err := l.Move([]string{"Trip"}, l.Downloads); err == nil {
		t.Fatal("moved into Downloads")
	}
	if _, err := l.Move([]string{"Trip"}, filepath.Join(pictures, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v", err)
	}
}

func TestDuplicates(t *testing.T) {
	l, _ := setup(t, "different.png")
	hour := func(name, content string, age int) {
		path := filepath.Join(l.Downloads, name)
		write(t, path, content)
		when := time.Now().Add(-time.Duration(age) * time.Hour)
		os.Chtimes(path, when, when)
	}
	hour("myimage(1).png", "same picture", 3)
	hour("myimage.png", "same picture", 1)
	hour("MyImage (2).png", "same picture", 2)
	hour("renamed.png", "same picture", 2)
	hour("myimage.jpg", "same picture", 2)
	hour("other image.png", "SAME PICTURE", 2)
	hour("report - Copy.pdf", "a longer report than the picture", 9)
	hour("report.pdf", "a longer report than the picture", 1)
	hour("empty 1.txt", "", 1)
	hour("empty 2.txt", "", 1)
	want := [][]string{{"report.pdf", "report - Copy.pdf"}, {"myimage.png", "myimage(1).png", "MyImage (2).png"}}
	got, err := l.Duplicates()
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(got, func(i, j int) bool { return len(got[i]) < len(got[j]) })
	same(t, got, want)
	hour("myimage.png", "edited image", 0)
	got, _ = l.Duplicates()
	sort.Slice(got, func(i, j int) bool { return len(got[i]) < len(got[j]) })
	same(t, len(got[0])+len(got[1]), 4)
}

func TestDuplicatesNeedTheSameName(t *testing.T) {
	for _, c := range []struct {
		names []string
		want  [][]string
	}{
		{[]string{"a.png", "b.png"}, [][]string{}},
		{[]string{"a.png", "a.jpg"}, [][]string{}},
		{[]string{"Invoice-1.pdf", "Invoice-2.pdf"}, [][]string{}},
		{[]string{"Invoice 1.pdf", "Invoice 2.pdf"}, [][]string{}},
		{[]string{"photo.png", "photo-1.png", "photo 2.png"}, [][]string{{"photo.png", "photo 2.png", "photo-1.png"}}},
		{[]string{"a (1).png", "a (2).png"}, [][]string{{"a (1).png", "a (2).png"}}},
		{[]string{"a.png", "a (1) (1).png"}, [][]string{{"a.png", "a (1) (1).png"}}},
		{[]string{"a.png", "a copy.png", "a copy 2.png"}, [][]string{{"a.png", "a copy 2.png", "a copy.png"}}},
		{[]string{"a.tar.gz", "a (1).tar.gz"}, [][]string{{"a.tar.gz", "a (1).tar.gz"}}},
		{[]string{"a.png", "a (1).png", "b.png", "b (1).png"}, [][]string{{"a.png", "a (1).png"}, {"b.png", "b (1).png"}}},
	} {
		l, _ := setup(t)
		when := time.Now()
		for _, name := range c.names {
			write(t, filepath.Join(l.Downloads, name), "same")
			os.Chtimes(filepath.Join(l.Downloads, name), when, when)
		}
		got, err := l.Duplicates()
		if err != nil {
			t.Fatal(err)
		}
		same(t, got, c.want)
	}
}

func TestNewVersion(t *testing.T) {
	latest := "/releases/tag/v0.10.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, latest, http.StatusFound)
	}))
	defer server.Close()
	same(t, NewVersion(server.URL, "0.9.1"), "0.10.0")
	same(t, NewVersion(server.URL, "0.10.0"), "")
	same(t, NewVersion(server.URL, "1.0.0"), "")
	latest = "/releases"
	same(t, NewVersion(server.URL, "0.1.0"), "")
	server.Close()
	same(t, NewVersion(server.URL, "0.1.0"), "")
}

func TestTwoThousandFilesAreQuick(t *testing.T) {
	l, pictures := setup(t)
	names := []string{}
	for i := range 2000 {
		names = append(names, fmt.Sprintf("%d.png", i))
		write(t, filepath.Join(l.Downloads, names[i]), "x")
	}
	start := time.Now()
	find(t, l, "7.png")
	send(t, l, pictures, 2000, 0, 0, names...)
	t.Logf("list and move took %s", time.Since(start))
	if time.Since(start) > 30*time.Second {
		t.Fatal("too slow")
	}
}

func TestDeleteOnlyMovesChosenDownloadsToTheTrash(t *testing.T) {
	l, pictures := setup(t, "a.pdf", "b.png", "keep.txt", "Trip/x.txt")
	outside := filepath.Join(filepath.Dir(l.Downloads), "outside.txt")
	write(t, outside, "outside")
	send(t, l, pictures, 1, 0, 0, "b.png")
	bin := fakeTrash(t)
	result := l.Delete([]string{"a.pdf", "Trip", "b.png", "../outside.txt", "..", ""})
	same(t, []int{result.Deleted, len(result.Problems)}, []int{2, 4})
	same(t, contents(t, bin), map[string]string{"a.pdf": "a.pdf", "Trip": ""})
	same(t, contents(t, pictures), map[string]string{"b.png": "b.png"})
	same(t, contents(t, l.Downloads), map[string]string{"keep.txt": "keep.txt"})
	same(t, exists(outside), true)
}

func TestDeleteReportsAFileThatWillNotMove(t *testing.T) {
	l, _ := setup(t, "a.pdf")
	trash = func(string) error { return errors.New("It is open.") }
	t.Cleanup(func() { trash = moveToTrash })
	same(t, l.Delete([]string{"a.pdf"}).Problems, []Problem{{"a.pdf", "It is open."}})
	same(t, contents(t, l.Downloads), map[string]string{"a.pdf": "a.pdf"})
}

func TestRealTrash(t *testing.T) {
	if os.Getenv("CI") == "" {
		t.Skip("puts a file in the real Trash")
	}
	l, _ := setup(t, "tidy test é.pdf", "keep.txt")
	same(t, l.Delete([]string{"tidy test é.pdf"}), Result{Deleted: 1, Freed: int64(len("tidy test é.pdf")), Problems: []Problem{}})
	same(t, contents(t, l.Downloads), map[string]string{"keep.txt": "keep.txt"})
	if runtime.GOOS != "windows" {
		return
	}
	found, _ := filepath.Glob(filepath.VolumeName(l.Downloads) + `\$Recycle.Bin\*\$R*.pdf`)
	same(t, len(found) > 0, true)
}

func TestAddNeverReplaces(t *testing.T) {
	l, _ := setup(t, "Rent.pdf")
	from := filepath.Join(t.TempDir(), "new.pdf")
	write(t, from, "new")
	name, err := l.Add(from, "Rent.pdf")
	if err != nil || name == "Rent.pdf" {
		t.Fatalf("saved as %q: %v", name, err)
	}
	for file, want := range map[string]string{"Rent.pdf": "Rent.pdf", name: "new"} {
		if data, err := os.ReadFile(filepath.Join(l.Downloads, file)); err != nil || string(data) != want {
			t.Errorf("%s holds %q: %v", file, data, err)
		}
	}
}
