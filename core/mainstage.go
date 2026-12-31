// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"log/slog"
	"os"

	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
)

// newMainStage returns a new MainStage with given type and scene contents.
// Make further configuration choices using Set* methods, which
// can be chained directly after the newMainStage call.
// Use an appropriate Run call at the end to start the Stage running.
func newMainStage(typ StageTypes, sc *Scene) *Stage {
	st := &Stage{}
	st.setType(typ)
	st.setScene(sc)
	st.popups = &stages{}
	st.popups.main = st
	st.Main = st
	return st
}

func generateHTMLBody(bd *Body) {
	if !system.GenerateHTMLArg() || ExternalParent != nil {
		return
	}
	if GenerateHTML == nil {
		fmt.Fprintln(os.Stderr, "-generatehtml: no HTML generator is linked into this app; import _ \"cogentcore.org/core/htmlcore/tohtml\" (the core tool does this when it runs -generatehtml)")
		os.Exit(1)
	}
	wb := NewWidgetBase()
	ExternalParent = wb
	wb.SetOnChildAdded(func(n tree.Node) {
		fmt.Println(GenerateHTML(n.(Widget)))
		os.Exit(0)
	})
	bd.handleExternalParent()
}

// RunMainWindow creates a new main window from the body,
// runs it, starts the app's main loop, and waits for all windows
// to close. It should typically be called once by every app at
// the end of their main function. It can not be called more than
// once for one app. For secondary windows, see [Body.RunWindow].
// If you need to configure the [Stage] further, use [Body.NewWindow]
// and then [Stage.RunMain] on the resulting [Stage].
func (bd *Body) RunMainWindow() {
	generateHTMLBody(bd)
	if ExternalParent != nil {
		bd.handleExternalParent()
		return
	}
	bd.NewWindow().Run()
	Wait()
}

// RunMain runs the stage, starts the app's main loop,
// and waits for all windows to close. It can be called instead
// of [Body.RunMainWindow] if extra configuration steps are necessary
// on the [Stage]. It can not be called more than once for one app.
// For secondary stages, see [Stage.Run].
func (st *Stage) RunMain() {
	generateHTMLBody(st.Scene.Body)
	if ExternalParent != nil {
		st.Scene.Body.handleExternalParent()
		return
	}
	st.Run()
	Wait()
}

// ExternalParent is a parent widget external to this program.
// If it is set, calls to [Body.RunWindow] before [Wait] and
// calls to [Body.RunMainWindow] and [Stage.RunMain] will add the [Body] to this
// parent instead of creating a new window. It should typically not be
// used by end users; it is used in mvmcore and for pre-rendering apps
// as HTML that can be used as a preview and for SEO purposes.
var ExternalParent Widget

// waitCalled is whether [Wait] has been called. It is used for
// [ExternalParent] logic in [Body.RunWindow].
var waitCalled bool

// RunWindow returns and runs a new [WindowStage] that is placed in
// a new system window on multi-window platforms.
// See [Body.NewWindow] to make a window without running it.
// For the first window of your app, you should typically call
// [Body.RunMainWindow] instead. If the window is [Stage.Borderless],
// its title is displayed in its top bar.
func (bd *Body) RunWindow() *Stage {
	generateHTMLBody(bd)
	if ExternalParent != nil && !waitCalled {
		bd.handleExternalParent()
		return nil
	}
	return bd.NewWindow().displayBorderlessTitle().Run()
}

// handleExternalParent handles [ExternalParent] logic for
// [Body.RunWindow] and [Body.RunMainWindow].
func (bd *Body) handleExternalParent() {
	ExternalParent.AsWidget().AddChild(bd)
	// we must set the correct scene for each node
	for n := range bd.All() {
		n.(Widget).AsWidget().Scene = bd.Scene
	}
	// we must not get additional scrollbars here
	bd.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowVisible)
	})
}

// NewWindow returns a new [WindowStage] that is placed in
// a new system window on multi-window platforms.
// You must call [Stage.Run] or [Stage.RunMain] to run the window;
// see [Body.RunWindow] and [Body.RunMainWindow] for versions that
// automatically do so. The window is [Stage.Borderless] by default if
// the body has a top bar (see [Body.AddTopBar]) at this point.
func (bd *Body) NewWindow() *Stage {
	ms := newMainStage(WindowStage, bd.Scene)
	ms.SetNewWindow(true)
	ms.SetBorderless(!bd.Scene.Bars.Top.isEmpty())
	return ms
}

// displayBorderlessTitle sets [Stage.DisplayTitle] if the stage has its own
// [Stage.Borderless] window, which has no title bar to show the title. It is
// for secondary windows, where the title tells what is shown.
func (st *Stage) displayBorderlessTitle() *Stage {
	if st.Borderless && st.Scene.hasOwnWindow() {
		st.DisplayTitle = true
	}
	return st
}

func (st *Stage) addSceneParts() {
	if st.Type != DialogStage || st.FullWindow || st.NewWindow {
		return
	}
	// TODO: convert to use [Scene.Bars] instead of parts
	sc := st.Scene
	parts := sc.newParts()
	parts.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(0, 1)
		s.Gap.Zero()
	})
	mv := NewHandle(parts)
	mv.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
	})
	mv.FinalStyler(func(s *styles.Style) {
		s.Cursor = cursors.Move
	})
	mv.SetName("move")
	mv.OnChange(func(e events.Event) {
		e.SetHandled()
		pd := e.PrevDelta()
		np := sc.SceneGeom.Pos.Add(pd)
		np.X = max(np.X, 0)
		np.Y = max(np.Y, 0)
		rw := sc.RenderWindow()
		sz := rw.SystemWindow.Size()
		mx := sz.X - int(sc.SceneGeom.Size.X)
		my := sz.Y - int(sc.SceneGeom.Size.Y)
		np.X = min(np.X, mx)
		np.Y = min(np.Y, my)
		sc.SceneGeom.Pos = np
		sc.NeedsRender()
	})
	if st.Resizable {
		rsz := NewHandle(parts)
		rsz.Styler(func(s *styles.Style) {
			s.Direction = styles.Column
			s.FillMargin = false
		})
		rsz.FinalStyler(func(s *styles.Style) {
			s.Cursor = cursors.ResizeNWSE
			s.Min.Set(units.Em(1))
		})
		rsz.SetName("resize")
		rsz.OnChange(func(e events.Event) {
			e.SetHandled()
			pd := e.PrevDelta()
			np := sc.SceneGeom.Size.Add(pd)
			minsz := 100
			np.X = max(np.X, minsz)
			np.Y = max(np.Y, minsz)
			ng := sc.SceneGeom
			ng.Size = np
			sc.Resize(ng)
		})
	}
}

// firstWindowStages creates a temporary [stages] for the first window
// to be able to get sizing information prior to having a RenderWindow,
// based on the system App Screen Size. Only adds a RenderContext.
func (st *Stage) firstWindowStages() *stages {
	ms := &stages{}
	ms.renderContext = newRenderContext()
	return ms
}

// targetScreen returns the screen to use for opening a new window
// based on Screen field, currentRenderWindow's screen, and a fallback
// default of Screen 0.
func (st *Stage) targetScreen() *system.Screen {
	if st.Screen >= 0 && st.Screen < TheApp.NScreens() {
		return TheApp.Screen(st.Screen)
	}
	if cw := getCurrentRenderWindow(); cw != nil {
		return cw.SystemWindow.Screen()
	}
	return TheApp.Screen(0)
}

// configMainStage does main-stage configuration steps
func (st *Stage) configMainStage() {
	sc := st.Scene
	if st.NewWindow {
		st.FullWindow = true
	}
	if TheApp.Platform().IsMobile() {
		// If we are a new window dialog on a large single-window platform,
		// we use a modeless dialog as a substitute.
		if st.NewWindow && st.Type == DialogStage && st.Context != nil && st.Context.AsWidget().SizeClass() != SizeCompact {
			st.FullWindow = false
			st.Modal = false
			st.Scrim = false
			// Default is to add back button in this situation.
			if !st.BackButton.Valid {
				st.SetBackButton(true)
			}
		}
		// If we are on mobile, we can never have new windows.
		st.NewWindow = false
	}
	if st.FullWindow || st.NewWindow {
		st.Scrim = false
	}
	if st.Type == WindowStage && st.Context != nil { // a secondary window
		st.displayBorderlessTitle()
	}
	sc.makeSceneBars()
	sc.updateScene()
}

// runWindow runs a Window with current settings.
func (st *Stage) runWindow() *Stage {
	sc := st.Scene
	newWindow := st.NewWindow && !TheApp.Platform().IsMobile()
	// The current window is read once, as the event loop of a window that
	// is closed sets it to another window.
	cw := getCurrentRenderWindow()
	if cw == nil || newWindow {
		// If we have no current render window, we need to be in a new window,
		// and we need a *temporary* Mains to get initial pref size.
		// A new window also gets its own, which it keeps, so that it never
		// uses the render context of another window, which that window can
		// be rendering or closing in its own goroutine.
		st.setMains(st.firstWindowStages())
	} else {
		st.setMains(&cw.mains)
	}
	st.configMainStage()
	st.addSceneParts()

	sz := st.renderContext.geom.Size
	// Mobile windows must take up the whole window
	// and thus don't consider pref size.
	// Desktop new windows and non-full windows can pref size.
	if !TheApp.Platform().IsMobile() &&
		(st.NewWindow || !st.FullWindow || cw == nil) {
		initSz := sz
		sz = st.windowSize(initSz)
		// A new window is first sized for the size class of a scene with
		// no size yet. If that gives a size of another size class, it is
		// sized again for that one, as it is laid out for it once shown.
		if sc.RenderWindow() == nil {
			if sizeClassOf(sc.dotsToDp(sz).X) != sizeClassOf(sc.dotsToDp(sc.SceneGeom.Size).X) {
				sc.sizingSize = sz
				sz = st.windowSize(initSz)
				sc.sizingSize = image.Point{}
			}
		}
	}
	st.storeMains(nil) // reset
	if DebugSettings.WindowRenderTrace {
		fmt.Println("MainStage.RunWindow: Window Size:", sz)
	}

	if st.NewWindow || cw == nil {
		sc.Resize(math32.Geom2DInt{Pos: st.renderContext.geom.Pos, Size: sz})
		if st.shareLockOf != nil && newWindow {
			if rc := st.shareLockOf.renderContext(); rc != nil {
				st.renderContext.Mutex = rc.Mutex
			}
		}
		win := st.newRenderWindow(st.renderContext)
		mainRenderWindows.add(win)
		setCurrentRenderWindow(win)
		win.goStartEventLoop()
		return st
	}
	if st.Context != nil {
		ms := st.Context.AsWidget().Scene.Stage.Mains
		msc := ms.top().Scene
		sc.SceneGeom.Size = sz
		sc.fitInWindow(msc.SceneGeom) // does resize
		ms.push(st)
		st.setMains(ms)
	} else {
		ms := &cw.mains
		if ms.top() == nil {
			// a window without stages fills the window, as on mobile and
			// the web, where the window stays when its last stage is closed
			// (as in the tests, which then run a window again), with its
			// title, as a new window
			sc.Resize(math32.Geom2DInt{Size: cw.SystemWindow.Size()})
			cw.setTitle(st.Title)
		} else {
			msc := ms.top().Scene
			sc.SceneGeom.Size = sz
			sc.fitInWindow(msc.SceneGeom) // does resize
		}
		ms.push(st)
		st.setMains(ms)
	}
	return st
}

// windowSize returns the size of the window of the stage, based on the
// size of the content of its scene within the given initial size.
func (st *Stage) windowSize(initSz image.Point) image.Point {
	sz := st.Scene.contentSize(initSz)
	// On offscreen, we don't want any extra space, as we want the smallest
	// possible representation of the content.
	if TheApp.Platform() == system.Offscreen {
		return sz
	}
	sz = sz.Add(image.Pt(20, 20))
	screen := st.targetScreen()
	if screen != nil {
		st.SetScreen(screen.ScreenNumber)
		if st.NewWindow && st.UseMinSize {
			// we require windows to be at least 60% and no more than 80% of the
			// screen size by default
			scsz := screen.PixelSize
			sz = image.Pt(max(sz.X, scsz.X*6/10), max(sz.Y, scsz.Y*6/10))
			sz = image.Pt(min(sz.X, scsz.X*8/10), min(sz.Y, scsz.Y*8/10))
		}
	}
	return sz
}

// getValidContext ensures that the Context is non-nil and has a valid
// Scene pointer, using the top stage of the current render window if the
// current Context is not valid, or else of the last main window that has one
// (when the current window is closing). If there is none (should not happen),
// then it returns false and the calling function must bail.
func (st *Stage) getValidContext() bool {
	if st.Context == nil || st.Context.AsTree().This == nil || st.Context.AsWidget().Scene == nil {
		var top *Stage
		if cw := getCurrentRenderWindow(); cw != nil {
			top = cw.mains.top()
		}
		if top == nil { // the current window is closing, such as a dialog
			ws := mainRenderWindows.Windows()
			for i := len(ws) - 1; i >= 0 && top == nil; i-- {
				top = ws[i].mains.top()
			}
		}
		if top == nil || top.Scene == nil {
			slog.Error("Stage.Run: Context is nil and there is no window with a stage, so cannot Run", "Name", st.Name, "Title", st.Title)
			return false
		}
		st.Context = top.Scene
	}
	return true
}

// runDialog runs a Dialog with current settings.
func (st *Stage) runDialog() *Stage {
	if !st.getValidContext() {
		return st
	}
	ctx := st.Context.AsWidget()

	// if our main stages are nil, we wait until our context is shown and then try again
	if ctx.Scene.Stage == nil || ctx.Scene.Stage.Mains == nil {
		ctx.Defer(func() {
			st.runDialog()
		})
		return st
	}

	ms := ctx.Scene.Stage.Mains

	sc := st.Scene
	st.configMainStage()
	st.addSceneParts()
	sc.SceneGeom.Pos = st.Pos

	st.setMains(ms) // temporary for prefs

	sz := ms.renderContext.geom.Size
	if !st.FullWindow || st.NewWindow {
		sz = sc.contentSize(sz)
		if st.UseMinSize {
			// dialogs have extra space, and must be at least 400dp wide by default
			sz = sz.Add(image.Pt(50, 50))
			minx := int(ctx.Scene.Styles.UnitContext.Dp(400))
			sz.X = max(sz.X, minx)
		} else {
			// just the size of the content, so that widgets that grow (as a
			// text field) do not grow past it (#1326); one more pixel, as
			// the content size is floored
			sz = sz.Add(image.Pt(1, 1))
		}
		if st.MinSize != (math32.Vector2{}) {
			uc := &ctx.Scene.Styles.UnitContext
			sz.X = max(sz.X, int(math32.Ceil(uc.Dp(st.MinSize.X))))
			sz.Y = max(sz.Y, int(math32.Ceil(uc.Dp(st.MinSize.Y))))
			if screen := st.targetScreen(); screen != nil && st.NewWindow { // (fits in the screen)
				sz = image.Pt(min(sz.X, screen.PixelSize.X*9/10), min(sz.Y, screen.PixelSize.Y*9/10))
			}
		}
		sc.SceneGeom.Pos = sc.SceneGeom.Pos.Sub(sz.Div(2)) // center dialogs by default
		sc.Events.startFocusFirst = true                   // popup dialogs always need focus
		screen := st.targetScreen()
		if screen != nil {
			st.SetScreen(screen.ScreenNumber)
		}
	}
	if DebugSettings.WindowRenderTrace {
		slog.Info("MainStage.RunDialog", "size", sz)
	}

	if st.NewWindow {
		st.storeMains(nil)
		sc.Resize(math32.Geom2DInt{Pos: st.renderContext.geom.Pos, Size: sz})
		st.Type = WindowStage            // critical: now is its own window!
		sc.SceneGeom.Pos = image.Point{} // ignore pos
		win := st.newRenderWindow(nil)
		dialogRenderWindows.add(win)
		setCurrentRenderWindow(win)
		win.goStartEventLoop()
		return st
	}
	sc.SceneGeom.Size = sz
	sc.fitInWindow(st.renderContext.geom) // does resize
	ms.push(st)
	// st.SetMains(ms) // already set
	return st
}

// newRenderWindow returns a new [renderWindow] for the stage, with the given
// render context if it is non-nil and a new one otherwise.
func (st *Stage) newRenderWindow(rc *renderContext) *renderWindow {
	name := st.Name
	title := st.Title
	opts := &system.NewWindowOptions{
		Title:     title,
		Icon:      appIconImages(),
		Size:      st.Scene.SceneGeom.Size,
		Pos:       st.Pos,
		StdPixels: false,
		Screen:    st.Screen,
	}
	opts.Flags.SetFlag(!st.Resizable, system.FixedSize)
	opts.Flags.SetFlag(st.Maximized, system.Maximized)
	opts.Flags.SetFlag(st.Fullscreen, system.Fullscreen)
	opts.Flags.SetFlag(st.Borderless, system.Borderless)
	screen := st.targetScreen()
	screenName := ""
	if screen != nil {
		screenName = screen.Name
	}
	var wgp *windowGeometry
	wgp, screen = theWindowGeometrySaver.get(title, screenName)
	if wgp != nil {
		theWindowGeometrySaver.settingStart()
		opts.Screen = screen.ScreenNumber
		opts.Size = wgp.Size
		opts.Pos = wgp.Pos
		opts.StdPixels = false
		if w := AllRenderWindows.FindName(title); w != nil { // offset from existing
			opts.Pos.X += 20
			opts.Pos.Y += 20
		}
		opts.Flags.SetFlag(wgp.Max, system.Maximized)
	}
	win := newRenderWindow(name, title, opts)
	theWindowGeometrySaver.settingEnd()
	if win == nil {
		return nil
	}
	AllRenderWindows.add(win)
	// initialize Mains
	win.mains.renderWindow = win
	if rc == nil {
		rc = newRenderContext() // sets defaults according to Screen
	}
	win.mains.renderContext = rc
	// note: win is not yet created by the OS and we don't yet know its actual size
	// or dpi.
	win.mains.push(st)
	st.setMains(&win.mains)
	return win
}

// mainHandleEvent handles main stage events
func (st *Stage) mainHandleEvent(e events.Event) {
	if st.Scene == nil {
		return
	}
	st.popups.popupHandleEvent(e)
	if e.IsHandled() || (st.popups != nil && st.popups.topIsModal()) || st.Scene == nil {
		if DebugSettings.EventTrace && e.Type() != events.MouseMove {
			fmt.Println("Event handled by popup:", e)
		}
		return
	}
	e.SetLocalOff(st.Scene.SceneGeom.Pos)
	st.Scene.Events.handleEvent(e)
}

// mainHandleEvent calls mainHandleEvent on relevant stages in reverse order.
func (sm *stages) mainHandleEvent(e events.Event) {
	n := sm.stack.Len()
	for i := n - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		st.mainHandleEvent(e)
		if e.IsHandled() || st.Modal || st.FullWindow {
			break
		}
		if st.Type == DialogStage { // modeless dialog, by definition
			if e.HasPos() && st.Scene != nil {
				b := st.Scene.SceneGeom.Bounds()
				if e.WindowPos().In(b) { // don't propagate
					break
				}
			}
		}
	}
}

func init() {
	system.HandleBack = handleBack
}

// handleBack handles the back button or gesture of the system (on
// Android; see [system.HandleBack]), returning whether it went back within
// the app: it closes the top popup of the current window (as a menu), or
// else the top stage if it has a back button (see [Stage.hasBackButton])
// or is a dialog, as its back button or Escape does.
func handleBack() bool {
	rw := getCurrentRenderWindow()
	if rw == nil {
		return false
	}
	rc := rw.renderContext()
	if rc == nil {
		return false
	}
	rc.Lock()
	defer rc.Unlock()
	top := rw.mains.top()
	if top == nil || top.Scene == nil {
		return false
	}
	if top.popups != nil {
		if pop := top.popups.top(); pop != nil {
			return pop.ClosePopup()
		}
	}
	if top.Type != DialogStage && !top.hasBackButton(len(rw.mains.list()) > 1) {
		return false
	}
	return top.Scene.Close()
}

// hasBackButton returns whether the stage has a back button in its top
// bar (see [Stage.BackButton]), given whether there are other stages
// below it in its stack.
func (st *Stage) hasBackButton(below bool) bool {
	return st.BackButton.Or(st.FullWindow && !st.NewWindow && below)
}
