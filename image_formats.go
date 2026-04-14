package main

// Register image format decoders so Fyne/Go can recognize them.
import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/bmp"
)

// minImageBytes is the smallest a valid image file can reasonably be.
// A 1x1 PNG is ~67 bytes; anything smaller is certainly not a real image.
const minImageBytes = 64

// isValidImage checks that data is large enough and actually decodes as
// a recognized image format with at least 1x1 dimensions.
func isValidImage(data []byte) bool {
	if len(data) < minImageBytes {
		return false
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}
	if cfg.Width < 1 || cfg.Height < 1 {
		return false
	}

	return true
}
