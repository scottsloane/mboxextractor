package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MboxMessage holds metadata about one parsed email.
type MboxMessage struct {
	Index   int
	Subject string
	From    string
	Date    time.Time
	Images  []*DecodeResult // decoded images found in this message
}

// MboxScanProgress reports progress during mbox processing.
type MboxScanProgress struct {
	Phase        string  // "scanning", "processing", "done"
	Message      string
	MsgProcessed int
	MsgTotal     int // -1 if unknown
	ImagesFound  int
	Progress     float64 // 0.0 to 1.0 based on bytes read / file size
}

// ScanMboxFile streams through an mbox file, extracting images from message bodies
// and attachments. It processes one message at a time to handle large files efficiently.
func ScanMboxFile(path string, progressFn func(MboxScanProgress)) ([]*MboxMessage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open mbox: %w", err)
	}
	defer f.Close()

	// Get file size for progress estimation
	stat, _ := f.Stat()
	fileSize := stat.Size()

	var messages []*MboxMessage
	totalImages := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024) // 10MB max line buffer

	var currentLines []string
	msgIndex := 0
	bytesRead := int64(0)

	flushMessage := func() {
		if len(currentLines) == 0 {
			return
		}

		raw := strings.Join(currentLines, "\n")
		currentLines = nil

		msg, err := parseEmailMessage(raw, msgIndex)
		if err != nil {
			return
		}

		if len(msg.Images) > 0 {
			messages = append(messages, msg)
			totalImages += len(msg.Images)
		}
		msgIndex++

		// Progress update
		progress := float64(0)
		if fileSize > 0 {
			progress = float64(bytesRead) / float64(fileSize)
			if progress > 1.0 {
				progress = 1.0
			}
		}
		progressFn(MboxScanProgress{
			Phase:        "scanning",
			Message:      fmt.Sprintf("Processed %d messages, found %d images (%.0f%%)", msgIndex, totalImages, progress*100),
			MsgProcessed: msgIndex,
			MsgTotal:     -1,
			ImagesFound:  totalImages,
			Progress:     progress,
		})
	}

	for scanner.Scan() {
		line := scanner.Text()
		bytesRead += int64(len(line)) + 1

		// "From " at start of line is the mbox message delimiter
		if strings.HasPrefix(line, "From ") && len(currentLines) > 0 {
			flushMessage()
		}

		currentLines = append(currentLines, line)
	}

	// Flush the last message
	flushMessage()

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading mbox: %w", err)
	}

	progressFn(MboxScanProgress{
		Phase:        "done",
		Message:      fmt.Sprintf("Complete: %d messages, %d images found", msgIndex, totalImages),
		MsgProcessed: msgIndex,
		ImagesFound:  totalImages,
		Progress:     1.0,
	})

	return messages, nil
}

// parseEmailMessage parses a single email from raw text and extracts images.
func parseEmailMessage(raw string, index int) (*MboxMessage, error) {
	// Skip the "From " line
	body := raw
	if strings.HasPrefix(raw, "From ") {
		if idx := strings.Index(raw, "\n"); idx >= 0 {
			body = raw[idx+1:]
		}
	}

	msg, err := mail.ReadMessage(strings.NewReader(body))
	if err != nil {
		return nil, err
	}

	result := &MboxMessage{
		Index:   index,
		Subject: decodeHeader(msg.Header.Get("Subject")),
		From:    decodeHeader(msg.Header.Get("From")),
	}

	if dateStr := msg.Header.Get("Date"); dateStr != "" {
		result.Date, _ = mail.ParseDate(dateStr)
	}

	// Extract images from the message, then filter to only valid images
	contentType := msg.Header.Get("Content-Type")
	encoding := msg.Header.Get("Content-Transfer-Encoding")
	candidates := extractImagesFromPart(contentType, encoding, msg.Body, index)
	for _, img := range candidates {
		if !isValidImage(img.Data) {
			continue
		}
		// Ensure the filename has an image extension; fix it from magic bytes if not
		if !isImageFile(img.Filename) {
			ext := detectImageExt(img.Data)
			if ext == "" {
				continue
			}
			img.Filename = strings.TrimSuffix(img.Filename, filepath.Ext(img.Filename)) + ext
		}
		result.Images = append(result.Images, img)
	}

	return result, nil
}

// extractImagesFromPart recursively extracts images from a MIME part.
func extractImagesFromPart(contentType, encoding string, body io.Reader, msgIndex int) []*DecodeResult {
	var results []*DecodeResult

	if contentType == "" {
		contentType = "text/plain"
	}

	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		// Try to read body as text and scan for encoded content
		results = append(results, extractFromTextBody(body, encoding)...)
		return results
	}

	switch {
	case strings.HasPrefix(mediaType, "multipart/"):
		boundary := params["boundary"]
		if boundary == "" {
			break
		}
		reader := multipart.NewReader(body, boundary)
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			partCT := part.Header.Get("Content-Type")
			partEnc := part.Header.Get("Content-Transfer-Encoding")
			results = append(results, extractImagesFromPart(partCT, partEnc, part, msgIndex)...)
			part.Close()
		}

	case strings.HasPrefix(mediaType, "image/"):
		// Direct image attachment — decode the transfer encoding
		data, err := decodeTransferEncoding(body, encoding)
		if err != nil || !isValidImage(data) {
			break
		}
		filename := getFilename(params, mediaType, len(results)+1)
		results = append(results, &DecodeResult{
			Filename: filepath.Base(filename),
			Data:     data,
		})

	case strings.HasPrefix(mediaType, "text/"):
		// Scan text bodies for embedded encoded images (uuencode, yEnc, base64 blocks)
		results = append(results, extractFromTextBody(body, encoding)...)

	case mediaType == "application/octet-stream":
		// Unknown binary — decode and check if it's actually an image
		data, err := decodeTransferEncoding(body, encoding)
		if err != nil || !isValidImage(data) {
			break
		}
		filename := getFilename(params, "", len(results)+1)
		ext := detectImageExt(data)
		if ext != "" && filepath.Ext(filename) == "" {
			filename += ext
		}
		results = append(results, &DecodeResult{
			Filename: filepath.Base(filename),
			Data:     data,
		})

	default:
		// For any other type, try to decode and see if it's an image
		data, err := decodeTransferEncoding(body, encoding)
		if err != nil || !isValidImage(data) {
			break
		}
		filename := getFilename(params, mediaType, len(results)+1)
		results = append(results, &DecodeResult{
			Filename: filepath.Base(filename),
			Data:     data,
		})
	}

	return results
}

// extractFromTextBody reads a text body and scans for encoded image data.
func extractFromTextBody(body io.Reader, encoding string) []*DecodeResult {
	data, err := decodeTransferEncoding(body, encoding)
	if err != nil {
		return nil
	}

	text := string(data)
	return extractAllEncoded(text)
}

// decodeTransferEncoding decodes Content-Transfer-Encoding.
func decodeTransferEncoding(r io.Reader, encoding string) ([]byte, error) {
	var reader io.Reader

	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		reader = base64.NewDecoder(base64.StdEncoding, r)
	case "quoted-printable":
		reader = quotedprintable.NewReader(r)
	default:
		// 7bit, 8bit, binary, or empty — read as-is
		reader = r
	}

	// Read with a size limit to prevent memory issues (50MB per part)
	limited := io.LimitReader(reader, 50*1024*1024)
	return io.ReadAll(limited)
}

// getFilename extracts a filename from MIME params or generates one.
func getFilename(params map[string]string, mediaType string, index int) string {
	if name := params["name"]; name != "" {
		return filepath.Base(name)
	}
	if name := params["filename"]; name != "" {
		return filepath.Base(name)
	}

	ext := ".bin"
	if mediaType != "" {
		switch {
		case strings.Contains(mediaType, "png"):
			ext = ".png"
		case strings.Contains(mediaType, "jpeg"), strings.Contains(mediaType, "jpg"):
			ext = ".jpg"
		case strings.Contains(mediaType, "gif"):
			ext = ".gif"
		case strings.Contains(mediaType, "bmp"):
			ext = ".bmp"
		}
	}
	return fmt.Sprintf("attachment_%d%s", index, ext)
}

// decodeHeader decodes RFC 2047 encoded-word headers.
func decodeHeader(s string) string {
	dec := new(mime.WordDecoder)
	decoded, err := dec.DecodeHeader(s)
	if err != nil {
		return s
	}
	return decoded
}
