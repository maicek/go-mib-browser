package gui

import (
	"sync/atomic"

	"github.com/maicek/go-mib-browser/smi"
	"github.com/sqweek/dialog"
)

var isChoosingFile atomic.Bool

func openFilePicker() {
	if !isChoosingFile.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer isChoosingFile.Store(false)

		filePath, err := dialog.File().
			Title("Select MIB file").
			Filter("MIB", "mib", "txt", "my").
			Filter("All files", "*").
			Load()

		if err != nil {
			return
		}

		if err := smi.LoadFromFile(filePath, false); err != nil {
			SetStatus("Failed to load MIB: "+err.Error(), true)
			return
		}

		SetStatus("Loaded MIB file: "+filePath, false)
	}()
}
