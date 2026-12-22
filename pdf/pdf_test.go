package pdf

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
)

var quiet = func(string, int, int) {}

func put(t *testing.T, folder, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// written makes a PDF from its objects. The first one has to be the catalog.
func written(objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	at := []int{}
	for i, object := range objects {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, a := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&b, "trailer\n<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return b.Bytes()
}

func streamed(dict, content string) string {
	return fmt.Sprintf("<<%s/Length %d>>\nstream\n%s\nendstream", dict, len(content), content)
}

// colored has one page for each color, such as "1 0 0" for red.
func colored(extra string, colors ...string) []byte {
	objects := []string{"<</Type/Catalog/Pages 2 0 R>>", ""}
	kids := ""
	for _, c := range colors {
		kids += fmt.Sprintf("%d 0 R ", len(objects)+1)
		objects = append(objects, fmt.Sprintf("<</Type/Page/Parent 2 0 R/Contents %d 0 R%s>>", len(objects)+2, extra), streamed("", c+" rg 0 0 1000 1000 re f"))
	}
	objects[1] = fmt.Sprintf("<</Type/Pages/Kids[%s]/Count %d/MediaBox[0 0 200 300]>>", kids, len(colors))
	return written(objects...)
}

func filledForm(value string) []byte {
	return written(
		"<</Type/Catalog/Pages 2 0 R/AcroForm<</Fields[6 0 R]/DR<</Font<</F1 5 0 R>>>>/DA(/F1 24 Tf 0 g)>>/Outlines 9 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[0 0 400 400]/Resources<</Font<</F1 5 0 R>>>>>>",
		"<</Type/Page/Parent 2 0 R/Contents 4 0 R/Annots[6 0 R 8 0 R]>>",
		streamed("", "BT /F1 30 Tf 40 330 Td (Form) Tj ET"),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
		"<</Type/Annot/Subtype/Widget/FT/Tx/T(field)/V("+value+")/Rect[40 200 360 240]/F 4/P 3 0 R/DA(/F1 24 Tf 0 g)/AP<</N 7 0 R>>>>",
		streamed("/Type/XObject/Subtype/Form/BBox[0 0 320 40]/Resources<</Font<</F1 5 0 R>>>>", "/Tx BMC BT /F1 24 Tf 4 10 Td ("+value+") Tj ET EMC"),
		"<</Type/Annot/Subtype/Link/Rect[40 100 200 130]/Border[0 0 2]/C[1 0 0]/A<</S/URI/URI(https://example.com)>>>>",
		"<</Type/Outlines/First 10 0 R/Last 10 0 R/Count 1>>",
		"<</Title(Chapter)/Parent 9 0 R/Dest[3 0 R /Fit]>>",
	)
}

func pagesOf(t *testing.T, path string, side float64) []image.Image {
	t.Helper()
	var v Viewer
	defer v.Close()
	count, err := v.Pages(path)
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(path), err)
	}
	pages := []image.Image{}
	for page := 1; page <= count; page++ {
		data, err := v.Page(path, page, side)
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, img)
	}
	return pages
}

func near(got color.Color, want color.RGBA) bool {
	r, g, b, _ := got.RGBA()
	off := func(a uint32, b uint8) bool { d := int(a>>8) - int(b); return d < -14 || d > 14 }
	return !off(r, want.R) && !off(g, want.G) && !off(b, want.B)
}

// middles describes a page by the color in its middle.
func middles(pages []image.Image) string {
	names := map[string]color.RGBA{"red": {255, 0, 0, 255}, "green": {0, 255, 0, 255}, "blue": {0, 0, 255, 255}, "white": {255, 255, 255, 255}}
	got := []string{}
	for _, page := range pages {
		name := fmt.Sprint(page.At(page.Bounds().Dx()/2, page.Bounds().Dy()/2))
		for word, c := range names {
			if near(page.At(page.Bounds().Dx()/2, page.Bounds().Dy()/2), c) {
				name = word
			}
		}
		got = append(got, name)
	}
	return strings.Join(got, " ")
}

func dark(img image.Image, area image.Rectangle) int {
	count := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); r+g+b < 3*0x6000 {
				count++
			}
		}
	}
	return count
}

var corners = [4]color.RGBA{{230, 20, 20, 255}, {20, 200, 20, 255}, {20, 20, 230, 255}, {240, 220, 20, 255}}

// quarters has red, green, blue and yellow in its corners, so it shows which way up it is.
func quarters(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetRGBA(x, y, corners[y*2/height*2+x*2/width])
		}
	}
	return img
}

func jpegWith(img image.Image, segments ...[]byte) []byte {
	var b bytes.Buffer
	jpeg.Encode(&b, img, &jpeg.Options{Quality: 95})
	data := append([]byte{}, b.Bytes()[:2]...)
	for _, s := range segments {
		data = append(data, s...)
	}
	return append(data, b.Bytes()[2:]...)
}

func exif(how int) []byte {
	body := []byte("Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00")
	body = append(body, byte(how), 0, 0, 0, 0, 0, 0)
	return append([]byte{0xFF, 0xE1, 0, byte(len(body) + 2)}, body...)
}

// seen lists the corner colors of a photo on its page, clockwise from the top left would be 0 1 3 2.
func seen(t *testing.T, page image.Image, photo image.Rectangle) string {
	t.Helper()
	got := ""
	for _, y := range []int{1, 3} {
		for _, x := range []int{1, 3} {
			at := page.At(photo.Min.X+photo.Dx()*x/4, photo.Min.Y+photo.Dy()*y/4)
			found := "?"
			for i, c := range corners {
				if near(at, c) {
					found = fmt.Sprint(i)
				}
			}
			got += found
		}
	}
	return got
}

func inked(img image.Image) image.Rectangle {
	area := image.Rectangle{}
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); min(r, g, b) < 0xC000 {
				area = area.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return area
}

func TestPhotosTheRightWayUp(t *testing.T) {
	dir := t.TempDir()
	files := []string{}
	for how := 1; how <= 8; how++ {
		files = append(files, put(t, dir, fmt.Sprintf("%d.jpg", how), jpegWith(quarters(800, 600), exif(how))))
	}
	out := filepath.Join(dir, "out.pdf")
	if err := Photos(context.Background(), files, out, quiet); err != nil {
		t.Fatal(err)
	}
	// What the eight camera notes mean, as the corners top left, top right, bottom left, bottom right.
	want := []string{"0123", "1032", "3210", "2301", "0213", "2031", "3120", "1302"}
	for i, page := range pagesOf(t, out, 842) {
		photo := inked(page)
		if got := seen(t, page, photo); got != want[i] {
			t.Errorf("note %d: corners %s, want %s", i+1, got, want[i])
		}
		wide := photo.Dx() > photo.Dy()
		if wide != (i < 4) || (page.Bounds().Dx() > page.Bounds().Dy()) != wide {
			t.Errorf("note %d: photo %v on page %v", i+1, photo, page.Bounds())
		}
		if ratio := float64(max(photo.Dx(), photo.Dy())) / float64(min(photo.Dx(), photo.Dy())); ratio < 1.31 || ratio > 1.35 {
			t.Errorf("note %d: the photo is stretched: %v", i+1, photo)
		}
	}
}

func TestPhotoFormats(t *testing.T) {
	dir := t.TempDir()
	encode := func(name string, write func(b *bytes.Buffer) error) string {
		var b bytes.Buffer
		if err := write(&b); err != nil {
			t.Fatal(err)
		}
		return put(t, dir, name, b.Bytes())
	}
	img := quarters(300, 200)
	clear := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	for y := range 100 {
		for x := range 150 {
			clear.SetNRGBA(x, y, color.NRGBA{230, 20, 20, 255})
		}
	}
	gray := image.NewGray(image.Rect(0, 0, 300, 200))
	deep := image.NewNRGBA64(image.Rect(0, 0, 300, 200))
	for y := range 200 {
		for x := range 300 {
			deep.Set(x, y, img.At(x, y))
		}
	}
	files := []string{
		encode("a.png", func(b *bytes.Buffer) error { return png.Encode(b, img) }),
		encode("b.gif", func(b *bytes.Buffer) error { return gif.Encode(b, img, nil) }),
		encode("c.bmp", func(b *bytes.Buffer) error { return bmp.Encode(b, img) }),
		encode("d.tiff", func(b *bytes.Buffer) error { return tiff.Encode(b, img, &tiff.Options{Compression: tiff.Deflate}) }),
		encode("e.png", func(b *bytes.Buffer) error { return png.Encode(b, deep) }),
		encode("wrong ending.jpg", func(b *bytes.Buffer) error { return png.Encode(b, img) }),
		encode("clear.png", func(b *bytes.Buffer) error { return png.Encode(b, clear) }),
		encode("black.png", func(b *bytes.Buffer) error { return png.Encode(b, gray) }),
		encode("black.jpg", func(b *bytes.Buffer) error { return jpeg.Encode(b, gray, nil) }),
	}
	out := filepath.Join(dir, "out.pdf")
	if err := Photos(context.Background(), files, out, quiet); err != nil {
		t.Fatal(err)
	}
	pages := pagesOf(t, out, 842)
	if len(pages) != len(files) {
		t.Fatalf("%d pages", len(pages))
	}
	for i, page := range pages[:6] {
		if got := seen(t, page, inked(page)); got != "0123" {
			t.Errorf("%s: corners %s", files[i], got)
		}
	}
	if photo := inked(pages[6]); photo.Dx() < 148 || photo.Dx() > 152 || photo.Dy() < 98 || photo.Dy() > 102 {
		t.Errorf("a see-through picture has to be white behind: %v", photo)
	}
	for _, page := range pages[7:] {
		if photo := inked(page); dark(page, photo) < 58000 {
			t.Error("a black picture is not black")
		}
	}
}

func TestScanWithManyPages(t *testing.T) {
	dir := t.TempDir()
	var data []byte
	link := 4
	for i := range 3 {
		img := image.NewRGBA(image.Rect(0, 0, 200, 300))
		for p := range img.Pix {
			img.Pix[p] = map[bool]uint8{true: 255}[p%4 == i || p%4 == 3]
		}
		var b bytes.Buffer
		if err := tiff.Encode(&b, img, nil); err != nil {
			t.Fatal(err)
		}
		part := b.Bytes()
		base := uint32(len(data))
		first := binary.LittleEndian.Uint32(part[4:])
		// Every place that points into the file has to move along with it.
		entries := int(binary.LittleEndian.Uint16(part[first:]))
		sizes := map[uint16]uint32{1: 1, 2: 1, 3: 2, 4: 4, 5: 8}
		for n := range entries {
			entry := part[int(first)+2+n*12:]
			count := binary.LittleEndian.Uint32(entry[4:])
			if tag := binary.LittleEndian.Uint16(entry); sizes[binary.LittleEndian.Uint16(entry[2:])]*count > 4 || tag == 273 {
				binary.LittleEndian.PutUint32(entry[8:], binary.LittleEndian.Uint32(entry[8:])+base)
			}
		}
		data = append(data, part...)
		binary.LittleEndian.PutUint32(data[link:], base+first)
		link = int(base+first) + 2 + entries*12
	}
	out := filepath.Join(dir, "out.pdf")
	if err := Photos(context.Background(), []string{put(t, dir, "scan.tif", data)}, out, quiet); err != nil {
		t.Fatal(err)
	}
	if got := middles(pagesOf(t, out, 300)); got != "red green blue" {
		t.Error(got)
	}
	// When one page can't be read, the whole scan is refused.
	copy(data[len(data)/2-200:], bytes.Repeat([]byte{0xFF}, 1))
	binary.LittleEndian.PutUint32(data[link:], uint32(len(data)+50))
	if err := Photos(context.Background(), []string{put(t, dir, "cut.tif", data)}, out, quiet); !errors.Is(err, ErrPhoto) {
		t.Error(err)
	}
}

func TestDamagedPhotoIsNamed(t *testing.T) {
	dir := t.TempDir()
	good := put(t, dir, "good.jpg", jpegWith(quarters(100, 100)))
	for name, data := range map[string][]byte{"cut with preview.jpg": jpegWith(noisy(900, 900), append([]byte{0xFF, 0xE2, 0, 8}, 0, 0, 0, 0, 0xFF, 0xD9))[:40000], "cut.jpg": jpegWith(noisy(900, 900))[:40000], "empty.png": {}, "text.jpg": []byte("hello")} {
		bad := put(t, dir, name, data)
		out := filepath.Join(dir, "out.pdf")
		err := Photos(context.Background(), []string{good, bad}, out, quiet)
		var about *FileError
		if !errors.As(err, &about) || about.File != bad {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s left a file behind", name)
		}
	}
}

func TestJoin(t *testing.T) {
	dir := t.TempDir()
	a := put(t, dir, "a.pdf", colored("", "1 0 0", "0 1 0"))
	b := put(t, dir, "b.pdf", colored("/Rotate 90", "0 0 1"))
	c := put(t, dir, "c.pdf", colored("/CropBox[50 50 150 100]", "1 0 0"))
	form := put(t, dir, "form.pdf", filledForm("FILLED IN"))
	out := filepath.Join(dir, "out.pdf")
	if _, err := Join(context.Background(), []string{b, a, c, form, a}, out, quiet); err != nil {
		t.Fatal(err)
	}
	pages := pagesOf(t, out, 400)
	if got := middles(append(pages[:4:4], pages[5:]...)); got != "blue red green red red green" {
		t.Error(got)
	}
	if size := pages[0].Bounds(); size.Dx() < size.Dy() {
		t.Error("the turned page is no longer turned")
	}
	if size := pages[3].Bounds(); size.Dx() != 400 || size.Dy() != 200 {
		t.Errorf("the cropped page is %v", size)
	}
	if dark(pages[4], image.Rect(40, 160, 360, 200)) < 200 {
		t.Error("the filled-in text is gone")
	}
	data, _ := os.ReadFile(out)
	doc, err := api.ReadAndValidate(context.Background(), bytes.NewReader(data), settings())
	if err != nil {
		t.Fatal(err)
	}
	marks, err := api.Bookmarks(context.Background(), bytes.NewReader(data), nil)
	if err != nil || len(marks) != 5 || doc.PageCount != 7 {
		t.Errorf("%d bookmarks, %d pages, %v", len(marks), doc.PageCount, err)
	}
}

func TestSecondWayOfJoining(t *testing.T) {
	dir := t.TempDir()
	a := put(t, dir, "a.pdf", colored("/Rotate 270", "1 0 0", "0 1 0", "0 0 1"))
	form := put(t, dir, "form.pdf", filledForm("FILLED IN"))
	out := filepath.Join(dir, "out.pdf")
	_, err := run(context.Background(), out, func(e *engine, _ string) error {
		return e.combine([]source{{form, []int{1}}, {a, []int{3, 1}}}, out, quiet, func() error { return errors.New("can't") })
	})
	if err != nil {
		t.Fatal(err)
	}
	pages := pagesOf(t, out, 400)
	if got := middles(pages[1:]); len(pages) != 3 || got != "blue red" {
		t.Error(got)
	}
	if dark(pages[0], image.Rect(40, 160, 360, 200)) < 200 {
		t.Error("the filled-in text is gone")
	}
}

func TestWrongResultIsNotSaved(t *testing.T) {
	dir := t.TempDir()
	a := put(t, dir, "a.pdf", colored("", "1 0 0", "0 1 0"))
	out := filepath.Join(dir, "out.pdf")
	_, err := run(context.Background(), out, func(e *engine, _ string) error {
		if err := os.WriteFile(out, colored("", "1 0 0", "0 0 1"), 0o644); err != nil {
			return err
		}
		return e.same([]source{{a, []int{1, 2}}}, out, nearly, quiet)
	})
	if !errors.Is(err, ErrDifferent) {
		t.Error(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the wrong PDF is still there")
	}
}

func TestPages(t *testing.T) {
	dir := t.TempDir()
	a := put(t, dir, "a.pdf", colored("", "1 0 0", "0 1 0", "0 0 1", "1 0 0"))
	out := filepath.Join(dir, "out.pdf")
	for _, test := range []struct {
		pages []int
		want  string
	}{{[]int{2}, "green"}, {[]int{1, 3}, "red blue"}, {[]int{1, 2, 3, 4}, "red green blue red"}} {
		if _, err := Pages(context.Background(), a, test.pages, out, quiet); err != nil {
			t.Fatal(err)
		}
		if got := middles(pagesOf(t, out, 200)); got != test.want {
			t.Errorf("%v: %s", test.pages, got)
		}
	}
	for _, pages := range [][]int{{}, {0}, {5}} {
		if _, err := Pages(context.Background(), a, pages, out, quiet); !errors.Is(err, ErrNoSuchPage) {
			t.Errorf("%v: %v", pages, err)
		}
	}
	form := put(t, dir, "form.pdf", filledForm("FILLED IN"))
	if _, err := Pages(context.Background(), form, []int{1}, out, quiet); err != nil {
		t.Fatal(err)
	}
	if dark(pagesOf(t, out, 400)[0], image.Rect(40, 160, 360, 200)) < 200 {
		t.Error("the filled-in text is gone")
	}
}

func TestPictures(t *testing.T) {
	dir := t.TempDir()
	colors := []string{}
	for range 11 {
		colors = append(colors, "0 1 0")
	}
	a := put(t, dir, "a.pdf", colored("", colors...))
	folder := filepath.Join(dir, "pictures")
	os.Mkdir(folder, 0o755)
	if err := Pictures(context.Background(), a, []int{2, 11}, folder, quiet); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Page 02.jpg", "Page 11.jpg"} {
		file, err := os.Open(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(file)
		file.Close()
		if err != nil || img.Bounds().Dx() != 556 || img.Bounds().Dy() != 833 || middles([]image.Image{img}) != "green" {
			t.Error(name, err)
		}
	}
	clear := put(t, dir, "clear.pdf", written(
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[0 0 200 200]>>",
		"<</Type/Page/Parent 2 0 R/Contents 4 0 R/Group<</S/Transparency/CS/DeviceRGB>>/Resources<</ExtGState<</G<</ca 0.5>>>>>>>>",
		streamed("", "/G gs 1 0 0 rg 0 0 100 200 re f")))
	page := pagesOf(t, clear, 200)[0]
	if !near(page.At(150, 100), color.RGBA{255, 255, 255, 255}) || !near(page.At(50, 100), color.RGBA{255, 127, 127, 255}) {
		t.Error("a see-through page has to be on white paper", page.At(150, 100), page.At(50, 100))
	}
}

// noisy looks like a photo to a JPEG: soft shapes with a little grain.
func noisy(width, height int) *image.RGBA {
	img := quarters(width, height)
	random := rand.New(rand.NewSource(1))
	for i := range img.Pix {
		if i%4 < 3 {
			img.Pix[i] = uint8(min(255, max(0, int(img.Pix[i])+random.Intn(24)-12+(i/4%width)*40/width)))
		}
	}
	return img
}

func TestSmaller(t *testing.T) {
	dir := t.TempDir()
	photo := put(t, dir, "photo.jpg", jpegWith(noisy(3600, 2700)))
	var b bytes.Buffer
	png.Encode(&b, noisy(1600, 1200))
	lossless := put(t, dir, "photo.png", b.Bytes())
	big, out := filepath.Join(dir, "big.pdf"), filepath.Join(dir, "out.pdf")
	if err := Photos(context.Background(), []string{photo, lossless}, big, quiet); err != nil {
		t.Fatal(err)
	}
	if _, err := Smaller(context.Background(), big, out, quiet); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(big)
	after, _ := os.Stat(out)
	if after.Size() > before.Size()/5 {
		t.Errorf("from %d to only %d", before.Size(), after.Size())
	}
	for _, page := range pagesOf(t, out, 842) {
		if photo := inked(page); photo.Dx() < 725 || seen(t, page, photo) == "" {
			t.Error(photo)
		}
	}
	if _, err := Smaller(context.Background(), out, big, quiet); !errors.Is(err, ErrSmall) {
		t.Error("the second time there is nothing left to save:", err)
	}
	if _, err := Smaller(context.Background(), put(t, dir, "tiny.pdf", colored("", "1 0 0")), out, quiet); !errors.Is(err, ErrSmall) {
		t.Error(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("nothing should be saved when it doesn't get smaller")
	}
}

func TestLockedAndDamaged(t *testing.T) {
	dir := t.TempDir()
	plain := put(t, dir, "plain.pdf", colored("", "1 0 0", "0 1 0"))
	lock := func(name, user string, allowed model.PermissionFlags) string {
		conf := model.NewAESConfiguration(user, "owner", 256)
		conf.Permissions = allowed
		path := filepath.Join(dir, name)
		if err := api.EncryptFile(context.Background(), plain, path, conf); err != nil {
			t.Fatal(err)
		}
		return path
	}
	password := lock("password.pdf", "secret", model.PermissionsAll)
	restricted := lock("restricted.pdf", "", model.PermissionsNone)
	open := lock("open.pdf", "", model.PermissionsAll)
	broken := put(t, dir, "broken.pdf", []byte("%PDF-1.7\nnot really"))
	empty := put(t, dir, "empty.pdf", nil)
	out := filepath.Join(dir, "out.pdf")
	tools := map[string]func(file string) error{
		"join": func(file string) error {
			_, err := Join(context.Background(), []string{plain, file}, out, quiet)
			return err
		},
		"pages": func(file string) error { _, err := Pages(context.Background(), file, []int{2}, out, quiet); return err },
		"pictures": func(file string) error {
			return Pictures(context.Background(), file, []int{2}, t.TempDir(), quiet)
		},
		"smaller": func(file string) error { _, err := Smaller(context.Background(), file, out, quiet); return err },
	}
	for name, tool := range tools {
		for file, want := range map[string]error{password: ErrLocked, restricted: ErrProtected, broken: ErrDamaged, empty: ErrDamaged} {
			if err := tool(file); !errors.Is(err, want) {
				t.Errorf("%s %s: %v", name, filepath.Base(file), err)
			}
		}
	}
	if err := tools["join"](open); err != nil {
		t.Fatal(err)
	}
	if got := middles(pagesOf(t, out, 200)); got != "red green red green" {
		t.Error(got)
	}
	if err := tools["pages"](open); err != nil {
		t.Fatal(err)
	}
	if got := middles(pagesOf(t, out, 200)); got != "green" {
		t.Error(got)
	}
}

func TestSignedIsReported(t *testing.T) {
	dir := t.TempDir()
	signed := put(t, dir, "signed.pdf", written(
		"<</Type/Catalog/Pages 2 0 R/AcroForm<</SigFlags 3/Fields[4 0 R]>>>>", "<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[0 0 200 200]>>",
		"<</Type/Page/Parent 2 0 R/Annots[4 0 R]>>",
		"<</Type/Annot/Subtype/Widget/FT/Sig/T(Signature)/Rect[0 0 0 0]/F 132/P 3 0 R/V 5 0 R>>",
		"<</Type/Sig/Filter/Adobe.PPKLite/SubFilter/adbe.pkcs7.detached/ByteRange[0 10 20 10]/Contents<00>>>"))
	plain := put(t, dir, "plain.pdf", colored("", "1 0 0"))
	for file, want := range map[string]bool{signed: true, plain: false} {
		if got, err := Join(context.Background(), []string{plain, file}, filepath.Join(dir, "out.pdf"), quiet); err != nil || got != want {
			t.Error(filepath.Base(file), got, err)
		}
	}
}

func TestStop(t *testing.T) {
	dir := t.TempDir()
	colors := strings.Split(strings.Repeat("1 0 0,", 400)+"0 1 0", ",")
	a := put(t, dir, "a.pdf", colored("", colors...))
	out := filepath.Join(dir, "out.pdf")
	ctx, stop := context.WithCancel(context.Background())
	begun := time.Now()
	_, err := Join(ctx, []string{a, a}, out, func(doing string, done, _ int) {
		if doing == "check" && done == 3 {
			stop()
			begun = time.Now()
		}
	})
	if !errors.Is(err, ErrStopped) || time.Since(begun) > 2*time.Second {
		t.Error(err, time.Since(begun))
	}
	for range 100 {
		if _, err := os.Stat(out); err != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("a stopped job left a file behind")
}
