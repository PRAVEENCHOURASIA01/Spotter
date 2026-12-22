package pdf

// #cgo LDFLAGS: -framework ImageIO -framework CoreGraphics -framework CoreFoundation
// #include <stdlib.h>
// unsigned char *readPicture(const void *data, size_t size, size_t most, size_t *width, size_t *height);
import "C"

import (
	"image"
	"unsafe"
)

var extraFormats = []string{"heic", "heif", "avif"}

// native lets macOS read what Go can't, such as iPhone photos.
func native(data []byte) ([]picture, error) {
	if len(data) == 0 {
		return nil, ErrPhoto
	}
	var width, height C.size_t
	pixels := C.readPicture(unsafe.Pointer(&data[0]), C.size_t(len(data)), mostPhotoPixels, &width, &height)
	if pixels == nil {
		return nil, ErrPhoto
	}
	defer C.free(unsafe.Pointer(pixels))
	img := &image.RGBA{Pix: unsafe.Slice((*byte)(pixels), int(width*height*4)), Stride: int(width) * 4, Rect: image.Rect(0, 0, int(width), int(height))}
	p, err := asJPEG(img)
	return []picture{p}, err
}
