//go:build !darwin

package pdf

var extraFormats []string

func native([]byte) ([]picture, error) { return nil, ErrPhoto }
