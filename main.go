package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func main() {
	a := app.New()
	w := a.NewWindow("MBox Extractor")
	w.Resize(fyne.NewSize(1200, 700))

	store := NewFileStore()

	browserPanel, refreshBrowser := MakeBrowserTab(store, w)
	decodeTab := MakeDecodeTab(store, w, refreshBrowser)
	sqliteTab := MakeSQLiteTab(store, w, refreshBrowser)
	mboxTab := MakeMboxTab(store, w, refreshBrowser)

	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon("Mbox Import", theme.MailComposeIcon(), mboxTab),
		container.NewTabItemWithIcon("Decode", theme.ContentPasteIcon(), decodeTab),
		container.NewTabItemWithIcon("SQLite Import", theme.StorageIcon(), sqliteTab),
	)
	tabs.SetTabLocation(container.TabLocationTop)

	gallery := container.NewBorder(
		widget.NewLabel("Image Gallery"),
		nil, nil, nil,
		browserPanel,
	)

	showImport := true
	showGallery := true

	var importBtn, galleryBtn, bothBtn *widget.Button

	// Content area below the tab bar
	contentArea := container.NewStack()

	split := container.NewHSplit(contentArea, gallery)
	split.SetOffset(0.6)

	// mainArea is the outermost content container
	mainArea := container.NewStack()

	updateLayout := func() {
		importBtn.Importance = widget.MediumImportance
		galleryBtn.Importance = widget.MediumImportance
		bothBtn.Importance = widget.MediumImportance

		mainArea.Objects = nil
		switch {
		case showImport && showGallery:
			bothBtn.Importance = widget.HighImportance
			contentArea.Objects = []fyne.CanvasObject{tabs}
			split.Leading = contentArea
			split.Trailing = gallery
			mainArea.Objects = []fyne.CanvasObject{split}
		case showImport:
			importBtn.Importance = widget.HighImportance
			mainArea.Objects = []fyne.CanvasObject{tabs}
		case showGallery:
			galleryBtn.Importance = widget.HighImportance
			mainArea.Objects = []fyne.CanvasObject{gallery}
		}
		mainArea.Refresh()
		importBtn.Refresh()
		galleryBtn.Refresh()
		bothBtn.Refresh()
	}

	importBtn = widget.NewButtonWithIcon("", theme.DownloadIcon(), func() {
		showImport = true
		showGallery = false
		updateLayout()
	})

	galleryBtn = widget.NewButtonWithIcon("", theme.MediaPhotoIcon(), func() {
		showImport = false
		showGallery = true
		updateLayout()
	})

	bothBtn = widget.NewButtonWithIcon("", theme.ViewFullScreenIcon(), func() {
		showImport = true
		showGallery = true
		updateLayout()
	})

	// Toggle buttons anchored top-right, floating over the tab bar row
	toggleButtons := container.NewHBox(importBtn, galleryBtn, bothBtn)
	floatingToggle := container.NewHBox(layout.NewSpacer(), toggleButtons)

	updateLayout()

	// Stack: mainArea fills the space, floating toggle overlays top-right
	w.SetContent(container.NewStack(
		mainArea,
		container.NewBorder(floatingToggle, nil, nil, nil, nil),
	))
	w.ShowAndRun()
}
