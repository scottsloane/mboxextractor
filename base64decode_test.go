package main

import (
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"bytes"
	"strings"
	"testing"
)

func makeTestPNGBase64() string {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img.Set(1, 0, color.RGBA{0, 255, 0, 255})
	img.Set(0, 1, color.RGBA{0, 0, 255, 255})
	img.Set(1, 1, color.RGBA{255, 255, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestBase64DecodeValid(t *testing.T) {
	encoded := makeTestPNGBase64()
	data, err := Base64Decode(encoded)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Should start with PNG magic bytes
	if len(data) < 4 || data[0] != 0x89 || data[1] != 0x50 {
		t.Error("decoded data does not look like a PNG")
	}
}

func TestBase64DecodeTooShort(t *testing.T) {
	_, err := Base64Decode("AQID") // just 3 bytes
	if err == nil {
		t.Error("expected error for short base64")
	}
}

func TestBase64DecodeGarbage(t *testing.T) {
	_, err := Base64Decode("not valid base64!!! @#$%")
	if err == nil {
		t.Error("expected error for garbage input")
	}
}

func TestDetectImageExtPNG(t *testing.T) {
	data := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if ext := detectImageExt(data); ext != ".png" {
		t.Errorf("expected .png, got %q", ext)
	}
}

func TestDetectImageExtJPEG(t *testing.T) {
	data := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	if ext := detectImageExt(data); ext != ".jpg" {
		t.Errorf("expected .jpg, got %q", ext)
	}
}

func TestDetectImageExtGIF(t *testing.T) {
	data := []byte("GIF89a")
	if ext := detectImageExt(data); ext != ".gif" {
		t.Errorf("expected .gif, got %q", ext)
	}
}

func TestDetectImageExtUnknown(t *testing.T) {
	data := []byte{0x00, 0x01, 0x02, 0x03}
	if ext := detectImageExt(data); ext != "" {
		t.Errorf("expected empty, got %q", ext)
	}
}

func TestExtractAllBase64DataURI(t *testing.T) {
	encoded := makeTestPNGBase64()
	text := "some text data:image/png;base64," + encoded + " more text"
	results := extractAllBase64(text)
	if len(results) < 1 {
		t.Fatal("expected at least 1 result from data URI")
	}
	if !strings.HasSuffix(results[0].Filename, ".png") {
		t.Errorf("expected .png filename, got %q", results[0].Filename)
	}
}

func TestExtractAllBase64Block(t *testing.T) {
	encoded := makeTestPNGBase64()
	// Split into 76-char lines like real base64
	var lines []string
	for len(encoded) > 0 {
		n := 76
		if n > len(encoded) {
			n = len(encoded)
		}
		lines = append(lines, encoded[:n])
		encoded = encoded[n:]
	}
	text := "header text\n\n" + strings.Join(lines, "\n") + "\n\nfooter text"
	results := extractAllBase64(text)
	if len(results) < 1 {
		t.Fatal("expected at least 1 result from base64 block")
	}
}

func TestMimeToExt(t *testing.T) {
	tests := map[string]string{
		"image/png":  ".png",
		"image/jpeg": ".jpg",
		"image/gif":  ".gif",
		"image/bmp":  ".bmp",
		"text/plain": ".bin",
	}
	for mime, want := range tests {
		if got := mimeToExt(mime); got != want {
			t.Errorf("mimeToExt(%q) = %q, want %q", mime, got, want)
		}
	}
}
