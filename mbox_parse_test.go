package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPNGBytes() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img.Set(1, 0, color.RGBA{0, 255, 0, 255})
	img.Set(0, 1, color.RGBA{0, 0, 255, 255})
	img.Set(1, 1, color.RGBA{255, 255, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

func testPNGBase64() string {
	return base64.StdEncoding.EncodeToString(testPNGBytes())
}

// wrapBase64 splits a base64 string into 76-char lines.
func wrapBase64(s string) string {
	var lines []string
	for len(s) > 0 {
		n := 76
		if n > len(s) {
			n = len(s)
		}
		lines = append(lines, s[:n])
		s = s[n:]
	}
	return strings.Join(lines, "\n")
}

func TestScanMboxWithImageAttachment(t *testing.T) {
	b64 := wrapBase64(testPNGBase64())

	mbox := fmt.Sprintf(`From sender@example.com Mon Jan  2 15:04:05 2006
From: sender@example.com
To: recipient@example.com
Subject: Test with image
Date: Mon, 02 Jan 2006 15:04:05 -0700
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="BOUNDARY1"

--BOUNDARY1
Content-Type: text/plain

Hello, this email has an image attached.
--BOUNDARY1
Content-Type: image/png; name="test.png"
Content-Transfer-Encoding: base64
Content-Disposition: attachment; filename="test.png"

%s
--BOUNDARY1--
`, b64)

	mboxPath := filepath.Join(t.TempDir(), "test.mbox")
	os.WriteFile(mboxPath, []byte(mbox), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("expected 1 message with images, got %d", len(messages))
	}

	if len(messages[0].Images) != 1 {
		t.Fatalf("expected 1 image, got %d", len(messages[0].Images))
	}

	if messages[0].Images[0].Filename != "test.png" {
		t.Errorf("expected filename 'test.png', got %q", messages[0].Images[0].Filename)
	}

	if !isValidImage(messages[0].Images[0].Data) {
		t.Error("decoded image data is not valid")
	}

	if messages[0].Subject != "Test with image" {
		t.Errorf("expected subject 'Test with image', got %q", messages[0].Subject)
	}
}

func TestScanMboxWithUUEncodedBody(t *testing.T) {
	// UUencode a PNG in the message body
	pngData := testPNGBytes()
	var uuLines []string
	uuLines = append(uuLines, "begin 644 embedded.png")
	for len(pngData) > 0 {
		n := 45
		if n > len(pngData) {
			n = len(pngData)
		}
		line := pngData[:n]
		pngData = pngData[n:]

		out := string(rune(n + 32))
		for len(line)%3 != 0 {
			line = append(line, 0)
		}
		for i := 0; i < len(line); i += 3 {
			b0, b1, b2 := line[i], line[i+1], line[i+2]
			c0 := (b0 >> 2) & 0x3F
			c1 := ((b0 << 4) | (b1 >> 4)) & 0x3F
			c2 := ((b1 << 2) | (b2 >> 6)) & 0x3F
			c3 := b2 & 0x3F
			out += string([]rune{rune(c0 + 32), rune(c1 + 32), rune(c2 + 32), rune(c3 + 32)})
		}
		uuLines = append(uuLines, out)
	}
	uuLines = append(uuLines, "`")
	uuLines = append(uuLines, "end")
	uuBody := strings.Join(uuLines, "\n")

	mbox := fmt.Sprintf(`From sender@example.com Mon Jan  2 15:04:05 2006
From: sender@example.com
To: recipient@example.com
Subject: UUEncoded image in body
Date: Mon, 02 Jan 2006 15:04:05 -0700
Content-Type: text/plain

Here is an image:

%s

End of message.
`, uuBody)

	mboxPath := filepath.Join(t.TempDir(), "uu.mbox")
	os.WriteFile(mboxPath, []byte(mbox), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("expected 1 message with images, got %d", len(messages))
	}

	if len(messages[0].Images) < 1 {
		t.Fatal("expected at least 1 image from uuencoded body")
	}
}

func TestScanMboxMultipleMessages(t *testing.T) {
	b64 := wrapBase64(testPNGBase64())

	msg1 := fmt.Sprintf(`From a@test.com Mon Jan  2 15:04:05 2006
From: a@test.com
Subject: First
Date: Mon, 02 Jan 2006 15:04:05 -0700
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="B1"

--B1
Content-Type: text/plain

Text body
--B1
Content-Type: image/png; name="img1.png"
Content-Transfer-Encoding: base64

%s
--B1--
`, b64)

	msg2 := `From b@test.com Tue Jan  3 10:00:00 2006
From: b@test.com
Subject: Second no images
Date: Tue, 03 Jan 2006 10:00:00 -0700
Content-Type: text/plain

Just a text email, no images here.
`

	msg3 := fmt.Sprintf(`From c@test.com Wed Jan  4 12:00:00 2006
From: c@test.com
Subject: Third with two images
Date: Wed, 04 Jan 2006 12:00:00 -0700
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="B3"

--B3
Content-Type: image/png; name="pic1.png"
Content-Transfer-Encoding: base64

%s
--B3
Content-Type: image/png; name="pic2.png"
Content-Transfer-Encoding: base64

%s
--B3--
`, b64, b64)

	mbox := msg1 + msg2 + msg3
	mboxPath := filepath.Join(t.TempDir(), "multi.mbox")
	os.WriteFile(mboxPath, []byte(mbox), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have 2 messages with images (msg2 has none)
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages with images, got %d", len(messages))
	}

	if len(messages[0].Images) != 1 {
		t.Errorf("first message: expected 1 image, got %d", len(messages[0].Images))
	}

	if len(messages[1].Images) != 2 {
		t.Errorf("third message: expected 2 images, got %d", len(messages[1].Images))
	}
}

func TestScanMboxOctetStream(t *testing.T) {
	// An image disguised as application/octet-stream
	b64 := wrapBase64(testPNGBase64())

	mbox := fmt.Sprintf(`From sender@example.com Mon Jan  2 15:04:05 2006
From: sender@example.com
Subject: Octet stream image
Date: Mon, 02 Jan 2006 15:04:05 -0700
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="OCT"

--OCT
Content-Type: text/plain

See attached.
--OCT
Content-Type: application/octet-stream; name="mystery.dat"
Content-Transfer-Encoding: base64

%s
--OCT--
`, b64)

	mboxPath := filepath.Join(t.TempDir(), "octet.mbox")
	os.WriteFile(mboxPath, []byte(mbox), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}

	if len(messages[0].Images) != 1 {
		t.Fatalf("expected 1 image from octet-stream, got %d", len(messages[0].Images))
	}
}

func TestScanMboxEmpty(t *testing.T) {
	mboxPath := filepath.Join(t.TempDir(), "empty.mbox")
	os.WriteFile(mboxPath, []byte(""), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(messages) != 0 {
		t.Errorf("expected 0 messages, got %d", len(messages))
	}
}

func TestScanMboxNoImages(t *testing.T) {
	mbox := `From sender@example.com Mon Jan  2 15:04:05 2006
From: sender@example.com
Subject: Plain text
Date: Mon, 02 Jan 2006 15:04:05 -0700
Content-Type: text/plain

Just a normal email with no images at all.
`
	mboxPath := filepath.Join(t.TempDir(), "plain.mbox")
	os.WriteFile(mboxPath, []byte(mbox), 0644)

	messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(messages) != 0 {
		t.Errorf("expected 0 messages with images, got %d", len(messages))
	}
}

func TestDecodeTransferEncodingBase64(t *testing.T) {
	original := []byte("Hello, World!")
	encoded := base64.StdEncoding.EncodeToString(original)
	r := strings.NewReader(encoded)
	data, err := decodeTransferEncoding(r, "base64")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Hello, World!" {
		t.Errorf("expected 'Hello, World!', got %q", string(data))
	}
}

func TestDecodeTransferEncodingQP(t *testing.T) {
	r := strings.NewReader("Hello=20World")
	data, err := decodeTransferEncoding(r, "quoted-printable")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "Hello World" {
		t.Errorf("expected 'Hello World', got %q", string(data))
	}
}
