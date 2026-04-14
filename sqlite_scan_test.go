package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestOpenAndAnalyze(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`
		CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, body TEXT, views INTEGER);
		CREATE TABLE images (id INTEGER PRIMARY KEY, data BLOB, name VARCHAR(255));
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	db2, columns, err := OpenAndAnalyze(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	// Should find: posts.title (TEXT), posts.body (TEXT), images.data (BLOB), images.name (VARCHAR)
	if len(columns) < 4 {
		t.Errorf("expected at least 4 text/blob columns, got %d", len(columns))
		for _, c := range columns {
			t.Logf("  %s.%s (%s)", c.Table, c.Column, c.Type)
		}
	}
}

func TestScanForUUEncoded(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.Exec(`CREATE TABLE messages (id INTEGER PRIMARY KEY, content TEXT)`)
	if err != nil {
		t.Fatal(err)
	}

	// A real 1x1 PNG uuencoded (generated from image/png)
	uuImage := "begin 644 pixel.png\n" +
		"MB5!.1PT*&@H    -24A$4@    $    !\" (   \"0=U/>    $$E$051XG&+Z\n" +
		"<S\\  \"   __\\#\"0$\"6+;54     !)14Y$KD)@@@  \n" +
		"`\n" +
		"end"
	_, err = db.Exec(`INSERT INTO messages (content) VALUES (?)`, uuImage)
	if err != nil {
		t.Fatal(err)
	}

	// Insert a row with uuencoded non-image data (should be filtered out by extension)
	uuText := "begin 644 readme.txt\n#0V%T\n`\nend\n"
	_, err = db.Exec(`INSERT INTO messages (content) VALUES (?)`, uuText)
	if err != nil {
		t.Fatal(err)
	}

	// Insert a row with fake image (right extension but invalid data, filtered by validation)
	uuFake := "begin 644 fake.jpg\n#0V%T\n`\nend\n"
	_, err = db.Exec(`INSERT INTO messages (content) VALUES (?)`, uuFake)
	if err != nil {
		t.Fatal(err)
	}

	// Insert a row without uuencoded data
	_, err = db.Exec(`INSERT INTO messages (content) VALUES (?)`, "just regular text")
	if err != nil {
		t.Fatal(err)
	}

	columns := []ColumnInfo{{Table: "messages", Column: "content", Type: "TEXT"}}
	results, err := ScanForUUEncoded(db, columns, func(p ScanProgress) {})
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	if len(results) != 1 {
		t.Fatalf("expected 1 valid image result (txt filtered by ext, fake.jpg filtered by validation), got %d", len(results))
	}

	if results[0].Filename != "pixel.png" {
		t.Errorf("expected filename 'pixel.png', got %q", results[0].Filename)
	}
}

func TestExtractAllUUEncoded(t *testing.T) {
	// Multiple uuencoded blocks in one string
	input := "Header text\n\nbegin 644 file1.txt\n#0V%T\n`\nend\n\nMiddle text\n\nbegin 644 file2.txt\n#0V%T\n`\nend\n"
	results := extractAllUUEncoded(input)
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].Filename != "file1.txt" {
		t.Errorf("first filename: expected 'file1.txt', got %q", results[0].Filename)
	}
	if results[1].Filename != "file2.txt" {
		t.Errorf("second filename: expected 'file2.txt', got %q", results[1].Filename)
	}
}

func TestExtractNoUUEncoded(t *testing.T) {
	results := extractAllUUEncoded("just plain text with no encoding")
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestOpenAndAnalyzeBadPath(t *testing.T) {
	db, _, err := OpenAndAnalyze(filepath.Join(t.TempDir(), "nonexistent.db"))
	// modernc sqlite creates the file on open, so just verify no panic
	if err != nil {
		return
	}
	db.Close()
}

func TestScanEmptyDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "empty.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE empty_table (id INTEGER PRIMARY KEY, data TEXT)`)
	if err != nil {
		t.Fatal(err)
	}

	columns := []ColumnInfo{{Table: "empty_table", Column: "data", Type: "TEXT"}}
	results, err := ScanForUUEncoded(db, columns, func(p ScanProgress) {})
	db.Close()
	os.Remove(dbPath)

	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results from empty table, got %d", len(results))
	}
}
