package tidy

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type clock struct {
	a   *Auto
	now time.Time
}

func (c *clock) pass(t *testing.T, d time.Duration) {
	t.Helper()
	for end := c.now.Add(d); c.now.Before(end); {
		c.now = c.now.Add(10 * time.Second)
		c.a.Tick(c.now)
	}
}

func startAuto(t *testing.T, files ...string) (*Auto, *clock, string) {
	t.Helper()
	l, _ := setup(t, files...)
	documents := filepath.Join(filepath.Dir(l.Downloads), "Documents")
	if err := os.Mkdir(documents, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &Auto{Library: l, Folder: filepath.Join(t.TempDir(), "settings"), Every: time.Millisecond}
	return a, &clock{a, time.Now()}, documents
}

func rule(t *testing.T, a *Auto, kind, folder string, here ...string) {
	t.Helper()
	got, err := a.SetRule(kind, folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(here) {
		t.Fatalf("already there: %v, want %v", got, here)
	}
}

func view(t *testing.T, a *Auto, now time.Time) Automatic {
	t.Helper()
	v, err := a.View(now)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func names(m map[string]string) int { return len(m) }

func TestOnlyNewDownloadsMoveByThemselves(t *testing.T) {
	a, c, documents := startAuto(t, "old.pdf", "photo.png")
	rule(t, a, "pdf", documents, "old.pdf")
	download := func(name string) { write(t, filepath.Join(a.Library.Downloads, name), name) }
	download("new.pdf")
	download("new.png")
	c.pass(t, 4*time.Minute)
	same(t, names(contents(t, documents)), 0)
	v := view(t, a, c.now)
	if len(v.Waiting) != 1 || v.Waiting[0].Name != "new.pdf" || v.Waiting[0].Seconds > 70 || v.Waiting[0].Seconds < 50 {
		t.Fatalf("waiting: %+v", v.Waiting)
	}
	c.pass(t, 2*time.Minute)
	same(t, contents(t, documents), map[string]string{"new.pdf": "new.pdf"})
	same(t, contents(t, a.Library.Downloads), map[string]string{"old.pdf": "old.pdf", "photo.png": "photo.png", "new.png": "new.png"})
	v = view(t, a, c.now)
	same(t, len(v.Waiting), 0)
	same(t, v.Moved[0].Path, filepath.Join(documents, "new.pdf"))
	c.pass(t, 48*time.Hour)
	same(t, names(contents(t, documents)), 1)
}

func TestUndoneFilesStayInDownloads(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, filepath.Join(a.Library.Downloads, "bill.pdf"), "bill")
	c.pass(t, 6*time.Minute)
	id := view(t, a, c.now).Moved[0].ID
	r := a.Undo([]int64{id})
	same(t, r.Moved, 1)
	same(t, contents(t, a.Library.Downloads), map[string]string{"bill.pdf": "bill"})
	same(t, a.Undo([]int64{id}).Moved, 0)
	c.pass(t, 24*time.Hour)
	same(t, names(contents(t, documents)), 0)
	// It is still the same file after the user renames it.
	os.Rename(filepath.Join(a.Library.Downloads, "bill.pdf"), filepath.Join(a.Library.Downloads, "electricity.pdf"))
	c.pass(t, 24*time.Hour)
	same(t, contents(t, a.Library.Downloads), map[string]string{"electricity.pdf": "bill"})
	// A later download with the old name is a new file.
	write(t, filepath.Join(a.Library.Downloads, "bill.pdf"), "next bill")
	c.pass(t, 6*time.Minute)
	same(t, contents(t, documents), map[string]string{"bill.pdf": "next bill"})
}

func TestUndoLeavesOtherFilesAlone(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	for _, name := range []string{"gone.pdf", "swapped.pdf", "again.pdf", "edited.pdf"} {
		write(t, filepath.Join(a.Library.Downloads, name), name)
	}
	c.pass(t, 6*time.Minute)
	os.Remove(filepath.Join(documents, "gone.pdf"))
	os.Remove(filepath.Join(documents, "swapped.pdf"))
	write(t, filepath.Join(documents, "swapped.pdf"), "somebody else's file")
	write(t, filepath.Join(a.Library.Downloads, "again.pdf"), "a new download")
	write(t, filepath.Join(documents, "edited.pdf"), "edited by the user")
	ids := []int64{}
	for _, m := range view(t, a, c.now).Moved {
		ids = append(ids, m.ID)
	}
	r := a.Undo(ids)
	same(t, r.Moved, 1)
	same(t, len(r.Problems), 3)
	same(t, contents(t, documents), map[string]string{"swapped.pdf": "somebody else's file", "again.pdf": "again.pdf"})
	same(t, contents(t, a.Library.Downloads), map[string]string{"again.pdf": "a new download", "edited.pdf": "edited by the user"})
}

func TestDownloadsInProgressWait(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "video", documents)
	path := filepath.Join(a.Library.Downloads, "film.mp4")
	write(t, path, "")
	c.pass(t, time.Hour)
	for i := 1; i <= 20; i++ {
		write(t, path, fmt.Sprintf("%0*d", i, 0))
		os.Chtimes(path, c.now, c.now)
		c.pass(t, time.Minute)
	}
	same(t, names(contents(t, documents)), 0)
	write(t, path+".part", "")
	c.pass(t, time.Hour)
	same(t, names(contents(t, documents)), 0)
	os.Remove(path + ".part")
	c.pass(t, 6*time.Minute)
	same(t, names(contents(t, documents)), 1)
}

func TestTimeAsleepIsNotEnough(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "a")
	c.pass(t, 10*time.Second)
	c.now = c.now.Add(8 * time.Hour)
	c.a.Tick(c.now)
	same(t, names(contents(t, documents)), 0)
	c.pass(t, 30*time.Second)
	same(t, names(contents(t, documents)), 1)
	// Setting the clock back must not move anything early, or make a file wait for years.
	write(t, filepath.Join(a.Library.Downloads, "b.pdf"), "b")
	c.pass(t, time.Minute)
	c.now = c.now.Add(-1000 * time.Hour)
	c.pass(t, 4*time.Minute)
	same(t, names(contents(t, documents)), 1)
	c.pass(t, 2*time.Minute)
	same(t, names(contents(t, documents)), 2)
}

func TestAutomaticNeverReplacesOrDeletes(t *testing.T) {
	bin := fakeTrash(t)
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, filepath.Join(documents, "a.pdf"), "somebody else's")
	write(t, filepath.Join(documents, "same.pdf"), "same")
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "mine")
	write(t, filepath.Join(a.Library.Downloads, "same.pdf"), "same")
	c.pass(t, 24*time.Hour)
	same(t, contents(t, documents), map[string]string{"a.pdf": "somebody else's", "a (2).pdf": "mine", "same.pdf": "same"})
	same(t, contents(t, a.Library.Downloads), map[string]string{"same.pdf": "same"})
	same(t, names(contents(t, bin)), 0)
	v := view(t, a, c.now)
	same(t, len(v.Moved), 2)
	same(t, v.Moved[0].Already != v.Moved[1].Already, true)
}

func TestMissingFolderWaitsForItsDrive(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	os.Rename(documents, documents+" away")
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "a")
	c.pass(t, time.Hour)
	same(t, exists(documents), false)
	same(t, len(view(t, a, c.now).Trouble), 1)
	os.Rename(documents+" away", documents)
	same(t, len(view(t, a, c.now).Trouble), 0)
	c.pass(t, time.Minute)
	same(t, contents(t, documents), map[string]string{"a.pdf": "a"})
}

func TestAFileInUseIsTriedAgain(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "a")
	tries := 0
	rename = func(from, to string) error {
		tries++
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: inUse}
	}
	t.Cleanup(func() { rename = renameWithoutReplacing })
	c.pass(t, 14*time.Minute)
	same(t, tries, 2)
	same(t, view(t, a, c.now).Waiting[0].Why, "It is open in another app.")
	rename = renameWithoutReplacing
	c.pass(t, 6*time.Minute)
	same(t, contents(t, documents), map[string]string{"a.pdf": "a"})
}

func TestPowerCutDuringAMove(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	from := filepath.Join(a.Library.Downloads, "a.pdf")
	write(t, from, "a")
	rename = func(from, to string) error { renameWithoutReplacing(from, to); panic("power cut") }
	func() {
		defer func() { recover() }()
		c.pass(t, 6*time.Minute)
	}()
	rename = renameWithoutReplacing
	same(t, contents(t, documents), map[string]string{"a.pdf": "a"})
	same(t, len(view(t, a, c.now).Moved), 0)
	c.pass(t, 10*time.Second)
	v := view(t, a, c.now)
	same(t, len(v.Moved), 1)
	same(t, a.Undo([]int64{v.Moved[0].ID}).Moved, 1)

	// Cut before anything happened: the file is still in Downloads and moves later.
	write(t, filepath.Join(a.Library.Downloads, "b.pdf"), "b")
	rename = func(from, to string) error { panic("power cut") }
	func() {
		defer func() { recover() }()
		c.pass(t, 6*time.Minute)
	}()
	rename = renameWithoutReplacing
	c.pass(t, 10*time.Second)
	same(t, contents(t, documents), map[string]string{"b.pdf": "b"})
}

func TestPowerCutWhileCopyingToAnotherDrive(t *testing.T) {
	fakeTrash(t)
	pretendOtherDrive(t)
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	from := filepath.Join(a.Library.Downloads, "a.pdf")
	write(t, from, "a")
	bin := trash
	// Cut after the copy arrived, but before the original left Downloads.
	trash = func(string) error { panic("power cut") }
	func() {
		defer func() { recover() }()
		c.pass(t, 6*time.Minute)
	}()
	same(t, contents(t, documents), map[string]string{"a.pdf": "a"})
	// And a half-finished hidden copy from an earlier cut.
	s, _ := a.load()
	write(t, s.Moving.Temp, "half")
	write(t, filepath.Join(documents, ".tidy-1"), "not ours")
	trash = bin
	c.pass(t, 10*time.Minute)
	same(t, contents(t, documents), map[string]string{"a.pdf": "a", ".tidy-1": "not ours"})
	same(t, contents(t, a.Library.Downloads), map[string]string{"a.pdf": "a"})
	same(t, view(t, a, c.now).Moved[0].Already, true)
}

func TestAFileThatChangesWhileItIsCopied(t *testing.T) {
	fakeTrash(t)
	pretendOtherDrive(t)
	l, pictures := setup(t, "log.txt")
	from := filepath.Join(l.Downloads, "log.txt")
	real := trash
	trash = func(path string) error { t.Error("the original was thrown away"); return real(path) }
	copying = func(a, b string) error {
		err := copyItem(a, b)
		write(t, from, "log.txt and more")
		return err
	}
	t.Cleanup(func() { copying = copyItem })
	send(t, l, pictures, 0, 0, 1, "log.txt")
	same(t, contents(t, pictures), map[string]string{})
	same(t, contents(t, l.Downloads), map[string]string{"log.txt": "log.txt and more"})
}

// Random downloads, renames, edits, deletions, undos and rule changes. No content may ever be lost or replaced.
func TestNothingIsEverLost(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		random := rand.New(rand.NewSource(seed))
		a, c, documents := startAuto(t)
		pictures := filepath.Join(filepath.Dir(documents), "Pictures")
		places := []string{a.Library.Downloads, documents, pictures}
		rule(t, a, "pdf", documents)
		rule(t, a, "image", pictures)
		alive := map[string]bool{}
		names := []string{"a.pdf", "b.pdf", "c.png", "d.png", "e.txt"}
		everything := func() map[string]int {
			found := map[string]int{}
			for _, dir := range places {
				for _, content := range contents(t, dir) {
					found[content]++
				}
			}
			return found
		}
		for step := range 150 {
			name := names[random.Intn(len(names))]
			path := filepath.Join(places[random.Intn(3)], name)
			content := ""
			if data, err := os.ReadFile(path); err == nil {
				content = string(data)
			}
			switch random.Intn(9) {
			case 0, 1, 2:
				if down := filepath.Join(a.Library.Downloads, name); !exists(down) {
					content = fmt.Sprint(seed, "/", step)
					write(t, down, content)
					alive[content] = true
				}
			case 3:
				if to := filepath.Join(filepath.Dir(path), names[random.Intn(len(names))]); content != "" && !exists(to) {
					os.Rename(path, to)
				}
			case 4:
				if content != "" {
					delete(alive, content)
					write(t, path, content+"+")
					alive[content+"+"] = true
				}
			case 5:
				if content != "" {
					delete(alive, content)
					os.Remove(path)
				}
			case 6:
				if moved := view(t, a, c.now).Moved; len(moved) > 0 {
					a.Undo([]int64{moved[random.Intn(len(moved))].ID})
				}
			case 7:
				a.SetRule([]string{"pdf", "image"}[random.Intn(2)], append(places, "")[random.Intn(4)])
			case 8:
				a.Keep([]string{name})
			}
			c.pass(t, time.Duration(random.Intn(400))*time.Second)
			got := everything()
			if len(got) != len(alive) {
				t.Fatalf("seed %d, step %d: %d contents, want %d", seed, step, len(got), len(alive))
			}
			for content := range alive {
				if got[content] != 1 {
					t.Fatalf("seed %d, step %d: %q is there %d times", seed, step, content, got[content])
				}
			}
		}
	}
}

func TestNothingMovesIfItCannotBeWrittenDown(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "a")
	c.pass(t, 4*time.Minute+50*time.Second)
	os.Mkdir(a.path("settings.new"), 0o755)
	c.pass(t, 2*time.Minute)
	same(t, names(contents(t, documents)), 0)
	os.Remove(a.path("settings.new"))
	c.pass(t, time.Minute)
	same(t, names(contents(t, documents)), 1)
}

func TestRules(t *testing.T) {
	a, c, documents := startAuto(t, "a.pdf")
	for _, bad := range [][2]string{{"folder", documents}, {"other", documents}, {"", documents}, {"pdf", a.Library.Downloads}, {"pdf", "Documents"}, {"pdf", documents + " missing"}, {"pdf", filepath.Join(a.Library.Downloads, "a.pdf")}} {
		if _, err := a.SetRule(bad[0], bad[1]); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	same(t, len(view(t, a, c.now).Rules), 0)
	same(t, errors.Is(a.SetWait(7), nil), false)
	same(t, a.SetWait(60), nil)
	rule(t, a, "pdf", documents, "a.pdf")
	same(t, names(contents(t, documents)), 0)
	write(t, filepath.Join(a.Library.Downloads, "b.pdf"), "b")
	write(t, filepath.Join(a.Library.Downloads, "keep.pdf"), "keep")
	c.pass(t, 20*time.Second)
	same(t, a.Keep([]string{"keep.pdf", "gone.pdf"}), nil)
	c.pass(t, 2*time.Minute)
	same(t, contents(t, documents), map[string]string{"b.pdf": "b"})
	// Switched off, a waiting file no longer moves. Switched on again, it was already there.
	write(t, filepath.Join(a.Library.Downloads, "c.pdf"), "c")
	c.pass(t, 20*time.Second)
	rule(t, a, "pdf", "")
	c.pass(t, time.Hour)
	rule(t, a, "pdf", documents, "a.pdf", "c.pdf", "keep.pdf")
	c.pass(t, time.Hour)
	same(t, names(contents(t, documents)), 1)
}

func TestFoldersAndTheAppItselfNeverMove(t *testing.T) {
	a, c, documents := startAuto(t)
	for kind := range kinds {
		rule(t, a, kind, documents)
	}
	os.Mkdir(filepath.Join(a.Library.Downloads, "Trip"), 0o755)
	os.Mkdir(filepath.Join(a.Library.Downloads, "Thing.app"), 0o755)
	os.Mkdir(filepath.Join(a.Library.Downloads, "Essay.pages"), 0o755)
	write(t, filepath.Join(a.Library.Downloads, "strange.xyz"), "?")
	write(t, filepath.Join(a.Library.Downloads, ".hidden.pdf"), "?")
	c.pass(t, time.Hour)
	same(t, names(contents(t, documents)), 0)
	program, _ := os.Executable()
	same(t, isThisApp(program), true)
}

func TestOnlyOneProgramMoves(t *testing.T) {
	a, _, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	a.update(func(s *settings) error { s.Wait = 0; return nil })
	b := &Auto{Library: a.Library, Folder: a.Folder, Every: a.Every}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan bool)
	for _, x := range []*Auto{a, b} {
		go func() { x.Work(ctx); done <- true }()
	}
	const n = 60
	for i := range n {
		write(t, filepath.Join(a.Library.Downloads, fmt.Sprint(i, ".pdf")), fmt.Sprint(i))
	}
	for start := time.Now(); names(contents(t, documents)) < n && time.Since(start) < 20*time.Second; {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	<-done
	<-done
	same(t, names(contents(t, documents)), n)
	same(t, names(contents(t, a.Library.Downloads)), 0)
	v := view(t, a, time.Now())
	same(t, len(v.Moved), n)
	ids := map[int64]bool{}
	for _, m := range v.Moved {
		ids[m.ID] = true
	}
	same(t, len(ids), n)
}

func TestHelperStopsByItself(t *testing.T) {
	a, _, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	ended := make(chan error)
	start := func() {
		go func() { ended <- a.Help(context.Background()) }()
		for i := 0; !a.helperRunning(); i++ {
			if i > 500 {
				t.Fatal("the helper did not start")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	for _, change := range []func(*settings){
		func(s *settings) { s.Background = false },
		func(s *settings) { delete(s.Rules, "pdf") },
		func(s *settings) { s.Helper = "another copy" },
	} {
		a.update(func(s *settings) error {
			s.Background, s.Rules["pdf"], s.Helper = true, documents, ""
			return nil
		})
		start()
		a.update(func(s *settings) error { change(s); return nil })
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			t.Fatal("the helper did not stop")
		}
		same(t, a.helperRunning(), false)
	}
}

func TestBrokenSettingsMoveNothing(t *testing.T) {
	a, c, documents := startAuto(t)
	rule(t, a, "pdf", documents)
	write(t, a.path("settings.json"), `{"rules": {"pdf"`)
	write(t, filepath.Join(a.Library.Downloads, "a.pdf"), "a")
	c.pass(t, time.Hour)
	same(t, names(contents(t, documents)), 0)
	rule(t, a, "pdf", documents, "a.pdf")
}

func TestCleanup(t *testing.T) {
	l, _ := setup(t, "Zoom.dmg", "tool-setup.exe", "portable.exe", "notes.txt", "photo.png", "photo (1).png")
	write(t, filepath.Join(l.Downloads, "photo.png"), "p")
	write(t, filepath.Join(l.Downloads, "photo (1).png"), "p")
	os.Mkdir(filepath.Join(l.Downloads, "Trip"), 0o755)
	for _, name := range []string{"film.mp4", "film (1).mp4", "big.dmg"} {
		file, _ := os.Create(filepath.Join(l.Downloads, name))
		file.Truncate(bigFile)
		file.Close()
	}
	at := func(days int) Cleanup {
		c, err := l.Cleanup(time.Now().AddDate(0, 0, days))
		if err != nil {
			t.Fatal(err)
		}
		sort2(c.Copies)
		return c
	}
	copies := [][]string{{"film.mp4", "film (1).mp4"}, {"photo.png", "photo (1).png"}}
	same(t, at(1), Cleanup{copies, []string{}, []string{}})
	same(t, at(15), Cleanup{copies, []string{"big.dmg", "tool-setup.exe", "Zoom.dmg"}, []string{}})
	same(t, at(100), Cleanup{copies, []string{"big.dmg", "tool-setup.exe", "Zoom.dmg"}, []string{"film.mp4"}})
}

func sort2(groups [][]string) {
	if len(groups) == 2 && groups[0][0] > groups[1][0] {
		groups[0], groups[1] = groups[1], groups[0]
	}
}

func TestAskingForSupport(t *testing.T) {
	a, _, _ := startAuto(t)
	start := time.Now()
	asks := func(day int) bool { return a.Support(start.AddDate(0, 0, day)).Ask }
	same(t, asks(0), false)
	a.Count(49, 9e8)
	same(t, asks(10), false)
	a.Count(1, 0)
	same(t, asks(1), false)
	same(t, asks(4), true)
	a.Answer(false, start.AddDate(0, 0, 4))
	a.Count(100, 0)
	same(t, asks(90), false)
	a.Count(100, 0)
	same(t, asks(30), false)
	same(t, asks(90), true)
	a.Answer(true, start.AddDate(0, 0, 90))
	a.Count(10000, 1e12)
	same(t, asks(900), false)
}
