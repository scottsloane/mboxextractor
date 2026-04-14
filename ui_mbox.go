package main

import (
	"crypto/sha256"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// MakeMboxTab builds the Mbox import tab content.
func MakeMboxTab(store *FileStore, w fyne.Window, refreshBrowser func()) fyne.CanvasObject {
	var uniqueImages []*DecodeResult

	statusLabel := widget.NewLabel("Import an mbox file to scan for images in emails.")
	statusLabel.Wrapping = fyne.TextWrapWord

	progressBar := widget.NewProgressBar()
	progressBar.Hide()

	// Preview panel
	previewContainer := container.NewStack(
		widget.NewLabel("Select an image to preview"),
	)

	// Image thumbnail list (left panel)
	imageList := widget.NewList(
		func() int { return len(uniqueImages) },
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewIcon(theme.MediaPhotoIcon()),
				widget.NewLabel("filename"),
				layout.NewSpacer(),
				widget.NewLabel("size"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id >= len(uniqueImages) {
				return
			}
			img := uniqueImages[id]
			box := obj.(*fyne.Container)
			nameLabel := box.Objects[1].(*widget.Label)
			sizeLabel := box.Objects[3].(*widget.Label)
			nameLabel.SetText(img.Filename)
			sizeLabel.SetText(formatSize(int64(len(img.Data))))
		},
	)

	// Wire image selection -> preview
	imageList.OnSelected = func(id widget.ListItemID) {
		if id >= len(uniqueImages) {
			return
		}
		img := uniqueImages[id]

		savedPath, err := store.Save(img.Filename, img.Data)
		if err != nil {
			previewContainer.Objects = []fyne.CanvasObject{
				widget.NewLabel(fmt.Sprintf("Error: %s", err)),
			}
			previewContainer.Refresh()
			return
		}

		info := fmt.Sprintf("File: %s\nSize: %s\nSaved: %s",
			img.Filename, formatSize(int64(len(img.Data))), savedPath)

		preview := canvas.NewImageFromFile(savedPath)
		preview.FillMode = canvas.ImageFillContain
		preview.SetMinSize(fyne.NewSize(400, 400))

		previewContainer.Objects = []fyne.CanvasObject{
			container.NewBorder(
				widget.NewLabel(info),
				nil, nil, nil,
				preview,
			),
		}
		previewContainer.Refresh()
		refreshBrowser()
	}

	// Buttons
	saveAllBtn := widget.NewButtonWithIcon("Save All Images", theme.DocumentSaveIcon(), nil)
	saveAllBtn.Disable()

	importBtn := widget.NewButtonWithIcon("Import Mbox File", theme.FolderOpenIcon(), func() {
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil || reader == nil {
				return
			}
			reader.Close()
			mboxPath := reader.URI().Path()

			statusLabel.SetText(fmt.Sprintf("Scanning: %s", mboxPath))
			progressBar.Show()
			progressBar.SetValue(0)
			uniqueImages = nil
			imageList.Refresh()

			go func() {
				messages, err := ScanMboxFile(mboxPath, func(p MboxScanProgress) {
					statusLabel.SetText(p.Message)
					progressBar.SetValue(p.Progress)
				})

				progressBar.Hide()

				if err != nil {
					statusLabel.SetText(fmt.Sprintf("Error: %s", err))
					return
				}

				// Flatten and deduplicate by SHA-256
				seen := make(map[[32]byte]bool)
				totalBefore := 0
				for _, msg := range messages {
					for _, img := range msg.Images {
						totalBefore++
						hash := sha256.Sum256(img.Data)
						if seen[hash] {
							continue
						}
						seen[hash] = true
						uniqueImages = append(uniqueImages, img)
					}
				}

				imageList.Refresh()

				if len(uniqueImages) == 0 {
					statusLabel.SetText("Scan complete. No images found.")
				} else {
					dupes := totalBefore - len(uniqueImages)
					if dupes > 0 {
						statusLabel.SetText(fmt.Sprintf("Found %d unique images (%d duplicates removed).",
							len(uniqueImages), dupes))
					} else {
						statusLabel.SetText(fmt.Sprintf("Found %d images.", len(uniqueImages)))
					}
					saveAllBtn.Enable()
				}
			}()
		}, w)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".mbox", ".mbx", ".eml"}))
		fd.Show()
	})

	saveAllBtn.OnTapped = func() {
		if len(uniqueImages) == 0 {
			return
		}
		saved := 0
		for _, img := range uniqueImages {
			_, err := store.Save(img.Filename, img.Data)
			if err == nil {
				saved++
			}
		}
		statusLabel.SetText(fmt.Sprintf("Saved %d images to output folder.", saved))
		refreshBrowser()
	}

	// Layout: toolbar + status on top, images | preview below
	toolbar := container.NewHBox(importBtn, saveAllBtn)
	topSection := container.NewVBox(toolbar, progressBar, statusLabel)

	leftPanel := container.NewBorder(
		widget.NewLabel("Images"),
		nil, nil, nil,
		imageList,
	)

	rightPanel := container.NewBorder(
		widget.NewLabel("Preview"),
		nil, nil, nil,
		container.NewScroll(previewContainer),
	)

	split := container.NewHSplit(leftPanel, rightPanel)
	split.SetOffset(0.35)

	return container.NewBorder(topSection, nil, nil, nil, split)
}
