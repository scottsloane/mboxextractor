package main

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	_ "modernc.org/sqlite"
)

// ColumnInfo describes a database column that may contain uuencoded data.
type ColumnInfo struct {
	Table  string
	Column string
	Type   string
}

// ScanResult holds a single uuencoded item found in the database.
type ScanResult struct {
	Table    string
	Column   string
	RowID    int64
	Filename string
	Data     []byte
}

// ScanProgress reports progress during a scan.
type ScanProgress struct {
	Phase   string // "analyzing", "scanning", "decoding", "done"
	Message string
	Current int
	Total   int
}

var uuBeginPattern = regexp.MustCompile(`(?m)^begin\s+\d{3,4}\s+\S+`)

// OpenAndAnalyze opens a SQLite database and finds columns likely to contain uuencoded data.
func OpenAndAnalyze(dbPath string) (*sql.DB, []ColumnInfo, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	columns, err := findTextColumns(db)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("failed to analyze schema: %w", err)
	}

	return db, columns, nil
}

// findTextColumns returns all TEXT/BLOB/VARCHAR columns across all tables.
func findTextColumns(db *sql.DB) ([]ColumnInfo, error) {
	tables, err := listTables(db)
	if err != nil {
		return nil, err
	}

	var columns []ColumnInfo
	for _, table := range tables {
		rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%q)", table))
		if err != nil {
			continue
		}

		for rows.Next() {
			var cid int
			var name, colType string
			var notNull int
			var dfltValue sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
				continue
			}

			upper := strings.ToUpper(colType)
			if isTextLikeType(upper) {
				columns = append(columns, ColumnInfo{
					Table:  table,
					Column: name,
					Type:   colType,
				})
			}
		}
		rows.Close()
	}

	return columns, nil
}

func listTables(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			continue
		}
		tables = append(tables, name)
	}
	return tables, nil
}

func isTextLikeType(colType string) bool {
	textTypes := []string{"TEXT", "BLOB", "VARCHAR", "CHAR", "CLOB", "STRING", "NVARCHAR", "NCHAR", ""}
	for _, t := range textTypes {
		if strings.Contains(colType, t) || colType == "" {
			return true
		}
	}
	return false
}

// ScanForEncodedImages scans identified columns for uuencoded, yEnc, and base64
// encoded image data. It calls progressFn with updates as it works.
func ScanForUUEncoded(db *sql.DB, columns []ColumnInfo, progressFn func(ScanProgress)) ([]ScanResult, error) {
	var results []ScanResult

	for colIdx, col := range columns {
		progressFn(ScanProgress{
			Phase:   "scanning",
			Message: fmt.Sprintf("Scanning %s.%s (%d/%d)", col.Table, col.Column, colIdx+1, len(columns)),
			Current: colIdx + 1,
			Total:   len(columns),
		})

		// Query rowid and the text column
		query := fmt.Sprintf("SELECT rowid, %q FROM %q WHERE %q IS NOT NULL", col.Column, col.Table, col.Column)
		rows, err := db.Query(query)
		if err != nil {
			continue
		}

		for rows.Next() {
			var rowID int64
			var value string
			if err := rows.Scan(&rowID, &value); err != nil {
				continue
			}

			// Try all three decoders and collect valid images
			candidates := extractAllEncoded(value)
			for _, decoded := range candidates {
				if !isValidImage(decoded.Data) {
					continue
				}
				// If filename doesn't have an image extension, try to assign one from magic bytes
				if !isImageFile(decoded.Filename) {
					ext := detectImageExt(decoded.Data)
					if ext == "" {
						continue
					}
					decoded.Filename = strings.TrimSuffix(decoded.Filename, filepath.Ext(decoded.Filename)) + ext
				}
				results = append(results, ScanResult{
					Table:    col.Table,
					Column:   col.Column,
					RowID:    rowID,
					Filename: decoded.Filename,
					Data:     decoded.Data,
				})
			}
		}
		rows.Close()
	}

	progressFn(ScanProgress{
		Phase:   "done",
		Message: fmt.Sprintf("Found %d encoded images (uuencode/yEnc/base64)", len(results)),
		Current: len(columns),
		Total:   len(columns),
	})

	return results, nil
}

// extractAllUUEncoded finds and decodes all uuencoded blocks within a string.
func extractAllUUEncoded(text string) []*DecodeResult {
	var results []*DecodeResult

	// Normalize line endings
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")

	i := 0
	for i < len(lines) {
		// Look for a "begin" line
		if !uuBeginPattern.MatchString(lines[i]) {
			i++
			continue
		}

		// Found a begin line, collect until "end"
		blockStart := i
		endFound := false
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "end" {
				// Extract the block and try to decode
				block := strings.Join(lines[blockStart:j+1], "\n")
				result, err := UUDecode(block)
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

// extractAllEncoded tries all three decoders (uuencode, yEnc, base64) on the text
// and returns all decoded results.
func extractAllEncoded(text string) []*DecodeResult {
	var results []*DecodeResult
	results = append(results, extractAllUUEncoded(text)...)
	results = append(results, extractAllYEnc(text)...)
	results = append(results, extractAllBase64(text)...)
	return results
}
