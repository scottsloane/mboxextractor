package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	yBeginPattern = regexp.MustCompile(`(?m)^=ybegin\s+.*name=(\S+)`)
	yEndPattern   = regexp.MustCompile(`(?m)^=yend`)
	yPartPattern  = regexp.MustCompile(`(?m)^=ypart\s+`)
)

// YEncDecode decodes yEnc encoded data.
func YEncDecode(input string) (*DecodeResult, error) {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")

	// Find =ybegin line
	beginIdx := -1
	var filename string
	for i, line := range lines {
		m := yBeginPattern.FindStringSubmatch(line)
		if m != nil {
			beginIdx = i
			filename = filepath.Base(m[1])
			break
		}
	}
	if beginIdx == -1 {
		return nil, errors.New("no '=ybegin' header found")
	}

	// Find where data starts (skip =ypart if present)
	dataStart := beginIdx + 1
	if dataStart < len(lines) && yPartPattern.MatchString(lines[dataStart]) {
		dataStart++
	}

	// Decode lines until =yend
	var decoded []byte
	for i := dataStart; i < len(lines); i++ {
		line := lines[i]
		if yEndPattern.MatchString(line) {
			break
		}
		decoded = append(decoded, yencDecodeLine(line)...)
	}

	if len(decoded) == 0 {
		return nil, errors.New("no data decoded from yEnc input")
	}

	return &DecodeResult{
		Filename: filename,
		Mode:     "",
		Data:     decoded,
	}, nil
}

// yencDecodeLine decodes a single yEnc body line.
func yencDecodeLine(line string) []byte {
	var out []byte
	i := 0
	for i < len(line) {
		ch := line[i]
		if ch == '=' && i+1 < len(line) {
			// Escape sequence: next char - 64 - 42
			i++
			out = append(out, line[i]-64-42)
		} else {
			// Normal: char - 42
			out = append(out, ch-42)
		}
		i++
	}
	return out
}

// extractAllYEnc finds and decodes all yEnc blocks within a string.
func extractAllYEnc(text string) []*DecodeResult {
	var results []*DecodeResult

	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	i := 0
	for i < len(lines) {
		if !yBeginPattern.MatchString(lines[i]) {
			i++
			continue
		}

		// Found a =ybegin, collect until =yend
		blockStart := i
		endFound := false
		for j := i + 1; j < len(lines); j++ {
			if yEndPattern.MatchString(lines[j]) {
				block := strings.Join(lines[blockStart:j+1], "\n")
				result, err := YEncDecode(block)
				if err == nil && len(result.Data) > 0 {
					results = append(results, result)
				}
				i = j + 1
				endFound = true
				break
			}
		}
		if !endFound {
			i++
		}
	}

	return results
}

// FormatYEncHeader creates a human-readable description of yEnc parameters.
func FormatYEncHeader(input string) string {
	lines := strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")
	for _, line := range lines {
		if yBeginPattern.MatchString(line) {
			return fmt.Sprintf("yEnc: %s", line)
		}
	}
	return "yEnc encoded data"
}
