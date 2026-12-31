// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"cmp"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/profile"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/cam/hct"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/paint/render"
	_ "cogentcore.org/core/paint/renderers" // installs default renderer
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/tree"
	"golang.org/x/image/draw"
)

// AsyncLock must be called before making any updates in a separate goroutine
// outside of the main configuration, rendering, and event handling structure.
// It must have a matching [WidgetBase.AsyncUnlock] after it.
//
// If the widget has been deleted, or if the [Scene] has been shown but the render
// context is not available, then this will block forever. Enable
// [DebugSettingsData.UpdateTrace] in [DebugSettings] to see when that happens.
// If the scene has not been shown yet, it waits until the scene is shown.
func (wb *WidgetBase) AsyncLock() {
	sc := wb.Scene
	// A scene that has not been shown can be in the process of being run,
	// in another goroutine without the lock, so its stage is only read
	// once it has been shown (except for an offscreen scene, which is
	// never shown).
	if !sc.hasShown.Load() && sc.offscreen == nil {
		if DebugSettings.UpdateTrace {
			fmt.Println("AsyncLock: waiting for scene to be shown:", wb)
		}
		<-sc.shown
	}
	rc := sc.renderContext()
	if rc == nil {
		// If the scene has been shown but there is no render context,
		// we are probably being deleted, so we just block forever.
		if DebugSettings.UpdateTrace {
			fmt.Println("AsyncLock: scene shown but no render context; blocking forever:", wb)
		}
		select {}
	}
	rc.Lock()
	if wb.This == nil {
		rc.Unlock()
		if DebugSettings.UpdateTrace {
			fmt.Println("AsyncLock: widget deleted; blocking forever:", wb)
		}
		select {}
	}
	wb.Scene.asyncLocked = rc
	rc.asyncScene.Store(wb.Scene)
	wb.Scene.setFlag(true, sceneUpdating)
}

// AsyncLockIfShown is like [WidgetBase.AsyncLock], but it never waits for
// the scene to be shown or blocks forever: if the widget has been deleted,
// or its [Scene] has no render context because it has not been shown yet
// or is no longer shown (as while it is being closed), it returns false
// without locking. Otherwise it locks and returns true, and it must have
// a matching [WidgetBase.AsyncUnlock] after it. It is for updates from a
// separate goroutine that only matter for a widget that is shown, such
// as updates that just render it again, so that a goroutine that updates
// several widgets is not stuck on one of them.
func (wb *WidgetBase) AsyncLockIfShown() bool {
	// This is only read under the lock, as the widget can be destroyed
	// (setting This to nil) under the lock at any time.
	// A scene that has not been shown can be in the process of being run,
	// in another goroutine without the lock of its render context.
	if wb.Scene == nil || !wb.Scene.hasShown.Load() {
		return false
	}
	rc := wb.Scene.renderContext()
	if rc == nil {
		return false
	}
	rc.Lock()
	// The scene can have been closed while we waited for the lock.
	if wb.This == nil || wb.Scene.renderContext() != rc {
		rc.Unlock()
		return false
	}
	wb.Scene.asyncLocked = rc
	rc.asyncScene.Store(wb.Scene)
	wb.Scene.setFlag(true, sceneUpdating)
	return true
}

// AsyncUnlock must be called after making any updates in a separate goroutine
// outside of the main configuration, rendering, and event handling structure.
// It must have a matching [WidgetBase.AsyncLock] before it.
func (wb *WidgetBase) AsyncUnlock() {
	sc := wb.Scene
	if sc == nil {
		return
	}
	rc := sc.asyncLocked // the one that was locked
	sc.asyncLocked = nil
	if rc == nil {
		rc = sc.renderContext()
	}
	if rc == nil {
		return
	}
	sc.setFlag(false, sceneUpdating)
	rc.asyncScene.CompareAndSwap(sc, nil)
	rc.Unlock()
}

// windowFunc is a function that is run in the event loop of a window,
// sent to it as the data of an [events.Custom] event by
// [WidgetBase.runInWindow].
type windowFunc func()

// runInWindow runs the given function, which updates the widget (or other
// widgets in its window), from the event handling of the given other widget.
// The event loop of each window only holds the lock of its own render
// context, so if the widgets are in different windows (on multi-window
// platforms), the function is sent to the event loop of the window of the
// widget, to run there later; otherwise it is run directly. This does not
// wait on the other window, so that two windows that update each other
// cannot deadlock. The function is not run if the widget is no longer shown,
// or has been deleted by the time that it would run in the other window.
func (wb *WidgetBase) runInWindow(from *WidgetBase, f func()) {
	// A widget that has been deleted is not updated.
	if wb.This == nil {
		return
	}
	// A widget that is not in a window, such as the argument value of a
	// solo [FuncButton] (see [CallFunc]), is updated directly, from the
	// event loop of the other widget, as nothing renders it.
	if wb.Scene == nil {
		f()
		return
	}
	rw := wb.Scene.RenderWindow()
	if rw == nil {
		return
	}
	if from.Scene != nil && rw == from.Scene.RenderWindow() {
		f()
		return
	}
	rw.SystemWindow.Events().Custom(windowFunc(func() {
		if wb.This != nil {
			f()
		}
	}))
}

// runInEachWindow runs the given function, which updates the render context
// of a window, in the event loop of each window, where it has the lock of
// the render context. It is sent to each window as a custom event, so it
// never waits on the lock of any window: the caller typically holds the lock
// of its own window, and waiting on another window while holding it could
// deadlock with that window waiting on this one.
func runInEachWindow(f func(w *renderWindow, rc *renderContext)) {
	for _, w := range AllRenderWindows.Windows() {
		w.SystemWindow.Events().Custom(windowFunc(func() {
			f(w, w.renderContext())
		}))
	}
}

// runInCurrentWindow runs the given function in the event loop of the
// current window, where it has the lock of its render context, as for
// updates from callbacks that do not have a window or a lock, such as
// those of the browser on the web. It is sent as a custom event, so it
// does not wait for the function to run. Nothing is done if there is no
// current window.
func runInCurrentWindow(f func()) {
	w := getCurrentRenderWindow()
	if w == nil {
		return
	}
	w.SystemWindow.Events().Custom(windowFunc(f))
}

// NeedsRender specifies that the widget needs to be rendered.
func (wb *WidgetBase) NeedsRender() {
	if DebugSettings.UpdateTrace {
		fmt.Println("\tDebugSettings.UpdateTrace: NeedsRender:", wb)
	}
	wb.setFlag(true, widgetNeedsRender)
	wb.setParentsChildNeedsRender()
	if wb.Scene != nil {
		wb.Scene.setFlag(true, sceneNeedsRender)
	}
}

// setParentsChildNeedsRender marks all of the parents of the widget as
// having a widget inside of them that needs to be rendered.
func (wb *WidgetBase) setParentsChildNeedsRender() {
	for pwb := wb.parentWidget(); pwb != nil; pwb = pwb.parentWidget() {
		pwb.setFlag(true, widgetChildNeedsRender)
	}
}

// NeedsLayout specifies that the widget's scene needs to do a layout.
// This needs to be called after any changes that affect the structure
// and/or size of elements.
func (wb *WidgetBase) NeedsLayout() {
	if DebugSettings.UpdateTrace {
		fmt.Println("\tDebugSettings.UpdateTrace: NeedsLayout:", wb)
	}
	if wb.Scene != nil {
		wb.Scene.setFlag(true, sceneNeedsLayout)
	}
}

// NeedsRebuild returns whether the [renderContext] indicates
// a full rebuild is needed. This is typically used to detect
// when the settings have been changed, such as when the color
// scheme or zoom is changed.
func (wb *WidgetBase) NeedsRebuild() bool {
	if wb.This == nil || wb.Scene == nil || wb.Scene.Stage == nil {
		return false
	}
	rc := wb.Scene.renderContext()
	if rc == nil {
		return false
	}
	return rc.rebuild
}

// LayoutScene does a layout of the scene: Size, Position
func (sc *Scene) LayoutScene() {
	if DebugSettings.LayoutTrace {
		fmt.Println("\n############################\nLayoutScene SizeUp start:", sc)
	}
	sc.spaceChanged = false
	sc.layoutFrame(math32.FromPoint(sc.SceneGeom.Size))
	for range 3 { // with the padding and margins of the final sizes
		if !sc.spaceChanged || sc.hasFlag(sceneContentSizing) {
			break
		}
		sc.spaceChanged = false
		sc.layoutFrame(math32.FromPoint(sc.SceneGeom.Size))
	}
	sc.ApplyScenePos()
}

// layoutFrame does the frame layout core functionality
func (fr *Frame) layoutFrame(size math32.Vector2) {
	fr.SizeUp()
	sz := &fr.Geom.Size
	sz.Alloc.Total = size
	sz.SetContentFromTotal(&sz.Alloc)
	if DebugSettings.LayoutTrace {
		fmt.Println("\n############################\nSizeDown start:", fr)
	}
	// The layout takes up to maxIter iterations while it needs to redo.
	// After those, it continues (up to maxSettle in all) only while the
	// sizes of the widgets are still changing, as when the heights of
	// nested blocks of text follow widths that changed in the previous
	// iteration, which otherwise leaves them (and their parents) higher
	// than their final content. The redo of some widgets is always true,
	// so it is not enough to know that they have settled. Sizes that
	// alternate (as a scrollbar that is added and removed) stop it too.
	const maxIter, maxSettle = layoutIters, 6
	var sizes, prev, prev2 float64
	for iter := range maxSettle {
		redo := fr.SizeDown(iter)
		if !redo {
			break
		}
		if iter >= maxIter-2 {
			prev2, prev = prev, sizes
			sizes = fr.sizesSum()
			if iter >= maxIter-1 && (sizes == prev || sizes == prev2) {
				break
			}
		}
		if DebugSettings.LayoutTrace {
			fmt.Println("\n############################\nSizeDown redo:", fr, "iter:", iter+1)
		}
	}
	if DebugSettings.LayoutTrace {
		fmt.Println("\n############################\nSizeFinal start:", fr)
	}
	fr.SizeFinal()
	if DebugSettings.LayoutTrace {
		fmt.Println("\n############################\nPosition start:", fr)
	}
	fr.Position()
	if DebugSettings.LayoutTrace {
		fmt.Println("\n############################\nScenePos start:", fr)
	}
}

// layoutIters is the number of SizeDown iterations that a layout takes
// while it needs to redo, after which it only continues while the sizes of
// the widgets are still changing (see [Frame.layoutFrame]).
const layoutIters = 3

// sizesSum returns the sum of the actual sizes of the frame and the
// widgets in it, which changes when any of them changes (practically),
// for knowing whether the layout has settled.
func (fr *Frame) sizesSum() float64 {
	sum := float64(0)
	for _, cwb := range fr.AllWidgets() {
		sz := cwb.Geom.Size.Actual.Total
		sum += float64(sz.X)*1.0001 + float64(sz.Y)
	}
	return sum
}

// LayoutFrame does a layout on the given Frame using given size.
func (fr *Frame) LayoutFrame(size math32.Vector2) {
	fr.layoutFrame(size)
	fr.ApplyScenePos()
}

// LayoutRenderScene does a layout and render of the tree:
// GetSize, DoLayout, Render.  Needed after Config.
func (sc *Scene) LayoutRenderScene() {
	sc.LayoutScene()
	sc.renderWhole()
}

func (sc *Scene) Render() {
	if TheApp.Platform() == system.Web {
		sc.Painter.Fill.Color = colors.Uniform(colors.Transparent)
		sc.Painter.Clear()
	}
	sc.RenderStandardBox()
}

// renderGrouper is implemented by widgets that are rendered as a whole when
// any widget in them needs to be rendered, if RenderGroup returns true,
// instead of only that widget: those that leave a region of the scene
// transparent for another source that is drawn under their partly
// transparent content (as a video under its controls, see the video
// package), which would otherwise be drawn over its previous rendering.
type renderGrouper interface {
	RenderGroup() bool
}

// doNeedsRender calls Render on tree from me for nodes
// with NeedsRender flags set. It only goes into the widgets
// that have such nodes inside of them.
func (wb *WidgetBase) doNeedsRender() {
	if wb.This == nil {
		return
	}
	var again map[*WidgetBase]bool // (see below)
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb.hasFlag(widgetNeedsRender) {
			cwb.setFlag(false, widgetChildNeedsRender)
			if a := cwb.seeThroughRoot(); a != nil {
				// it would paint over its last render, so the widget that
				// it is in with an opaque background is rendered again, with
				// what is under it (once, for all of the widgets in it)
				if !again[a] {
					if again == nil {
						again = map[*WidgetBase]bool{}
					}
					again[a] = true
					a.This.(Widget).RenderWidget()
					for p := a.parentWidget(); p != nil; p = p.parentWidget() {
						p.renderRaised()
					}
				}
				return tree.Break
			}
			cw.RenderWidget()
			// the widgets in it that are raised to the widgets that it is in,
			// which are not rendered now, are rendered over it
			for p := cwb.parentWidget(); p != nil; p = p.parentWidget() {
				p.renderRaised()
			}
			return tree.Break // don't go any deeper
		}
		if !cwb.hasFlag(widgetChildNeedsRender) {
			return tree.Break // nothing inside needs to be rendered
		}
		if rg, ok := cw.(renderGrouper); ok && rg.RenderGroup() {
			// it is rendered as a whole (see renderGrouper)
			for _, dwb := range cwb.AllWidgets() {
				dwb.setFlag(false, widgetChildNeedsRender)
			}
			// not when it is covered by widgets rendered over it in the
			// image of the scene, which it would paint over (as a playing
			// video under an absolute dialog of a page), but it is when they
			// are in the layer of the scene (as a fixed dialog), which is
			// composed over it (see [WidgetBase.isCovered] and [sceneLayer])
			covered, over := cwb.coverage(false)
			if covered {
				return tree.Break
			}
			cw.RenderWidget()
			// (with the widgets raised over it, as below)
			for p := cwb.parentWidget(); p != nil; p = p.parentWidget() {
				p.renderRaised()
			}
			// and the widgets that are over a part of it, which it painted
			// over (as the controls of a player of a page over its playing
			// video, which flickered as they were rendered again)
			for _, ow := range over {
				ow.RenderWidget()
			}
			return tree.Break
		}
		cwb.setFlag(false, widgetChildNeedsRender)
		if ly := AsFrame(cw); ly != nil {
			for d := math32.X; d <= math32.Y; d++ {
				if ly.HasScroll[d] && ly.Scrolls[d] != nil {
					ly.Scrolls[d].doNeedsRender()
				}
			}
		}
		return tree.Continue
	})
}

////////  Scene

var sceneShowIters = 2

// doUpdate checks scene Needs flags to do whatever updating is required.
// returns false if already updating.
// This is the main update call made by the RenderWindow at FPS frequency.
func (sc *Scene) doUpdate() bool {
	if sc.hasFlag(sceneUpdating) {
		return false
	}
	sc.setFlag(true, sceneUpdating) // prevent rendering
	defer func() { sc.setFlag(false, sceneUpdating) }()

	sc.runAnimations()
	rc := sc.renderContext()

	if sc.showIter < sceneShowIters {
		sc.setFlag(true, sceneNeedsLayout)
		sc.showIter++
	}

	// When the size class of the scene has changed since its widgets were
	// last all updated, they are updated again, so that the makers of those
	// that depend on it make their children for it, and then styled again.
	restyle := false
	if !rc.rebuild && sc.sizeClassChanged() {
		sc.updateScene()
		sc.setFlag(true, sceneUpdating) // (updateScene clears it)
		restyle = true
	}

	switch {
	case rc.rebuild:
		// pr := profile.Start("rebuild")
		sc.doRebuild()
		sc.setFlag(false, sceneNeedsLayout, sceneNeedsRender)
		sc.setFlag(true, sceneImageUpdated)
		// pr.End()
	case restyle || rc.restyle || sc.lastRender.needsRestyle(rc):
		// pr := profile.Start("restyle")
		sc.applyStyleScene()
		sc.LayoutRenderScene()
		sc.setFlag(false, sceneNeedsLayout, sceneNeedsRender)
		sc.setFlag(true, sceneImageUpdated)
		sc.lastRender.saveRender(rc)
		// pr.End()
	case sc.hasFlag(sceneNeedsLayout):
		// pr := profile.Start("layout")
		sc.LayoutRenderScene()
		sc.setFlag(false, sceneNeedsLayout, sceneNeedsRender)
		sc.setFlag(true, sceneImageUpdated)
		// pr.End()
	case sc.hasFlag(sceneNeedsRender):
		// pr := profile.Start("render")
		sc.doNeedsRender()
		sc.setFlag(false, sceneNeedsRender)
		sc.setFlag(true, sceneImageUpdated)
		// pr.End()
	default:
		return false
	}

	sc.Events.releaseDeleted()
	sc.deferredAgain = 0               // (rendered)
	if sc.showIter == sceneShowIters { // end of first pass
		sc.showIter++ // just go 1 past the iters cutoff
	}
	return true
}

// updateScene calls UpdateTree on the Scene, which calls
// UpdateWidget on all widgets in the Scene.  This will set
// NeedsLayout to drive subsequent layout and render.
// This is a top-level call, typically only done when the window
// is first drawn or resized, or during rebuild,
// once the full sizing information is available.
func (sc *Scene) updateScene() {
	sc.setFlag(true, sceneUpdating) // prevent rendering
	defer func() { sc.setFlag(false, sceneUpdating) }()

	sc.UpdateTree()
	sc.updatedSizeClass = sc.SizeClass()
	sc.sizeClassUpdated = true
}

// sizeClassChanged returns whether the size class of the scene is not the
// one with which its widgets were last all updated, so that the makers of
// those that depend on it need to make their children again (#1037).
func (sc *Scene) sizeClassChanged() bool {
	return sc.sizeClassUpdated && sc.SizeClass() != sc.updatedSizeClass
}

// applyStyleScene calls ApplyStyle on all widgets in the Scene,
// This is needed whenever the window geometry, DPI,
// etc is updated, which affects styling.
func (sc *Scene) applyStyleScene() {
	sc.setFlag(true, sceneUpdating) // prevent rendering
	defer func() { sc.setFlag(false, sceneUpdating) }()

	sc.StyleTree()
	if sc.Painter.Paint != nil {
		sc.Painter.UnitContext = sc.Styles.UnitContext
	}
	sc.setFlag(true, sceneNeedsLayout)
}

// doRebuild does the full re-render and RenderContext Rebuild flag
// should be used by Widgets to rebuild things that are otherwise
// cached (e.g., Icon, TextCursor).
func (sc *Scene) doRebuild() {
	sc.Stage.Sprites.reset()
	sc.updateScene()
	sc.applyStyleScene()
	sc.LayoutRenderScene()
}

// contentSize computes the size of the scene based on current content.
// initSz is the initial size, e.g., size of screen.
// Used for auto-sizing windows when created, and in [Scene.ResizeToContent].
func (sc *Scene) contentSize(_ image.Point) image.Point {
	sc.setFlag(true, sceneUpdating) // prevent rendering
	defer func() { sc.setFlag(false, sceneUpdating) }()

	sc.setFlag(true, sceneContentSizing)
	sc.updateScene()
	sc.applyStyleScene()
	sc.LayoutScene()
	sz := &sc.Geom.Size
	psz := sz.Actual.Total
	sc.setFlag(false, sceneContentSizing)
	sc.showIter = 0
	return psz.ToPointFloor()
}

//////// Widget local rendering

// StartRender starts the rendering process in the Painter, if the
// widget is visible, otherwise it returns false.
// It pushes our context and bounds onto the render stack.
// This must be called as the first step in [Widget.RenderWidget] implementations.
func (wb *WidgetBase) StartRender() bool {
	if wb == nil || wb.This == nil {
		return false
	}
	wb.setFlag(false, widgetNeedsRender) // done!
	if !wb.IsVisible() && !wb.rendersOverflow() {
		return false
	}
	if wb.Styles.Opacity <= 0 { // fully transparent (as for visibility: hidden in CSS): nothing to render
		return false
	}
	wb.Styles.ComputeActualBackground(wb.parentActualBackground())
	if wb.Scene == nil {
		return false
	}
	if l := &wb.Scene.layer; l.mode != layerOff && !l.layerStart(wb.Scene, wb) {
		return false
	}
	pc := &wb.Scene.Painter
	if pc.State == nil {
		return false
	}
	var sty *styles.Paint
	if rot := wb.Styles.Rotate; rot != 0 { // around its center
		sty = styles.NewPaint()
		sty.UnitContext = pc.Context().Style.UnitContext
		pos, size := wb.Geom.Pos.Total, wb.Geom.Size.Actual.Total
		sty.Transform = math32.Rotate2DAround(math32.DegToRad(rot), pos.Add(size.MulScalar(0.5)))
	}
	if wb.noClip() || sty != nil { // its children can be outside of it
		pc.PushContext(sty, render.NewBoundsRect(wb.childClipBBox(false), sides.Floats{}))
	} else {
		if wb.Styles.BoxShadowOutside && wb.Styles.HasBoxShadow() { // the shadows are around the box
			m := wb.Styles.BoxShadowMargin()
			bb := wb.Geom.TotalBBox
			bb.Min = bb.Min.Sub(image.Pt(int(math32.Ceil(m.Left)), int(math32.Ceil(m.Top))))
			bb.Max = bb.Max.Add(image.Pt(int(math32.Ceil(m.Right)), int(math32.Ceil(m.Bottom))))
			pc.PushContext(nil, render.NewBoundsRect(bb, sides.Floats{}))
		} else {
			bb := wb.Geom.TotalBBox
			if tx, ok := wb.This.(*Text); ok {
				bb = tx.inkBBox()
			}
			pc.PushContext(nil, render.NewBoundsRect(bb, wb.Styles.Border.Radius.Dots()))
		}
	}
	pc.Defaults() // start with default style values
	if DebugSettings.RenderTrace {
		fmt.Printf("Render: %v at %v\n", wb.Path(), wb.Geom.TotalBBox)
	}
	return true
}

// EndRender is the last step in [Widget.RenderWidget] implementations after
// rendering children. It pops our state off of the render stack.
func (wb *WidgetBase) EndRender() {
	if wb == nil || wb.This == nil {
		return
	}
	pc := &wb.Scene.Painter

	isSelw := wb.Scene.selectedWidget == wb.This
	if wb.Scene.renderBBoxes || isSelw {
		pos := math32.FromPoint(wb.Geom.TotalBBox.Min)
		sz := math32.FromPoint(wb.Geom.TotalBBox.Size())
		// node: we won't necc. get a push prior to next update, so saving these.
		pcsw := pc.Stroke.Width
		pcsc := pc.Stroke.Color
		pcfc := pc.Fill.Color
		pcop := pc.Fill.Opacity
		pc.Stroke.Width.Dot(1)
		pc.Stroke.Color = colors.Uniform(hct.New(wb.Scene.renderBBoxHue, 100, 50))
		pc.Fill.Color = nil
		if isSelw {
			fc := pc.Stroke.Color
			pc.Fill.Color = fc
			pc.Fill.Opacity = 0.2
		}
		pc.Rectangle(pos.X, pos.Y, sz.X, sz.Y)
		pc.Draw()
		// restore
		pc.Fill.Opacity = pcop
		pc.Fill.Color = pcfc
		pc.Stroke.Width = pcsw
		pc.Stroke.Color = pcsc

		wb.Scene.renderBBoxHue += 10
		if wb.Scene.renderBBoxHue > 360 {
			rmdr := (int(wb.Scene.renderBBoxHue-360) + 1) % 9
			wb.Scene.renderBBoxHue = float32(rmdr)
		}
	}

	pc.PopContext()
}

// Render is the method that widgets should implement to define their
// custom rendering steps. It should not typically be called outside of
// [Widget.RenderWidget], which also does other steps applicable
// for all widgets. The base [WidgetBase.Render] implementation
// renders the standard box model.
func (wb *WidgetBase) Render() {
	wb.RenderStandardBox()
}

// RenderWidget renders the widget and any parts and children that it has.
// It does not render if the widget is invisible. It calls Widget.Render]
// for widget-specific rendering.
func (wb *WidgetBase) RenderWidget() {
	if wb.StartRender() {
		wb.This.(Widget).Render()
		wb.renderChildren()
		wb.renderParts()
		wb.EndRender()
		wb.renderOutOfFlowChildren()
	}
}

// rendersOverflow returns whether the widget is rendered although it has no
// size, for its children: if it does not clip them (see
// [styles.Style.NoClip]), they can be outside of it, as in CSS, where a
// box with overflow visible shows its overflowing content (as the fixed
// consent banner of nytimes.com, in a fixed div that has no size, which
// was not shown and took the clicks of the page).
func (wb *WidgetBase) rendersOverflow() bool {
	sz := wb.Geom.Size.Actual.Total
	return (sz.X <= 0 || sz.Y <= 0) && wb.noClip() && wb.HasChildren() && wb.IsDisplayable()
}

// renderOutOfFlowChildren renders the children of the widget that are out
// of the flow of its layout (absolute and fixed positions), after the
// widget, outside of its clipping, as they can be outside of it.
func (wb *WidgetBase) renderOutOfFlowChildren() {
	for _, cw := range wb.renderOrder() {
		if cw.AsWidget().outOfFlow() && cw.AsWidget().Styles.ZIndex >= 0 {
			if root := cw.AsWidget().raisedTo(); root != nil {
				root.raised = append(root.raised, cw)
				continue
			}
			cw.RenderWidget()
		}
	}
	wb.renderRaised()
}

// raisedTo returns the widget that the widget is rendered after the
// content of (see [WidgetBase.raised]): its positioned ancestor for an
// absolute or fixed widget of no z-index (see
// [WidgetBase.positionedAncestor]), or the stacking context that the
// widget is rendered in if it has a positive z-index (see
// [styles.Style.ZIndex]) and that is not its parent, or nil: the nearest
// widget that it is in that has a z-index (as in CSS, where a z-index of auto,
// the default, makes no stacking context), or the top widget. As in CSS,
// it is then rendered over the widgets after the ones that it is in (as
// the dropdown menus in the header of Wikipedia, over the page).
func (wb *WidgetBase) raisedTo() *WidgetBase {
	if wb.Styles.ZIndex == 0 && wb.outOfFlow() {
		return wb.positionedAncestor()
	}
	if wb.Styles.ZIndex <= 0 {
		return nil
	}
	parent := wb.parentWidget()
	if parent == nil {
		return nil
	}
	root := parent
	for p := parent; p != nil; p = p.parentWidget() {
		root = p
		if p.Styles.ZIndex != 0 {
			break
		}
	}
	if root == parent {
		return nil
	}
	return root
}

// positionedAncestor returns the nearest widget that the widget is in that
// is positioned (not [styles.PositionInParent]), if that is not its parent,
// or nil. An absolute or fixed widget of no z-index is rendered after the
// content of that one, as in CSS, where it is painted after the widgets in
// the flow (as the absolute images of edition.cnn.com, in a picture before
// the ::after of their box, which painted over them).
func (wb *WidgetBase) positionedAncestor() *WidgetBase {
	parent := wb.parentWidget()
	if parent == nil || parent.Styles.Position != styles.PositionInParent {
		return nil
	}
	for p := parent.parentWidget(); p != nil; p = p.parentWidget() {
		if p.Styles.Position != styles.PositionInParent || p.Styles.ZIndex != 0 {
			return p
		}
	}
	return nil
}

// renderRaised renders the widgets that are raised to this one as their
// stacking context (see [WidgetBase.raisedTo]), in the order of their
// z-index, after its other content.
func (wb *WidgetBase) renderRaised() {
	if len(wb.raised) == 0 {
		return
	}
	raised := wb.raised
	wb.raised = nil
	slices.SortStableFunc(raised, func(a, b Widget) int {
		return cmp.Compare(a.AsWidget().Styles.ZIndex, b.AsWidget().Styles.ZIndex)
	})
	for _, cw := range raised {
		cw.RenderWidget()
	}
}

func (wb *WidgetBase) renderParts() {
	if wb.Parts != nil {
		wb.Parts.RenderWidget()
	}
}

// renderChildren renders all of the widget's children.
func (wb *WidgetBase) renderChildren() {
	if order := wb.renderOrder(); order != nil { // positioned children
		for _, cw := range order {
			// out of flow ones are rendered after (see RenderWidget), except
			// those with a negative z-index, which are under the others (as
			// the offset shadows of github.com, under their content)
			if cwb := cw.AsWidget(); !cwb.outOfFlow() || cwb.Styles.ZIndex < 0 {
				if root := cw.AsWidget().raisedTo(); root != nil {
					root.raised = append(root.raised, cw)
					continue
				}
				cw.RenderWidget()
			}
		}
		return
	}
	wb.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		cw.RenderWidget()
		return tree.Continue
	})
}

////////  Defer

// Defer adds a function to [WidgetBase.Deferred] that will be called after the next
// [Scene] update/render, including on the initial Scene render. After the function
// is called, it is removed and not called again. In the function, sending events
// etc will work as expected.
func (wb *WidgetBase) Defer(fun func()) {
	wb.Deferred = append(wb.Deferred, fun)
	sc := wb.Scene
	if sc == nil {
		return
	}
	if sc.runningDeferred && sc.deferredAgain >= maxDeferredAgain {
		sc.flags.SetFlag(true, sceneHasDeferred) // without waking the window
		return
	}
	sc.setFlag(true, sceneHasDeferred)
}

// maxDeferredAgain is the number of times in a row, without a render, that
// functions deferred by deferred functions wake the window to run them, as
// for one that waits for a layout. One that defers itself again until
// something happens, as until its widget or window is shown, would
// otherwise keep the window awake, going through all of its widgets at
// every paint event. After that, they run when something else wakes the
// window, as everything that they can wait for does.
const maxDeferredAgain = 10

// runDeferred runs deferred functions on all widgets in the scene.
// Functions deferred while they run, as by one of them, run after
// the next render (see [maxDeferredAgain]).
func (sc *Scene) runDeferred() {
	sc.runningDeferred = true
	defer func() {
		sc.runningDeferred = false
		if sc.hasFlag(sceneHasDeferred) {
			sc.deferredAgain++
		} else {
			sc.deferredAgain = 0
		}
	}()
	for _, cwb := range sc.AllWidgets() {
		fs := cwb.Deferred
		cwb.Deferred = nil
		for _, f := range fs {
			f()
		}
	}
}

// DeferShown adds a [WidgetBase.Defer] function to call [WidgetBase.Shown]
// and activate [WidgetBase.StartFocus]. For example, this is called in [Tabs]
// and [Pages] when a tab/page is newly shown, so that elements can perform
// [WidgetBase.OnShow] updating as needed.
func (wb *WidgetBase) DeferShown() {
	wb.Defer(func() {
		// Before its scene has been shown, its widgets are not sent the
		// show event, as the scene sends it to all of them once it is, and
		// they cannot be updated from other goroutines before then (see
		// [WidgetBase.AsyncLockIfShown]), as for the tab that is selected
		// in a window that is about to be shown.
		if wb.Scene == nil || !wb.Scene.hasShown.Load() {
			return
		}
		wb.Shown()
	})
}

// Shown sends [events.Show] to all widgets from this one down. Also see
// [WidgetBase.DeferShown].
func (wb *WidgetBase) Shown() {
	for _, cwb := range wb.AllWidgets() {
		cwb.Send(events.Show)
	}
	wb.Events().activateStartFocus()
}

////////  Standard Box Model rendering

// RenderBoxGeom renders a box with the given geometry.
func (wb *WidgetBase) RenderBoxGeom(pos math32.Vector2, sz math32.Vector2, bs styles.Border) {
	wb.Scene.Painter.Border(pos.X, pos.Y, sz.X, sz.Y, bs)
}

// RenderStandardBox renders the standard box model, using Actual size.
func (wb *WidgetBase) RenderStandardBox() {
	pos := wb.Geom.Pos.Total
	sz := wb.Geom.Size.Actual.Total
	// (no background, or a transparent one, as the controls of the video
	// players of npr.org, which painted the black of the player over their
	// video when they were rendered after it)
	if (wb.Styles.Background == nil || transparentBackground(wb.Styles.Background)) && wb.inTransparentOverlap() {
		// An absolute or fixed widget is painted over the widgets that it overlaps,
		// so without a background of its own it does not paint that of its
		// parent over them (its actual background is kept for its content),
		// and neither do the widgets in it without one (as the text over
		// the percentage bars of Wikipedia). The same holds for a widget
		// that overlaps the one before it by a negative margin (as the
		// comments of news.ycombinator.com over their headers).
		abg, fm := wb.Styles.ActualBackground, wb.Styles.FillMargin
		clear := colors.Uniform(colors.Transparent)
		wb.Styles.ActualBackground, wb.Styles.FillMargin = clear, false
		wb.Scene.Painter.StandardBox(&wb.Styles, pos, sz, clear)
		wb.Styles.ActualBackground, wb.Styles.FillMargin = abg, fm
		return
	}
	if wb.Styles.FillMargin && wb.inTransparentOutOfFlow() {
		// A widget with a background of its own in such an absolute or
		// fixed widget does not fill its margin with the background of its
		// parent either, which is not painted there (as the center line of
		// the bars of the election results of nytimes.com, in an absolute
		// marker over the bars, which painted the gray of the bars in its
		// wide margin).
		wb.Styles.FillMargin = false
		defer func() { wb.Styles.FillMargin = true }()
	}
	if wb.inRoundedCorners() {
		// A widget in the rounded corners of a parent that does not clip
		// (whose radius is not in the bounds of the painter, as for a
		// clipping one) does not fill its box with the background of the
		// parent as a square over its corners, nor its own box without a
		// background of its own (as the search box of the results of
		// google.com, of which only the top and bottom of the border were
		// shown, under the field in it with its background and radius).
		abg, fm := wb.Styles.ActualBackground, wb.Styles.FillMargin
		pabg := wb.parentActualBackground()
		wb.Styles.FillMargin = false
		if wb.Styles.Background == nil {
			clear := colors.Uniform(colors.Transparent)
			wb.Styles.ActualBackground, pabg = clear, clear
		}
		wb.Scene.Painter.StandardBox(&wb.Styles, pos, sz, pabg)
		wb.Styles.ActualBackground, wb.Styles.FillMargin = abg, fm
		return
	}
	if bg := wb.translucentOverlapBackground(); bg != nil {
		// A translucent background of a widget that is painted over the
		// widgets that it overlaps (as the dimming overlay of a modal
		// dialog, as the consent dialog of nytimes.com) is blended with
		// them, not with the background of its parent, which made it
		// opaque (the window was gray).
		abg, fm := wb.Styles.ActualBackground, wb.Styles.FillMargin
		wb.Styles.ActualBackground, wb.Styles.FillMargin = bg, false
		wb.Scene.Painter.StandardBox(&wb.Styles, pos, sz, colors.Uniform(colors.Transparent))
		wb.Styles.ActualBackground, wb.Styles.FillMargin = abg, fm
		return
	}
	wb.Scene.Painter.StandardBox(&wb.Styles, pos, sz, wb.parentActualBackground())
}

// seeThroughRoot returns, for a widget that does not paint an opaque
// background and is painted over the widgets that it overlaps (see
// [WidgetBase.inTransparentOverlap]), so that rendering it alone would paint
// over its last render (as the anti-aliased text of the items of the
// sidebar of MDN, of a transparent background, which grew bold as they were
// hovered), the nearest widget that it is in that paints an opaque
// background (or the top one), which is rendered again for it. It returns
// nil for other widgets, and for those in the layer of the scene, which is
// cleared as it is rendered again (see [sceneLayer]), and for those of no
// box, which paint nothing (as a scrollbar of no width).
func (wb *WidgetBase) seeThroughRoot() *WidgetBase {
	if wb.hasFlag(widgetInLayer) || wb.Geom.TotalBBox.Empty() || paintsOpaqueBackground(wb) || !wb.inTransparentOverlap() {
		return nil
	}
	for p := wb.parentWidget(); p != nil; p = p.parentWidget() {
		if paintsOpaqueBackground(p) || p.parentWidget() == nil {
			return p
		}
	}
	return nil
}

// SolidBackground returns the opaque color that is under all of what the
// widget paints (as its [styles.Style.ActualBackground]), or nil if it is
// not on a single one: as for a widget without a background that is over
// other widgets, one with rounded corners or an opacity, and one in the
// layer of its scene. This is for a widget whose content is drawn by the
// GPU, in place of the region of it in the image of the scene.
func (wb *WidgetBase) SolidBackground() image.Image {
	u, ok := wb.Styles.ActualBackground.(*image.Uniform)
	if !ok || wb.hasFlag(widgetInLayer) || wb.Styles.StateLayer > 0 {
		return nil
	}
	if _, _, _, a := u.RGBA(); a != 0xffff {
		return nil
	}
	for w := wb; w != nil; w = w.parentWidget() {
		if w.Styles.Opacity < 1 {
			return nil
		}
	}
	if wb.Styles.Border.Radius.Dots() != (sides.Floats{}) || wb.inRoundedCorners() {
		return nil
	}
	if !paintsOpaqueBackground(wb) && wb.inTransparentOverlap() {
		return nil
	}
	return u
}

// paintsOpaqueBackground returns whether the widget paints an opaque
// background over all of its box.
func paintsOpaqueBackground(wb *WidgetBase) bool {
	bg := wb.Styles.Background
	if bg == nil || wb.Styles.Opacity < 1 || wb.Styles.Border.Radius.Dots() != (sides.Floats{}) {
		return false
	}
	if u, ok := bg.(*image.Uniform); ok {
		_, _, _, a := u.RGBA()
		return a == 0xffff
	}
	if tb, ok := bg.(styles.TranslucentBackground); ok && tb.IsTranslucent() {
		return false
	}
	return true // (as an image, or a gradient)
}

// inRoundedCorners returns whether the widget is in the rounded corners of
// its parent, when the parent does not clip its children.
func (wb *WidgetBase) inRoundedCorners() bool {
	p := wb.parentWidget()
	if p == nil || !p.noClip() {
		return false
	}
	r := p.Styles.Border.Radius.Dots()
	radius := max(r.Top, r.Right, r.Bottom, r.Left)
	if radius <= 0 {
		return false
	}
	pb, b := p.Geom.TotalBBox, wb.Geom.TotalBBox
	return float32(b.Min.Y-pb.Min.Y) < radius || float32(b.Min.X-pb.Min.X) < radius ||
		float32(pb.Max.X-b.Max.X) < radius || float32(pb.Max.Y-b.Max.Y) < radius
}

// translucentOverlapBackground returns the background of the widget with
// its opacity, if it is translucent and the widget is painted over
// the widgets that it overlaps (see [WidgetBase.inTransparentOverlap]), or
// nil otherwise.
func (wb *WidgetBase) translucentOverlapBackground() image.Image {
	if tb, ok := wb.Styles.Background.(styles.TranslucentBackground); ok {
		if tb.IsTranslucent() && wb.Styles.StateLayer <= 0 && wb.Styles.Opacity >= 1 && wb.inTransparentOverlap() {
			return tb
		}
		return nil
	}
	u, ok := wb.Styles.Background.(*image.Uniform)
	if !ok || colors.IsNil(u.C) || wb.Styles.StateLayer > 0 {
		return nil
	}
	c := colors.AsRGBA(u.C)
	if c.A == 255 && wb.Styles.Opacity >= 1 {
		return nil
	}
	if !wb.inTransparentOverlap() {
		return nil
	}
	if wb.Styles.Opacity < 1 {
		return colors.Uniform(colors.ApplyOpacity(c, wb.Styles.Opacity))
	}
	return u
}

// inTransparentOverlap returns whether the widget is out of flow (see
// [WidgetBase.outOfFlow]), has a positive z-index, or overlaps the widget
// before it (see [WidgetBase.overlapsPrevious]) or an out of flow one under
// it (see [layout.State.Under]) or those beside its parent (see
// [WidgetBase.overflowsParent]), or is in one that does, with no backgrounds
// from it to the widget, so that it is painted over the widgets that it
// overlaps: with a z-index, these are out of flow ones (as the fixed canvas
// of kaioreilly.com, under the text of the page).
func (wb *WidgetBase) inTransparentOverlap() bool {
	for w := wb; w != nil; w = w.parentWidget() {
		if w.outOfFlow() || w.Styles.ZIndex > 0 || w.overlapsPrevious() || w.overflowsParent() {
			return true
		}
		if w != wb && w.Styles.Background != nil {
			// (what is under the gradient of an overlay, as of a caption over
			// a photo, is also seen through the widgets in it)
			if tb, ok := w.Styles.Background.(styles.TranslucentBackground); !ok || !tb.IsTranslucent() {
				return false
			}
		}
	}
	return false
}

// inTransparentOutOfFlow returns whether the widget is in an out of flow
// widget (see [WidgetBase.outOfFlow]) with no background between them
// (that one included), which paints nothing of its parent under it.
func (wb *WidgetBase) inTransparentOutOfFlow() bool {
	for w := wb.parentWidget(); w != nil; w = w.parentWidget() {
		if w.Styles.Background != nil && !transparentBackground(w.Styles.Background) {
			return false
		}
		if w.outOfFlow() {
			return true
		}
	}
	return false
}

// overflowsParent returns whether the widget is wider than its parent, which
// does not clip it, so that it can be over the widgets beside that (as an
// article of Wikipedia with a wide line, which painted the background of the
// page over the panel at its right).
func (wb *WidgetBase) overflowsParent() bool {
	p := wb.parentWidget()
	if p == nil || !p.noClip() {
		return false
	}
	right := wb.Geom.Pos.Total.X + wb.Geom.Size.Actual.Total.X
	return right > p.Geom.Pos.Total.X+p.Geom.Size.Actual.Total.X+1
}

// overlapsPrevious returns whether the widget can overlap the widget
// before it in its parent, by a negative top or left margin of its own, or
// a negative bottom or right margin of that one, as in CSS, or as a cell of
// a table with cells that overlap (see [Frame.TableSpans]), or over an out
// of flow widget of a negative z-index.
func (wb *WidgetBase) overlapsPrevious() bool {
	m := &wb.Styles.Margin
	if m.Top.Dots < 0 || m.Left.Dots < 0 {
		return true
	}
	p := wb.parentWidget()
	if p == nil {
		return false
	}
	if fr := AsFrame(p.This); fr != nil && (fr.layout.Overlaps || fr.layout.Under) {
		return true
	}
	i := wb.IndexInParent()
	if i <= 0 {
		return false
	}
	prev := AsWidget(p.Child(i - 1))
	if prev == nil {
		return false
	}
	pm := &prev.Styles.Margin
	return pm.Bottom.Dots < 0 || pm.Right.Dots < 0
}

// RenderAllocBox renders the standard box model using Alloc size, instead of Actual.
func (wb *WidgetBase) RenderAllocBox() {
	pos := wb.Geom.Pos.Total
	sz := wb.Geom.Size.Alloc.Total
	wb.Scene.Painter.StandardBox(&wb.Styles, pos, sz, wb.parentActualBackground())
}

////////	Widget position functions

// PointToRelPos translates a point in Scene pixel coords
// into relative position within node, based on the Content BBox
func (wb *WidgetBase) PointToRelPos(pt image.Point) image.Point {
	return pt.Sub(wb.Geom.ContentBBox.Min)
}

// winBBox returns the RenderWindow based bounding box for the widget
// by adding the Scene position to the ScBBox
func (wb *WidgetBase) winBBox() image.Rectangle {
	bb := wb.Geom.TotalBBox
	if wb.Scene != nil {
		return bb.Add(wb.Scene.SceneGeom.Pos)
	}
	return bb
}

// winPos returns the RenderWindow based position within the
// bounding box of the widget, where the x, y coordinates
// are the proportion across the bounding box to use:
// 0 = left / top, 1 = right / bottom
func (wb *WidgetBase) winPos(x, y float32) image.Point {
	bb := wb.winBBox()
	sz := bb.Size()
	var pt image.Point
	pt.X = bb.Min.X + int(math32.Round(float32(sz.X)*x))
	pt.Y = bb.Min.Y + int(math32.Round(float32(sz.Y)*y))
	return pt
}

//////// Profiling and Benchmarking, controlled by settings app bar

// ProfileToggle turns profiling on or off, which does both
// targeted profiling and global CPU and memory profiling.
func ProfileToggle() { //types:add
	if profile.Profiling {
		endTargetedProfile()
		endCPUMemoryProfile()
	} else {
		startTargetedProfile()
		startCPUMemoryProfile()
	}
}

var (
	// cpuProfileDir is the directory where the profile started
	cpuProfileDir string

	// cpuProfileFile is the file created by [startCPUMemoryProfile],
	// which needs to be stored so that it can be closed in [endCPUMemoryProfile].
	cpuProfileFile *os.File
)

// startCPUMemoryProfile starts the standard Go cpu and memory profiling.
func startCPUMemoryProfile() {
	cpuProfileDir, _ = os.Getwd()
	cpufnm := filepath.Join(cpuProfileDir, "cpu.prof")
	fmt.Println("Starting standard cpu and memory profiling to:", cpufnm)
	f, err := os.Create(cpufnm)
	if errors.Log(err) == nil {
		cpuProfileFile = f
		errors.Log(pprof.StartCPUProfile(f))
	}
}

// endCPUMemoryProfile ends the standard Go cpu and memory profiling.
func endCPUMemoryProfile() {
	memfnm := filepath.Join(cpuProfileDir, "mem.prof")
	fmt.Println("Ending standard cpu and memory profiling to:", memfnm)
	pprof.StopCPUProfile()
	errors.Log(cpuProfileFile.Close())
	f, err := os.Create(memfnm)
	if errors.Log(err) == nil {
		runtime.GC() // get up-to-date statistics
		errors.Log(pprof.WriteHeapProfile(f))
		errors.Log(f.Close())
	}
}

// startTargetedProfile starts targeted profiling using the [profile] package.
func startTargetedProfile() {
	fmt.Println("Starting targeted profiling")
	profile.Reset()
	profile.Profiling = true
}

// endTargetedProfile ends targeted profiling and prints the report.
func endTargetedProfile() {
	profile.Report(time.Millisecond)
	profile.Profiling = false
}

//////// Scene

// SceneSource returns a [composer.Source] for the given scene
// using the given suggested draw operation.
func SceneSource(sc *Scene, op draw.Op) composer.Source {
	if sc.Painter.State == nil || sc.Renderer == nil {
		return nil
	}
	render := sc.Painter.RenderDone()
	return &paintSource{render: render, renderer: sc.Renderer, drawOp: op, drawPos: sc.SceneGeom.Pos}
}

// paintSource is the [composer.Source] for [paint.Painter] content, such as for a [Scene].
type paintSource struct {

	// render is the render content.
	render render.Render

	// renderer is the renderer for drawing the painter content.
	renderer render.Renderer

	// drawOp is the [draw.Op] operation: [draw.Src] to copy source,
	// [draw.Over] to alpha blend.
	drawOp draw.Op

	// drawPos is the position offset for the [Image] renderer to
	// use in its Draw to a [composer.Drawer] (i.e., the [Scene] position).
	drawPos image.Point
}

//////// Scrim

// ScrimSource returns a [composer.Source] for a scrim with the given bounding box.
func ScrimSource(bbox image.Rectangle) composer.Source {
	return &scrimSource{bbox: bbox}
}

// scrimSource is a [composer.Source] implementation for a scrim.
type scrimSource struct {
	bbox image.Rectangle
}

//////// Sprites

// SpritesSource returns a [composer.Source] for rendering [Sprites].
func SpritesSource(stage *Stage, mainScene *Scene) composer.Source {
	stage.Sprites.Lock()
	defer stage.Sprites.Unlock()

	// Sprites are drawn in window coordinates, so the painter covers the
	// scene from the top left of the window, as the scene is offset in it
	// by the safe area on mobile platforms: it was the size of the scene,
	// which clipped the sprites (such as a text cursor) below that height.
	sz := math32.FromPoint(mainScene.SceneGeom.Pos.Add(mainScene.SceneGeom.Size))
	if stage.spritePainter == nil || stage.spritePainter.Size != sz {
		stage.spritePainter = paint.NewPainter(sz)
		stage.spritePainter.UnitContext = mainScene.Styles.UnitContext
		stage.spriteRenderer = paint.NewSourceRenderer(sz)
	}
	pc := stage.spritePainter
	pc.Fill.Color = colors.Uniform(colors.Transparent)
	pc.Clear()
	stage.Sprites.Do(func(sl *SpriteList) {
		for _, sp := range sl.Values {
			if sp == nil || !sp.Active || sp.Draw == nil {
				continue
			}
			sp.Draw(stage.spritePainter)
		}
	})
	stage.Sprites.modified = false
	render := stage.spritePainter.RenderDone()
	return &paintSource{render: render, renderer: stage.spriteRenderer, drawOp: draw.Over, drawPos: image.Point{}}
}

// IsInvisible returns whether the widget is not currently seen: it is not
// visible (see [WidgetBase.IsVisible]), or it is covered by a widget that
// is rendered over it (see [WidgetBase.isCovered]), as a dialog in the
// page over a video, or by an opaque widget in the layer of the scene (see
// [sceneLayer]), through which a translucent one is seen. It is more
// expensive than [WidgetBase.IsVisible], as it looks at the widgets of the
// scene for those over it, and is for a widget that renders often by
// itself (as a video does).
func (wb *WidgetBase) IsInvisible() bool {
	return !wb.IsVisible() || wb.covered(true)
}

// isCovered returns whether at least half of the visible box of the widget
// is covered by a box that paints over it (with a background, or an image),
// in a widget that is stacked (positioned or of a z-index, see
// [WidgetBase.stacked]) and that is rendered after it: of a higher z-index
// than the stacked widget that it is in (or itself), or of the same one but
// after it in the tree, as in the stacking of the layout of a [Frame]. It
// is covered also by a translucent box, which is the same as an opaque one
// here (rendering the widget would paint over it). The widgets in the layer
// of the scene (see [sceneLayer]) do not cover a widget that is not, which
// is rendered into the image of the scene, under the layer.
func (wb *WidgetBase) isCovered() bool {
	return wb.covered(false)
}

// covered returns whether the widget is covered (see
// [WidgetBase.isCovered]), also by the opaque widgets in the layer of the
// scene if seen is true.
func (wb *WidgetBase) covered(seen bool) bool {
	covered, _ := wb.coverage(seen)
	return covered
}

// coverage returns whether the widget is covered (see [WidgetBase.covered]),
// and the stacked widgets that are rendered over it in the image of the
// scene (not in its layer) that paint over a part of it, in the order of
// the tree: those that it paints over when it is rendered alone (as a
// render group, as a playing video under the controls of a player of a
// page), which are rendered again after it (see [WidgetBase.doNeedsRender]).
func (wb *WidgetBase) coverage(seen bool) (bool, []Widget) {
	bb := wb.Geom.TotalBBox
	if bb.Empty() || wb.Scene == nil {
		return false, nil
	}
	ancestors := map[*WidgetBase]bool{}
	var base *WidgetBase // the stacked widget that it is in, if any
	for w := wb; w != nil; w = w.parentWidget() {
		ancestors[w] = true
		if base == nil && w.stacked() {
			base = w
		}
	}
	baseZ := 0
	if base != nil {
		baseZ = base.Styles.ZIndex
	}
	half := bb.Dx() * bb.Dy() / 2
	passed := base == nil // after the base in the tree
	// the widgets in the layer of the scene are composed over the widget
	// (if it is not in the layer itself)
	layered := wb.Scene.layer.active && !wb.hasFlag(widgetInLayer)
	covered := false
	var over []Widget
	wb.Scene.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if cwb == base {
			passed = true
		}
		if covered || cwb == wb || !cwb.StateIs(states.Displayable) {
			return tree.Break // (skips its children)
		}
		if ancestors[cwb] || !cwb.stacked() {
			return tree.Continue
		}
		z := cwb.Styles.ZIndex
		if z < baseZ || (z == baseZ && (!passed || z < 0)) {
			return tree.Break // under it
		}
		inLayer := layered && cwb.hasFlag(widgetInLayer)
		if inLayer && !seen {
			return tree.Break
		}
		area := cwb.coversArea(bb, inLayer)
		if area >= half {
			covered = true
		} else if area > 0 && !inLayer {
			over = append(over, cw)
		}
		return tree.Break // (its children were looked at)
	})
	return covered, over
}

// coversArea returns the largest area of the given box that a box painted
// by the widget or a widget in it covers, only by an opaque box if opaque.
func (wb *WidgetBase) coversArea(bb image.Rectangle, opaque bool) int {
	area := 0
	wb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if !cwb.StateIs(states.Displayable) {
			return tree.Break
		}
		if !cwb.paints() || (opaque && !cwb.paintsOpaque()) {
			return tree.Continue
		}
		r := cwb.Geom.TotalBBox.Intersect(bb)
		area = max(area, r.Dx()*r.Dy())
		return tree.Continue
	})
	return area
}

// paints returns whether the widget paints its box: it has a background
// that is not transparent, or it is an image with an image.
func (wb *WidgetBase) paints() bool {
	if img, ok := wb.This.(*Image); ok && img.Image != nil {
		return true
	}
	bg := wb.Styles.Background
	if bg == nil {
		return false
	}
	if u, ok := bg.(*image.Uniform); ok {
		return !colors.IsNil(u.C) && colors.AsRGBA(u.C).A > 0 && wb.Styles.Opacity > 0
	}
	return true
}

// paintsOpaque returns whether the box that the widget paints (see
// [WidgetBase.paints]) is opaque: an image, or an opaque color.
func (wb *WidgetBase) paintsOpaque() bool {
	if img, ok := wb.This.(*Image); ok && img.Image != nil {
		return wb.Styles.Opacity >= 1
	}
	u, ok := wb.Styles.Background.(*image.Uniform)
	return ok && colors.AsRGBA(u.C).A == 255 && wb.Styles.Opacity >= 1
}
