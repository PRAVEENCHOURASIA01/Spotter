package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPageNames(t *testing.T) {
	long := []int{}
	for n := 1; n < 60; n += 2 {
		long = append(long, n)
	}
	for want, pages := range map[string][]int{"page 3": {3}, "pages 1-3, 8": {1, 2, 3, 8}, "pages 4, 6": {4, 6}, "30 pages": long} {
		if got := pageNames(pages); got != want {
			t.Errorf("%v is called %q, not %q", pages, got, want)
		}
	}
}

func TestMakePDF(t *testing.T) {
	home := t.TempDir()
	t.Setenv("TIDY_TEST_HOME", home)
	downloads, elsewhere := filepath.Join(home, "Downloads"), filepath.Join(home, "Elsewhere")
	for _, folder := range []string{downloads, elsewhere} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{filepath.Join(downloads, "One.png"), filepath.Join(elsewhere, "Two.png")} {
		file, err := os.Create(path)
		if err == nil {
			err = png.Encode(file, image.NewGray(image.Rect(0, 0, 40, 30)))
			file.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := newApp()
	if err != nil {
		t.Fatal(err)
	}
	brought := a.bring([]string{filepath.Join(elsewhere, "Two.png"), elsewhere})
	if len(brought) != 1 {
		t.Fatalf("a folder is not a file to use: %v", brought)
	}
	for _, want := range []string{"One and 1 more.pdf", "One and 1 more (2).pdf"} {
		made, err := a.MakePDF("photos", []string{"One.png", brought[0].ID}, nil)
		if err != nil || made.Name != want {
			t.Fatalf("made %q instead of %q: %v", made.Name, want, err)
		}
		if count, err := a.CountPages(made.Name); err != nil || count != 2 {
			t.Fatalf("%d pages instead of 2: %v", count, err)
		}
		a.ClosePDF()
	}
	for _, id := range []string{"../Elsewhere/Two.png", "elsewhere/1", "elsewhere/-1", "elsewhere/x"} {
		if _, err := a.MakePDF("photos", []string{id}, nil); err == nil {
			t.Errorf("%s must be out of reach", id)
		}
	}
	if left, _ := os.ReadDir(downloads); len(left) != 3 {
		t.Errorf("Downloads should hold the photo and two PDFs: %v", left)
	}
}
