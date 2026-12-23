package tidy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// home makes a Library with Downloads, Desktop, Documents and Pictures. Names are paths inside it.
func home(t *testing.T, files ...string) (*Library, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &Folders{Downloads: filepath.Join(root, "Downloads"), File: filepath.Join(root, "settings", "folders.json")}
	for _, name := range []string{"Pictures", "Documents", "Desktop"} {
		f.Usual = append(f.Usual, Place{Name: name, Path: filepath.Join(root, name)})
	}
	for _, name := range []string{"Downloads", "Pictures", "Documents", "Desktop"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		write(t, filepath.Join(root, filepath.FromSlash(name)), name)
	}
	if closed, err := f.OpenAll(); err != nil || len(closed) > 0 {
		t.Fatal(closed, err)
	}
	return &Library{Downloads: f.Downloads, Folders: f}, root
}

func search(t *testing.T, x *Index, words, kind string, since time.Time) (Search, []string) {
	t.Helper()
	from := int64(0)
	if !since.IsZero() {
		from = since.UnixMilli()
	}
	found := x.Find(words, kind, from, time.Now())
	for start := time.Now(); found.Busy; found = x.Find(words, kind, from, time.Now()) {
		if time.Since(start) > 20*time.Second {
			t.Fatal("the search never finished")
		}
		time.Sleep(2 * time.Millisecond)
	}
	names := []string{}
	for _, f := range found.Files {
		names = append(names, f.Name)
	}
	return found, names
}

func age(t *testing.T, path string, days int) {
	t.Helper()
	then := time.Now().AddDate(0, 0, -days)
	if err := os.Chtimes(path, then, then); err != nil {
		t.Fatal(err)
	}
}

func TestSearchFindsFilesInEveryFolder(t *testing.T) {
	l, root := home(t, "Downloads/Train_Ticket.pdf", "Documents/Goa trip/ticket.pdf", "Documents/Goa trip/hotel.pdf", "Documents/my-ticket.txt",
		"Desktop/Résumé.docx", "Pictures/छुट्टी की फोटो.jpg", "Documents/unticketed.pdf", "Documents/.hidden ticket.pdf", "Documents/site/node_modules/ticket.js", "Documents/Tool.app/Contents/ticket.plist")
	x := &Index{Folders: l.Folders}
	_, names := search(t, x, "ticket", "", time.Time{})
	same(t, names[0], "ticket.pdf")
	same(t, len(names), 4)
	same(t, names[3], "unticketed.pdf")
	for words, want := range map[string]string{"TRAIN ticket": "Train_Ticket.pdf", "ticket train": "Train_Ticket.pdf", "resume": "Résumé.docx", "résumé": "Résumé.docx", "छुट्टी": "छुट्टी की फोटो.jpg", "goa hotel": "hotel.pdf", "tool": "Tool.app"} {
		if _, names := search(t, x, words, "", time.Time{}); len(names) != 1 || names[0] != want {
			t.Errorf("%q found %v, want %s", words, names, want)
		}
	}
	found, _ := search(t, x, "hotel", "", time.Time{})
	same(t, found.Files[0].Where, "Documents › Goa trip")
	same(t, found.Files[0].ID, filepath.Join(root, "Documents", "Goa trip", "hotel.pdf"))
	_, names = search(t, x, "nothing like this", "", time.Time{})
	same(t, names, []string{})
	_, names = search(t, x, "ticket", "document", time.Time{})
	same(t, names, []string{"my-ticket.txt"})
	_, names = search(t, x, "", "folder", time.Time{})
	same(t, len(names), 3)
}

func TestSearchNoticesChanges(t *testing.T) {
	l, root := home(t, "Documents/plan.txt")
	x := &Index{Folders: l.Folders}
	search(t, x, "plan", "", time.Time{})
	r, err := l.Rename(filepath.Join(root, "Documents", "plan.txt"), "budget.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Even before the next look a file that is gone is never shown.
	same(t, len(x.Find("plan", "", 0, time.Now()).Files), 0)
	x.Refresh()
	_, names := search(t, x, "budget", "", time.Time{})
	same(t, names, []string{"budget.txt"})
	undo(t, l, r.ID, 1, 0)
	x.Refresh()
	_, names = search(t, x, "plan", "", time.Time{})
	same(t, names, []string{"plan.txt"})
}

func TestRecentFiles(t *testing.T) {
	l, root := home(t, "Downloads/new.pdf", "Documents/old.pdf", "Documents/letter.txt")
	for i := range 20 {
		write(t, filepath.Join(root, "Documents", "Unpacked", fmt.Sprint(i, ".txt")), "x")
	}
	if runtime.GOOS == "darwin" {
		// On a Mac a file can't be younger than its last change, so this moves both dates back.
		age(t, filepath.Join(root, "Documents", "old.pdf"), 40)
	}
	age(t, filepath.Join(root, "Documents", "letter.txt"), -30)
	x := &Index{Folders: l.Folders}
	found, names := search(t, x, "", "", time.Time{})
	same(t, found.Trimmed, true)
	same(t, len(names), 3+mostPerFolder)
	if strings.Contains(fmt.Sprint(names), "Unpacked") {
		t.Fatal("folders are not recent files")
	}
	if runtime.GOOS == "darwin" {
		same(t, names[len(names)-1], "old.pdf")
		_, names = search(t, x, "", "pdf", time.Now().AddDate(0, 0, -7))
		same(t, names, []string{"new.pdf"})
	}
	for _, f := range found.Files {
		if f.Time > time.Now().Add(time.Hour).UnixMilli() {
			t.Fatalf("%s is from the future", f.Name)
		}
	}
}

func TestMacAsksBeforeFoldersAreSearched(t *testing.T) {
	l, root := home(t, "Desktop/secret.txt", "Downloads/open.txt")
	os.Remove(l.Folders.File)
	f := &Folders{Downloads: l.Downloads, Usual: l.Folders.Usual, File: l.Folders.File}
	x := &Index{Folders: f}
	found, names := search(t, x, "secret", "", time.Time{})
	if runtime.GOOS != "darwin" {
		same(t, len(found.Ask), 0)
		return
	}
	same(t, names, []string{})
	same(t, found.Ask, []string{"Documents", "Desktop"})
	l.Folders = f
	if _, err := l.Browse(filepath.Join(root, "Desktop")); err != nil {
		t.Fatal(err)
	}
	x.Refresh()
	found, names = search(t, x, "secret", "", time.Time{})
	same(t, names, []string{"secret.txt"})
	same(t, found.Ask, []string{"Documents"})
	again := &Folders{Downloads: f.Downloads, Usual: f.Usual, File: f.File}
	same(t, again.All()[3].Ask, false)
}

func TestBrowse(t *testing.T) {
	l, root := home(t, "Documents/Work/2026/plan.txt", "Downloads/Trip/a.jpg", "Pictures/Photos Library.photoslibrary/x", "Pictures/cat.png")
	work := filepath.Join(root, "Documents", "Work")
	b, err := l.Browse(filepath.Join(work, "2026"))
	if err != nil {
		t.Fatal(err)
	}
	same(t, b.Trail, []Place{{Name: "Documents", Path: filepath.Join(root, "Documents")}, {Name: "Work", Path: work}, {Name: "2026", Path: filepath.Join(work, "2026")}})
	same(t, b.Files[0].ID, filepath.Join(work, "2026", "plan.txt"))
	b, err = l.Browse("Trip")
	same(t, []any{err, b.Path, b.Trail[0].Name}, []any{nil, filepath.Join(root, "Downloads", "Trip"), "Downloads"})
	b, err = l.Browse(filepath.Join(root, "Pictures"))
	same(t, []any{err, len(b.Files), b.Files[0].Name}, []any{nil, 1, "cat.png"})
	for _, bad := range []string{root, filepath.Dir(root), "", "..", filepath.Join(root, "settings"), root + "/Documents/../settings", filepath.Join(root, "Documents", "none")} {
		if _, err := l.Browse(bad); err == nil {
			t.Errorf("%q could be opened", bad)
		}
	}
}

func TestFilesInOtherFolders(t *testing.T) {
	bin := fakeTrash(t)
	l, root := home(t, "Documents/a.txt", "Documents/Work/b.txt", "Pictures/a.txt", "Downloads/c.txt", "outside.txt")
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }
	r := send(t, l, at("Pictures"), 2, 0, 0, at("Documents/a.txt"), at("Documents/Work"))
	same(t, contents(t, at("Pictures")), map[string]string{"a.txt": "Pictures/a.txt", "a (2).txt": "Documents/a.txt", "Work": ""})
	undo(t, l, r.ID, 2, 0)
	same(t, contents(t, at("Documents")), map[string]string{"a.txt": "Documents/a.txt", "Work": ""})
	same(t, len(l.moves[r.ID]), 0)

	r = send(t, l, at("Downloads"), 1, 0, 1, at("Documents/a.txt"), "c.txt")
	same(t, r.Back, []string{"a.txt"})
	write(t, at("Documents/a.txt"), "newer")
	undo(t, l, r.ID, 0, 1)
	same(t, contents(t, at("Documents"))["a.txt"], "newer")

	send(t, l, at("Documents"), 0, 0, 5, at("outside.txt"), at("Documents/../outside.txt"), at("Pictures"), root, at("Documents/a.txt"))
	d := l.Delete([]string{at("Documents/Work"), at("outside.txt"), at("Pictures"), root})
	same(t, []int{d.Deleted, len(d.Problems)}, []int{1, 3})
	same(t, exists(filepath.Join(bin, "Work", "b.txt")), true)
	same(t, exists(at("outside.txt")), true)
	if _, err := (&Library{Downloads: l.Downloads}).Path(at("Documents/a.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestALinkDoesNotLeadOut(t *testing.T) {
	l, root := home(t, "private/x.txt")
	if err := os.Symlink(filepath.Join(root, "private"), filepath.Join(root, "Documents", "link")); err != nil {
		t.Skip(err)
	}
	if _, err := l.Path(filepath.Join(root, "Documents", "link", "x.txt")); err == nil {
		t.Fatal("a link led out of Documents")
	}
	if _, err := l.Browse(filepath.Join(root, "Documents", "link")); err == nil {
		t.Fatal("a link was opened")
	}
}

func TestRename(t *testing.T) {
	l, root := home(t, "Downloads/a.txt", "Downloads/b.txt", "Documents/Work/c.txt")
	r, err := l.Rename("a.txt", "  Résumé 1.txt ")
	same(t, []any{err, r.Moved, r.Renamed}, []any{nil, 1, "Résumé 1.txt"})
	same(t, contents(t, l.Downloads), map[string]string{"Résumé 1.txt": "Downloads/a.txt", "b.txt": "Downloads/b.txt"})
	if _, err := l.Rename("b.txt", "Résumé 1.txt"); err == nil {
		t.Fatal("replaced a file")
	}
	undo(t, l, r.ID, 1, 0)
	same(t, contents(t, l.Downloads), map[string]string{"a.txt": "Downloads/a.txt", "b.txt": "Downloads/b.txt"})

	// Only the size of a letter changes, which is the same file on most computers.
	r, err = l.Rename("a.txt", "A.txt")
	same(t, []any{err, r.Moved}, []any{nil, 1})
	same(t, contents(t, l.Downloads), map[string]string{"A.txt": "Downloads/a.txt", "b.txt": "Downloads/b.txt"})
	undo(t, l, r.ID, 1, 0)
	same(t, contents(t, l.Downloads)["a.txt"], "Downloads/a.txt")

	r, err = l.Rename(filepath.Join(root, "Documents", "Work"), "Job")
	same(t, []any{err, r.Renamed}, []any{nil, filepath.Join(root, "Documents", "Job")})
	r, err = l.Rename("a.txt", "a.txt")
	same(t, []any{err, r.Moved}, []any{nil, 0})
	for _, bad := range []string{"", " ", ".", "..", ".hidden", "a/b", `a\b`, "a:b", "what?", "end.", "CON", "nul.txt", "line\nbreak"} {
		if _, err := l.Rename("a.txt", bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := l.Rename(filepath.Join(root, "Documents"), "Papers"); err == nil {
		t.Fatal("renamed a main folder")
	}
	same(t, exists(filepath.Join(root, "Documents")), true)
}

func TestFoldersInTheSidebar(t *testing.T) {
	l, root := home(t, "Projects/site/index.html", "Documents/Work/x.txt")
	// On Windows the test folders are inside AppData of the real home, where nothing may be added.
	user := t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("USERPROFILE", user)
	f := l.Folders
	projects, work := filepath.Join(root, "Projects"), filepath.Join(root, "Documents", "Work")
	for _, path := range []string{projects, work} {
		if err := f.Add(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, bad := range []string{projects, l.Downloads, filepath.Join(root, "none"), user, filepath.Dir(user), filepath.VolumeName(user) + string(filepath.Separator), filepath.Join(projects, "site", "index.html")} {
		if err := f.Add(bad); err == nil {
			t.Errorf("%q was added", bad)
		}
	}
	x := &Index{Folders: f}
	_, names := search(t, x, "index", "", time.Time{})
	same(t, names, []string{"index.html"})
	// Work is inside Documents, so its files must not be listed twice.
	_, names = search(t, x, "x.txt", "", time.Time{})
	same(t, names, []string{"x.txt"})
	same(t, len((&Folders{Downloads: f.Downloads, Usual: f.Usual, File: f.File}).All()), 6)
	if err := f.Remove(projects); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Path(filepath.Join(projects, "site")); err == nil {
		t.Fatal("still open after it was taken off the sidebar")
	}
}

func TestSearchingManyFilesIsQuick(t *testing.T) {
	x := &Index{Folders: &Folders{Downloads: t.TempDir(), File: filepath.Join(t.TempDir(), "f.json")}, ready: true, finished: time.Now()}
	x.places = []shelf{{path: "/nowhere", where: "Documents", key: "documents"}}
	for i := range mostFiles {
		name := fmt.Sprintf("Report %d of the year.pdf", i)
		x.items = append(x.items, item{File{Name: name, Kind: "pdf", Time: int64(i)}, fold(name), 0})
	}
	start := time.Now()
	x.Find("999 year", "", 0, time.Now())
	if took := time.Since(start); took > time.Second {
		t.Fatalf("took %v", took)
	}
}
