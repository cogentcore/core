// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// imagelessRenderer is a renderer without an image, as the HTML canvas
// renderer of the web.
type imagelessRenderer struct{ size math32.Vector2 }

func (r *imagelessRenderer) Render(render.Render) render.Renderer { return r }
func (r *imagelessRenderer) Size() (units.Units, math32.Vector2) {
	return units.UnitDot, r.size
}
func (r *imagelessRenderer) SetSize(un units.Units, size math32.Vector2) { r.size = size }
func (r *imagelessRenderer) Image() image.Image                          { return nil }
func (r *imagelessRenderer) Source() []byte                              { return nil }

// A scene is restyled by its next update after a resize, once however many
// times it is resized before it, and a resize to its size does nothing, also
// with a renderer that has no image.
func TestSceneResizeRestyle(t *testing.T) {
	b := NewBody()
	styled := 0
	b.Styler(func(s *styles.Style) { styled++ })
	sc := b.Scene
	sc.Renderer = &imagelessRenderer{}
	rc := newRenderContext()
	sc.lastRender.saveRender(rc)

	geom := math32.Geom2DInt{Size: image.Pt(300, 200)}
	assert.True(t, sc.Resize(geom))
	assert.False(t, sc.Resize(geom))
	geom.Size.X = 400
	assert.True(t, sc.Resize(geom))
	assert.Equal(t, 0, styled)
	assert.True(t, sc.lastRender.needsRestyle(rc))
	assert.True(t, sc.hasFlag(sceneNeedsLayout))

	// The next update styles the scene once.
	sc.lastRender.saveRender(rc)
	assert.False(t, sc.lastRender.needsRestyle(rc))
}

// Resizing a scene to its content sizes it in another goroutine, and the
// timeout of a snackbar closes it in a timer, while the event loop and
// other goroutines update the widgets of the scene, all with the render
// lock, so that the race detector finds no races on the plain flags of
// the scene and its widgets.
func TestResizeToContentAsync(t *testing.T) {
	b := NewBody()
	bt := NewButton(b).SetText("Resize")
	tx := NewText(b).SetText("Text")
	bt.OnClick(func(e events.Event) {
		// As in an event handler, with the render lock held.
		b.Scene.ResizeToContent()
		tx.SetText("Clicked").Update()
	})
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	sc := b.Scene
	for i := range 20 {
		b.AsyncLock()
		bt.Send(events.Click)
		NewBody().AddSnackbarText("Snackbar").NewSnackbar(bt).SetTimeout(time.Millisecond).Run()
		b.AsyncUnlock()
		b.AsyncLock()
		sc.ResizeToContent()
		tx.SetText(fmt.Sprintf("Text %d", i)).Update()
		bt.NeedsRender()
		b.AsyncUnlock()
		time.Sleep(time.Millisecond)
	}
	// The resizes of the goroutines above are done once we have their lock,
	// and the snackbar timers are done after waiting for them.
	time.Sleep(50 * time.Millisecond)
	func() { // (waits for them)
		rw.resizeMu.Lock()
		defer rw.resizeMu.Unlock()
	}()
	b.waitNoEvents(rw)
	rw.waitRenderDone()
	rc := sc.renderContext()
	rc.Lock()
	assert.False(t, sc.hasFlag(sceneContentSizing))
	b.Close()
	rc.Unlock()
}

// A function that [WidgetBase.runInWindow] sends to the event loop of a
// window runs there, with the render lock.
func TestRunInWindowEvent(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Text")
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	done := make(chan struct{})
	rw.SystemWindow.Events().Custom(windowFunc(func() {
		tx.SetText("Updated").Update()
		close(done)
	}))
	<-done
	rc := b.Scene.renderContext()
	rc.Lock()
	assert.Equal(t, "Updated", tx.Text)
	b.Close()
	rc.Unlock()
}

// A function that [runInCurrentWindow] sends from a goroutine without a lock,
// as the snackbar for an update of a web app from the browser, runs in the
// event loop of the current window, with its lock.
func TestRunInCurrentWindow(t *testing.T) {
	b := NewBody()
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	done := make(chan *Stage)
	go runInCurrentWindow(func() {
		done <- NewBody().AddSnackbarText("A new version is available").
			NewSnackbar(nil).SetTimeout(0).Run()
	})
	st := <-done
	rc := b.Scene.renderContext()
	rc.Lock()
	assert.Same(t, &rw.mains, st.Mains)
	st.ClosePopup()
	b.Close()
	rc.Unlock()
}

// TestAsyncUnlockNoRenderContext tests that AsyncUnlock unlocks the render
// context that AsyncLock locked, even if the scene has no render context
// in between, as while a new window is being created. It used to leave it
// locked, so that the event loop of the window blocked forever.
func TestAsyncUnlockNoRenderContext(t *testing.T) {
	b := NewBody()
	b.runAndShowNewWindow()
	st := b.Scene.Stage
	rc := b.Scene.renderContext()
	b.AsyncLock()
	mains := st.Mains
	st.storeMains(nil)
	b.AsyncUnlock()
	st.storeMains(mains)
	if !rc.TryLock() {
		t.Fatal("render context left locked")
	}
	rc.Unlock()

	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestResizeToContentWrapped tests that a window with wrapped text and a
// wrapped row of buttons is resized to the same size for its content from
// any width, and that the content then fits without scrolling (#1307).
func TestResizeToContentWrapped(t *testing.T) {
	var sizes []image.Point
	for _, w := range []int{300, 600, 1200} {
		b := NewBody()
		NewText(b).SetText(strings.Repeat("This is a long paragraph of text that wraps. ", 12))
		fr := NewFrame(b)
		fr.Styler(func(s *styles.Style) { s.Wrap = true })
		for i := range 12 {
			NewButton(fr).SetText("Button " + strconv.Itoa(i))
		}
		NewText(b).SetText("The end")
		b.runAndShowNewWindow()
		rw := b.Scene.RenderWindow()
		rw.SystemWindow.SetSize(image.Pt(w, 500))
		b.waitNoEvents(rw)
		b.AsyncLock()
		b.Scene.ResizeToContent()
		b.AsyncUnlock()
		func() { // (waits for the resize)
			time.Sleep(50 * time.Millisecond)
			rw.resizeMu.Lock()
			defer rw.resizeMu.Unlock()
		}()
		b.waitNoEvents(rw)
		b.AsyncLock()
		sizes = append(sizes, rw.SystemWindow.Size())
		sz := &b.Geom.Size
		assert.LessOrEqual(t, sz.Internal.Y, sz.Alloc.Content.Y, "the content fits from %d", w)
		assert.False(t, b.HasScroll[math32.Y], "from %d", w)
		b.Close()
		b.AsyncUnlock()
	}
	assert.Equal(t, sizes[0], sizes[1])
	assert.Equal(t, sizes[0], sizes[2])
}

// TestSizeClassMaker tests that a Maker that makes children based on the
// size class of the scene makes them for its size class when it is first
// shown and when the window is resized to another size class (#1037).
func TestSizeClassMaker(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "for-"+fr.SizeClass().String(), func(w *Text) {
			w.SetText(fr.SizeClass().String())
		})
	})
	childName := func() string {
		if !fr.HasChildren() {
			return ""
		}
		return fr.Child(0).AsTree().Name
	}
	RenderImage(b, func() {
		b.AsyncLock()
		assert.Equal(t, "for-"+fr.SizeClass().String(), childName(), "when shown")
		b.AsyncUnlock()
		rw := b.Scene.RenderWindow()
		ht := b.Scene.SceneGeom.Size.Y
		dpd := b.Scene.Styles.UnitContext.Dp(1)
		for _, dp := range []float32{1000, 400, 700, 1000, 300} {
			wd := int(dp * dpd)
			b.AsyncLock()
			b.Scene.Resize(math32.Geom2DInt{Size: image.Pt(wd, ht)})
			b.AsyncUnlock()
			for range 6 {
				rw.waitRenderDone() // or the render is skipped
				rw.renderWindow()
			}
			b.AsyncLock()
			sc := fr.SizeClass()
			assert.Equal(t, sizeClassOf(dp), sc, dp)
			assert.Equal(t, "for-"+sc.String(), childName(), dp)
			b.AsyncUnlock()
		}
	})
}

// TestSizeClassMakerShown tests that a Maker that makes children based on
// the size class of the scene makes them for the size class of the scene
// when it is first shown, which is not known when its widgets are first
// made (#1037).
func TestSizeClassMakerShown(t *testing.T) {
	skipOnWeb(t, "the window is the page, whose size does not depend on its contents")
	for _, dp := range []float32{1000, 700, 400} {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.X.Dp(dp)
		})
		fr := NewFrame(b)
		fr.Maker(func(p *tree.Plan) {
			tree.AddAt(p, "for-"+fr.SizeClass().String(), func(w *Text) {
				w.SetText(fr.SizeClass().String())
			})
		})
		RenderImage(b, func() {
			sc := fr.SizeClass()
			assert.Equal(t, sizeClassOf(dp), sc, dp)
			assert.Equal(t, "for-"+sc.String(), fr.Child(0).AsTree().Name, dp)
		})
	}
}

// TestSaveSnapshot tests that a snapshot of a scene is saved in each
// format, from the Snapshot menu of the Window menu (#1637).
func TestSaveSnapshot(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("Snapshot")
	NewButton(b).SetText("A button")
	RenderImage(b, Locked(b, func() {
		m := NewScene()
		b.Scene.standardContextMenu(m, image.Point{})
		var win *Button
		for _, c := range m.Children {
			if bt, ok := c.(*Button); ok && bt.Text == "Window" {
				win = bt
			}
		}
		require.NotNil(t, win)
		wm := NewScene()
		win.Menu(wm, image.Point{})
		var snap *Button
		for _, c := range wm.Children {
			if bt, ok := c.(*Button); ok && bt.Text == "Snapshot" {
				snap = bt
			}
		}
		require.NotNil(t, snap, "a Snapshot menu")
		sm := NewScene()
		snap.Menu(sm, image.Point{})
		var items []string
		for _, c := range sm.Children {
			items = append(items, c.(*Button).Text)
		}
		assert.Equal(t, []string{"PNG", "PDF", "SVG"}, items)

		if runtime.GOOS == "js" {
			// The browser of the tests has no files to write, so only the
			// image that is saved is checked.
			img := b.Scene.snapshotImage()
			require.NotNil(t, img, "the image of the scene")
			assert.Equal(t, b.Scene.SceneGeom.Size, img.Bounds().Size())
			return
		}
		magic := map[string]string{"png": "\x89PNG", "pdf": "%PDF", "svg": "<svg"}
		for format, start := range magic {
			fnm, err := b.Scene.SaveSnapshot(format)
			require.NoError(t, err, format)
			data, err := os.ReadFile(fnm)
			require.NoError(t, err, format)
			assert.True(t, bytes.Contains(data[:min(len(data), 200)], []byte(start)), "%s starts with %q", format, start)
			os.Remove(fnm)
		}
		_, err := b.Scene.SaveSnapshot("gif")
		assert.Error(t, err)
	}))
}

// TestDeferAgain tests that a function deferred by a deferred function, as
// to try again after the next render, runs then, instead of being dropped.
func TestDeferAgain(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Hi")
	first, again := 0, 0
	RenderImage(b, Locked(b, func() {
		tx.Defer(func() {
			first++
			tx.Defer(func() { again++ })
		})
	}))
	assert.Equal(t, 1, first)
	assert.Equal(t, 1, again, "deferred again")
}

// TestHideOnClose tests that closing a window with [Stage.HideOnClose],
// as with its close button, hides it (minimizes it on the offscreen
// platform) instead, keeping it as it is, until it is raised again, as
// when the dock icon is clicked, and that it closes without it.
func TestHideOnClose(t *testing.T) {
	skipOnWeb(t, "there is one window, which is not hidden")
	b := NewBody("hide-on-close")
	NewText(b).SetText("Hello")
	b.NewWindow().SetHideOnClose(true).Run()
	b.AsyncLock()
	w := b.Scene.RenderWindow()
	b.AsyncUnlock()
	require.NotNil(t, w)
	sw := w.SystemWindow
	assert.True(t, sw.IsVisible(), "shown")

	sw.CloseReq() // as the close button
	assert.False(t, sw.IsClosed(), "not closed")
	assert.False(t, sw.IsVisible(), "hidden")
	assert.Contains(t, AllRenderWindows.Windows(), w, "still a window")

	sw.Raise() // as the dock icon
	assert.True(t, sw.IsVisible(), "shown again")
	b.AsyncLock()
	assert.Equal(t, "Hello", b.Child(0).(*Text).Text, "as it was")
	b.Scene.Stage.HideOnClose = false
	b.AsyncUnlock()

	sw.CloseReq()
	deadline := time.Now().Add(5 * time.Second)
	for !sw.IsClosed() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.True(t, sw.IsClosed(), "closed without HideOnClose")
}

// TestHideOnCloseSystem tests that a close request from the system, as that
// of Quit in the GNOME dock, closes a borderless window with
// [Stage.HideOnClose], whose close button is that of the app, and hides one
// with the close button of the system.
func TestHideOnCloseSystem(t *testing.T) {
	skipOnWeb(t, "there is one window, which is not hidden")
	for _, borderless := range []bool{false, true} {
		b := NewBody("hide-on-close-system")
		NewText(b).SetText("Hello")
		b.NewWindow().SetHideOnClose(true).SetBorderless(borderless).Run()
		b.AsyncLock()
		sw := b.Scene.RenderWindow().SystemWindow
		b.AsyncUnlock()

		sw.CloseReq() // the close button of the app
		assert.False(t, sw.IsClosed(), "not closed")
		sw.Raise()

		sw.(interface{ SystemCloseReq() }).SystemCloseReq()
		if borderless {
			assert.Eventually(t, sw.IsClosed, 5*time.Second, 10*time.Millisecond, "closed by the system")
			continue
		}
		assert.False(t, sw.IsClosed(), "hidden by the close button of the system")
		assert.False(t, sw.IsVisible())
		b.AsyncLock()
		b.Scene.Stage.HideOnClose = false
		b.AsyncUnlock()
		sw.CloseReq()
	}
}

// TestHiddenNotUpdated tests that the scenes of a hidden window are not
// updated, so that their renders do not pile up, as they are only taken
// when the window is drawn (an app updated for hours while hidden then took
// minutes to draw them all when it was shown, holding the window lock), and
// that the updates are made once it is shown again.
func TestHiddenNotUpdated(t *testing.T) {
	skipOnWeb(t, "there is one window, which is not hidden")
	b := NewBody("hidden-not-updated")
	tx := NewText(b).SetText("Hello")
	b.NewWindow().SetHideOnClose(true).Run()
	b.AsyncLock()
	w := b.Scene.RenderWindow()
	b.AsyncUnlock()
	require.NotNil(t, w)
	sw := w.SystemWindow
	sw.CloseReq() // hidden
	require.False(t, sw.IsVisible(), "hidden")

	for i := range 20 {
		b.AsyncLock()
		tx.SetText("Hello " + string(rune('a'+i))).UpdateRender()
		b.AsyncUnlock()
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	b.AsyncLock()
	assert.Empty(t, b.Scene.Painter.State.Render, "nothing rendered while hidden")
	assert.True(t, b.Scene.hasFlag(sceneNeedsRender) || b.Scene.hasFlag(sceneNeedsLayout), "still to be rendered")
	b.AsyncUnlock()

	sw.Raise()
	assert.Eventually(t, func() bool {
		b.AsyncLock()
		defer b.AsyncUnlock()
		return !b.Scene.hasFlag(sceneNeedsRender) && !b.Scene.hasFlag(sceneNeedsLayout)
	}, 5*time.Second, 10*time.Millisecond, "rendered once shown")
	b.AsyncLock()
	b.Scene.Stage.HideOnClose = false
	b.AsyncUnlock()
	sw.CloseReq()
}
