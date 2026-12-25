package main

import (
	"errors"
	"log/slog"
	"os"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// setMacMenu sets the menu bar of macOS. The system shows one for the
// application, and takes shortcuts such as copy and quit from it.
func setMacMenu(app *application.App, logger *slog.Logger) {
	menu := app.NewMenu()
	own := menu.AddSubmenu("Mutascope")
	own.AddRole(application.About)
	own.AddSeparator()
	if executable, err := os.Executable(); err != nil {
		logger.Error("the CLI tool cannot be found", "error", err)
	} else if tool, found := findCLI(executable); found {
		addCLIItem(own, app, tool, logger)
		own.AddSeparator()
	}
	own.AddRole(application.ServicesMenu)
	own.AddSeparator()
	own.AddRole(application.Hide)
	own.AddRole(application.HideOthers)
	own.AddRole(application.UnHide)
	own.AddSeparator()
	own.AddRole(application.Quit)

	menu.AddRole(application.FileMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	app.Menu.Set(menu)
}

// addCLIItem adds the menu item that installs the CLI tool, or removes it if
// it is installed.
func addCLIItem(menu *application.Menu, app *application.App, tool cliTool, logger *slog.Logger) {
	label := func(installed bool) string {
		if installed {
			return "Uninstall CLI Tool"
		}
		return "Install CLI Tool"
	}
	installed := tool.installed()
	logger.Debug("CLI tool", "program", tool.program, "installed", installed)

	item := menu.Add(label(installed))
	var busy sync.Mutex
	item.OnClick(func(*application.Context) {
		if !busy.TryLock() {
			return
		}
		defer busy.Unlock()
		// Another copy of the application may have changed the link. Then the
		// item did not say what a click would do.
		if now := tool.installed(); now != installed {
			installed = now
			item.SetLabel(label(installed))
			return
		}
		item.SetEnabled(false)
		defer item.SetEnabled(true)
		change, done, failed := tool.install, "CLI tool installed", "CLI tool not installed"
		if installed {
			change, done, failed = tool.uninstall, "CLI tool removed", "CLI tool not removed"
		}
		err := change()
		installed = tool.installed()
		item.SetLabel(label(installed))
		switch {
		case errors.Is(err, errCancelled):
		case err != nil:
			logger.Error(failed, "error", err)
			app.Dialog.Error().SetTitle(failed).SetMessage(err.Error()).Show()
		default:
			app.Dialog.Info().SetTitle(done).SetMessage(tool.link).Show()
		}
	})
}
