package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <Cocoa/Cocoa.h>

static bool containsStatusButton(NSView *view) {
	if ([view isKindOfClass:[NSStatusBarButton class]]) {
		return true;
	}
	for (NSView *child in view.subviews) {
		if (containsStatusButton(child)) {
			return true;
		}
	}
	return false;
}

// placeAsMenu moves a window to where macOS opens the menu of the tray icon.
// It returns false if the application has no tray icon.
static bool placeAsMenu(void *handle) {
	NSWindow *icon = nil;
	for (NSWindow *candidate in NSApp.windows) {
		if (containsStatusButton(candidate.contentView)) {
			icon = candidate;
			break;
		}
	}
	if (icon == nil) {
		return false;
	}

	NSWindow *window = (NSWindow *)handle;
	NSRect screen = icon.screen.visibleFrame;
	NSRect frame = window.frame;
	// A menu that does not fit to the right of the icon moves to the left.
	frame.origin.x = MAX(NSMinX(screen), MIN(NSMinX(icon.frame), NSMaxX(screen) - NSWidth(frame)));
	// Menus leave a gap of one point below the bar.
	frame.origin.y = NSMinY(icon.frame) - 1 - NSHeight(frame);
	[window setFrame:frame display:YES];
	window.level = NSPopUpMenuWindowLevel;
	return true;
}
*/
import "C"

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// attachDropdown makes a click on the tray icon open and close the dropdown.
//
// It opens where macOS opens a menu: right below the bar, and with its left
// side in line with the icon. Wails would center it and leave a gap.
func attachDropdown(tray *application.SystemTray, dropdown application.Window, logger *slog.Logger) {
	tray.OnClick(func() {
		if dropdown.IsVisible() {
			dropdown.Hide()
			return
		}
		if !C.placeAsMenu(dropdown.NativeWindow()) {
			logger.Error("the dropdown is out of place, because the tray icon was not found")
		}
		dropdown.Show().Focus()
	})
}
