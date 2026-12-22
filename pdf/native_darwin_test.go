package pdf

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPhonePhoto(t *testing.T) {
	dir := t.TempDir()
	turned := put(t, dir, "turned.jpg", jpegWith(quarters(800, 600), exif(6)))
	heic := filepath.Join(dir, "phone.heic")
	if output, err := exec.Command("/usr/bin/sips", "-s", "format", "heic", turned, "--out", heic).CombinedOutput(); err != nil {
		t.Skip("this Mac can't make a HEIC photo: ", string(output))
	}
	out := filepath.Join(dir, "out.pdf")
	if err := Photos(context.Background(), []string{heic}, out, quiet); err != nil {
		t.Fatal(err)
	}
	page := pagesOf(t, out, 842)[0]
	photo := inked(page)
	if got := seen(t, page, photo); got != "2031" || photo.Dx() > photo.Dy() {
		t.Error(got, photo)
	}
	data, _ := os.ReadFile(heic)
	if err := Photos(context.Background(), []string{put(t, dir, "cut.heic", data[:len(data)*2/3])}, out, quiet); !errors.Is(err, ErrPhoto) {
		t.Error("half a photo was accepted:", err)
	}
}

func TestMissingFontComesFromTheComputer(t *testing.T) {
	path := put(t, t.TempDir(), "chinese.pdf", written(
		"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1/MediaBox[0 0 200 100]>>",
		"<</Type/Page/Parent 2 0 R/Contents 4 0 R/Resources<</Font<</C 5 0 R>>>>>>",
		streamed("", "BT /C 40 Tf 20 30 Td <4F60597D> Tj ET"),
		"<</Type/Font/Subtype/Type0/BaseFont/STSong-Light/Encoding/UniGB-UCS2-H/DescendantFonts[6 0 R]>>",
		"<</Type/Font/Subtype/CIDFontType0/BaseFont/STSong-Light/CIDSystemInfo<</Registry(Adobe)/Ordering(GB1)/Supplement 2>>/FontDescriptor 7 0 R>>",
		"<</Type/FontDescriptor/FontName/STSong-Light/Flags 6/FontBBox[-25 -254 1000 880]/ItalicAngle 0/Ascent 880/Descent -120/CapHeight 880/StemV 93>>"))
	page := pagesOf(t, path, 400)[0]
	if dark(page, page.Bounds()) < 300 {
		t.Error("the text is missing")
	}
}
