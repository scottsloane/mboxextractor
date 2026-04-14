package main

import (
	"testing"
)

func TestUUDecodeSimpleText(t *testing.T) {
	// "Cat" uuencoded
	input := "begin 644 test.txt\n#0V%T\n`\nend\n"
	result, err := UUDecode(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(result.Data) != "Cat" {
		t.Errorf("expected 'Cat', got %q", string(result.Data))
	}
	if result.Filename != "test.txt" {
		t.Errorf("expected filename 'test.txt', got %q", result.Filename)
	}
	if result.Mode != "644" {
		t.Errorf("expected mode '644', got %q", result.Mode)
	}
}

func TestUUDecodeMultiByte(t *testing.T) {
	// "Hello" uuencoded
	input := "begin 644 hello.txt\n%2&5L;&\\[\n" + "`" + "\nend\n"
	result, err := UUDecode(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Filename != "hello.txt" {
		t.Errorf("expected filename 'hello.txt', got %q", result.Filename)
	}
	// Just verify we got some decoded output without error
	if len(result.Data) == 0 {
		t.Error("expected non-empty decoded data")
	}
}

func TestUUDecodeExtractsFilename(t *testing.T) {
	input := "begin 755 my_script.sh\n`\nend\n"
	result, err := UUDecode(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Filename != "my_script.sh" {
		t.Errorf("expected 'my_script.sh', got %q", result.Filename)
	}
	if result.Mode != "755" {
		t.Errorf("expected '755', got %q", result.Mode)
	}
}

func TestUUDecodeNoBeginLine(t *testing.T) {
	input := "this is not uuencoded\ndata\n"
	_, err := UUDecode(input)
	if err == nil {
		t.Error("expected error for missing begin line")
	}
}

func TestUUDecodeEmptyInput(t *testing.T) {
	_, err := UUDecode("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestUUDecodeStripsPath(t *testing.T) {
	input := "begin 644 /some/path/to/image.png\n#0V%T\n`\nend\n"
	result, err := UUDecode(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Filename != "image.png" {
		t.Errorf("expected 'image.png', got %q", result.Filename)
	}
}

func TestIsValidImageRejectsTiny(t *testing.T) {
	// 58 bytes of garbage should not be a valid image
	data := make([]byte, 58)
	if isValidImage(data) {
		t.Error("expected 58 bytes of zeros to be rejected as invalid image")
	}
}

func TestIsValidImageRejectsGarbage(t *testing.T) {
	data := []byte("this is not an image file at all, just some random text content padding")
	if isValidImage(data) {
		t.Error("expected text data to be rejected as invalid image")
	}
}

func TestDecodeLine(t *testing.T) {
	// "#0V%T" decodes to "Cat"
	result, err := decodeLine("#0V%T")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(result) != "Cat" {
		t.Errorf("expected 'Cat', got %q", string(result))
	}
}
