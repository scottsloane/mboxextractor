package main

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

// DecodeResult holds the output of a successful uudecode operation.
type DecodeResult struct {
	Filename string
	Mode     string
	Data     []byte
}

// UUDecode parses uuencoded text and returns the decoded binary content.
func UUDecode(input string) (*DecodeResult, error) {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")

	// Find the "begin" line
	beginIdx := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "begin ") {
			beginIdx = i
			break
		}
	}
	if beginIdx == -1 {
		return nil, errors.New("no 'begin' header found in input")
	}

	mode, filename, err := parseHeader(lines[beginIdx])
	if err != nil {
		return nil, fmt.Errorf("invalid header: %w", err)
	}

	var buf bytes.Buffer
	for i := beginIdx + 1; i < len(lines); i++ {
		line := lines[i]

		// End markers
		if line == "end" || line == "" {
			break
		}
		// Zero-length line (backtick or space)
		if line == "`" || line == " " {
			continue
		}

		decoded, err := decodeLine(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		buf.Write(decoded)
	}

	return &DecodeResult{
		Filename: filename,
		Mode:     mode,
		Data:     buf.Bytes(),
	}, nil
}

func parseHeader(line string) (mode string, filename string, err error) {
	parts := strings.SplitN(line, " ", 3)
	if len(parts) < 3 || parts[0] != "begin" {
		return "", "", errors.New("expected 'begin <mode> <filename>'")
	}
	// Strip any directory path, keep only the base filename
	name := strings.TrimSpace(parts[2])
	name = filepath.Base(name)
	return parts[1], name, nil
}

func decodeLine(line string) ([]byte, error) {
	if len(line) == 0 {
		return nil, nil
	}

	// Length byte: number of decoded bytes this line represents
	n := (int(line[0]) - 32) & 0x3F
	if n == 0 {
		return nil, nil
	}

	// Pad the line with spaces if it's short (some encoders trim trailing spaces)
	chars := line[1:]
	for len(chars) < ((n*4 + 2) / 3) {
		chars += " "
	}

	var buf bytes.Buffer
	for i := 0; i < len(chars); i += 4 {
		c := make([]byte, 4)
		for j := 0; j < 4; j++ {
			if i+j < len(chars) {
				c[j] = (chars[i+j] - 32) & 0x3F
			}
		}

		b1 := (c[0] << 2) | (c[1] >> 4)
		b2 := (c[1] << 4) | (c[2] >> 2)
		b3 := (c[2] << 6) | c[3]

		buf.WriteByte(b1)
		if buf.Len()-((i/4)*3) < 3 {
			buf.WriteByte(b2)
		}
		if buf.Len()-((i/4)*3) < 3 {
			buf.WriteByte(b3)
		}
	}

	// Only return the expected number of bytes
	result := buf.Bytes()
	if len(result) > n {
		result = result[:n]
	}
	return result, nil
}
