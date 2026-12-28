// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package system provides a Go operating system interface framework
// to support events, window management, and other OS-specific
// functionality needed for full GUI support.
package system

import (
	"fmt"
	"os"
	"runtime/debug"

	"cogentcore.org/core/styles"
)

//go:generate core generate

var (
	// TheApp is the current [App]; only one is ever in effect.
	TheApp App

	// AppVersion is the version of the current app.
	// It is set by a linker flag in the core command line tool,
	// with a backup based on [debug.ReadBuildInfo].
	AppVersion = "dev"

	// CoreVersion is the version of Cogent Core that the current app is using.
	// It is set by a linker flag in the core command line tool,
	// with a backup based on [debug.ReadBuildInfo].
	CoreVersion = "dev"

	// AppID is the ID of the current app, such as com.org.app, which is its
	// package name on Android. It is set by a linker flag in the core command
	// line tool, and is empty otherwise.
	AppID = ""

	// ReservedWebShortcuts is a list of shortcuts that are reserved on the web
	// platform, meaning that they are handled by the browser instead of Cogent Core.
	// By default, this list contains important web shortcuts like Command+r and Command+(1-9).
	// All instances of "Command" are automatically converted to "Control" on non-macOS system
	// platforms, meaning that shortcuts should typically be expressed using "Command" for
	// cross-platform support. Modifiers should be specified in the order of [key.Modifiers]:
	// Shift, Control, Alt, Command. Shortcuts can be removed from this list by an app whose use of
	// them is more important than the default web action for that shortcut.
	ReservedWebShortcuts = []string{"Command+r", "Command+Shift+r", "Command+w", "Command+t", "Command+Shift+t", "Command+q", "Command+n", "Command+m", "Command+l", "Command+h", "Command+Shift+j", "Command+Alt+j", "Command+Alt+∆", "Command+1", "Command+2", "Command+3", "Command+4", "Command+5", "Command+6", "Command+7", "Command+8", "Command+9"}
)

// App represents the overall OS GUI hardware, and creates Images, Textures
// and Windows, appropriate for that hardware / OS, and maintains data about
// the physical screen(s)
type App interface {

	// Platform returns the platform type, which can be used
	// for conditionalizing behavior.
	Platform() Platforms

	// SystemPlatform returns the platform type of the underlying
	// system, which can be used for conditionalizing behavior. On platforms
	// other than [Web], this is the same as [App.Platform]. On [Web], it
	// returns the platform of the underlying operating system.
	SystemPlatform() Platforms

	// SystemLocale returns the https://www.rfc-editor.org/rfc/bcp/bcp47.txt standard
	// language tag, consisting of language and region, e.g., "en-US", "fr-FR", "ja-JP".
	SystemLocale() Locale

	// LocaleFormats returns the formats of dates and times of the system,
	// as set by the user in its settings for language and region (#1138).
	LocaleFormats() LocaleFormats

	// SystemInfo returns any additional information about the underlying system
	// that is not otherwise given. It is used in crash logs.
	SystemInfo() string

	// Name is the overall name of the application. Used for specifying an
	// application-specific preferences directory, etc.
	Name() string

	// SetName sets the application name. Defaults to Cogent Core if not otherwise set.
	SetName(name string)

	// GetScreens gets the current list of screens.
	GetScreens()

	// NScreens returns the number of different logical and/or physical
	// screens managed under this overall screen hardware.
	NScreens() int

	// Screen returns the screen for the given screen number, or the first
	// screen if the number is out of range.
	Screen(n int) *Screen

	// ScreensState returns the number of times that the screens have changed,
	// and whether there are any now. The last screens are kept while there
	// are none, as when the only monitor is asleep, so this is how to know
	// about that, and that the same screens are there again after it.
	ScreensState() (changes int, available bool)

	// ScreenByName returns screen for given screen name, or nil if not a
	// valid screen name.
	ScreenByName(name string) *Screen

	// NWindows returns the number of windows open for this app.
	NWindows() int

	// Window returns given window in list of windows opened under this screen
	// -- list is not in any guaranteed order, but typically in order of
	// creation (see also WindowByName) -- returns nil for invalid index.
	Window(win int) Window

	// WindowByName returns given window in list of windows opened under this
	// screen, by name -- nil if not found.
	WindowByName(name string) Window

	// WindowInFocus returns the window currently in focus (receiving keyboard
	// input) -- could be nil if none are.
	WindowInFocus() Window

	// ContextWindow returns the window passed as context for clipboard, cursor, etc calls.
	ContextWindow() Window

	// NewWindow returns a new Window for this screen. A nil opts is valid and
	// means to use the default option values.
	NewWindow(opts *NewWindowOptions) (Window, error)

	// RemoveWindow removes the given Window from the app's list of windows.
	// It does not actually close it; see [Window.Close] for that.
	RemoveWindow(win Window)

	// Clipboard returns the [Clipboard] handler for the system,
	// in context of given window, which is optional (can be nil)
	// but can provide useful context on some systems.
	Clipboard(win Window) Clipboard

	// Cursor returns the [Cursor] handler for the system, in the context
	// of the given window.
	Cursor(win Window) Cursor

	// Notifier returns the [Notifier] for showing notifications with the
	// notification system of the operating system.
	Notifier() Notifier

	// DataDir returns the OS-specific data directory: Mac: ~/Library,
	// Linux: ~/.config, Windows: ~/AppData/Roaming
	DataDir() string

	// AppDataDir returns the application-specific data directory: [App.DataDir] +
	// [App.Name]. It ensures that the directory exists first.
	AppDataDir() string

	// CogentCoreDataDir returns the Cogent Core data directory: [App.DataDir] +
	// "Cogent Core". It ensures that the directory exists first.
	CogentCoreDataDir() string

	// OpenURL opens the given URL in the user's default browser.  On Linux
	// this requires that xdg-utils package has been installed, since it uses
	// the xdg-open command.
	OpenURL(url string)

	// SetBadge sets the badge shown on the icon of the app, as the number
	// of unread messages, or removes it if it is empty: on the icon in the
	// dock on macOS; on Linux, as a count (numbers only) on the icon in the
	// docks and task managers that support the launcher entry API of Unity
	// (Ubuntu Dock, Dash to Dock, KDE Plasma); and on the web, in parentheses
	// before the title of the page, and on the icon of an installed app
	// where the browser supports it. Elsewhere it does nothing.
	SetBadge(label string)

	// SetShowInTaskbar sets whether the app has an icon in the taskbar,
	// or in the dock on macOS, as for an app that is used from its icon in
	// the system tray (see the system/systray package): on macOS, the app
	// then has no icon in the dock and no menu bar (its windows can still
	// be shown); on Windows, its windows are tool windows, with no buttons
	// in the taskbar and Alt+Tab, and smaller title bars; on Linux with
	// X11, its windows skip the taskbar and the pager. It is true by
	// default, and does nothing elsewhere, including Linux with Wayland.
	SetShowInTaskbar(show bool)

	// OpenFiles returns file names that have been set to be open at startup.
	OpenFiles() []string

	// SetQuitReqFunc sets the function that is called whenever there is a
	// request to quit the app (via a OS or a call to QuitReq() method).  That
	// function can then adjudicate whether and when to actually call Quit.
	SetQuitReqFunc(fun func())

	// AddQuitCleanFunc adds the given function to a list that is called whenever
	// app is actually about to quit (irrevocably). Can do any necessary
	// last-minute cleanup here.
	AddQuitCleanFunc(fun func())

	// QuitReq is a quit request, triggered either by OS or user call (e.g.,
	// via Quit menu action) -- calls function previously registered by
	// SetQuitReqFunc, which is then solely responsible for actually calling
	// Quit.
	QuitReq()

	// IsQuitting returns true when the app is actually quitting -- it is set
	// to true just before the QuitClean function is called, and before all
	// the windows are closed.
	IsQuitting() bool

	// QuitClean calls the function setup in SetQuitCleanFunc and does other
	// app cleanup -- called on way to quitting. If it returns false, then
	// the app should not quit.
	QuitClean() bool

	// Quit closes all windows and exits the program.
	Quit()

	// MainLoop runs the main loop of the app.
	MainLoop()

	// RunOnMain runs given function on main thread (where [App.MainLoop] is running).
	// Some functions (GUI-specific etc) must run on this initial main thread for the
	// overall app. If [App.MainLoop] has not been called yet, RunOnMain assumes that
	// it is being called from the main thread and thus just calls the given function
	// directly.
	RunOnMain(f func())

	// SendEmptyEvent sends an empty, blank event to global event processing
	// system, which has the effect of pushing the system along during cases when
	// the event loop needs to be "pinged" to get things moving along.
	// See also similar method on Window.
	SendEmptyEvent()

	// ShowVirtualKeyboard shows a virtual keyboard of the given type.
	// ShowVirtualKeyboard only has an effect on mobile platforms (iOS, Android, and Web).
	// It should not be called with [styles.NoKeyboard].
	ShowVirtualKeyboard(typ styles.VirtualKeyboards)

	// HideVirtualKeyboard hides the virtual keyboard.
	// HideVirtualKeyboard only has an effect on mobile platforms (iOS, Android, and Web).
	HideVirtualKeyboard()

	// BeginBackgroundTask asks the operating system to keep the app running
	// for a while if it goes into the background (as when the user goes
	// to the home screen or locks the phone), until the returned function
	// is called, for finishing work such as saving or syncing data. It only
	// has an effect on iOS, where the app has about 30 seconds; elsewhere,
	// apps keep running in the background, or are not suspended anyway.
	// The returned function must be called once the work is done.
	BeginBackgroundTask(name string) (end func())

	// IsDark returns whether the system color theme is dark (as oppposed to light).
	IsDark() bool
}

// OnSystemWindowCreated is a channel used to communicate that the underlying
// system window has been created on iOS and Android. If it is nil, it indicates
// that the current platform does not have an underlying system window that is
// created asynchronously, or that system window has already been created and
// thus this is no longer applicable. If it is non-nil, no actions with the window
// should be taken until a signal is sent.
var OnSystemWindowCreated chan struct{}

// HandleBack is, if set, a function that is called by the drivers for the back button or
// gesture of the system (on Android), and returns whether it went back
// within the app; otherwise the system handles it (leaving the app).
// It is set by the core package (see core.handleBack).
var HandleBack func() bool

// Platforms are all the supported platforms for system
type Platforms int32 //enums:enum

const (
	// MacOS is a macOS computer (aka Darwin). It is a multi-window desktop platform.
	MacOS Platforms = iota

	// Linux is a Linux computer. It is a multi-window desktop platform.
	Linux

	// Windows is a Microsoft Windows computer. It is a multi-window desktop platform.
	Windows

	// IOS is an Apple iOS or iPadOS mobile phone or iPad. It is a single-window mobile platform.
	IOS

	// Android is an Android mobile phone or tablet. It is a single-window mobile platform.
	Android

	// Web is a web browser running the app through WASM. It is a single-window "mobile" platform.
	Web

	// Offscreen is an offscreen driver typically used for testing,
	// specified using the "offscreen" build tag. It is automatically
	// enabled when testing. It is a multi-window but single-screen platform.
	Offscreen
)

// IsMobile returns whether the platform is a "mobile" platform
// ([IOS], [Android], or [Web]). [Web] is considered a mobile platform
// because it only supports one window. You can use [App.SystemPlatform]
// to determine the underlying system platform on [Web] (IsMobile on SystemPlatform
// will only return true if the underlying system is actually iOS or Android).
func (p Platforms) IsMobile() bool {
	return p == IOS || p == Android || p == Web
}

func init() {
	// We only need this backup [debug.ReadBuildInfo] logic if the versions
	// weren't already set by the linker flags in the core tool.
	if AppVersion != "dev" || CoreVersion != "dev" {
		return
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}

	// the version of the main module, which Go sets for a program
	// installed with go install of a module version, and since Go 1.24
	// for one built in a git checkout (#1370)
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		AppVersion = v
	} else {
		revision, time := "dev", "unknown"
		for _, set := range bi.Settings {
			if set.Key == "vcs.revision" {
				revision = set.Value
			}
			if set.Key == "vcs.time" {
				time = set.Value
			}
		}
		AppVersion = fmt.Sprintf("%s (%s)", revision, time)
	}

	if bi.Main.Path == "cogentcore.org/core" {
		CoreVersion = AppVersion
	} else {
		for _, dep := range bi.Deps {
			if dep.Path == "cogentcore.org/core" {
				CoreVersion = dep.Version
				break
			}
		}
	}
}

// GenerateHTMLArg returns true if the first [os.Args] is -generatehtml.
// Apps that process args should test this first and skip arg processing
// if true.
func GenerateHTMLArg() bool {
	if len(os.Args) < 2 {
		return false
	}
	return os.Args[1] == "-generatehtml"
}
