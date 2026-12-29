// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/shaped"
	"cogentcore.org/core/tree"
)

// Scene contains a [Widget] tree, rooted in an embedded [Frame] layout,
// which renders into its own [paint.Painter]. The [Scene] is set in a
// [Stage], which the [Scene] has a pointer to.
//
// Each [Scene] contains state specific to its particular usage
// within a given [Stage] and overall rendering context, representing the unit
// of rendering in the Cogent Core framework.
type Scene struct { //core:no-new
	Frame

	// Body provides the main contents of scenes that use control Bars
	// to allow the main window contents to be specified separately
	// from that dynamic control content.  When constructing scenes using
	// a [Body], you can operate directly on the [Body], which has wrappers
	// for most major Scene functions.
	Body *Body `json:"-" xml:"-" set:"-"`

	// WidgetInit is a function called on every newly created [Widget].
	// This can be used to set global configuration and styling for all
	// widgets in conjunction with [App.SceneInit].
	WidgetInit func(w Widget) `json:"-" xml:"-" edit:"-"`

	// Bars are functions for creating control bars,
	// attached to different sides of a [Scene]. Functions
	// are called in forward order so first added are called first.
	Bars sides.Sides[BarFuncs] `json:"-" xml:"-" set:"-"`

	// Data is the optional data value being represented by this scene.
	// Used e.g., for recycling views of a given item instead of creating new one.
	Data any

	// Size and position relative to overall rendering context.
	SceneGeom math32.Geom2DInt `edit:"-" set:"-"`

	// painter for rendering all widgets in the scene.
	Painter paint.Painter `copier:"-" json:"-" xml:"-" display:"-" set:"-"`

	// event manager for this scene.
	Events Events `copier:"-" json:"-" xml:"-" set:"-"`

	// current stage in which this Scene is set.
	Stage *Stage `copier:"-" json:"-" xml:"-" set:"-"`

	// Animations are the currently active [Animation]s in this scene.
	Animations []*Animation `json:"-" xml:"-" set:"-"`

	// renderBBoxes indicates to render colored bounding boxes for all of the widgets
	// in the scene. This is enabled by the [Inspector] in select element mode.
	renderBBoxes bool

	// renderBBoxHue is current hue for rendering bounding box in [Scene.RenderBBoxes] mode.
	renderBBoxHue float32

	// spaceChanged is whether the padding or margins of a widget, of
	// percentages, changed with the sizes of the last layout (see
	// [WidgetBase.styleSizeUpdate]), for [Scene.LayoutScene] to lay it out
	// again with them.
	spaceChanged bool

	// selectedWidget is the currently selected/hovered widget through the [Inspector] selection mode
	// that should be highlighted with a background color.
	selectedWidget Widget

	// selectedWidgetChan is the channel on which the selected widget through the inspect editor
	// selection mode is transmitted to the inspect editor after the user is done selecting.
	selectedWidgetChan chan Widget

	// selectedText is a list of [Text] elements that have been selected,
	// to support multi-text selection.
	selectedText []*Text

	// source renderer for rendering the scene
	Renderer render.Renderer `copier:"-" json:"-" xml:"-" display:"-" set:"-"`

	// sizingSize is the size, in dots, that the scene of a new window is
	// expected to have, which determines its [SizeClasses] while it is sized
	// to its content (see [WidgetBase.SceneSize]).
	sizingSize image.Point

	// updatedSizeClass is the size class of the scene when its widgets
	// were last all updated (by [Scene.updateScene]), with which the
	// makers of the widgets that depend on it made their children. When
	// the scene has another size class, as when it gets its size when it
	// is first shown, or when its window is resized, its widgets are all
	// updated again (see [Scene.doUpdate]).
	updatedSizeClass SizeClasses

	// sizeClassUpdated is whether [Scene.updatedSizeClass] is set.
	sizeClassUpdated bool

	// lastRender captures key params from last render.
	// If different then a new ApplyStyleScene is needed.
	lastRender renderParams

	// showIter counts up at start of showing a Scene
	// to trigger Show event and other steps at start of first show
	showIter int

	// runningDeferred is whether the deferred functions are running
	// (see [Scene.runDeferred]).
	runningDeferred bool

	// deferredAgain is the number of times in a row, without a render, that
	// the deferred functions ran and deferred others (see [maxDeferredAgain]).
	deferredAgain int

	// directRenders are widgets that render directly to the [RenderWindow]
	// instead of rendering into the Scene Painter.
	directRenders []Widget

	// layer is the compositing layer of the scene, into which its fixed
	// widgets are rendered (see [sceneLayer]).
	layer sceneLayer

	// this is our own text shaper in case we don't have a render context
	textShaper shaped.Shaper

	// offscreen is the render context of a scene that is not in a window,
	// as that of [Scene.PreLayout], which shares the DPI and the text shaper
	// of the window of another scene.
	offscreen *renderContext

	// hasShown is whether this scene has been shown.
	// This is used to ensure that [events.Show] is only sent once.
	// It is atomic, unlike the flags, as [WidgetBase.AsyncLock]
	// reads it before it has the lock, when the scene has no
	// render context.
	hasShown atomic.Bool

	// shown is closed when the scene has been shown (with hasShown), for
	// [WidgetBase.AsyncLock] to wait on.
	shown chan struct{}

	// asyncLocked is the render context locked by [WidgetBase.AsyncLock]
	// (or [WidgetBase.AsyncLockIfShown]), which [WidgetBase.AsyncUnlock]
	// unlocks. The render context of the scene can be nil in between, as
	// it briefly is while a new window is created, and that must not
	// leave the render context locked. It is only accessed with the lock.
	asyncLocked *renderContext

	// flags are bit flags for [Scene] state. They are only accessed
	// in the event loop or with the lock of the render context, as
	// with [WidgetBase.AsyncLock].
	flags sceneFlags
}

// sceneFlags are bit flags for [Scene] state.
type sceneFlags int32 //enums:bitflag -trim-prefix scene

const (
	// sceneUpdating means the Scene is in the process of sceneUpdating.
	// It is set for any kind of tree-level update.
	// Skip any further update passes until it goes off.
	sceneUpdating sceneFlags = iota

	// sceneNeedsRender is whether anything in the Scene needs to be re-rendered
	// (but not necessarily the whole scene itself).
	sceneNeedsRender

	// sceneNeedsLayout is whether the Scene needs a new layout pass.
	sceneNeedsLayout

	// sceneHasDeferred is whether the Scene has elements with Deferred functions.
	sceneHasDeferred

	// sceneImageUpdated indicates that the Scene's image has been updated
	// e.g., due to a render or a resize. This is reset by the
	// global [RenderWindow] rendering pass, so it knows whether it needs to
	// copy the image up to the GPU or not.
	sceneImageUpdated

	// sceneContentSizing means that this scene is currently doing a
	// contentSize computation to compute the size of the scene
	// (for sizing window for example). Affects layout size computation.
	sceneContentSizing
)

// hasFlag returns whether the given flag is set.
func (sc *Scene) hasFlag(f sceneFlags) bool {
	return sc.flags&(1<<uint32(f)) != 0
}

// setFlag sets the given flags to the given value.
// Setting the flags that drive updates wakes the window (see [renderWindow.goIdle]).
func (sc *Scene) setFlag(on bool, f ...enums.BitFlag) {
	sc.flags.SetFlag(on, f...)
	if on && wakeFlags(f) {
		sc.wake()
	}
}

// newBodyScene creates a new Scene for use with an associated Body that
// contains the main content of the Scene (e.g., a Window, Dialog, etc).
// It will be constructed from the Bars-configured control bars on each
// side, with the given Body as the central content.
func newBodyScene(body *Body) *Scene {
	sc := NewScene(body.Name + " scene")
	sc.Body = body
	// need to set parent immediately so that SceneInit works,
	// but can not add it yet because it may go elsewhere due
	// to app bars
	tree.SetParent(body, sc)
	return sc
}

// NewScene creates a new [Scene] object without a [Body], e.g., for use
// in a Menu, Tooltip or other such simple popups or non-control-bar Scenes.
func NewScene(name ...string) *Scene {
	sc := tree.New[Scene]()
	if len(name) > 0 {
		sc.SetName(name[0])
	}
	sc.Events.scene = sc
	return sc
}

func (sc *Scene) Init() {
	sc.Scene = sc
	sc.shown = make(chan struct{})
	sc.Frame.Init()
	sc.AddContextMenu(sc.standardContextMenu)
	sc.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Clickable) // this is critical to enable click-off to turn off focus.
		s.Cursor = cursors.Arrow
		s.Background = colors.Scheme.Surface
		s.Color = colors.Scheme.OnSurface
		// we never want borders on scenes
		s.MaxBorder = styles.Border{}
		s.Direction = styles.Column
		s.Overflow.Set(styles.OverflowAuto) // screen is always scroller of last resort

		// insets and minimum window padding
		if sc.Stage == nil {
			return
		}
		if sc.Stage.Type.isPopup() || (sc.Stage.Type == DialogStage && !sc.Stage.FullWindow) {
			return
		}

		s.Padding.Set(units.Dp(8))
	})
	// the title of the window is that of its main stage on top: popups,
	// such as snackbars, which have no title of their own, do not change it.
	// It is the window of the scene, which need not be the current window:
	// a dialog run from the menu search opens its own window before the menu
	// search closes.
	sc.OnShow(func(e events.Event) {
		if sc.Stage == nil || sc.Stage.Type.isPopup() {
			return
		}
		if rw := sc.RenderWindow(); rw != nil {
			rw.SetStageTitle(sc.Stage.Title)
		}
	})
	sc.OnClose(func(e events.Event) {
		if sc.Stage == nil || sc.Stage.Type.isPopup() {
			return
		}
		sm := sc.Stage.Mains
		if sm == nil || sm.renderWindow == nil {
			return
		}
		sm.Lock()
		defer sm.Unlock()

		// the stage that will be visible next: the top one other than this
		for i := sm.stack.Len() - 1; i >= 0; i-- {
			if st := sm.stack.Values[i]; st != sc.Stage {
				sm.renderWindow.SetStageTitle(st.Title)
				return
			}
		}
	})
	sc.Updater(func() {
		if TheApp.Platform() == system.Offscreen {
			return
		}
		// At the scene level, we reset the shortcuts and add our context menu
		// shortcuts every time. This clears the way for buttons to add their
		// shortcuts in their own Updaters. We must get the shortcuts every time
		// since buttons may be added or removed dynamically.
		sc.Events.shortcuts = nil
		tmps := NewScene()
		sc.applyContextMenus(tmps, image.Point{})
		sc.Events.getShortcutsIn(tmps)
	})
	if TheApp.SceneInit != nil {
		TheApp.SceneInit(sc)
	}
}

// renderContext returns the current render context.
// This will be nil prior to actual rendering.
func (sc *Scene) renderContext() *renderContext {
	if sc.Stage == nil {
		return sc.offscreen
	}
	sm := sc.Stage.mains.Load()
	if sm == nil {
		return nil
	}
	return sm.renderContext
}

// MakeTextShaper makes our own text shaper for offline use,
// if not already in place.
func (sc *Scene) MakeTextShaper() shaped.Shaper {
	if sc.textShaper == nil {
		sc.textShaper = shaped.NewShaper()
	}
	return sc.textShaper
}

// TextShaper returns the current [shaped.TextShaper], for text shaping.
// may be nil if not yet initialized.
func (sc *Scene) TextShaper() shaped.Shaper {
	rc := sc.renderContext()
	if rc != nil {
		return rc.textShaper
	}
	return sc.textShaper
}

// RenderWindow returns the current render window for this scene.
// In general it is best to go through [renderContext] instead of the window.
// This will be nil prior to actual rendering.
func (sc *Scene) RenderWindow() *renderWindow {
	if sc.Stage == nil {
		return nil
	}
	sm := sc.Stage.mains.Load()
	if sm == nil {
		return nil
	}
	return sm.renderWindow
}

// fitInWindow fits Scene geometry (pos, size) into given window geom.
// Calls resize for the new size and returns whether it actually needed to
// be resized.
func (sc *Scene) fitInWindow(winGeom math32.Geom2DInt) bool {
	geom := sc.SceneGeom
	geom = geom.FitInWindow(winGeom)
	return sc.Resize(geom)
}

// Resize resizes the scene if needed, creating a new image; updates Geom.
// returns false if the scene is already the correct size.
func (sc *Scene) Resize(geom math32.Geom2DInt) bool {
	if geom.Size.X <= 0 || geom.Size.Y <= 0 {
		return false
	}
	sz := math32.FromPoint(geom.Size)
	if sc.Painter.State == nil {
		sc.Painter = *paint.NewPainter(sz)
		sc.Painter.UnitContext = sc.Styles.UnitContext
	}
	sc.SceneGeom.Pos = geom.Pos
	if sc.Renderer != nil {
		// A renderer without an image (such as the HTML canvas renderer
		// on the web) has the size of the scene it was last resized to.
		img := sc.Renderer.Image()
		if img != nil {
			isz := img.Bounds().Size()
			if isz == geom.Size {
				return false
			}
		} else if _, rsz := sc.Renderer.Size(); rsz == sz && sc.SceneGeom.Size == geom.Size {
			return false
		}
	} else {
		sc.Renderer = paint.NewSourceRenderer(sz)
	}
	sc.Painter.UnitContext = sc.Styles.UnitContext
	sc.Painter.Init(sc.Painter.Paint, sz)
	sc.Renderer.SetSize(units.UnitDot, sz)
	sc.SceneGeom.Size = geom.Size // make sure
	sc.layer.resize(sc)

	// sc.updateScene() // note: doing this every resize can be very expensive, and is unnec in general. really you just need a layout.
	// The scene is restyled by its next update, before it is laid out, so
	// that several resizes before an update, as when a window is shown,
	// style it only once.
	sc.lastRender.invalidate()
	// restart the multi-render updating after resize, to get windows to update correctly while
	// resizing on Windows (OS) and Linux (see https://github.com/cogentcore/core/issues/584),
	// to get windows on Windows (OS) to update after a window snap (see
	// https://github.com/cogentcore/core/issues/497),
	// and to get FillInsets to overwrite mysterious black bars that otherwise are rendered
	// on both iOS and Android in different contexts.
	// It also lays the scene out a second time, which wraps texts to their
	// new sizes (the first layout sizes them to their previous allocation).
	// TODO(kai): is there a more efficient way to do this, and do we need to do this on all platforms?
	sc.showIter = 0
	sc.NeedsLayout()
	return true
}

// ResizeToContent resizes the scene so it fits the current content.
// Only applicable to desktop systems where windows can be resized.
// Optional extra size is added to the amount computed to hold the contents.
// Wrapped text wraps at a readable measure, so that the size is the same
// from any current size of the window. See [Scene.SetGeometry] for a more general way
// to set all window geometry properties.
func (sc *Scene) ResizeToContent(extra ...image.Point) {
	if TheApp.Platform().IsMobile() { // not resizable
		return
	}
	win := sc.RenderWindow()
	if win == nil {
		return
	}
	// The content is sized in a goroutine, as the caller typically holds
	// the render context lock (for example in an event handler), which the
	// goroutine needs, as the content sizing sets the layout state and
	// flags of the scene and its widgets. The window is resized after it
	// unlocks, as resizing can wait on the main thread, which can wait on
	// the render context lock (as when closing a window).
	rc := sc.renderContext()
	if rc == nil {
		return
	}
	go func() {
		win.resizeMu.Lock()
		defer win.resizeMu.Unlock()
		rc.Lock()
		// The scene can have been closed while we waited for the lock.
		if sc.This == nil || sc.renderContext() != rc {
			rc.Unlock()
			return
		}
		scsz := system.TheApp.Screen(0).PixelSize
		sz := sc.contentSize(scsz)
		rc.Unlock()
		if len(extra) == 1 {
			sz = sz.Add(extra[0])
		}
		win.SystemWindow.SetSize(sz)
	}()
}

// SetGeometry uses [system.Window.SetGeometry] to set all window geometry properties,
// with pos in operating system window manager units and size in raw pixels.
// If pos and/or size is not specified, it defaults to the current value.
// If fullscreen is true, pos and size are ignored, and screen indicates the number
// of the screen on which to fullscreen the window. If fullscreen is false, the
// window is moved to the given pos and size on the given screen. If screen is -1,
// the current screen the window is on is used, and fullscreen/pos/size are all
// relative to that screen. It is only applicable on desktop and web platforms,
// with only fullscreen supported on web. See [Scene.SetFullscreen] for a simpler way
// to set only the fullscreen state. See [Scene.ResizeToContent] to resize the window
// to fit the current content.
func (sc *Scene) SetGeometry(fullscreen bool, pos image.Point, size image.Point, screen int) {
	rw := sc.RenderWindow()
	if rw == nil {
		return
	}
	scr := TheApp.Screen(screen)
	if screen < 0 {
		scr = rw.SystemWindow.Screen()
	}
	rw.SystemWindow.SetGeometry(fullscreen, pos, size, scr)
}

// IsFullscreen returns whether the window associated with this [Scene]
// is in fullscreen mode (true) or window mode (false). This is implemented
// on desktop and web platforms. See [Scene.SetFullscreen] to update the
// current fullscreen state and [Stage.SetFullscreen] to set the initial state.
func (sc *Scene) IsFullscreen() bool {
	rw := sc.RenderWindow()
	if rw == nil {
		return false
	}
	return rw.SystemWindow.Is(system.Fullscreen)
}

// SetFullscreen requests that the window associated with this [Scene]
// be updated to either fullscreen mode (true) or window mode (false).
// This is implemented on desktop and web platforms. See [Scene.IsFullscreen]
// to get the current fullscreen state and [Stage.SetFullscreen] to set the
// initial state. ([Stage.SetFullscreen] sets the initial state, whereas
// this function sets the current state after the [Stage] is already running).
// See [Scene.SetGeometry] for a more general way to set all window
// geometry properties.
func (sc *Scene) SetFullscreen(fullscreen bool) {
	rw := sc.RenderWindow()
	if rw == nil {
		return
	}
	wgp, screen := theWindowGeometrySaver.get(rw.title, "")
	if wgp != nil {
		rw.SystemWindow.SetGeometry(fullscreen, wgp.Pos, wgp.Size, screen)
	} else {
		rw.SystemWindow.SetGeometry(fullscreen, image.Point{}, image.Point{}, rw.SystemWindow.Screen())
	}
}

// IsMaximized returns whether the window of this [Scene] is maximized,
// on desktop platforms.
func (sc *Scene) IsMaximized() bool {
	rw := sc.RenderWindow()
	if rw == nil {
		return false
	}
	return rw.SystemWindow.Is(system.Maximized)
}

// SetMaximized maximizes the window of this [Scene], making it take up the
// screen, or restores it to its size before that, on desktop platforms,
// as for the buttons of a custom title bar of a [Stage.Borderless] window.
func (sc *Scene) SetMaximized(maximized bool) {
	if rw := sc.RenderWindow(); rw != nil {
		rw.SystemWindow.SetMaximized(maximized)
	}
}

// Minimize minimizes the window of this [Scene], on desktop platforms,
// as for the buttons of a custom title bar of a [Stage.Borderless] window.
// [Scene.Show] shows it again.
func (sc *Scene) Minimize() {
	if rw := sc.RenderWindow(); rw != nil {
		rw.minimize()
	}
}

// Hide hides the window of this [Scene], on desktop platforms, without an
// icon in the taskbar or dock, until [Scene.Show] shows it again, as for
// an app that stays in the system tray (see the system/systray package).
func (sc *Scene) Hide() {
	if rw := sc.RenderWindow(); rw != nil {
		rw.SystemWindow.Hide()
	}
}

// Show shows the window of this [Scene] again, after [Scene.Hide] or
// [Scene.Minimize], and raises it to the top, with the focus.
func (sc *Scene) Show() {
	if rw := sc.RenderWindow(); rw != nil {
		rw.Raise()
	}
}

// IsHidden returns whether the window of this [Scene] is hidden or
// minimized, as by [Scene.Hide] and [Scene.Minimize].
func (sc *Scene) IsHidden() bool {
	rw := sc.RenderWindow()
	if rw == nil {
		return false
	}
	return rw.SystemWindow.Is(system.Minimized)
}

// Close closes the [Stage] associated with this [Scene].
// This only works for main stages (windows and dialogs).
// It returns whether the [Stage] was successfully closed.
func (sc *Scene) Close() bool {
	if sc == nil {
		return true
	}
	e := &events.Base{Typ: events.Close}
	e.Init()
	for cw := range sc.AllWidgets() {
		cw.AsWidget().HandleEvent(e)
	}
	// if they set the event as handled, we do not close the scene
	if e.IsHandled() {
		return false
	}
	mm := sc.Stage.Mains
	if mm == nil {
		return false // todo: needed, but not sure why
	}
	mm.deleteStage(sc.Stage)
	if sc.Stage.NewWindow && !TheApp.Platform().IsMobile() && !mm.renderWindow.flags.HasFlag(winClosing) && !mm.renderWindow.flags.HasFlag(winStopEventLoop) && !TheApp.IsQuitting() {
		mm.renderWindow.closeReq()
	}
	return true
}

func (sc *Scene) ApplyScenePos() {
	sc.Frame.ApplyScenePos()
	if sc.Parts == nil {
		return
	}

	mvi := sc.Parts.ChildByName("move", 1)
	if mvi == nil {
		return
	}
	mv := mvi.(Widget).AsWidget()

	sc.Parts.Geom.Pos.Total.Y = math32.Ceil(0.5 * mv.Geom.Size.Actual.Total.Y)
	sc.Parts.Geom.Size.Actual = sc.Geom.Size.Actual
	sc.Parts.Geom.Size.Alloc = sc.Geom.Size.Alloc
	sc.Parts.setContentPosFromPos()
	sc.Parts.setBBoxesFromAllocs()
	sc.Parts.applyScenePosChildren()

	psz := sc.Parts.Geom.Size.Actual.Content

	mv.Geom.RelPos.X = 0.5*psz.X - 0.5*mv.Geom.Size.Actual.Total.X
	mv.Geom.RelPos.Y = 0
	mv.setPosFromParent()
	mv.setBBoxesFromAllocs()

	rszi := sc.Parts.ChildByName("resize", 1)
	if rszi == nil {
		return
	}
	rsz := rszi.(Widget).AsWidget()
	rsz.Geom.RelPos.X = psz.X // - 0.5*rsz.Geom.Size.Actual.Total.X
	rsz.Geom.RelPos.Y = psz.Y // - 0.5*rsz.Geom.Size.Actual.Total.Y
	rsz.setPosFromParent()
	rsz.setBBoxesFromAllocs()
}

// AddDirectRender adds the given widget to those that render directly to
// the window of the scene, with their [Widget.RenderSource], instead of
// into the image of the scene. See also [WindowLeaver].
func (sc *Scene) AddDirectRender(w Widget) {
	sc.directRenders = append(sc.directRenders, w)
}

// DeleteDirectRender removes the given widget from those of
// [Scene.AddDirectRender].
func (sc *Scene) DeleteDirectRender(w Widget) {
	idx := slices.Index(sc.directRenders, w)
	if idx >= 0 {
		sc.directRenders = slices.Delete(sc.directRenders, idx, idx+1)
	}
}

// WindowLeaver is an interface for widgets of [Scene.AddDirectRender] that
// have resources of the window that they are in, such as those of its GPU
// device, which each window has its own of.
type WindowLeaver interface {

	// LeaveWindow is called before the widget moves from its window into
	// another one, as when its tab is dragged there (see
	// [Tabs.DragToWindow]), in the event loop of its window. It releases
	// the resources of the window, which are made again in the other one.
	LeaveWindow()
}

// takeDirectRenders removes the widgets within the given widget from those of
// [Scene.AddDirectRender], and returns them, to be added to the given other
// scene, into which the widget moves. If that is in another window, or is not
// yet in one, their [WindowLeaver.LeaveWindow] is called.
func (sc *Scene) takeDirectRenders(within Widget, to *Scene) []Widget {
	var took []Widget
	sc.directRenders = slices.DeleteFunc(sc.directRenders, func(w Widget) bool {
		if w != within && !isParentOf(within, w) {
			return false
		}
		took = append(took, w)
		return true
	})
	if to == nil || sc.RenderWindow() != to.RenderWindow() {
		for _, w := range took {
			if wl, ok := w.(WindowLeaver); ok {
				wl.LeaveWindow()
			}
		}
	}
	return took
}

// Body holds the primary content of a [Scene].
// It is the main container for app content.
type Body struct { //core:no-new
	Frame

	// Title is the title of the body, which is also
	// used for the window title where relevant.
	Title string `set:"-"`
}

// NewBody creates a new [Body] that will serve as the content of a [Scene]
// (e.g., a Window, Dialog, etc). [Body] forms the central region
// of a [Scene], and has [styles.OverflowAuto] scrollbars by default.
// It will create its own parent [Scene] at this point, and has wrapper
// functions to transparently manage everything that the [Scene]
// typically manages during configuration, so you can usually avoid
// having to access the [Scene] directly. If a name is given, it will
// be used for the name of the window, and a title widget will be created
// with that text if [Stage.DisplayTitle] is true. Also, if the name of
// [TheApp] is unset, it sets it to the given name.
func NewBody(name ...string) *Body {
	bd := tree.New[Body]()
	nm := "body"
	if len(name) > 0 {
		nm = name[0]
	}
	if TheApp.Name() == "" {
		if len(name) == 0 {
			nm = "Cogent Core" // first one is called Cogent Core by default
		}
		TheApp.SetName(nm)
	}
	if AppearanceSettings.Zoom == 0 {
		// we load the settings in NewBody so that people can
		// add their own settings to AllSettings first
		errors.Log(LoadAllSettings())
		restoreWorkingDir()
	}
	bd.SetName(nm)
	bd.Title = nm
	bd.Scene = newBodyScene(bd)
	return bd
}

func (bd *Body) Init() {
	bd.Frame.Init()
	bd.Styler(func(s *styles.Style) {
		s.Overflow.Set(styles.OverflowAuto)
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
	})
}

// SetTitle sets the title in the [Body], [Scene], [Stage], [renderWindow],
// and title widget. This is the one place to change the title for everything.
func (bd *Body) SetTitle(title string) *Body {
	bd.Name = title
	bd.Title = title
	bd.Scene.Name = title
	if bd.Scene.Stage != nil {
		bd.Scene.Stage.Title = title
		win := bd.Scene.RenderWindow()
		if win != nil {
			win.setNameTitle(title)
		}
	}
	// title widget is contained within the top bar
	if tb, ok := bd.Scene.ChildByName("top-bar").(Widget); ok {
		tb.AsWidget().Update()
	}
	return bd
}

// SetData sets the [Body]'s [Scene.Data].
func (bd *Body) SetData(data any) *Body {
	bd.Scene.SetData(data)
	return bd
}

// SizeClasses are the different size classes that a window can have.
type SizeClasses int32 //enums:enum -trim-prefix Size

const (
	// SizeCompact is the size class for windows with a width less than
	// 600dp, which typically happens on phones.
	SizeCompact SizeClasses = iota

	// SizeMedium is the size class for windows with a width between 600dp
	// and 840dp inclusive, which typically happens on tablets.
	SizeMedium

	// SizeExpanded is the size class for windows with a width greater than
	// 840dp, which typically happens on desktop and laptop computers.
	SizeExpanded
)

// SceneSize returns the effective size of the scene in which the widget is contained
// in terms of dp (density-independent pixels).
func (wb *WidgetBase) SceneSize() math32.Vector2 {
	sc := wb.Scene
	dots := sc.SceneGeom.Size
	// While the scene is sized to its content, the size of the window that it
	// is shown in is used, if it has one. A scene of a new window does not
	// have one yet, so the size it is expected to have is used instead, once
	// that is known (see [Stage.runWindow]). It is
	// never the current window, which a new window is not shown in, and which
	// changes as other windows are opened and closed.
	if sc.hasFlag(sceneContentSizing) {
		if rw := sc.RenderWindow(); rw != nil {
			dots = rw.SystemWindow.RenderGeom().Size
		} else if sc.sizingSize != (image.Point{}) {
			dots = sc.sizingSize
		}
	}
	return sc.dotsToDp(dots)
}

// dotsToDp converts the given size in dots to dp (density-independent pixels).
func (sc *Scene) dotsToDp(dots image.Point) math32.Vector2 {
	dpd := sc.Styles.UnitContext.Dp(1)           // dots per dp
	return math32.FromPoint(dots).DivScalar(dpd) // dots / (dots / dp) = dots * (dp / dots) = dp
}

// SizeClass returns the size class of the scene in which the widget is contained
// based on [WidgetBase.SceneSize].
func (wb *WidgetBase) SizeClass() SizeClasses {
	return sizeClassOf(wb.SceneSize().X)
}

// sizeClassOf returns the size class for the given width in dp.
func sizeClassOf(dp float32) SizeClasses {
	switch {
	case dp < 600:
		return SizeCompact
	case dp > 840:
		return SizeExpanded
	default:
		return SizeMedium
	}
}

// SaveSnapshot saves a snapshot of the scene, as it is currently
// rendered, in the given format: "png", "svg", or "pdf", to a file in
// the app data directory ([App.AppDataDir]) named after the scene and
// the current time. It returns the file name.
func (sc *Scene) SaveSnapshot(format string) (string, error) {
	scnm := strings.ReplaceAll(strings.ReplaceAll(strcase.ToKebab(sc.Name), "/", "-"), "•", "-")
	dstr := time.Now().Format(time.DateOnly + "-" + "15-04-05")
	fnm := filepath.Join(TheApp.AppDataDir(), "screenshot-"+scnm+"-"+dstr+"."+format)
	if format == "png" {
		img := sc.snapshotImage()
		if img == nil {
			return "", errors.New("Save snapshot: no render image")
		}
		return fnm, imagex.Save(img, fnm)
	}
	// the svg and pdf renderers render the scene again, from the start
	sc.RenderWidget()
	rend := sc.Painter.RenderDone()
	var src []byte
	switch format {
	case "svg":
		src = paint.NewSVGRenderer(sc.Painter.Size).Render(rend).Source()
	case "pdf":
		src = paint.NewPDFRenderer(sc.Painter.Size, &sc.Painter.Context().Style.UnitContext).Render(rend).Source()
	default:
		return "", fmt.Errorf("Save snapshot: unknown format %q", format)
	}
	err := os.WriteFile(fnm, src, 0666)
	sc.SetScene(sc)
	sc.Update()
	return fnm, err
}

// snapshotMenu adds the buttons for saving a snapshot of the scene
// in each format to the given menu, which open the saved file
// (downloading it on web).
func (sc *Scene) snapshotMenu(m *Scene) {
	for _, format := range []string{"PNG", "PDF", "SVG"} {
		NewButton(m).SetText(format).SetTooltip("Save a snapshot of the window as " + format + " and open it").
			OnClick(func(e events.Event) {
				fnm, err := sc.SaveSnapshot(strings.ToLower(format))
				if err != nil {
					ErrorSnackbar(sc, err, "Error saving snapshot")
					return
				}
				MessageSnackbar(sc, "Saved snapshot to: "+fnm)
				if af, err := filepath.Abs(fnm); err == nil {
					TheApp.OpenURL(fsx.FileURL(af))
				}
			})
	}
}

// snapshotImage returns the image of the scene as it is rendered, or nil if
// there is none.
func (sc *Scene) snapshotImage() image.Image {
	if img := sc.Renderer.Image(); img != nil {
		return img
	}
	// On the web, the scene is drawn directly in the page.
	img := grabRenderFrom(sc)
	sc.Update()
	if img == nil { // not a nil pointer in the interface
		return nil
	}
	return img
}
