package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync"

	"github.com/PRAVEENCHOURASIA01/tidy-downloads/tidy"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend
var assets embed.FS

type App struct {
	ctx     context.Context
	mu      sync.Mutex
	library tidy.Library
	places  []tidy.Place
}

type View struct {
	System      string       `json:"system"`
	FileManager string       `json:"fileManager"`
	Trash       string       `json:"trash"`
	Files       []tidy.File  `json:"files"`
	Places      []tidy.Place `json:"places"`
}

func (a *App) Load() (View, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	files, err := a.library.Files()
	places := []tidy.Place{}
	for _, place := range a.places {
		if info, err := os.Stat(place.Path); err == nil && info.IsDir() {
			places = append(places, place)
		}
	}
	return View{goruntime.GOOS, tidy.FileManager, tidy.Trash, files, places}, explain(err, "Downloads")
}

func (a *App) Copy(names []string, folder string) (tidy.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	result, err := a.library.Copy(names, folder)
	return result, explain(err, filepath.Base(folder))
}

func (a *App) Undo(id int64) (tidy.Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.library.Undo(id)
}

func (a *App) Delete(names []string) tidy.Result {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.library.Delete(names)
}

func (a *App) ChooseFolder() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose where the copies go", CanCreateDirectories: true})
}

func (a *App) Reveal(name string) error {
	path, err := a.library.Path(name)
	if err != nil {
		return errors.New("That file is no longer in Downloads.")
	}
	return tidy.Reveal(path)
}

func (a *App) finishWork(context.Context) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return false
}

func explain(err error, folder string) error {
	switch {
	case errors.Is(err, fs.ErrPermission) && goruntime.GOOS == "darwin":
		return errors.New("Your Mac is blocking access to " + folder + ". Open System Settings → Privacy & Security → Files and Folders, allow Tidy Downloads, then open the app again.")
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
	name, found := strings.CutPrefix(r.URL.Path, "/preview/")
	kind := previews[strings.ToLower(filepath.Ext(name))]
	if !found || kind == "" {
		http.NotFound(w, r)
		return
	}
	path, err := a.library.Path(name)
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
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func newApp() (*App, error) {
	settings, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	downloads, places, err := tidy.Places()
	if err != nil {
		return nil, err
	}
	history := filepath.Join(settings, "Tidy Downloads", "copies.json")
	if home := os.Getenv("TIDY_TEST_HOME"); home != "" {
		downloads, history = filepath.Join(home, "Downloads"), filepath.Join(home, "copies.json")
		for i := range places {
			places[i].Path = filepath.Join(home, places[i].Name)
		}
	}
	return &App{library: tidy.Library{Downloads: downloads, History: history}, places: places}, nil
}

func main() {
	mime.AddExtensionType(".js", "text/javascript")
	app, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	err = wails.Run(&options.App{
		Title:            "Tidy Downloads",
		Width:            1200,
		Height:           760,
		MinWidth:         760,
		MinHeight:        520,
		AssetServer:      &assetserver.Options{Assets: assets, Handler: http.HandlerFunc(app.servePreview)},
		OnStartup:        func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose:    app.finishWork,
		Bind:             []any{app},
		BackgroundColour: &options.RGBA{},
		Mac:              &mac.Options{TitleBar: mac.TitleBarHiddenInset(), WebviewIsTransparent: true, WindowIsTranslucent: true},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "tidy-downloads",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { runtime.WindowUnminimise(app.ctx); runtime.Show(app.ctx) },
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
