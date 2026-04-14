package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// MakeBrowserTab builds the File Browser tab and returns the content and a refresh function.
func MakeBrowserTab(store *FileStore, w fyne.Window) (fyne.CanvasObject, func()) {
	var files []os.DirEntry
	var selectedFile string

	previewContainer := container.NewStack(
		widget.NewLabel("Select a file to preview"),
	)

	infoLabel := widget.NewLabel("")
	infoLabel.Wrapping = fyne.TextWrapWord

	var fileList *widget.List

	updatePreview := func(filename string) {
		selectedFile = filename
		filePath := store.FilePath(filename)

		info, err := os.Stat(filePath)
		if err != nil {
			previewContainer.Objects = []fyne.CanvasObject{
				widget.NewLabel("Error reading file"),
			}
			previewContainer.Refresh()
			return
		}

		infoText := fmt.Sprintf("Name: %s\nSize: %s\nModified: %s",
			filename,
			formatSize(info.Size()),
			info.ModTime().Format("2006-01-02 15:04:05"),
		)

		if isImageFile(filename) {
			img := canvas.NewImageFromFile(filePath)
			img.FillMode = canvas.ImageFillContain
			img.SetMinSize(fyne.NewSize(400, 400))

			previewContainer.Objects = []fyne.CanvasObject{
				container.NewBorder(
					widget.NewLabel(infoText),
					nil, nil, nil,
					img,
				),
			}
		} else {
			// Show file info and a preview of text content
			content := infoText
			data, err := os.ReadFile(filePath)
			if err == nil && len(data) <= 4096 && isTextData(data) {
				content += "\n\n--- Content Preview ---\n" + string(data)
			}
			label := widget.NewLabel(content)
			label.Wrapping = fyne.TextWrapWord
			previewContainer.Objects = []fyne.CanvasObject{
				container.NewScroll(label),
			}
		}
		previewContainer.Refresh()
	}

	fileList = widget.NewList(
		func() int { return len(files) },
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewIcon(theme.FileIcon()),
				widget.NewLabel("filename.ext"),
				layout.NewSpacer(),
				widget.NewLabel("0 KB"),
			)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id >= len(files) {
				return
			}
			entry := files[id]
			box := obj.(*fyne.Container)
			icon := box.Objects[0].(*widget.Icon)
			nameLabel := box.Objects[1].(*widget.Label)
			sizeLabel := box.Objects[3].(*widget.Label)

			nameLabel.SetText(entry.Name())

			if isImageFile(entry.Name()) {
				icon.SetResource(theme.MediaPhotoIcon())
			} else {
				icon.SetResource(theme.FileIcon())
			}

			info, err := entry.Info()
			if err == nil {
				sizeLabel.SetText(formatSize(info.Size()))
			}
		},
	)

	fileList.OnSelected = func(id widget.ListItemID) {
		if id < len(files) {
			updatePreview(files[id].Name())
		}
	}

	refresh := func() {
		var err error
		files, err = store.ListFiles()
		if err != nil {
			files = nil
		}
		fileList.Refresh()
		if len(files) == 0 {
			previewContainer.Objects = []fyne.CanvasObject{
				widget.NewLabel("No files yet. Decode and save a file from the Decode tab."),
			}
			previewContainer.Refresh()
		}
	}

	deleteBtn := widget.NewButtonWithIcon("Delete", theme.DeleteIcon(), func() {
		if selectedFile == "" {
			return
		}
		dialog.ShowConfirm("Delete File",
			fmt.Sprintf("Delete %q?", selectedFile),
			func(ok bool) {
				if !ok {
					return
				}
				store.Delete(selectedFile)
				selectedFile = ""
				refresh()
				previewContainer.Objects = []fyne.CanvasObject{
					widget.NewLabel("Select a file to preview"),
				}
				previewContainer.Refresh()
			}, w)
	})

	openFolderBtn := widget.NewButtonWithIcon("Open Folder", theme.FolderOpenIcon(), func() {
		openInFileManager(store.OutputDir)
	})

	refreshBtn := widget.NewButtonWithIcon("Refresh", theme.ViewRefreshIcon(), func() {
		refresh()
	})

	toolbar := container.NewHBox(
		refreshBtn,
		deleteBtn,
		layout.NewSpacer(),
		openFolderBtn,
	)

	leftPanel := container.NewBorder(
		toolbar,
		nil, nil, nil,
		fileList,
	)

	split := container.NewHSplit(leftPanel, container.NewScroll(previewContainer))
	split.SetOffset(0.35)

	// Initial load
	refresh()

	return split, refresh
}

func formatSize(bytes int64) string {
	switch {
	case bytes >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	case bytes >= 1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func isTextData(data []byte) bool {
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return true
}

func openInFileManager(path string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	cmd.Start()
}
