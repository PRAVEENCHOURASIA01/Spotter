package pdf

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"os"

	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/structs"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	xdraw "golang.org/x/image/draw"
)

const (
	enoughDPI  = 150
	goodEnough = 72
	// Screenshots and drawings show JPEG damage much sooner than photos.
	drawingsToo = 88
)

// Smaller rewrites a PDF without waste and stores its photos at the sharpness a screen or a home printer can show.
func Smaller(ctx context.Context, file, out string, step Step) (signed bool, err error) {
	return run(ctx, out, func(e *engine, folder string) error {
		before, err := os.Stat(file)
		if err != nil {
			return err
		}
		step("read", 0, 1)
		ready, err := e.unlocked(file, folder, 0, func(a *allowance) bool { return a.change })
		if err != nil {
			return err
		}
		shown, err := e.photoSizes(ready, step)
		if err != nil {
			return err
		}
		err = safely(func() error { return rewrite(ctx, ready.path, out, shown, step) })
		if err != nil {
			if ctx.Err() == nil {
				err = ErrDamaged
			}
			return err
		}
		after, err := os.Stat(out)
		if err != nil {
			return err
		}
		if after.Size() > before.Size()*9/10 {
			return ErrSmall
		}
		return e.same([]source{ready}, out, nearly, step)
	})
}

type pixels struct{ width, height int }

// photoSizes finds how many inches one pixel of every photo covers. The same photo can be used on many pages.
func (e *engine) photoSizes(file source, step Step) (map[pixels]float64, error) {
	shown := map[pixels]float64{}
	return shown, e.with(file.path, func(d *document) error {
		for page := range d.pages {
			if e.ctx.Err() != nil {
				return ErrStopped
			}
			step("read", page, d.pages)
			loaded, err := e.api.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: d.ref, Index: page})
			if err != nil {
				return ErrDamaged
			}
			at := requests.Page{ByReference: &loaded.Page}
			count, err := e.api.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: at})
			for i := 0; err == nil && i < count.Count; i++ {
				object, wrong := e.api.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: at, Index: i})
				if wrong != nil {
					err = wrong
					break
				}
				err = e.measure(object.PageObject, structs.FPDF_FS_MATRIX{A: 1, D: 1}, shown, 0)
			}
			e.api.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: loaded.Page})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *engine) measure(object references.FPDF_PAGEOBJECT, outer structs.FPDF_FS_MATRIX, shown map[pixels]float64, depth int) error {
	kind, err := e.api.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: object})
	if err != nil {
		return err
	}
	if kind.Type != enums.FPDF_PAGEOBJ_IMAGE && kind.Type != enums.FPDF_PAGEOBJ_FORM || depth > 12 {
		return nil
	}
	own, err := e.api.FPDFPageObj_GetMatrix(&requests.FPDFPageObj_GetMatrix{PageObject: object})
	if err != nil {
		return err
	}
	m := times(own.Matrix, outer)
	if kind.Type == enums.FPDF_PAGEOBJ_IMAGE {
		size, err := e.api.FPDFImageObj_GetImagePixelSize(&requests.FPDFImageObj_GetImagePixelSize{ImageObject: object})
		if err != nil {
			return err
		}
		key := pixels{int(size.Width), int(size.Height)}
		inches := max(math.Hypot(float64(m.A), float64(m.B))/float64(max(1, key.width)), math.Hypot(float64(m.C), float64(m.D))/float64(max(1, key.height))) / 72
		shown[key] = max(shown[key], inches)
		return nil
	}
	count, err := e.api.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: object})
	for i := 0; err == nil && i < count.Count; i++ {
		part, wrong := e.api.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: object, Index: uint64(i)})
		if wrong != nil {
			return wrong
		}
		err = e.measure(part.PageObject, m, shown, depth+1)
	}
	return err
}

func times(a, b structs.FPDF_FS_MATRIX) structs.FPDF_FS_MATRIX {
	return structs.FPDF_FS_MATRIX{
		A: a.A*b.A + a.B*b.C, B: a.A*b.B + a.B*b.D,
		C: a.C*b.A + a.D*b.C, D: a.C*b.B + a.D*b.D,
		E: a.E*b.A + a.F*b.C + b.E, F: a.E*b.B + a.F*b.D + b.F,
	}
}

func rewrite(ctx context.Context, file, out string, shown map[pixels]float64, step Step) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	conf := settings()
	conf.Cmd = model.OPTIMIZE
	doc, err := api.ReadValidateAndOptimize(ctx, in, conf, nil)
	if err != nil {
		return err
	}
	masks := map[int]bool{}
	for _, entry := range doc.Table {
		if stream, ok := photo(entry); ok {
			for _, name := range []string{"SMask", "Mask"} {
				if ref := stream.IndirectRefEntry(name); ref != nil {
					masks[ref.ObjectNumber.Value()] = true
				}
			}
		}
	}
	done := 0
	for number, entry := range doc.Table {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		step("write", done, len(doc.Table))
		done++
		if stream, ok := photo(entry); ok && !masks[number] {
			if lighter, ok := lighten(doc, stream, shown); ok {
				entry.Object = lighter
			}
		}
	}
	return writeFile(out, func(w io.Writer) error { return api.WriteContext(ctx, doc, w) })
}

func photo(entry *model.XRefTableEntry) (types.StreamDict, bool) {
	if entry == nil || entry.Free {
		return types.StreamDict{}, false
	}
	stream, ok := entry.Object.(types.StreamDict)
	return stream, ok && stream.Image()
}

// lighten stores a photo as a smaller JPEG. Anything unusual is left exactly as it is.
func lighten(doc *model.Context, stream types.StreamDict, shown map[pixels]float64) (types.StreamDict, bool) {
	width, height, bits := stream.IntEntry("Width"), stream.IntEntry("Height"), stream.IntEntry("BitsPerComponent")
	_, inverted := stream.Find("Decode")
	mask, masked := stream.Find("Mask")
	if _, list := mask.(types.Array); masked && list || inverted || width == nil || height == nil || bits == nil || *bits != 8 {
		return stream, false
	}
	if len(stream.Raw) < 20_000 || len(stream.FilterPipeline) != 1 || *width < 1 || *height < 1 || *width > mostPhotoPixels / *height {
		return stream, false
	}
	colors := components(doc, stream)
	if colors == 0 {
		return stream, false
	}
	var img image.Image
	keep, quality := 0.8, goodEnough
	switch stream.FilterPipeline[0].Name {
	case "DCTDecode":
		decoded, err := jpeg.Decode(bytes.NewReader(stream.Raw))
		if err != nil || decoded.Bounds().Dx() != *width || decoded.Bounds().Dy() != *height {
			return stream, false
		}
		if model := decoded.ColorModel(); colors == 3 && model != color.YCbCrModel || colors == 1 && model != color.GrayModel {
			return stream, false
		}
		img = decoded
	case "FlateDecode":
		copied := stream
		copied.Content = nil
		if err := copied.Decode(); err != nil || len(copied.Content) < *width**height*colors {
			return stream, false
		}
		img = raw(copied.Content, *width, *height, colors)
		keep, quality = 0.5, drawingsToo
	default:
		return stream, false
	}
	if scale := enoughDPI * shown[pixels{*width, *height}]; scale > 0 && scale < 0.8 {
		w, h := max(1, int(math.Round(float64(*width)*scale))), max(1, int(math.Round(float64(*height)*scale)))
		img = shrink(img, w, h, colors)
	} else if packedBefore(stream.Raw) {
		return stream, false
	}
	var packed bytes.Buffer
	if err := jpeg.Encode(&packed, img, &jpeg.Options{Quality: quality}); err != nil || float64(packed.Len()) > keep*float64(len(stream.Raw)) {
		return stream, false
	}
	lighter := stream
	lighter.Dict = stream.Dict.Clone().(types.Dict)
	lighter.Raw, lighter.Content = packed.Bytes(), nil
	size := int64(packed.Len())
	lighter.StreamLength, lighter.StreamLengthObjNr = &size, nil
	lighter.FilterPipeline = []types.PDFFilter{{Name: "DCTDecode"}}
	lighter.Delete("DecodeParms")
	lighter.Update("Filter", types.Name("DCTDecode"))
	lighter.Update("Length", types.Integer(size))
	lighter.Update("Width", types.Integer(img.Bounds().Dx()))
	lighter.Update("Height", types.Integer(img.Bounds().Dy()))
	return lighter, true
}

// packedBefore finds JPEGs that already gave up detail to be small. Doing it again would only make them look worse.
func packedBefore(data []byte) bool {
	const steps = 860 // The sum of the rounding steps in a JPEG of quality 88. A bigger sum means lower quality.
	found := false
	segments(data, func(marker byte, part []byte) {
		if marker == 0xDB && len(part) >= 65 && part[0] == 0 {
			sum := 0
			for _, step := range part[1:65] {
				sum += int(step)
			}
			found = sum >= steps
		}
	})
	return found
}

// components is 1 for gray, 3 for color and 0 for anything a plain JPEG can't hold.
func components(doc *model.Context, stream types.StreamDict) int {
	entry, found := stream.Find("ColorSpace")
	if !found {
		return 0
	}
	space, err := doc.Dereference(entry)
	if err != nil {
		return 0
	}
	switch space := space.(type) {
	case types.Name:
		return map[string]int{"DeviceGray": 1, "DeviceRGB": 3}[space.Value()]
	case types.Array:
		if len(space) < 2 {
			return 0
		}
		name, err := doc.Dereference(space[0])
		if err != nil {
			return 0
		}
		switch name {
		case types.Name("CalGray"):
			return 1
		case types.Name("CalRGB"):
			return 3
		case types.Name("ICCBased"):
			if profile, _, err := doc.DereferenceStreamDict(space[1]); err == nil && profile != nil {
				if n := profile.IntEntry("N"); n != nil && (*n == 1 || *n == 3) {
					return *n
				}
			}
		}
	}
	return 0
}

func raw(data []byte, width, height, colors int) image.Image {
	if colors == 1 {
		return &image.Gray{Pix: data, Stride: width, Rect: image.Rect(0, 0, width, height)}
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for from, to := 0, 0; to < len(img.Pix); from, to = from+3, to+4 {
		img.Pix[to], img.Pix[to+1], img.Pix[to+2], img.Pix[to+3] = data[from], data[from+1], data[from+2], 255
	}
	return img
}

func shrink(img image.Image, width, height, colors int) image.Image {
	var small xdraw.Image = image.NewRGBA(image.Rect(0, 0, width, height))
	if colors == 1 {
		small = image.NewGray(image.Rect(0, 0, width, height))
	}
	xdraw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	return small
}

// nearly compares two pages in small squares. Slightly softer photos pass, but missing or moved things don't.
func nearly(a, b *image.RGBA) bool {
	if a.Rect != b.Rect {
		return false
	}
	const square, most = 8, 26
	for y := 0; y < a.Rect.Dy(); y += square {
		for x := 0; x < a.Rect.Dx(); x += square {
			var sums [3]int
			count := 0
			for row := y; row < min(y+square, a.Rect.Dy()); row++ {
				for column := x; column < min(x+square, a.Rect.Dx()); column++ {
					i := row*a.Stride + column*4
					for c := range sums {
						sums[c] += int(a.Pix[i+c]) - int(b.Pix[i+c])
					}
					count++
				}
			}
			for _, sum := range sums {
				if max(sum, -sum) > most*count {
					return false
				}
			}
		}
	}
	return true
}
