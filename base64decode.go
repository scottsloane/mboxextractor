package main

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"strings"
)

var (
	// Match large contiguous base64 blocks (at least 80 chars of base64 on consecutive lines).
	// Base64 lines are typically 76 chars, but can vary.
	base64LinePattern = regexp.MustCompile(`^[A-Za-z0-9+/]{4,}={0,3}$`)

	// Data URI pattern: data:image/png;base64,<data>
	dataURIPattern = regexp.MustCompile(`data:([^;]+);base64,([A-Za-z0-9+/=\s]+)`)

	// Minimum base64 encoded length to consider (avoid false positives).
	// 100 base64 chars = ~75 bytes decoded, well above our 64-byte image minimum.
	minBase64Len = 100
)

// Base64Decode decodes a raw base64 string, returning the binary data.
func Base64Decode(encoded string) ([]byte, error) {
	// Strip whitespace
	cleaned := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, encoded)

	if len(cleaned) < minBase64Len {
		return nil, fmt.Errorf("base64 data too short (%d chars)", len(cleaned))
	}

	data, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		// Try with padding correction
		data, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(cleaned, "="))
		if err != nil {
			return nil, fmt.Errorf("invalid base64: %w", err)
		}
	}

	return data, nil
}

// extractAllBase64 finds and decodes all base64-encoded blocks within a string.
// It looks for:
//  1. data: URIs with base64 content
//  2. Contiguous blocks of base64 lines (minimum length threshold)
func extractAllBase64(text string) []*DecodeResult {
	var results []*DecodeResult

	// First: check for data URIs
	matches := dataURIPattern.FindAllStringSubmatch(text, -1)
	for idx, m := range matches {
		if len(m) >= 3 {
			mimeType := m[1]
			encoded := m[2]
			data, err := Base64Decode(encoded)
			if err != nil {
				continue
			}
			ext := mimeToExt(mimeType)
			results = append(results, &DecodeResult{
				Filename: fmt.Sprintf("image_%d%s", idx+1, ext),
				Data:     data,
			})
		}
	}

	// Second: look for contiguous blocks of base64 lines
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	i := 0
	blockIdx := 0
	for i < len(lines) {
		line := strings.TrimSpace(lines[i])
		if !base64LinePattern.MatchString(line) || len(line) < 20 {
			i++
			continue
		}

		// Found a potential base64 line, collect consecutive base64 lines
		var block strings.Builder
		start := i
		for i < len(lines) {
			trimmed := strings.TrimSpace(lines[i])
			if base64LinePattern.MatchString(trimmed) && len(trimmed) >= 4 {
				block.WriteString(trimmed)
				i++
			} else {
				break
			}
		}

		// Need at least 2 consecutive lines and minimum length
		encoded := block.String()
		if i-start < 2 || len(encoded) < minBase64Len {
			continue
		}

		data, err := Base64Decode(encoded)
		if err != nil {
			continue
		}

		blockIdx++
		ext := detectImageExt(data)
		if ext == "" {
			continue
		}

		results = append(results, &DecodeResult{
			Filename: fmt.Sprintf("base64_%d%s", blockIdx, ext),
			Data:     data,
		})
	}

	return results
}

// mimeToExt converts a MIME type to a file extension.
func mimeToExt(mime string) string {
	switch strings.ToLower(mime) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/bmp":
		return ".bmp"
	case "image/webp":
		return ".webp"
	default:
		return ".bin"
	}
}

// detectImageExt checks magic bytes to determine image format.
func detectImageExt(data []byte) string {
	if len(data) < 4 {
		return ""
	}

	// PNG: 89 50 4E 47
	if data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 {
		return ".png"
	}
	// JPEG: FF D8 FF
	if data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return ".jpg"
	}
	// GIF: GIF87a or GIF89a
	if data[0] == 'G' && data[1] == 'I' && data[2] == 'F' {
		return ".gif"
	}
	// BMP: BM
	if data[0] == 'B' && data[1] == 'M' {
		return ".bmp"
	}
	// WebP: RIFF....WEBP
	if len(data) >= 12 && data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F' &&
		data[8] == 'W' && data[9] == 'E' && data[10] == 'B' && data[11] == 'P' {
		return ".webp"
	}

	return ""
}

// guessFilenameFromMagic returns a filename based on detected magic bytes.
func guessFilenameFromMagic(data []byte, index int) string {
	ext := detectImageExt(data)
	if ext == "" {
		return ""
	}
	return fmt.Sprintf("image_%d%s", index, ext)
}
