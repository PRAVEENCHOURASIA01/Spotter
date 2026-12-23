package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/PRAVEENCHOURASIA01/tidy-downloads/pdf"
	"github.com/PRAVEENCHOURASIA01/tidy-downloads/tidy"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var assets embed.FS

//go:embed wails.json
var project []byte

const (
	releases = "https://github.com/PRAVEENCHOURASIA01/tidy-downloads/releases/latest"
	website  = "https://praveenchourasia01.github.io/tidy-downloads/#open"
)

type App struct {
	ctx     context.Context
	mu      sync.Mutex
	library *tidy.Library
	folders *tidy.Folders
	index   *tidy.Index
	auto    *tidy.Auto
	desk    desk
	renames map[int64]bool

	testing  bool
	syncing  sync.Mutex
	problem  atomic.Value
	finished atomic.Bool
}

type View struct {
	System      string       `json:"system"`
	Store       bool         `json:"store"`
	FileManager string       `json:"fileManager"`
	Trash       string       `json:"trash"`
	Files       []tidy.File  `json:"files"`
	Places      []tidy.Place `json:"places"`
	Folders     []tidy.Place `json:"folders"`
	Photos      []string     `json:"photos"`
}

func (a *App) Load() (View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	files, err := a.library.Files()
	folders := a.folders.All()
	places := []tidy.Place{}
	for _, place := range folders[1:] {
		if !place.Added {
			places = append(places, place)
		}
	}
	return View{goruntime.GOOS, tidy.FromStore(), tidy.FileManager, tidy.Trash, files, places, folders, pdf.PhotoFormats}, explain(err, "Downloads")
}

func (a *App) Move(names []string, folder string) (tidy.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	result, err := a.library.Move(names, folder)
	a.index.Refresh()
	a.auto.Count(result.Moved, 0)
	// What the user puts into Downloads by hand is not a new download, so automatic tidying leaves it there.
	a.auto.Keep(result.Back)
	return result, explain(err, filepath.Base(folder))
}

func (a *App) Undo(id int64) tidy.Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := a.library.Undo(id)
	a.index.Refresh()
	if !a.renames[id] {
		a.auto.Count(-result.Moved, 0)
	}
	a.auto.Keep(result.Back)
	return result
}

func (a *App) Rename(id, name string) (tidy.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	result, err := a.library.Rename(id, name)
	a.renames[result.ID] = true
	a.index.Refresh()
	return result, err
}

func (a *App) Find(words, kind string, since int64) tidy.Search {
	return a.index.Find(words, kind, since, time.Now())
}

func (a *App) Browse(id string) (tidy.Listing, error) {
	listing, err := a.library.Browse(id)
	return listing, explain(err, filepath.Base(id))
}

func (a *App) SearchAll() error {
	closed, err := a.folders.OpenAll()
	a.index.Refresh()
	if len(closed) > 0 {
		err = fs.ErrPermission
	}
	return explain(err, strings.Join(closed, " and "))
}

// AddFolder lets the user pick a folder for the sidebar. It returns "" if they changed their mind.
func (a *App) AddFolder() (string, error) {
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder to show in Spotter"})
	if err != nil || path == "" {
		return "", err
	}
	return path, a.addFolder(path)
}

func (a *App) addFolder(path string) error {
	defer a.index.Refresh()
	return explain(a.folders.Add(path), filepath.Base(path))
}

func (a *App) RemoveFolder(path string) error {
	defer a.index.Refresh()
	return a.folders.Remove(path)
}

func (a *App) Open(id string) error {
	path, err := a.find(id)
	if err != nil {
		return errors.New("That file is no longer there.")
	}
	return tidy.Open(path)
}

func (a *App) Delete(names []string) tidy.Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	result := a.library.Delete(names)
	a.index.Refresh()
	a.auto.Count(0, result.Freed)
	return result
}

func (a *App) Cleanup() (tidy.Cleanup, error) {
	found, err := a.library.Cleanup(time.Now())
	return found, explain(err, "Downloads")
}

func (a *App) Automatic() (tidy.Automatic, error) {
	view, err := a.auto.View(time.Now())
	if view.Blocked == tidy.NoPermission {
		view.Blocked = explain(fs.ErrPermission, "Downloads").Error()
	}
	view.Problem, _ = a.problem.Load().(string)
	return view, err
}

func (a *App) SetRule(kind, folder string) ([]string, error) {
	here, err := a.auto.SetRule(kind, folder)
	a.syncHelper()
	return here, explain(err, filepath.Base(folder))
}

func (a *App) SetWait(seconds int64) error { return a.auto.SetWait(seconds) }

func (a *App) SetBackground(on bool) error {
	err := a.auto.SetBackground(on)
	a.syncHelper()
	return err
}

func (a *App) KeepHere(names []string) error { return a.auto.Keep(names) }

func (a *App) UndoAutomatic(ids []int64) tidy.Result { return a.auto.Undo(ids) }

func (a *App) Support() tidy.Support { return a.auto.Support(time.Now()) }

func (a *App) AnswerSupport(paid bool) error { return a.auto.Answer(paid, time.Now()) }

func (a *App) syncHelper() {
	// A test run on sample files must not change what starts with this computer.
	if a.testing {
		return
	}
	go func() {
		a.syncing.Lock()
		defer a.syncing.Unlock()
		problem := ""
		if err := a.auto.SyncHelper(); err != nil {
			problem = err.Error()
		}
		a.problem.Store(problem)
	}()
}

func (a *App) Duplicates() ([][]string, error) {
	groups, err := a.library.Duplicates()
	return groups, explain(err, "Downloads")
}

func (a *App) FolderSize(name string) int64 {
	return a.library.FolderSize(name)
}

func (a *App) NewVersion() string {
	// The Store updates its apps itself.
	if tidy.FromStore() {
		return ""
	}
	return tidy.NewVersion(releases, version())
}

func (a *App) OpenWebsite() {
	runtime.BrowserOpenURL(a.ctx, website)
}

func version() string {
	var file struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	json.Unmarshal(project, &file)
	return file.Info.ProductVersion
}

func (a *App) ChooseFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose where the files go", CanCreateDirectories: true})
}

func (a *App) Reveal(name string) error {
	path, err := a.find(name)
	if err != nil {
		return errors.New("That file is no longer there.")
	}
	return tidy.Reveal(path)
}

// Closing the window must not cut a move in half. If one takes long, the window goes away and the app quits after it.
func (a *App) finishWork(ctx context.Context) bool {
	if a.finished.Load() {
		return false
	}
	a.StopPDF()
	done := make(chan bool)
	go func() {
		a.mu.Lock()
		a.auto.Finish()
		a.finished.Store(true)
		close(done)
	}()
	select {
	case <-done:
		return false
	case <-time.After(300 * time.Millisecond):
	}
	runtime.WindowHide(ctx)
	go func() {
		<-done
		runtime.Quit(ctx)
	}()
	return true
}

func explain(err error, folder string) error {
	switch {
	case errors.Is(err, fs.ErrPermission) && goruntime.GOOS == "darwin":
		return errors.New("Your Mac is blocking access to " + folder + ". Open System Settings → Privacy & Security → Files and Folders, allow Spotter, then open the app again.")
	case errors.Is(err, fs.ErrPermission):
		return errors.New("You don't have permission to use " + folder + ".")
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("The " + folder + " folder could not be found.")
	}
	return err
}

var previews = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".avif": "image/avif", ".bmp": "image/bmp", ".heic": "image/heic", ".heif": "image/heif", ".svg": "image/svg+xml",
	".tif": "image/tiff", ".tiff": "image/tiff", ".ico": "image/x-icon", ".pdf": "application/pdf",
}

func (a *App) servePreview(w http.ResponseWriter, r *http.Request) {
	if id, found := strings.CutPrefix(r.URL.Path, "/page/"); found {
		a.servePage(w, r, id)
		return
	}
	name, found := strings.CutPrefix(r.URL.Path, "/preview/")
	// A whole path has slashes, which the web view would tidy up, so it comes as a parameter.
	if path := r.URL.Query().Get("path"); path != "" {
		name = path
	}
	kind := previews[strings.ToLower(filepath.Ext(name))]
	if !found || kind == "" {
		http.NotFound(w, r)
		return
	}
	path, err := a.find(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func newApp() (*App, error) {
	downloads, places, err := tidy.Places()
	if err != nil {
		return nil, err
	}
	settings, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	home := os.Getenv("TIDY_TEST_HOME")
	if home != "" {
		settings = home
		downloads = filepath.Join(home, "Downloads")
		for i := range places {
			places[i].Path = filepath.Join(home, places[i].Name)
		}
	}
	// On a Mac and Windows the app used to be called Tidy Downloads. Its settings stay in that folder, so an update keeps them.
	if goruntime.GOOS == "linux" {
		settings = filepath.Join(settings, "spotter")
	} else {
		settings = filepath.Join(settings, "Tidy Downloads")
	}
	folders := &tidy.Folders{Downloads: downloads, Usual: places, File: filepath.Join(settings, "folders.json")}
	library := &tidy.Library{Downloads: downloads, Folders: folders}
	auto := &tidy.Auto{Library: library, Folder: settings, Every: 10 * time.Second}
	return &App{library: library, folders: folders, index: &tidy.Index{Folders: folders}, auto: auto, renames: map[int64]bool{}, testing: home != ""}, nil
}

func (a *App) start(ctx context.Context) {
	a.ctx = ctx
	hideFullScreenBar()
	go a.auto.Work(context.Background())
	a.syncHelper()
}

// linuxOptions is set in window_linux.go.
var linuxOptions *linux.Options

func main() {
	mime.AddExtensionType(".js", "text/javascript")
	app, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	if len(os.Args) > 1 && os.Args[1] == "--background" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := app.auto.Help(ctx); err != nil {
			log.Fatal(err)
		}
		return
	}
	err = wails.Run(&options.App{
		Title:            "Spotter",
		Width:            1200,
		Height:           760,
		MinWidth:         760,
		MinHeight:        520,
		AssetServer:      &assetserver.Options{Assets: assets, Handler: http.HandlerFunc(app.servePreview)},
		OnStartup:        app.start,
		OnBeforeClose:    app.finishWork,
		Bind:             []any{app},
		BackgroundColour: &options.RGBA{},
		Mac:              &mac.Options{TitleBar: mac.TitleBarHiddenInset(), WebviewIsTransparent: true, WindowIsTranslucent: true},
		Linux:            linuxOptions,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "spotter",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { runtime.WindowUnminimise(app.ctx); runtime.Show(app.ctx) },
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
