//go:build !darwin

package main

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// attachDropdown makes a click on the tray icon open and close the dropdown.
func attachDropdown(tray *application.SystemTray, dropdown application.Window, _ *slog.Logger) {
	tray.AttachWindow(dropdown).WindowOffset(5)
}
