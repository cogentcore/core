// Copyright 2019 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"

	"cogentcore.org/core/gpu"
	"cogentcore.org/core/gpu/gpudraw"
	"cogentcore.org/core/gpu/wgpuglfw"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/system/driver/base"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// Init sets up the desktop app. The windowing system is initialized
// when it is first needed (see [App.initGUI]).
func Init() {
	// some operating systems require us to be on the main thread
	runtime.LockOSThread()
	setMainThread()

	base.Init(TheApp, &TheApp.App)
	TheApp.OnMainThread = onMainThread
}

// hideNewWindows is whether new windows are not shown, which the tests set,
// so that they do not pop up on the screen of the user running them.
var hideNewWindows bool

// TheApp is the single [system.App] for the desktop platform
var TheApp = &App{AppMulti: base.NewAppMulti[*Window]()}

// App is the [system.App] implementation for the desktop platform
type App struct {
	base.AppMulti[*Window]

	// GPU is the system GPU used for the app
	GPU *gpu.GPU

	// Monitors are pointers to the glfw monitors corresponding to Screens.
	Monitors []*glfw.Monitor

	// dark is whether the system color theme is dark; see [App.IsDark].
	dark atomic.Bool

	// guiOnce initializes the windowing system once (see [App.initGUI]).
	guiOnce sync.Once

	// guiDone is whether the windowing system has been initialized.
	guiDone atomic.Bool

	// guiInitializing is whether the windowing system is being initialized,
	// during which the calls of [App.initGUI] on the main thread, as for the
	// screens when they are updated, return at once.
	guiInitializing atomic.Bool

	// hideTaskbar is whether the app has no icon in the taskbar, as set
	// by [App.SetShowInTaskbar].
	hideTaskbar atomic.Bool
}

// initGUI initializes the windowing system (glfw), the screens, and the
// theme watcher the first time that they are needed, as for the first
// window or the information about the screens, instead of when the
// program starts, so that a program that does not use the GUI, such as
// a server, does not initialize it, which gives it a dock icon on macOS.
// Like glfw, it runs on the main thread: in [App.MainLoop], which calls
// it first, so that it is done once the main loop runs, and before that,
// on the main goroutine, which [Init] locks to the main thread.
func (a *App) initGUI() {
	if a.guiDone.Load() || (a.guiInitializing.Load() && onMainThread()) {
		return
	}
	a.guiOnce.Do(func() {
		if !onMainThread() {
			panic("system/driver/desktop: the GUI must first be used on the main goroutine, as for the first window or screen information, before the main loop runs")
		}
		a.guiInitializing.Store(true)
		defer a.guiInitializing.Store(false)
		a.InitGPU()
		a.watchTheme()
		watchLiveResize()
		a.guiDone.Store(true)
	})
}

// NScreens returns the number of screens, initializing the windowing system
// if needed (see [App.initGUI]).
func (a *App) NScreens() int {
	a.initGUI()
	return a.AppMulti.NScreens()
}

// Screen returns the given screen, initializing the windowing system
// if needed (see [App.initGUI]).
func (a *App) Screen(n int) *system.Screen {
	a.initGUI()
	return a.AppMulti.Screen(n)
}

// ScreenByName returns the screen with the given name, initializing the
// windowing system if needed (see [App.initGUI]).
func (a *App) ScreenByName(name string) *system.Screen {
	a.initGUI()
	return a.AppMulti.ScreenByName(name)
}

// SendEmptyEvent sends an empty, blank event to global event processing
// system, which has the effect of pushing the system along during cases when
// the event loop needs to be "pinged" to get things moving along..
func (a *App) SendEmptyEvent() {
	if !a.guiDone.Load() {
		return // no event loop yet
	}
	glfw.PostEmptyEvent()
}

// MainLoop starts running event loop on main thread (must be called
// from the main thread).
func (a *App) MainLoop() {
	a.initGUI()
	a.InitMainQueue()
	a.MainRunning.Store(true)
	a.InitMainDone()
	for {
		select {
		case <-a.MainDone:
			glfw.Terminate()
			return
		case f := <-a.MainQueue:
			f.F()
			if f.Done != nil {
				f.Done <- struct{}{}
			}
		default:
			glfw.WaitEventsTimeout(0.1) // timeout is essential on linux
			// (here, not with the paint events of the windows, which are
			// paused while they are idle; and glfw is used on the main thread)
			a.PollScreenChanges()
		}
	}
}

// serveMainQueue runs the functions waiting to run on the main thread
// (see [base.App.RunOnMain]), without waiting for more. It is called on the
// main thread, from outside of [App.MainLoop], as during a live resize.
func (a *App) serveMainQueue() {
	for {
		select {
		case f := <-a.MainQueue:
			f.F()
			if f.Done != nil {
				f.Done <- struct{}{}
			}
		default:
			return
		}
	}
}

// InitGPU initializes glfw, gpu, and the screens.
func (a *App) InitGPU() {
	restore := imeInitApp()
	if err := glfw.Init(); err != nil {
		log.Fatalln("system/driver/desktop failed to initialize glfw:", err)
	}
	restore()
	glfw.SetMonitorCallback(a.MonitorChange)
	a.GetScreens()
}

func (a *App) NewWindow(opts *system.NewWindowOptions) (system.Window, error) {
	a.initGUI()
	if len(a.Windows) == 0 {
		setAppUserModelID()
	}
	if len(a.Windows) == 0 && system.UpdateLogicalDPIScaleFunc != nil {
		if ScreenDebug {
			log.Println("app first new window calling UpdateLogicalDPIScaleFunc")
		}
		system.UpdateLogicalDPIScaleFunc()
	}

	// glfw can find no monitors, as with an X display without RandR outputs
	scs := a.ScreenList()
	if len(scs) == 0 {
		return nil, errors.New("system/driver/desktop: no screens to open a window on")
	}
	sc := scs[0]

	if opts == nil {
		opts = &system.NewWindowOptions{}
	}
	opts.Fixup()
	// Wayland has no way for an app to move its windows, so that a
	// borderless window could not be moved or resized: it keeps the
	// decorations of the compositor
	if opts.Flags.HasFlag(system.Borderless) && glfw.GetPlatform() == glfw.PlatformWayland {
		opts.Flags.SetFlag(false, system.Borderless)
	}
	// can also apply further tuning here..
	if opts.Screen > 0 && opts.Screen < len(scs) {
		sc = scs[opts.Screen]
	}

	w := &Window{
		WindowMulti:  base.NewWindowMulti[*App, *composer.ComposerDrawer](a, opts),
		ScreenWindow: sc.Name,
	}
	w.This = w

	var err error
	a.RunOnMain(func() {
		err = w.newGlfwWindow(opts, sc)
	})
	if err != nil {
		return nil, err
	}

	a.RunOnMain(func() {
		surf := gpu.Instance().CreateSurface(wgpuglfw.GetSurfaceDescriptor(w.Glw))
		var fbsz image.Point
		fbsz.X, fbsz.Y = w.Glw.GetFramebufferSize()
		if fbsz == (image.Point{}) {
			fbsz = opts.Size
		}
		if a.GPU == nil {
			gp, err := gpu.TryNewGPU(surf)
			if err != nil {
				fmt.Fprintln(os.Stderr, noGPUMessage(err))
				os.Exit(1)
			}
			a.GPU = gp
		}
		// no multisample and no depth
		sf := gpu.NewSurface(a.GPU, surf, fbsz, 1, gpu.UndefinedType)
		w.Draw = gpudraw.NewDrawer(a.GPU, sf)
		w.Compose = &composer.ComposerDrawer{Drawer: w.Draw}
	})

	// w.Flgs.SetFlag(true, system.Focused) // starts out focused

	a.Mu.Lock()
	a.Windows = append(a.Windows, w)
	a.Mu.Unlock()

	w.Glw.SetPosCallback(w.Moved)
	w.Glw.SetSizeCallback(w.WinResized)
	w.Glw.SetFramebufferSizeCallback(w.FbResized)
	w.Glw.SetCloseCallback(w.OnCloseReq)
	// w.Glw.SetRefreshCallback(w.refresh)
	w.Glw.SetFocusCallback(w.Focused)
	w.Glw.SetIconifyCallback(w.Iconify)

	w.Glw.SetKeyCallback(w.KeyEvent)
	w.Glw.SetCharModsCallback(w.CharEvent)
	w.Glw.SetMouseButtonCallback(w.MouseButtonEvent)
	w.Glw.SetScrollCallback(w.ScrollEvent)
	w.Glw.SetCursorPosCallback(w.CursorPosEvent)
	w.Glw.SetCursorEnterCallback(w.CursorEnterEvent)
	w.Glw.SetDropCallback(w.DropEvent)
	w.Glw.SetInputMode(glfw.LockKeyMods, glfw.True)

	if a.hideTaskbar.Load() {
		a.RunOnMain(func() { w.setTaskbar(false) })
	}
	if opts.Flags.HasFlag(system.Borderless) {
		a.RunOnMain(w.setBorderlessStyle)
	}
	if !hideNewWindows {
		w.Show()
	}
	// a borderless window is maximized by the driver (see [Window.SetMaximized])
	borderlessMax := w.ownMaximize() && opts.Flags.HasFlag(system.Maximized)
	w.Flgs.SetFlag(false, system.Maximized)
	a.RunOnMain(func() {
		if borderlessMax {
			w.setBorderlessMaximized(true)
		}
		w.updateGeometry()
		w.ConstrainFrame(false) // constrain full frame on open
	})

	go w.WinLoop() // start window's own dedicated publish update loop

	return w, nil
}

func (a *App) Clipboard(win system.Window) system.Clipboard {
	a.setContext(win)
	return TheClipboard
}

func (a *App) Cursor(win system.Window) system.Cursor {
	a.setContext(win)
	return TheCursor
}

// setContext sets [App.CtxWindow] to the given window, if it is one,
// or else keeps the last one, as for the clipboard of a widget whose
// window has closed, such as a snackbar (which was a panic while
// holding [App.Mu], which hung the app in the crash dialog).
func (a *App) setContext(win system.Window) {
	w, ok := win.(*Window)
	if !ok || w == nil {
		return
	}
	a.Mu.Lock()
	a.CtxWindow = w
	a.Mu.Unlock()
}

// ShowHidden shows the windows hidden by [Window.Hide] again, as when the
// app's dock icon is clicked on macOS.
func (a *App) ShowHidden() {
	a.Mu.Lock()
	wins := slices.Clone(a.Windows)
	a.Mu.Unlock()
	var hidden []*Window
	a.RunOnMain(func() {
		for _, w := range wins {
			if w.hidden {
				hidden = append(hidden, w)
			}
		}
	})
	for _, w := range hidden {
		w.Raise()
	}
}

// noGPUMessage returns the message shown when the app exits because
// it cannot get a GPU to render its windows, with the given error (#1622).
func noGPUMessage(err error) string {
	return fmt.Sprintf(`This app cannot open a window: %v
It needs a graphics adapter supported by WebGPU: Vulkan, Metal, DirectX 12, or OpenGL.
In a virtual machine without access to a GPU, install a software Vulkan driver,
such as Mesa lavapipe (llvmpipe) on Linux.
To list the adapters that WebGPU finds, run:
  go run cogentcore.org/core/gpu/cmd/webgpuinfo@main`, err)
}
