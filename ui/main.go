// Command mutascope-ui shows the state of Mutagen sessions: in a window, and
// for a quick look in a dropdown of its tray icon. It draws what the core
// reports and holds no behavior of its own.
package main

import (
	"crypto/sha256"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/dock"

	"github.com/frnhr/mutascope/internal/daemon"
	"github.com/frnhr/mutascope/internal/server"
)

//go:embed frontend
var embedded embed.FS

// appIcon is rendered from frontend/favicon.svg by build/render-icon.sh.
//
//go:embed build/appicon.png
var appIcon []byte

const (
	// updateInterval is the shortest time between two updates of the view.
	updateInterval = 250 * time.Millisecond
	// shutdownPatience is how long quitting waits for background work to end.
	shutdownPatience = 2 * time.Second
)

// The events between this program and frontend/app.js.
const (
	eventView   = "view"   // To the front end: a view to draw.
	eventReady  = "ready"  // From a page: it is loaded and wants the view.
	eventDrawn  = "drawn"  // From a page: it has drawn a view.
	eventFailed = "failed" // From a page: it could not draw a view.
	eventOpen   = "open"   // From the dropdown or a second start: show the window, and the sync with the given ID if there is one.
	eventShow   = "show"   // To the window: show the sync with the given ID.
)

// mainPage is the page of the window.
const mainPage = "/"

// applicationID identifies the application to the operating system. It is also
// in build/macos/Info.plist.
const applicationID = "io.github.frnhr.mutascope"

// instanceID identifies the running application. There is one for each Mutagen
// daemon, so the test of the application does not meet an installed one.
func instanceID(endpoint string) string {
	// The letter is for D-Bus, where no part of a name starts with a digit.
	return fmt.Sprintf("%s.d%x", applicationID, sha256.Sum256([]byte(endpoint)))
}

func main() {
	frontend, err := fs.Sub(embedded, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	endpoint, err := daemon.EndpointPath()
	if err != nil {
		log.Fatal(err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	directory, err := server.NewDirectory()
	if err != nil {
		log.Fatal(err)
	}
	hidden := flag.Bool("hidden", false, "start in the tray, without the window")
	flag.Parse()
	logger := newLogger()

	dockIcon := dock.New()
	// On macOS the application has a Dock icon only while the window is open.
	policy := application.ActivationPolicyRegular
	if *hidden {
		policy = application.ActivationPolicyAccessory
	}
	app := application.New(application.Options{
		Name:        "Mutascope",
		Description: "A companion to Mutagen file synchronization",
		Icon:        appIcon,
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontend),
		},
		Mac:      application.MacOptions{ActivationPolicy: policy},
		Services: []application.Service{application.NewService(dockIcon)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID(endpoint),
			// Starting the application again shows the window of the one that
			// runs already.
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				application.Get().Event.Emit(eventOpen)
			},
		},
	})
	if runtime.GOOS == "darwin" {
		// macOS shows one menu bar for the application, and takes shortcuts
		// such as copy and quit from it.
		menu := app.NewMenu()
		menu.AddRole(application.AppMenu)
		menu.AddRole(application.FileMenu)
		menu.AddRole(application.EditMenu)
		menu.AddRole(application.WindowMenu)
		app.Menu.Set(menu)
	}

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Mutascope",
		URL:       mainPage,
		Width:     900,
		Height:    600,
		MinWidth:  640,
		MinHeight: 400,
		Hidden:    *hidden,
	})
	showWindow := func() {
		dockIcon.ShowAppIcon()
		window.Show()
		window.Focus()
		if logger.Enabled(app.Context(), slog.LevelDebug) {
			go reportVisible(window, logger)
		}
	}
	// Closing the window hides it; the application lives on in the tray.
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		window.Hide()
		dockIcon.HideAppIcon()
	})

	// macOS asks for this when the application is opened while it runs. Wails
	// would show all hidden windows, the dropdown too.
	app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(event *application.ApplicationEvent) {
		event.Cancel()
		showWindow()
	})

	dropdown := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "dropdown",
		Title:           "Mutascope",
		URL:             "/dropdown.html",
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
	dropdown.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		event.Cancel()
		dropdown.Hide()
	})
	navigation := &navigation{show: func(id string) { app.Event.Emit(eventShow, id) }}
	app.Event.On(eventOpen, func(event *application.CustomEvent) {
		dropdown.Hide()
		showWindow()
		if id, _ := event.Data.(string); id != "" {
			navigation.open(id)
		}
	})

	menu := app.NewMenu()
	menu.Add("Open Mutascope").OnClick(func(*application.Context) { showWindow() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon(stateUnavailable))
	tray.SetTooltip("Mutascope")
	tray.SetMenu(menu)
	tray.AttachWindow(dropdown).WindowOffset(5)
	if runtime.GOOS == "linux" {
		// On Linux the label names the tray item, and it would be "Wails".
		// Elsewhere a label is text beside the icon, which is not wanted.
		tray.SetLabel("Mutascope")
	}

	presenter := newPresenter(&wailsScreen{app: app, tray: tray, logger: logger})
	feed := newFeed(directory, home, presenter.show, logger)

	// A page asks for the view when it has loaded.
	//
	// A replay also shows the tray again. Wails does not say when the tray is
	// ready, and a view shown before that is lost on it. A loaded page makes a
	// ready tray likely; an opened dropdown makes it certain, because the
	// dropdown opens from the tray.
	app.Event.On(eventReady, func(event *application.CustomEvent) {
		logger.Debug("page ready", "page", event.Data)
		presenter.replay()
		if event.Data == mainPage {
			navigation.ready()
		}
	})
	dropdown.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		presenter.replay()
	})
	app.Event.On(eventDrawn, func(event *application.CustomEvent) {
		logger.Debug("page drawn", "view", event.Data)
	})
	app.Event.On(eventFailed, func(event *application.CustomEvent) {
		logger.Error("the front end could not draw a view", "error", event.Data)
	})

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go presenter.run(app.Context())
		follower := daemon.Follower{Endpoint: endpoint, Interval: updateInterval}
		go follower.Run(app.Context(), feed.put)
		go feed.run(app.Context())
	})

	// So that no ssh is left behind that is still looking for a name.
	app.OnShutdown(func() {
		select {
		case <-feed.named:
		case <-time.After(shutdownPatience):
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// reportVisible logs whether a window appears on the screen. That takes the
// system a moment after the window is told to show.
func reportVisible(window application.Window, logger *slog.Logger) {
	for range 50 {
		if window.IsVisible() {
			logger.Debug("window visible")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	logger.Error("the window did not appear")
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
	s.logger.Debug("view", "state", current.State, "syncs", len(current.Syncs), "servers", len(current.Servers), "message", current.Message)
	s.app.Event.Emit(eventView, current)
}
