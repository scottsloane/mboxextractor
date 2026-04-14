package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FileStore manages the output directory where decoded files are saved.
type FileStore struct {
	OutputDir string
}

// NewFileStore creates a FileStore, ensuring the output directory exists.
func NewFileStore() *FileStore {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	outputDir := filepath.Join(dir, "uudecodeui", "output")
	os.MkdirAll(outputDir, 0755)
	return &FileStore{OutputDir: outputDir}
}

// Save writes data to a file in the output directory, avoiding overwrites.
func (fs *FileStore) Save(filename string, data []byte) (string, error) {
	if filename == "" {
		filename = "decoded_file"
	}
	savePath := fs.uniquePath(filename)
	if err := os.WriteFile(savePath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to save file: %w", err)
	}
	return savePath, nil
}

// ListFiles returns directory entries sorted by modification time (newest first).
func (fs *FileStore) ListFiles() ([]os.DirEntry, error) {
	entries, err := os.ReadDir(fs.OutputDir)
	if err != nil {
		return nil, err
	}

	// Sort by mod time, newest first
	sort.Slice(entries, func(i, j int) bool {
		fi, _ := entries[i].Info()
		fj, _ := entries[j].Info()
		if fi == nil || fj == nil {
			return false
		}
		return fi.ModTime().After(fj.ModTime())
	})

	return entries, nil
}

// FilePath returns the absolute path for a file in the output directory.
func (fs *FileStore) FilePath(filename string) string {
	return filepath.Join(fs.OutputDir, filename)
}

// Delete removes a file from the output directory.
func (fs *FileStore) Delete(filename string) error {
	return os.Remove(fs.FilePath(filename))
}

// uniquePath returns a non-conflicting file path in the output directory.
func (fs *FileStore) uniquePath(filename string) string {
	base := filepath.Join(fs.OutputDir, filename)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return base
	}

	ext := filepath.Ext(filename)
	name := strings.TrimSuffix(filename, ext)
	for i := 1; ; i++ {
		candidate := filepath.Join(fs.OutputDir, fmt.Sprintf("%s_%d%s", name, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

// isImageFile checks if a filename has a supported image extension.
func isImageFile(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp":
		return true
	}
	return false
}
