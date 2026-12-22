// Package pdf makes and changes PDFs on this computer. It never touches the files it is given.
package pdf

import (
	"context"
	"errors"
	"image"
	"io"
	"math"
	"runtime/debug"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

var (
	ErrLocked     = errors.New("It is locked with a password.")
	ErrProtected  = errors.New("Its owner doesn't allow this.")
	ErrDamaged    = errors.New("It is damaged or not a real PDF.")
	ErrStopped    = errors.New("Stopped.")
	ErrSmall      = errors.New("This PDF is already about as small as it gets.")
	ErrDifferent  = errors.New("The new PDF would not look the same, so it was not saved.")
	ErrPhoto      = errors.New("This picture is damaged or in a format that can't be used here.")
	ErrTooBig     = errors.New("It is too big for this.")
	ErrNoSuchPage = errors.New("That page is not in this PDF.")
)

// Getting PDFium ready takes about a second, so the result is kept until the app closes.
var compiled = sync.OnceValue(wazero.NewCompilationCache)

// An engine is PDFium inside a WebAssembly sandbox: a broken or hostile PDF can't crash the app or reach other files.
type engine struct {
	ctx  context.Context
	pool pdfium.Pool
	api  pdfium.Pdfium
	// A signature stops counting as soon as a PDF changes, and people should know that.
	signed bool
}

func start(ctx context.Context) (*engine, error) {
	conf := wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
		WithCompilationCache(compiled())
	pool, err := webassembly.Init(webassembly.Config{
		Context: ctx, MaxIdle: 1, MaxTotal: 1, RuntimeConfig: conf, FSConfig: wazero.NewFSConfig().WithFSMount(fonts(), "/"), Stdout: io.Discard, Stderr: io.Discard,
	})
	if err != nil {
		return nil, stopped(ctx, err)
	}
	instance, err := pool.GetInstance(time.Minute)
	if err != nil {
		pool.Close()
		return nil, stopped(ctx, err)
	}
	first.Do(debug.FreeOSMemory)
	return &engine{ctx: ctx, pool: pool, api: instance}, nil
}

// Both leave hundreds of megabytes behind that Go would otherwise keep: getting PDFium ready for the first time, and a finished PDF.
var first sync.Once

func (e *engine) close() {
	e.api.Close()
	e.pool.Close()
	debug.FreeOSMemory()
}

func stopped(ctx context.Context, err error) error {
	if err != nil && ctx.Err() != nil {
		return ErrStopped
	}
	return err
}

type document struct {
	*engine
	ref    references.FPDF_DOCUMENT
	form   *references.FPDF_FORMHANDLE
	pages  int
	secure bool
}

func (e *engine) open(file io.ReadSeeker) (*document, error) {
	size, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	opened, err := e.api.OpenDocument(&requests.OpenDocument{FileReader: file, FileReaderSize: size})
	switch {
	case errors.Is(err, pdfiumerrors.ErrPassword):
		return nil, ErrLocked
	case errors.Is(err, pdfiumerrors.ErrSecurity):
		return nil, ErrProtected
	case err != nil:
		if e.ctx.Err() != nil {
			return nil, ErrStopped
		}
		return nil, ErrDamaged
	}
	d := &document{engine: e, ref: opened.Document}
	count, err := e.api.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: d.ref})
	if err != nil || count.PageCount < 1 {
		d.close()
		return nil, ErrDamaged
	}
	d.pages = count.PageCount
	if security, err := e.api.FPDF_GetSecurityHandlerRevision(&requests.FPDF_GetSecurityHandlerRevision{Document: d.ref}); err == nil {
		d.secure = security.SecurityHandlerRevision >= 0
	}
	if form, err := e.api.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{Document: d.ref, FormFillInfo: noForms}); err == nil {
		d.form = &form.FormHandle
	}
	return d, nil
}

// Forms are only drawn, never filled in, so nothing here has to do anything.
var noForms = structs.FPDF_FORMFILLINFO{
	FFI_Invalidate:         func(references.FPDF_PAGE, float64, float64, float64, float64) {},
	FFI_SetCursor:          func(enums.FXCT) {},
	FFI_SetTimer:           func(int, func(int)) int { return 0 },
	FFI_KillTimer:          func(int) {},
	FFI_GetLocalTime:       func() structs.FPDF_SYSTEMTIME { return structs.FPDF_SYSTEMTIME{} },
	FFI_GetPage:            func(references.FPDF_DOCUMENT, int) *references.FPDF_PAGE { return nil },
	FFI_GetRotation:        func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION { return 0 },
	FFI_ExecuteNamedAction: func(string) {},
}

func (d *document) close() {
	if d.form != nil {
		d.api.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: *d.form})
	}
	d.api.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: d.ref})
}

func (d *document) allows(allowed func(*allowance) bool) error {
	if !d.secure {
		return nil
	}
	permissions, err := d.api.FPDF_GetDocPermissions(&requests.FPDF_GetDocPermissions{Document: d.ref})
	if err != nil || !allowed(&allowance{permissions.ModifyContents, permissions.AssembleDocument, permissions.CopyOrExtractText}) {
		return ErrProtected
	}
	return nil
}

type allowance struct{ change, assemble, copy bool }

// size is in points, 72 to the inch, the way the page is shown.
func (d *document) size(page int) (width, height float64, err error) {
	size, err := d.api.FPDF_GetPageSizeByIndex(&requests.FPDF_GetPageSizeByIndex{Document: d.ref, Index: page})
	if err != nil {
		return 0, 0, stopped(d.ctx, ErrDamaged)
	}
	if !(size.Width > 0 && size.Height > 0) || math.IsInf(size.Width*size.Height, 0) {
		return 0, 0, ErrDamaged
	}
	return size.Width, size.Height, nil
}

// draw shows a page on white paper with its notes and filled-in forms, the way a PDF viewer does.
func (d *document) draw(page, width, height int) (*image.RGBA, error) {
	loaded, err := d.api.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: page})
	if err != nil {
		return nil, stopped(d.ctx, ErrDamaged)
	}
	defer d.api.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page})
	// With an alpha channel, PDFium smooths letters in gray. Without one, letters in forms get colored edges.
	created, err := d.api.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: width, Height: height, Alpha: 1})
	if err != nil {
		return nil, stopped(d.ctx, ErrTooBig)
	}
	bitmap := created.Bitmap
	defer d.api.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bitmap})
	if _, err := d.api.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{Bitmap: bitmap, Width: width, Height: height, Color: 0xFFFFFFFF}); err != nil {
		return nil, stopped(d.ctx, err)
	}
	const flags = enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER
	shown := requests.Page{ByReference: &loaded.Page}
	if _, err := d.api.FPDF_RenderPageBitmap(&requests.FPDF_RenderPageBitmap{Bitmap: bitmap, Page: shown, SizeX: width, SizeY: height, Flags: flags}); err != nil {
		return nil, stopped(d.ctx, ErrDamaged)
	}
	if d.form != nil {
		if _, err := d.api.FPDF_FFLDraw(&requests.FPDF_FFLDraw{FormHandle: *d.form, Bitmap: bitmap, Page: shown, SizeX: width, SizeY: height, Flags: flags}); err != nil {
			return nil, stopped(d.ctx, ErrDamaged)
		}
	}
	buffer, err := d.api.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bitmap})
	if err != nil {
		return nil, stopped(d.ctx, err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	if copy(picture.Pix, buffer.Buffer) != len(picture.Pix) {
		return nil, ErrDamaged
	}
	for i := 3; i < len(picture.Pix); i += 4 {
		picture.Pix[i] = 255
	}
	return picture, nil
}

const mostPixels = 60_000_000

// drawAt draws a page at the given pixels per inch, or a bit less when a poster would not fit in memory.
func (d *document) drawAt(page int, dpi float64) (*image.RGBA, error) {
	width, height, err := d.size(page)
	if err != nil {
		return nil, err
	}
	scale := min(dpi/72, math.Sqrt(mostPixels/(width*height)), 30000/max(width, height))
	return d.draw(page, max(1, int(math.Round(width*scale))), max(1, int(math.Round(height*scale))))
}

// drawWithin draws a page so that its longer side has this many pixels.
func (d *document) drawWithin(page int, side float64) (*image.RGBA, error) {
	width, height, err := d.size(page)
	if err != nil {
		return nil, err
	}
	return d.drawAt(page, 72*side/max(width, height))
}
