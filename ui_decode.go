package main

import (
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// MakeDecodeTab builds the Decode tab content.
func MakeDecodeTab(store *FileStore, w fyne.Window, refreshBrowser func()) fyne.CanvasObject {
	input := widget.NewMultiLineEntry()
	input.SetPlaceHolder("Paste encoded content here (auto-detects uuencode, yEnc, or base64)...\n\nExamples:\n  uuencode: begin 644 file.png ... end\n  yEnc: =ybegin ... =yend\n  base64: raw base64 data")
	input.Wrapping = fyne.TextWrapWord
	input.SetMinRowsVisible(10)

	statusLabel := widget.NewLabel("")
	statusLabel.Wrapping = fyne.TextWrapWord

	var lastResult *DecodeResult

	saveBtn := widget.NewButtonWithIcon("Save to Output", theme.DocumentSaveIcon(), nil)
	saveBtn.Disable()

	saveAsBtn := widget.NewButtonWithIcon("Save As...", theme.FolderOpenIcon(), nil)
	saveAsBtn.Disable()

	decodeBtn := widget.NewButtonWithIcon("Decode", theme.MediaPlayIcon(), func() {
		text := input.Text
		if text == "" {
			statusLabel.SetText("Error: No input provided")
			return
		}

		// Auto-detect format: try uuencode, yEnc, then base64
		var result *DecodeResult
		var format string

		if r, err := UUDecode(text); err == nil {
			result = r
			format = "uuencode"
		} else if r, err := YEncDecode(text); err == nil {
			result = r
			format = "yEnc"
		} else {
			// Try base64 (strip whitespace and decode)
			data, err := Base64Decode(text)
			if err == nil && len(data) > 0 {
				ext := detectImageExt(data)
				name := "decoded_file"
				if ext != "" {
					name = "decoded" + ext
				}
				result = &DecodeResult{Filename: name, Data: data}
				format = "base64"
			}
		}

		if result == nil {
			statusLabel.SetText("Error: could not detect encoding (tried uuencode, yEnc, base64)")
			lastResult = nil
			saveBtn.Disable()
			saveAsBtn.Disable()
			return
		}

		lastResult = result
		statusLabel.SetText(fmt.Sprintf("Decoded [%s]: %s (%d bytes)", format, result.Filename, len(result.Data)))
		saveBtn.Enable()
		saveAsBtn.Enable()
	})
	decodeBtn.Importance = widget.HighImportance

	saveBtn.OnTapped = func() {
		if lastResult == nil {
			return
		}
		savedPath, err := store.Save(lastResult.Filename, lastResult.Data)
		if err != nil {
			statusLabel.SetText(fmt.Sprintf("Save error: %s", err.Error()))
			return
		}
		statusLabel.SetText(fmt.Sprintf("Saved: %s", savedPath))
		refreshBrowser()
	}

	saveAsBtn.OnTapped = func() {
		if lastResult == nil {
			return
		}
		d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil || writer == nil {
				return
			}
			defer writer.Close()
			_, writeErr := writer.Write(lastResult.Data)
			if writeErr != nil {
				statusLabel.SetText(fmt.Sprintf("Save error: %s", writeErr.Error()))
				return
			}
			statusLabel.SetText(fmt.Sprintf("Saved: %s", writer.URI().Path()))
		}, w)
		d.SetFileName(lastResult.Filename)
		d.Show()
	}

	clearBtn := widget.NewButtonWithIcon("Clear", theme.ContentClearIcon(), func() {
		input.SetText("")
		statusLabel.SetText("")
		lastResult = nil
		saveBtn.Disable()
		saveAsBtn.Disable()
	})

	actionBar := container.NewHBox(
		decodeBtn,
		saveBtn,
		saveAsBtn,
		layout.NewSpacer(),
		clearBtn,
	)

	return container.NewBorder(
		nil,
		container.NewVBox(actionBar, statusLabel),
		nil,
		nil,
		container.NewScroll(input),
	)
}
