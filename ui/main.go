// Command mutascope-ui shows the state of Mutagen sessions as a tray icon with
// a session list. It draws what the core reports and holds no behavior of its
// own.
package main

import (
	"embed"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/frnhr/mutascope/internal/daemon"
)

//go:embed frontend
var embedded embed.FS

// appIcon is rendered from frontend/favicon.svg by build/render-icon.sh.
//
//go:embed build/appicon.png
var appIcon []byte

// updateInterval is the shortest time between two updates of the view.
const updateInterval = 250 * time.Millisecond

// The events between this program and frontend/app.js.
const (
	eventView   = "view"   // To the front end: a view to draw.
	eventReady  = "ready"  // From the front end: it is loaded and wants the view.
	eventFailed = "failed" // From the front end: it could not draw a view.
)

func main() {
	frontend, err := fs.Sub(embedded, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	endpoint, err := daemon.EndpointPath()
	if err != nil {
		log.Fatal(err)
	}
	logger := newLogger()

	app := application.New(application.Options{
		Name:        "Mutascope",
		Description: "A companion to Mutagen file synchronization",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontend),
		},
		Mac: application.MacOptions{
			// A menu-bar application: no Dock icon, no main window.
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "sessions",
		Title:           "Mutascope",
		Width:           400,
		Height:          460,
		Frameless:       true,
		AlwaysOnTop:     true,
		Hidden:          true,
		DisableResize:   true,
		HideOnEscape:    true,
		HideOnFocusLost: true,
		Windows: application.WindowsWindow{
			HiddenOnTaskbar: true,
		},
	})
	// Closing the window hides it; the application lives in the tray.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		window.Hide()
		event.Cancel()
	})

	menu := app.NewMenu()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon(stateUnavailable))
	tray.SetTooltip("Mutascope")
	tray.SetMenu(menu)
	tray.AttachWindow(window).WindowOffset(5)
	if runtime.GOOS == "linux" {
		// On Linux the label names the tray item, and it would be "Wails".
		// Elsewhere a label is text beside the icon, which is not wanted.
		tray.SetLabel("Mutascope")
	}

	presenter := newPresenter(&wailsScreen{app: app, tray: tray, logger: logger})

	// The front end asks for the view when it has loaded.
	//
	// A replay also shows the tray again. Wails does not say when the tray is
	// ready, and a view shown before that is lost on it. A loaded front end
	// makes a ready tray likely; an opened window makes it certain, because
	// the window opens from the tray.
	app.Event.On(eventReady, func(*application.CustomEvent) {
		logger.Debug("front end ready")
		presenter.replay()
	})
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		presenter.replay()
	})
	app.Event.On(eventFailed, func(event *application.CustomEvent) {
		logger.Error("the front end could not draw a view", "error", event.Data)
	})

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go presenter.run(app.Context())
		follower := daemon.Follower{Endpoint: endpoint, Interval: updateInterval}
		go follower.Run(app.Context(), func(update daemon.Update) {
			presenter.show(newView(update))
		})
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// newLogger returns the application's logger. It writes errors, and with
// MUTASCOPE_DEBUG set also every view, to standard error.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if os.Getenv("MUTASCOPE_DEBUG") != "" {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

// wailsScreen shows views with Wails: on the tray and in the front end.
type wailsScreen struct {
	app    *application.App
	tray   *application.SystemTray
	logger *slog.Logger
}

func (s *wailsScreen) setIcon(state string) {
	s.tray.SetIcon(trayIcon(state))
}

func (s *wailsScreen) setTooltip(text string) {
	s.tray.SetTooltip(text)
}

func (s *wailsScreen) draw(current view) {
	s.logger.Debug("view", "state", current.State, "sessions", len(current.Sessions), "message", current.Message)
	s.app.Event.Emit(eventView, current)
}
