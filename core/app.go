// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"cogentcore.org/core/base/dirsort"
	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"golang.org/x/term"
)

var (
	// TheApp is the current [App]; only one is ever in effect.
	TheApp = &App{App: system.TheApp}

	// AppAbout is the about information for the current app.
	// It is set by a linker flag in the core command line tool.
	AppAbout string

	// AppHelp, if set, opens the help of the current app, in the context
	// of the given widget, from the Help item of the app menu, as the
	// content package does for the documentation of the app.
	AppHelp func(ctx Widget)

	// AppIcon is the svg icon for the current app.
	// It is set by a linker flag in the core command line tool.
	// It defaults to [icons.CogentCore] otherwise.
	AppIcon string = string(icons.CogentCore)
)

// App represents a Cogent Core app. It extends [system.App] to provide both system-level
// and high-level data and functions to do with the currently running application. The
// single instance of it is [TheApp], which embeds [system.TheApp].
type App struct { //types:add -setters
	system.App `set:"-"`

	// SceneInit is a function called on every newly created [Scene].
	// This can be used to set global configuration and styling for all
	// widgets in conjunction with [Scene.WidgetInit].
	SceneInit func(sc *Scene) `edit:"-"`
}

// appIconImagesCache is a cached version of [appIconImages].
var appIconImagesCache []image.Image

// appIconImages returns a slice of images of sizes 16x16, 32x32, and 48x48
// rendered from [AppIcon], and 512x512 if it is the app's own icon, not the
// default one, which is the app icon in the Dock on macOS: otherwise the
// Dock keeps the icon of the app bundle, as for an app whose executable is
// one installed with go install, without the [AppIcon] of core build
// (see [system.NewWindowOptions.Icon]). It returns nil if [AppIcon] is ""
// or if there is an error. It automatically logs any errors. It caches the
// result for future calls.
func appIconImages() []image.Image {
	if appIconImagesCache != nil {
		return appIconImagesCache
	}
	if AppIcon == "" {
		return nil
	}

	res := make([]image.Image, 3, 4)

	sv := svg.NewSVG(math32.Vec2(16, 16))
	sv.DefaultFill = colors.Uniform(colors.FromRGB(66, 133, 244)) // Google Blue (#4285f4)
	err := sv.ReadXML(strings.NewReader(AppIcon))
	if errors.Log(err) != nil {
		return nil
	}

	res[0] = sv.RenderImage()

	sv.SetSize(math32.Vec2(32, 32))
	res[1] = sv.RenderImage()

	sv.SetSize(math32.Vec2(48, 48))
	res[2] = sv.RenderImage()

	if AppIcon != string(icons.CogentCore) {
		sv.SetSize(math32.Vec2(512, 512))
		res = append(res, sv.RenderImage())
	}

	appIconImagesCache = res
	return res
}

func init() {
	system.HandleRecover = handleRecover
	system.UpdateLogicalDPIScaleFunc = AppearanceSettings.updateLogicalDPI
	TheApp.CogentCoreDataDir() // ensure it exists
	theWindowGeometrySaver.open()
	if TheApp.Platform() != system.Offscreen {
		// the sort orders of directories are shared by all apps
		dirsort.DataDir = TheApp.CogentCoreDataDir()
	} else {
		// tests do not depend on the file manager of the machine
		dirsort.Native = nil
	}
}

// GenerateHTML is the function called for the -generatehtml argument,
// which the core tool uses to pre-render apps as HTML for a preview
// and for SEO purposes. It returns the generated HTML for the given widget.
// It exits the program if there is an error, but does not exit
// the program if there is no error. It is set by importing
// cogentcore.org/core/htmlcore/tohtml (which the core tool links into
// the app when it runs it with -generatehtml), and it may be replaced
// by packages with custom output (such as content).
var GenerateHTML func(w Widget) string

// timesCrashed is the number of times that the program has
// crashed. It is used to prevent an infinite crash loop
// when rendering the crash window.
var timesCrashed int

// webCrashDialog is the function used to display the crash dialog on web.
// It cannot be displayed normally due to threading and single-window issues.
var webCrashDialog func(title, txt, body string)

// handleRecover is the core value of [system.HandleRecover]. If r is not nil,
// it makes a window displaying information about the panic. [system.HandleRecover]
// is initialized to this in init.
func handleRecover(r any) {
	if r == nil {
		return
	}
	timesCrashed++
	system.HandleRecoverBase(r)
	// Nobody can close a crash window that is rendered offscreen, as in
	// tests, which would then wait for the event loop forever.
	if TheApp.Platform() == system.Offscreen {
		panic(r)
	}
	if timesCrashed > 1 {
		return
	}

	stack := string(debug.Stack())

	// we have to handle the quit button indirectly so that it has the
	// right stack for debugging when panicking
	quit := make(chan struct{})

	title := TheApp.Name() + " stopped unexpectedly"
	txt := "There was an unexpected error and " + TheApp.Name() + " stopped running."

	clpath := filepath.Join(TheApp.AppDataDir(), "crash-logs")
	clpath = strings.ReplaceAll(clpath, " ", `\ `) // escape spaces
	body := fmt.Sprintf("Crash log saved in %s\n\n%s", clpath, system.CrashLogText(r, stack))

	if webCrashDialog != nil {
		webCrashDialog(title, txt, body)
		return
	}

	b := NewBody(title)
	NewText(b).SetText(title).SetType(TextHeadlineSmall)
	NewText(b).SetType(TextSupporting).SetText(txt)
	b.AddBottomBar(func(bar *Frame) {
		NewButton(bar).SetText("Details").SetType(ButtonOutlined).OnClick(func(e events.Event) {
			d := NewBody("Crash details")
			NewText(d).SetText(body).Styler(func(s *styles.Style) {
				s.Font.Family = rich.Monospace
				s.Text.WhiteSpace = text.WhiteSpacePreWrap
			})
			d.AddBottomBar(func(bar *Frame) {
				NewButton(bar).SetText("Copy").SetIcon(icons.Copy).SetType(ButtonOutlined).
					OnClick(func(e events.Event) {
						d.Clipboard().Write(mimedata.NewText(body))
					})
				d.AddOK(bar)
			})
			d.RunFullDialog(b)
		})
		NewButton(bar).SetText("Quit").OnClick(func(e events.Event) {
			quit <- struct{}{}
		})
	})
	b.RunWindow()
	<-quit
	panic(r)
}

// SetWorkingDir sets the current working directory of the app to the
// given directory, or the directory of the given file, and saves it, so
// that it is restored when the app is started again (see
// [restoreWorkingDir]), and the [FilePicker] starts in it. Apps call it
// when a project or document level file is opened or saved under a new
// name (Save As), with the name of that file. Errors are logged. It does
// nothing on the web and offscreen platforms, where there is no working
// directory to keep (or tests must keep theirs).
func SetWorkingDir(path string) {
	if p := TheApp.Platform(); p == system.Web || p == system.Offscreen || path == "" {
		return
	}
	errors.Log(setWorkingDir(path, workingDirFile()))
}

// setWorkingDir changes to the given directory, or the directory of the
// given file, and saves it in the given file.
func setWorkingDir(path, file string) error {
	dir, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = filepath.Dir(dir)
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(dir+"\n"), 0666)
}

// workingDirFile returns the file in which the working directory of the
// app is saved.
func workingDirFile() string {
	return filepath.Join(TheApp.AppDataDir(), "working-directory")
}

// restoreWorkingDir restores the working directory saved by
// [SetWorkingDir] on desktop platforms, if the app was started from the
// Finder, the dock, or a desktop launcher, where the working directory is
// of no use (see [isLauncherDir]). If none is saved, or it no longer exists,
// it is the home directory. When started from a terminal, or by a command
// run in another directory, as from Cogent Code (which has no terminal for
// it), the working directory is kept.
func restoreWorkingDir() {
	switch TheApp.Platform() {
	case system.MacOS, system.Linux, system.Windows:
	default:
		return
	}
	if startedFromTerminal() {
		return
	}
	if wd, err := os.Getwd(); err == nil {
		exe, _ := os.Executable()
		home, _ := os.UserHomeDir()
		if !isLauncherDir(wd, exe, home) {
			return
		}
	}
	errors.Log(chdirSaved(workingDirFile()))
}

// isLauncherDir returns whether the given working directory is one that
// desktop launchers start apps in, given the executable of the app and the
// home directory: a root directory (macOS), the home directory (Linux), one
// within an app bundle, or on Windows, that of the system, or of the
// executable of an installed app (as in the shortcuts of core install),
// but not that of one built in the directory of its source, as by core run.
func isLauncherDir(wd, exe, home string) bool {
	wd = filepath.Clean(wd)
	if filepath.Dir(wd) == wd || sameDir(wd, home) {
		return true
	}
	if strings.Contains(filepath.ToSlash(wd)+"/", ".app/Contents/") {
		return true
	}
	if sameDir(wd, filepath.Dir(exe)) && strings.EqualFold(filepath.Base(wd), "bin") {
		return true
	}
	for _, env := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)"} { // (only set on Windows)
		if dir := os.Getenv(env); dir != "" && isWithin(wd, dir) {
			return true
		}
	}
	return false
}

// sameDir returns whether the given paths are of the same existing
// directory, even through different links.
func sameDir(a, b string) bool {
	as, err := os.Stat(a)
	if err != nil {
		return false
	}
	bs, err := os.Stat(b)
	return err == nil && os.SameFile(as, bs)
}

// isWithin returns whether the given path is the given directory or in it,
// ignoring case, for the paths of Windows.
func isWithin(path, dir string) bool {
	path, dir = strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(dir))
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// chdirSaved changes to the directory saved in the given file,
// or the home directory if there is none or it does not exist.
func chdirSaved(file string) error {
	if b, err := os.ReadFile(file); err == nil {
		dir := strings.TrimSpace(string(b))
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return os.Chdir(dir)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return os.Chdir(home)
}

// startedFromTerminal returns whether the app was started from a terminal,
// as its standard input is one (not /dev/null, as from the Finder).
func startedFromTerminal() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}
