package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/PRAVEENCHOURASIA01/tidy-downloads/pdf"
	"github.com/PRAVEENCHOURASIA01/tidy-downloads/tidy"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// A desk is where PDFs are made: the files brought from other folders, the PDF being looked at and the one being made.
type desk struct {
	mu       sync.Mutex
	brought  []string
	viewer   pdf.Viewer
	stop     context.CancelFunc
	progress Progress
}

type Progress struct {
	Doing string `json:"doing"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

type Made struct {
	Name   string `json:"name"`
	Folder bool   `json:"folder"`
	Size   int64  `json:"size"`
	Before int64  `json:"before"`
	Signed bool   `json:"signed"`
}

const fromElsewhere = "elsewhere/"

// find turns what the window calls a file into its path. Only the folders in the sidebar and files picked in the system dialog are reachable.
func (a *App) find(id string) (string, error) {
	number, found := strings.CutPrefix(id, fromElsewhere)
	if !found {
		return a.library.Path(id)
	}
	a.desk.mu.Lock()
	defer a.desk.mu.Unlock()
	n, err := strconv.Atoi(number)
	if err != nil || n < 0 || n >= len(a.desk.brought) {
		return "", os.ErrNotExist
	}
	return a.desk.brought[n], nil
}

func (a *App) BringFiles(photos bool) ([]tidy.File, error) {
	filter := runtime.FileFilter{DisplayName: "PDFs", Pattern: "*.pdf"}
	if photos {
		endings := []string{"*.jpg", "*.tif"}
		for _, format := range pdf.PhotoFormats {
			endings = append(endings, "*."+format)
		}
		filter = runtime.FileFilter{DisplayName: "Photos", Pattern: strings.Join(endings, ";")}
	}
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose files", Filters: []runtime.FileFilter{filter}})
	if err != nil {
		return nil, err
	}
	return a.bring(paths), nil
}

func (a *App) bring(paths []string) []tidy.File {
	a.desk.mu.Lock()
	defer a.desk.mu.Unlock()
	chosen := []tidy.File{}
	for _, path := range paths {
		if file, err := tidy.Describe(path); err == nil && !file.Folder {
			file.ID = fmt.Sprint(fromElsewhere, len(a.desk.brought))
			chosen = append(chosen, file)
			a.desk.brought = append(a.desk.brought, path)
		}
	}
	return chosen
}

func (a *App) CountPages(id string) (int, error) {
	path, err := a.find(id)
	if err != nil {
		return 0, a.explainPDF(err, path)
	}
	count, err := a.desk.viewer.Pages(path)
	return count, a.explainPDF(err, path)
}

// ClosePDF lets go of the PDF on the screen. Windows can't move or delete a file that is open.
func (a *App) ClosePDF() { a.desk.viewer.Close() }

func (a *App) servePage(w http.ResponseWriter, r *http.Request, id string) {
	if path := r.URL.Query().Get("path"); path != "" {
		id = path
	}
	path, err := a.find(id)
	number, wrong := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || wrong != nil {
		http.NotFound(w, r)
		return
	}
	picture, err := a.desk.viewer.Page(path, number, 440)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Write(picture)
}

func (a *App) PDFProgress() Progress {
	a.desk.mu.Lock()
	defer a.desk.mu.Unlock()
	return a.desk.progress
}

func (a *App) StopPDF() {
	a.desk.mu.Lock()
	defer a.desk.mu.Unlock()
	if a.desk.stop != nil {
		a.desk.stop()
	}
}

func (a *App) begin() (context.Context, context.CancelFunc, error) {
	a.desk.mu.Lock()
	defer a.desk.mu.Unlock()
	if a.desk.stop != nil {
		return nil, nil, errors.New("Another PDF is still being made.")
	}
	ctx, stop := context.WithCancel(context.Background())
	a.desk.stop, a.desk.progress = stop, Progress{}
	return ctx, func() {
		stop()
		a.desk.mu.Lock()
		defer a.desk.mu.Unlock()
		a.desk.stop = nil
	}, nil
}

// MakePDF does one job and puts the result into Downloads. The files it starts from are never changed.
func (a *App) MakePDF(tool string, ids []string, pages []int) (made Made, err error) {
	paths := []string{}
	for _, id := range ids {
		path, err := a.find(id)
		if err != nil {
			return made, errors.New("“" + nameOf(id) + "” is no longer there.")
		}
		info, err := os.Stat(path)
		if err != nil {
			return made, a.explainPDF(&pdf.FileError{File: path, Err: err}, path)
		}
		made.Before += info.Size()
		paths = append(paths, path)
	}
	if len(paths) == 0 {
		return made, errors.New("Choose a file first.")
	}
	ctx, finish, err := a.begin()
	if err != nil {
		return made, err
	}
	defer finish()
	folder, err := os.MkdirTemp("", "tidy-pdf-")
	if err != nil {
		return made, a.explainPDF(err, "")
	}
	defer os.RemoveAll(folder)

	step := func(doing string, done, total int) {
		a.desk.mu.Lock()
		defer a.desk.mu.Unlock()
		if ctx.Err() == nil {
			a.desk.progress = Progress{doing, done, total}
		}
	}
	first := strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
	together := first
	if len(paths) > 1 {
		together = fmt.Sprintf("%s and %d more", first, len(paths)-1)
	}
	out := filepath.Join(folder, "new.pdf")
	name := ""
	switch tool {
	case "photos":
		name, err = together+".pdf", pdf.Photos(ctx, paths, out, step)
	case "join":
		name = together + ".pdf"
		made.Signed, err = pdf.Join(ctx, paths, out, step)
	case "pages":
		name = first + " " + pageNames(pages) + ".pdf"
		made.Signed, err = pdf.Pages(ctx, paths[0], pages, out, step)
	case "smaller":
		name = first + " smaller.pdf"
		made.Signed, err = pdf.Smaller(ctx, paths[0], out, step)
	case "pictures":
		out = filepath.Join(folder, "pictures")
		if err = os.Mkdir(out, 0o755); err != nil {
			break
		}
		name = first + " pictures"
		err = pdf.Pictures(ctx, paths[0], pages, out, step)
		if err == nil && len(pages) == 1 {
			var found []string
			if found, err = filepath.Glob(filepath.Join(out, "*.jpg")); err == nil && len(found) == 1 {
				out, name = found[0], first+" "+pageNames(pages)+".jpg"
			}
		}
	default:
		err = errors.New("This tool doesn't exist.")
	}
	if err != nil {
		return made, a.explainPDF(err, paths[0])
	}
	info, err := os.Stat(out)
	if err != nil {
		return made, a.explainPDF(err, "")
	}
	made.Folder, made.Size = info.IsDir(), info.Size()

	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return made, pdf.ErrStopped
	}
	if made.Name, err = a.library.Add(out, name); err != nil {
		return made, a.explainPDF(err, "")
	}
	// The window says the new file is in Downloads, so automatic tidying has to leave it there.
	a.auto.Keep([]string{made.Name})
	return made, nil
}

// pageNames writes pages the short way, such as "pages 1-3, 8".
func pageNames(pages []int) string {
	if len(pages) == 1 {
		return fmt.Sprintf("page %d", pages[0])
	}
	parts := []string{}
	for i := 0; i < len(pages); {
		last := i
		for last+1 < len(pages) && pages[last+1] == pages[last]+1 {
			last++
		}
		if last == i {
			parts = append(parts, strconv.Itoa(pages[i]))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", pages[i], pages[last]))
		}
		i = last + 1
	}
	if list := strings.Join(parts, ", "); len(list) <= 30 {
		return "pages " + list
	}
	return fmt.Sprintf("%d pages", len(pages))
}

func nameOf(id string) string {
	if strings.HasPrefix(id, fromElsewhere) {
		return "The file"
	}
	return filepath.Base(id)
}

func (a *App) explainPDF(err error, path string) error {
	if err == nil || errors.Is(err, pdf.ErrStopped) || errors.Is(err, pdf.ErrSmall) || errors.Is(err, pdf.ErrDifferent) || errors.Is(err, pdf.ErrNoSuchPage) {
		return err
	}
	var about *pdf.FileError
	if errors.As(err, &about) {
		path = about.File
	}
	if path == "" {
		return errors.New("The new file could not be saved. " + tidy.Reason(err))
	}
	return fmt.Errorf("“%s” can't be used. %s", filepath.Base(path), tidy.Reason(err))
}
