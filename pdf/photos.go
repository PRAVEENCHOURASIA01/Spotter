package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"strings"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// PhotoFormats are the picture formats that can go into a PDF on this computer.
var PhotoFormats = append([]string{"jpeg", "png", "webp", "gif", "bmp", "tiff"}, extraFormats...)

// A picture is stored the way a PDF wants it: a whole JPEG, or the compressed rows of a PNG.
type picture struct {
	width, height int
	turned        int
	colors        int
	jpeg          bool
	data          []byte
	profile       []byte
}

const (
	paperShort, paperLong = 595.28, 841.89
	margin                = 24
)

// Photos puts each photo on its own A4 page, turned to fit. JPEG photos go in untouched, so they lose no quality.
func Photos(ctx context.Context, files []string, out string, step Step) (err error) {
	defer func() {
		if err = stopped(ctx, err); err != nil {
			os.Remove(out)
		}
	}()
	return writeFile(out, func(w io.Writer) error {
		b := &builder{w: w}
		b.print("%%PDF-1.5\n%%\xe2\xe3\xcf\xd3\n")
		kids := []string{}
		for i, file := range files {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			step("write", i, len(files))
			var pictures []picture
			err := safely(func() (err error) { pictures, err = load(file); return err })
			if err != nil {
				return &FileError{file, err}
			}
			for _, p := range pictures {
				kids = append(kids, fmt.Sprintf("%d 0 R", b.photo(p)))
			}
		}
		b.at[1] = b.object(1, "<</Type/Pages/Count %d/Kids[%s]>>", len(kids), strings.Join(kids, " "))
		b.at[0] = b.object(0, "<</Type/Catalog/Pages 2 0 R>>")
		b.finish()
		return b.err
	})
}

type builder struct {
	w    io.Writer
	size int
	at   []int
	err  error
}

func (b *builder) write(data []byte) {
	if b.err == nil {
		var n int
		n, b.err = b.w.Write(data)
		b.size += n
	}
}

func (b *builder) print(format string, values ...any) { b.write(fmt.Appendf(nil, format, values...)) }

func (b *builder) reserve() int {
	for len(b.at) < 2 {
		b.at = append(b.at, 0)
	}
	b.at = append(b.at, 0)
	return len(b.at) - 1
}

func (b *builder) object(number int, format string, values ...any) int {
	start := b.size
	b.print("%d 0 obj\n", number+1)
	b.print(format, values...)
	b.print("\nendobj\n")
	return start
}

func (b *builder) stream(dict string, data []byte) int {
	number := b.reserve()
	b.at[number] = b.size
	b.print("%d 0 obj\n<<%s/Length %d>>\nstream\n", number+1, dict, len(data))
	b.write(data)
	b.print("\nendstream\nendobj\n")
	return number + 1
}

func (b *builder) photo(p picture) int {
	space := map[int]string{1: "/DeviceGray", 3: "/DeviceRGB"}[p.colors]
	if p.profile != nil {
		var packed bytes.Buffer
		z := zlib.NewWriter(&packed)
		z.Write(p.profile)
		z.Close()
		space = fmt.Sprintf("[/ICCBased %d 0 R]", b.stream(fmt.Sprintf("/N %d/Alternate%s/Filter/FlateDecode", p.colors, space), packed.Bytes()))
	}
	filter := "/Filter/DCTDecode"
	if !p.jpeg {
		filter = fmt.Sprintf("/Filter/FlateDecode/DecodeParms<</Predictor 15/Colors %d/BitsPerComponent 8/Columns %d>>", p.colors, p.width)
	}
	photo := b.stream(fmt.Sprintf("/Type/XObject/Subtype/Image/Width %d/Height %d/BitsPerComponent 8/ColorSpace%s%s", p.width, p.height, space, filter), p.data)

	w, h := float64(p.width), float64(p.height)
	if p.turned >= 5 {
		w, h = h, w
	}
	paperWidth, paperHeight := paperShort, paperLong
	if w > h {
		paperWidth, paperHeight = paperLong, paperShort
	}
	scale := min((paperWidth-2*margin)/w, (paperHeight-2*margin)/h, 1)
	w, h = w*scale, h*scale
	x, y := (paperWidth-w)/2, (paperHeight-h)/2
	// Cameras save photos sideways with a note about how to turn them. These are the eight possible notes.
	matrix := map[int][6]float64{
		2: {-w, 0, 0, h, x + w, y}, 3: {-w, 0, 0, -h, x + w, y + h}, 4: {w, 0, 0, -h, x, y + h},
		5: {0, -h, -w, 0, x + w, y + h}, 6: {0, -h, w, 0, x, y + h}, 7: {0, h, w, 0, x, y}, 8: {0, h, -w, 0, x + w, y},
	}
	m, turned := matrix[p.turned]
	if !turned {
		m = [6]float64{w, 0, 0, h, x, y}
	}
	content := b.stream("", fmt.Appendf(nil, "q %.3f %.3f %.3f %.3f %.3f %.3f cm /P Do Q", m[0], m[1], m[2], m[3], m[4], m[5]))
	page := b.reserve()
	b.at[page] = b.object(page, "<</Type/Page/Parent 2 0 R/MediaBox[0 0 %.2f %.2f]/Resources<</XObject<</P %d 0 R>>>>/Contents %d 0 R>>", paperWidth, paperHeight, photo, content)
	return page + 1
}

func (b *builder) finish() {
	start := b.size
	b.print("xref\n0 %d\n0000000000 65535 f \n", len(b.at)+1)
	for _, at := range b.at {
		b.print("%010d 00000 n \n", at)
	}
	b.print("trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(b.at)+1, start)
}

const mostPhotoPixels = 250_000_000

func load(path string) ([]picture, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	conf, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && (conf.Width < 1 || conf.Height < 1 || conf.Width > mostPhotoPixels/conf.Height) {
		return nil, ErrTooBig
	}
	if format == "tiff" {
		if pictures, err := scans(bytes.Clone(data)); err == nil {
			return pictures, nil
		}
		return native(data)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil && cutOff(data) {
		return nil, ErrPhoto
	}
	if err != nil {
		return native(data)
	}
	switch format {
	case "jpeg":
		colors := map[color.Model]int{color.GrayModel: 1, color.YCbCrModel: 3}[conf.ColorModel]
		if colors == 0 {
			p, err := asJPEG(decoded)
			p.turned = turned(data)
			return []picture{p}, err
		}
		return []picture{{conf.Width, conf.Height, turned(data), colors, true, data, photoProfile(data, colors)}}, nil
	case "png":
		if p, err := pngRows(data); err == nil {
			return []picture{p}, nil
		}
		p, err := asPNG(decoded)
		if parts, _ := pngChunks(data); err == nil {
			p.profile = unpackProfile(parts["iCCP"], p.colors)
		}
		return []picture{p}, err
	case "webp":
		p, err := asJPEG(decoded)
		return []picture{p}, err
	}
	p, err := asPNG(decoded)
	return []picture{p}, err
}

// cutOff finds photos that were not downloaded completely. macOS would open the first half and say nothing.
func cutOff(data []byte) bool {
	if bytes.HasPrefix(data, []byte{0xFF, 0xD8}) {
		at := 2
		segments(data, func(_ byte, part []byte) { at += 4 + len(part) })
		return !bytes.Contains(data[min(at, len(data)):], []byte{0xFF, 0xD9})
	}
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	// HEIC and AVIF files are a row of boxes that each start with their size.
	at := uint64(0)
	for at+16 <= uint64(len(data)) {
		size := uint64(binary.BigEndian.Uint32(data[at:]))
		if size == 1 {
			size = binary.BigEndian.Uint64(data[at+8:])
		}
		if size == 0 {
			return false
		}
		if size < 8 || size > uint64(len(data))-at {
			return true
		}
		at += size
	}
	return false
}

// A scanner often puts many pages in one TIFF. Each page is read by pointing the start of the file at it.
func scans(data []byte) ([]picture, error) {
	if len(data) < 8 {
		return nil, ErrPhoto
	}
	var order binary.ByteOrder = binary.LittleEndian
	if data[0] == 'M' {
		order = binary.BigEndian
	}
	pictures := []picture{}
	seen := map[uint32]bool{}
	for at := order.Uint32(data[4:]); at != 0; {
		if seen[at] || uint64(at)+2 > uint64(len(data)) || len(seen) > 2000 {
			return nil, ErrPhoto
		}
		seen[at] = true
		order.PutUint32(data[4:], at)
		conf, err := tiff.DecodeConfig(bytes.NewReader(data))
		if err != nil || conf.Width < 1 || conf.Height < 1 || conf.Width > mostPhotoPixels/conf.Height {
			return nil, ErrPhoto
		}
		page, err := tiff.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		p, err := asPNG(page)
		if err != nil {
			return nil, err
		}
		entries := uint64(order.Uint16(data[at:]))
		next := uint64(at) + 2 + entries*12
		if next+4 > uint64(len(data)) {
			return nil, ErrPhoto
		}
		for i := range entries {
			entry := data[uint64(at)+2+i*12:]
			if order.Uint16(entry) == 0x0112 {
				p.turned = int(order.Uint16(entry[8:]))
			}
		}
		pictures = append(pictures, p)
		at = order.Uint32(data[next:])
	}
	if len(pictures) == 0 {
		return nil, ErrPhoto
	}
	return pictures, nil
}

func onWhite(img image.Image) *image.RGBA {
	paper := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(paper, paper.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(paper, paper.Rect, img, img.Bounds().Min, draw.Over)
	return paper
}

func asJPEG(img image.Image) (picture, error) {
	paper := onWhite(img)
	var out bytes.Buffer
	err := jpeg.Encode(&out, paper, &jpeg.Options{Quality: 92})
	return picture{width: paper.Rect.Dx(), height: paper.Rect.Dy(), colors: 3, jpeg: true, data: out.Bytes()}, err
}

func asPNG(img image.Image) (picture, error) {
	if _, gray := img.(*image.Gray); !gray {
		img = onWhite(img)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return picture{}, err
	}
	return pngRows(out.Bytes())
}

func pngChunks(data []byte) (map[string][]byte, error) {
	chunks := map[string][]byte{}
	for at := 8; at+12 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[at:]))
		if size > len(data)-at-12 {
			return chunks, ErrPhoto
		}
		name := string(data[at+4 : at+8])
		chunks[name] = append(chunks[name], data[at+8:at+8+size]...)
		at += 12 + size
	}
	return chunks, nil
}

// pngRows takes the pixels of a simple PNG as they are. A PDF stores them the same way, so nothing is lost.
func pngRows(data []byte) (picture, error) {
	chunks, err := pngChunks(data)
	head := chunks["IHDR"]
	if err != nil || len(head) < 13 {
		return picture{}, ErrPhoto
	}
	colors := map[byte]int{0: 1, 2: 3}[head[9]]
	if colors == 0 || head[8] != 8 || head[12] != 0 || chunks["tRNS"] != nil {
		return picture{}, errors.New("not simple enough")
	}
	return picture{
		width: int(binary.BigEndian.Uint32(head)), height: int(binary.BigEndian.Uint32(head[4:])),
		colors: colors, data: chunks["IDAT"], profile: unpackProfile(chunks["iCCP"], colors),
	}, nil
}

func unpackProfile(chunk []byte, colors int) []byte {
	_, packed, found := bytes.Cut(chunk, []byte{0})
	if !found || len(packed) < 2 {
		return nil
	}
	z, err := zlib.NewReader(bytes.NewReader(packed[1:]))
	if err != nil {
		return nil
	}
	profile, err := io.ReadAll(io.LimitReader(z, 4<<20))
	if err != nil {
		return nil
	}
	return usable(profile, colors)
}

// usable makes sure a color profile fits the picture. A wrong one would spoil the colors.
func usable(profile []byte, colors int) []byte {
	space := map[int]string{1: "GRAY", 3: "RGB "}[colors]
	if len(profile) < 128 || string(profile[36:40]) != "acsp" || string(profile[16:20]) != space {
		return nil
	}
	return profile
}

// segments calls use for each part before the picture itself in a JPEG file.
func segments(data []byte, use func(marker byte, part []byte)) {
	for at := 2; at+4 <= len(data) && data[at] == 0xFF; {
		marker := data[at+1]
		if marker == 0xFF {
			at++
			continue
		}
		size := int(binary.BigEndian.Uint16(data[at+2:]))
		if marker == 0xDA || size < 2 || at+2+size > len(data) {
			return
		}
		use(marker, data[at+4:at+2+size])
		at += 2 + size
	}
}

func photoProfile(data []byte, colors int) []byte {
	parts := map[byte][]byte{}
	count := byte(0)
	segments(data, func(marker byte, part []byte) {
		if rest, found := bytes.CutPrefix(part, []byte("ICC_PROFILE\x00")); found && marker == 0xE2 && len(rest) > 2 {
			parts[rest[0]], count = rest[2:], rest[1]
		}
	})
	profile := []byte{}
	for i := byte(1); i <= count && i < math.MaxUint8; i++ {
		if parts[i] == nil {
			return nil
		}
		profile = append(profile, parts[i]...)
	}
	return usable(profile, colors)
}

func turned(data []byte) int {
	how := 1
	segments(data, func(marker byte, part []byte) {
		exif, found := bytes.CutPrefix(part, []byte("Exif\x00\x00"))
		if !found || marker != 0xE1 || len(exif) < 8 {
			return
		}
		var order binary.ByteOrder = binary.LittleEndian
		if exif[0] == 'M' {
			order = binary.BigEndian
		}
		at := uint64(order.Uint32(exif[4:]))
		if at+2 > uint64(len(exif)) {
			return
		}
		for i := range uint64(order.Uint16(exif[at:])) {
			entry := at + 2 + i*12
			if entry+12 > uint64(len(exif)) {
				return
			}
			if order.Uint16(exif[entry:]) == 0x0112 {
				how = int(order.Uint16(exif[entry+8:]))
			}
		}
	})
	return how
}
