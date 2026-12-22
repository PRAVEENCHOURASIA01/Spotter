package pdf

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// Without this, pdfcpu puts a settings folder of its own on every computer.
func init() { api.DisableConfigDir() }

// Step is told how far a job is. Doing is "read", "write" or "check".
type Step func(doing string, done, total int)

// FileError says which of several files a problem is about.
type FileError struct {
	File string
	Err  error
}

func (e *FileError) Error() string { return e.Err.Error() }
func (e *FileError) Unwrap() error { return e.Err }

type source struct {
	path  string
	pages []int
}

// Join puts whole PDFs one after another. It reports whether one of them was digitally signed.
func Join(ctx context.Context, files []string, out string, step Step) (signed bool, err error) {
	return run(ctx, out, func(e *engine, folder string) error {
		sources := []source{}
		for i, file := range files {
			if ctx.Err() != nil {
				return ErrStopped
			}
			step("read", i, len(files))
			ready, err := e.unlocked(file, folder, i, func(a *allowance) bool { return a.assemble || a.change })
			if err != nil {
				return &FileError{file, err}
			}
			sources = append(sources, ready)
		}
		return e.combine(sources, out, step, func() error {
			paths := []string{}
			for _, s := range sources {
				paths = append(paths, s.path)
			}
			return writeFile(out, func(w io.Writer) error { return api.Merge(ctx, "", paths, w, settings(), false) })
		})
	})
}

// Pages makes a PDF from some pages of another one. The first page is 1.
func Pages(ctx context.Context, file string, pages []int, out string, step Step) (signed bool, err error) {
	return run(ctx, out, func(e *engine, folder string) error {
		step("read", 0, 1)
		ready, err := e.unlocked(file, folder, 0, func(a *allowance) bool { return a.assemble || a.change })
		if err != nil {
			return err
		}
		if err := inside(pages, len(ready.pages)); err != nil {
			return err
		}
		chosen := []string{}
		for _, page := range pages {
			chosen = append(chosen, strconv.Itoa(page))
		}
		return e.combine([]source{{ready.path, pages}}, out, step, func() error {
			in, err := os.Open(ready.path)
			if err != nil {
				return err
			}
			defer in.Close()
			return writeFile(out, func(w io.Writer) error { return api.Collect(ctx, in, w, chosen, settings()) })
		})
	})
}

// Pictures saves pages as JPG files in a folder, sharp enough to print.
func Pictures(ctx context.Context, file string, pages []int, folder string, step Step) error {
	_, err := run(ctx, "", func(e *engine, _ string) error {
		return e.with(file, func(d *document) error {
			if err := d.allows(func(a *allowance) bool { return a.copy }); err != nil {
				return err
			}
			if err := inside(pages, d.pages); err != nil {
				return err
			}
			digits := len(strconv.Itoa(pages[len(pages)-1]))
			for i, page := range pages {
				if ctx.Err() != nil {
					return ErrStopped
				}
				step("write", i, len(pages))
				picture, err := d.drawAt(page-1, 200)
				if err != nil {
					return err
				}
				name := filepath.Join(folder, fmt.Sprintf("Page %0*d.jpg", digits, page))
				if err := writeFile(name, func(w io.Writer) error { return jpeg.Encode(w, picture, &jpeg.Options{Quality: 92}) }); err != nil {
					return err
				}
			}
			return nil
		})
	})
	return err
}

func inside(pages []int, count int) error {
	for _, page := range pages {
		if page < 1 || page > count {
			return ErrNoSuchPage
		}
	}
	if len(pages) == 0 {
		return ErrNoSuchPage
	}
	return nil
}

// run returns at once when it is stopped. The page being drawn at that moment is finished and thrown away.
func run(ctx context.Context, out string, job func(e *engine, folder string) error) (signed bool, err error) {
	done := make(chan struct{})
	var found bool
	var problem error
	go func() {
		defer close(done)
		found, problem = carryOut(ctx, out, job)
	}()
	select {
	case <-done:
		return found, problem
	case <-ctx.Done():
		return false, ErrStopped
	}
}

// carryOut gives a job its own engine and a folder for temporary files, and leaves nothing behind when it fails.
func carryOut(ctx context.Context, out string, job func(e *engine, folder string) error) (signed bool, err error) {
	defer func() {
		if wrong := recover(); wrong != nil {
			err = ErrDamaged
		}
		if err = stopped(ctx, err); err != nil && out != "" {
			os.Remove(out)
		}
	}()
	folder, err := os.MkdirTemp("", "tidy-pdf-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(folder)
	e, err := start(ctx)
	if err != nil {
		return false, err
	}
	defer e.close()
	err = job(e, folder)
	return e.signed, err
}

func (e *engine) with(file string, use func(d *document) error) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	d, err := e.open(in)
	if err != nil {
		return err
	}
	defer d.close()
	return use(d)
}

// unlocked checks that a PDF can be used. If its contents are scrambled but need no password, it makes a readable copy.
func (e *engine) unlocked(file, folder string, number int, allowed func(*allowance) bool) (source, error) {
	ready := source{path: file}
	err := e.with(file, func(d *document) error {
		if err := d.allows(allowed); err != nil {
			return err
		}
		if found, err := e.api.FPDF_GetSignatureCount(&requests.FPDF_GetSignatureCount{Document: d.ref}); err == nil && found.Count > 0 {
			e.signed = true
		}
		for page := range d.pages {
			ready.pages = append(ready.pages, page+1)
		}
		if !d.secure {
			return nil
		}
		// The file name becomes a bookmark in a joined PDF, so the copy has to keep it.
		ready.path = filepath.Join(folder, strconv.Itoa(number), filepath.Base(file))
		if err := os.MkdirAll(filepath.Dir(ready.path), 0o700); err != nil {
			return err
		}
		return d.save(ready.path, requests.SaveFlagRemoveSecurity)
	})
	return ready, err
}

func (d *document) save(path string, flags requests.SaveFlags) error {
	return writeFile(path, func(w io.Writer) error {
		_, err := d.api.FPDF_SaveAsCopy(&requests.FPDF_SaveAsCopy{Document: d.ref, FileWriter: w, Flags: flags})
		return err
	})
}

// combine writes a PDF and then compares every page with the original.
// pdfcpu keeps bookmarks and forms but gives up on some damaged PDFs, so PDFium is the second try.
func (e *engine) combine(sources []source, out string, step Step, write func() error) error {
	step("write", 0, 1)
	err := safely(write)
	if err == nil {
		err = e.same(sources, out, exact, step)
	}
	if err == nil || e.ctx.Err() != nil {
		return err
	}
	step("write", 0, 1)
	if err := e.copyPages(sources, out); err != nil {
		return err
	}
	return e.same(sources, out, exact, step)
}

func (e *engine) copyPages(sources []source, out string) error {
	made, err := e.api.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	if err != nil {
		return err
	}
	all := &document{engine: e, ref: made.Document}
	defer all.close()
	for _, s := range sources {
		if e.ctx.Err() != nil {
			return ErrStopped
		}
		err := e.with(s.path, func(d *document) error {
			indices := []int{}
			for _, page := range s.pages {
				indices = append(indices, page-1)
			}
			if _, err := e.api.FPDF_ImportPagesByIndex(&requests.FPDF_ImportPagesByIndex{Source: d.ref, Destination: all.ref, PageIndices: indices, Index: all.pages}); err != nil {
				return err
			}
			kind, err := e.api.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: d.ref})
			for range indices {
				if err == nil && kind.FormType != enums.FPDF_FORMTYPE_NONE {
					err = all.flatten(all.pages)
				}
				all.pages++
			}
			return err
		})
		if err != nil {
			return err
		}
	}
	return all.save(out, requests.SaveFlagNoIncremental)
}

// flatten turns filled-in form fields into normal text, because copied pages lose the form they belong to.
func (d *document) flatten(page int) error {
	loaded, err := d.api.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: page})
	if err != nil {
		return err
	}
	defer d.api.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page})
	_, err = d.api.FPDFPage_Flatten(&requests.FPDFPage_Flatten{Page: requests.Page{ByReference: &loaded.Page}, Usage: requests.FPDFPage_FlattenUsageNormalDisplay})
	return err
}

// same draws every page of the new PDF beside the page it came from.
func (e *engine) same(sources []source, out string, alike func(a, b *image.RGBA) bool, step Step) error {
	total := 0
	for _, s := range sources {
		total += len(s.pages)
	}
	return e.with(out, func(made *document) error {
		if made.pages != total {
			return ErrDifferent
		}
		at := 0
		for _, s := range sources {
			err := e.with(s.path, func(d *document) error {
				for _, page := range s.pages {
					if e.ctx.Err() != nil {
						return ErrStopped
					}
					step("check", at, total)
					before, err := d.drawWithin(page-1, 700)
					if err != nil {
						return err
					}
					after, err := made.drawWithin(at, 700)
					if err != nil {
						return err
					}
					if !alike(before, after) {
						return ErrDifferent
					}
					at++
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func exact(a, b *image.RGBA) bool { return a.Rect == b.Rect && bytes.Equal(a.Pix, b.Pix) }

func settings() *model.Configuration {
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	conf.Offline = true
	return conf
}

func safely(action func() error) (err error) {
	defer func() {
		if wrong := recover(); wrong != nil {
			err = fmt.Errorf("%v", wrong)
		}
	}()
	return action()
}

func writeFile(path string, write func(w io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	buffer := bufio.NewWriterSize(file, 1<<20)
	return errors.Join(write(buffer), buffer.Flush(), file.Close())
}
