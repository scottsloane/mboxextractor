# MBoxExtractor

A cross-platform desktop application for extracting images from email archives (MBOX files), encoded text (Base64, UUEncode, yEnc), and SQLite databases.

Built with Go and [Fyne](https://fyne.io/) for a native GUI experience on Windows, macOS, and Linux.

## Features

### MBOX Import
- Parse MBOX email archive files and extract embedded images
- Handle multipart MIME structures and nested messages
- Support for Base64, quoted-printable, 7bit, and 8bit content transfer encodings
- Deduplicate extracted images using SHA-256 hashing
- Real-time progress tracking for large archives

### Decode
- Paste encoded content and decode it directly
- Auto-detection of encoding format:
  - **Base64** (including data URI support)
  - **UUEncode**
  - **yEnc**
- Validates decoded output as a valid image before saving

### SQLite Scan
- Scan SQLite database files for columns containing encoded image data
- Searches all TEXT, BLOB, and VARCHAR columns across every table
- Extracts and decodes any Base64, UUEncode, or yEnc content found

### File Browser
- Built-in gallery view for previewing extracted images
- File management with deletion support

## Supported Image Formats

PNG, JPEG, GIF, BMP, and WebP. Images are validated using magic byte detection to ensure only valid files are saved.

## Building from Source

### Prerequisites

- [Go](https://go.dev/) 1.25 or later

### Build

```bash
git clone https://github.com/yourusername/MBoxExtractor.git
cd MBoxExtractor
go build -o mboxextractor
```

### Run

```bash
./mboxextractor
```

On Windows a pre-built `mboxextractor.exe` binary is also available from the [Releases](https://github.com/yourusername/MBoxExtractor/releases) page.

### Test

```bash
go test ./...
```

## How It Works

Extracted images are saved to a per-user output directory (e.g. `~/.config/uudecodeui/output` on Linux/macOS, the equivalent app data location on Windows). Filenames are automatically deduplicated to prevent overwrites.

A 50 MB per-part size limit is enforced during MBOX parsing to prevent memory exhaustion on malformed archives.

## License

This project is licensed under the [Creative Commons Attribution 4.0 International License](LICENSE.md).
