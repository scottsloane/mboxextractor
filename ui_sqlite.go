package main

import (
	"database/sql"
	"fmt"
	"path/filepath"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// MakeSQLiteTab builds the SQLite import tab content.
func MakeSQLiteTab(store *FileStore, w fyne.Window, refreshBrowser func()) fyne.CanvasObject {
	var currentDB *sql.DB
	var scanResults []ScanResult

	// Status and progress
	statusLabel := widget.NewLabel("Import a SQLite database to scan for uuencoded data.")
	statusLabel.Wrapping = fyne.TextWrapWord

	progressBar := widget.NewProgressBar()
	progressBar.Hide()

	// Column analysis display
	columnList := widget.NewList(
		func() int { return 0 },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, obj fyne.CanvasObject) {},
	)

	// Results display
	var resultFiles []ScanResult
	previewContainer := container.NewStack(
		widget.NewLabel("Select a result to preview"),
	)

	resultList := widget.NewList(
		func() int { return len(resultFiles) },
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewIcon(theme.MediaPhotoIcon()),
				widget.NewLabel("filename"),
				layout.NewSpacer(),
				widget.NewLabel("source"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id >= len(resultFiles) {
				return
			}
			r := resultFiles[id]
			box := obj.(*fyne.Container)
			nameLabel := box.Objects[1].(*widget.Label)
			sourceLabel := box.Objects[3].(*widget.Label)
			nameLabel.SetText(r.Filename)
			sourceLabel.SetText(fmt.Sprintf("%s.%s [row %d]", r.Table, r.Column, r.RowID))
		},
	)

	resultList.OnSelected = func(id widget.ListItemID) {
		if id >= len(resultFiles) {
			return
		}
		r := resultFiles[id]
		// Save to temp for preview, check if it's an image
		savedPath, err := store.Save(r.Filename, r.Data)
		if err != nil {
			previewContainer.Objects = []fyne.CanvasObject{
				widget.NewLabel(fmt.Sprintf("Error saving preview: %s", err)),
			}
			previewContainer.Refresh()
			return
		}

		info := fmt.Sprintf("File: %s\nSource: %s.%s (row %d)\nSize: %s\nSaved: %s",
			r.Filename, r.Table, r.Column, r.RowID,
			formatSize(int64(len(r.Data))), savedPath)

		if isImageFile(r.Filename) {
			img := canvas.NewImageFromFile(savedPath)
			img.FillMode = canvas.ImageFillContain
			img.SetMinSize(fyne.NewSize(400, 400))
			previewContainer.Objects = []fyne.CanvasObject{
				container.NewBorder(
					widget.NewLabel(info),
					nil, nil, nil,
					img,
				),
			}
		} else {
			previewContainer.Objects = []fyne.CanvasObject{
				widget.NewLabel(info),
			}
		}
		previewContainer.Refresh()
		refreshBrowser()
	}

	// Analysis panel (shown after DB is opened)
	var analysisColumns []ColumnInfo
	columnList.Length = func() int { return len(analysisColumns) }
	columnList.CreateItem = func() fyne.CanvasObject {
		return container.NewHBox(
			widget.NewIcon(theme.StorageIcon()),
			widget.NewLabel("table.column"),
			layout.NewSpacer(),
			widget.NewLabel("TYPE"),
		)
	}
	columnList.UpdateItem = func(id widget.ListItemID, obj fyne.CanvasObject) {
		if id >= len(analysisColumns) {
			return
		}
		col := analysisColumns[id]
		box := obj.(*fyne.Container)
		nameLabel := box.Objects[1].(*widget.Label)
		typeLabel := box.Objects[3].(*widget.Label)
		nameLabel.SetText(fmt.Sprintf("%s.%s", col.Table, col.Column))
		typeLabel.SetText(col.Type)
	}

	// Buttons
	scanBtn := widget.NewButtonWithIcon("Scan && Decode All", theme.SearchIcon(), nil)
	scanBtn.Importance = widget.HighImportance
	scanBtn.Disable()

	saveAllBtn := widget.NewButtonWithIcon("Save All to Output", theme.DocumentSaveIcon(), nil)
	saveAllBtn.Disable()

	importBtn := widget.NewButtonWithIcon("Import SQLite File", theme.FolderOpenIcon(), func() {
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil || reader == nil {
				return
			}
			reader.Close()
			dbPath := reader.URI().Path()

			// Close previous DB if open
			if currentDB != nil {
				currentDB.Close()
				currentDB = nil
			}

			statusLabel.SetText(fmt.Sprintf("Analyzing: %s", filepath.Base(dbPath)))
			progressBar.Show()
			progressBar.SetValue(0.1)

			db, columns, err := OpenAndAnalyze(dbPath)
			if err != nil {
				statusLabel.SetText(fmt.Sprintf("Error: %s", err))
				progressBar.Hide()
				return
			}

			currentDB = db
			analysisColumns = columns
			columnList.Refresh()
			progressBar.SetValue(1.0)

			statusLabel.SetText(fmt.Sprintf("Found %d text/blob columns across database. Ready to scan.", len(columns)))
			if len(columns) > 0 {
				scanBtn.Enable()
			} else {
				statusLabel.SetText("No text/blob columns found in database.")
			}
			progressBar.Hide()
		}, w)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".sqlite", ".db", ".sqlite3", ".sdb"}))
		fd.Show()
	})

	scanBtn.OnTapped = func() {
		if currentDB == nil || len(analysisColumns) == 0 {
			return
		}

		scanBtn.Disable()
		progressBar.Show()
		progressBar.SetValue(0)
		statusLabel.SetText("Scanning database for uuencoded data...")

		// Run scan in goroutine to keep UI responsive
		go func() {
			results, err := ScanForUUEncoded(currentDB, analysisColumns, func(p ScanProgress) {
				// Update progress on main thread
				if p.Total > 0 {
					progressBar.SetValue(float64(p.Current) / float64(p.Total))
				}
				statusLabel.SetText(p.Message)
			})

			if err != nil {
				statusLabel.SetText(fmt.Sprintf("Scan error: %s", err))
				progressBar.Hide()
				scanBtn.Enable()
				return
			}

			scanResults = results
			resultFiles = results
			resultList.Refresh()
			progressBar.Hide()
			scanBtn.Enable()

			if len(results) == 0 {
				statusLabel.SetText("Scan complete. No uuencoded data found.")
			} else {
				statusLabel.SetText(fmt.Sprintf("Found %d uuencoded items. Select to preview or save all.", len(results)))
				saveAllBtn.Enable()
			}
		}()
	}

	saveAllBtn.OnTapped = func() {
		if len(scanResults) == 0 {
			return
		}

		saved := 0
		var lastErr error
		for _, r := range scanResults {
			_, err := store.Save(r.Filename, r.Data)
			if err != nil {
				lastErr = err
			} else {
				saved++
			}
		}

		if lastErr != nil {
			statusLabel.SetText(fmt.Sprintf("Saved %d/%d files (some errors: %s)", saved, len(scanResults), lastErr))
		} else {
			statusLabel.SetText(fmt.Sprintf("Saved all %d files to output folder.", saved))
		}
		refreshBrowser()
	}

	// Layout: top section for import/status, middle for columns+scan, bottom for results
	topSection := container.NewVBox(
		container.NewHBox(importBtn, scanBtn, saveAllBtn),
		progressBar,
		statusLabel,
	)

	// Columns panel
	columnsCard := widget.NewCard("Identified Columns", "Text/blob columns that may contain uuencoded data", columnList)

	// Results split: list on left, preview on right
	resultsSplit := container.NewHSplit(resultList, container.NewScroll(previewContainer))
	resultsSplit.SetOffset(0.4)
	resultsCard := widget.NewCard("Decoded Results", "Uuencoded items found in the database", resultsSplit)

	// Main layout
	topPanel := container.NewVBox(topSection, columnsCard)

	return container.NewBorder(
		topPanel,
		nil, nil, nil,
		resultsCard,
	)
}
