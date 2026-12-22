package pdf

import (
	"bytes"
	"context"
	"image/jpeg"
	"os"
	"sync"
	"time"
)

// A Viewer draws small pictures of pages. It keeps the last PDF open, because the window asks for one page at a time.
type Viewer struct {
	mu       sync.Mutex
	engine   *engine
	document *document
	file     *os.File
	path     string
	changed  time.Time
}

func (v *Viewer) Pages(path string) (count int, err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	err = v.show(path)
	if err != nil {
		return 0, err
	}
	return v.document.pages, nil
}

func (v *Viewer) Page(path string, page int, side float64) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	// A late request must not open a PDF again that the window has let go of.
	if v.document == nil || v.path != path {
		return nil, ErrNoSuchPage
	}
	if page < 1 || page > v.document.pages {
		return nil, ErrNoSuchPage
	}
	picture, err := v.document.drawWithin(page-1, side)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = jpeg.Encode(&out, picture, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}

func (v *Viewer) show(path string) (err error) {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if v.document != nil && v.path == path && v.changed.Equal(info.ModTime()) {
		return nil
	}
	v.forget()
	defer func() {
		if err != nil {
			v.forget()
		}
	}()
	if v.file, err = os.Open(path); err != nil {
		return err
	}
	if v.engine, err = start(context.Background()); err != nil {
		return err
	}
	v.document, err = v.engine.open(v.file)
	v.path, v.changed = path, info.ModTime()
	return err
}

// Close lets go of the PDF, so it can be moved or deleted, and frees the memory.
func (v *Viewer) Close() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.forget()
}

func (v *Viewer) forget() {
	if v.document != nil {
		v.document.close()
	}
	if v.engine != nil {
		v.engine.close()
	}
	if v.file != nil {
		v.file.Close()
	}
	v.document, v.engine, v.file = nil, nil, nil
}
