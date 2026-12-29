// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/events"
	"cogentcore.org/core/system/composer"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// countComposer is a [composer.Composer] that counts its compositions.
type countComposer struct{ n int }

func (cc *countComposer) Start()                         {}
func (cc *countComposer) Add(s composer.Source, ctx any) {}
func (cc *countComposer) Compose()                       { cc.n++ }
func (cc *countComposer) Redraw()                        {}

// TestRenderHidden tests that a render that was started before the window
// was hidden does not draw to it, which is an error on Wayland, and that the
// window is drawn again when it is shown.
func TestRenderHidden(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be hidden")
	b := NewBody()
	NewText(b).SetText("hidden")
	RenderImage(b, func() {
		rw := b.Scene.RenderWindow()
		cc := &countComposer{}
		render := func() {
			rw.winRenderCounter.Add(1)
			rw.renderAsync(cc)
		}
		render()
		assert.Equal(t, 1, cc.n)
		b.Scene.Hide()
		render()
		assert.Equal(t, 1, cc.n, "not drawn while hidden")
		assert.True(t, rw.flags.HasFlag(winRenderSkipped), "drawn when shown")
		b.Scene.Show()
		render()
		assert.Equal(t, 2, cc.n)
	})
}

// TestIdleWake checks that the paint events of a window with nothing to
// update are paused (see [renderWindow.goIdle]), and that it is woken to render a
// change made from another goroutine, after which it is idle again.
func TestIdleWake(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Before")
	b.runAndShowNewWindow()
	defer func() {
		rc := b.Scene.renderContext()
		rc.Lock()
		b.Close()
		rc.Unlock()
	}()
	rw := b.Scene.RenderWindow()
	sw, ok := rw.SystemWindow.(interface{ PaintIsIdle() bool })
	if !ok {
		t.Skip("the window does not report whether it is idle")
	}
	assert.Eventually(t, sw.PaintIsIdle, 2*time.Second, time.Millisecond, "idle")

	b.AsyncLock()
	tx.SetText("After").UpdateRender()
	assert.True(t, b.Scene.hasFlag(sceneNeedsRender))
	b.AsyncUnlock()
	assert.Eventually(t, func() bool {
		b.AsyncLock()
		defer b.AsyncUnlock()
		return !b.Scene.hasFlag(sceneNeedsRender)
	}, 2*time.Second, time.Millisecond, "woken to render the change")
	assert.Eventually(t, sw.PaintIsIdle, 2*time.Second, time.Millisecond, "idle again")
}

// occludedComposer is a composer of a window that is occluded (hidden)
// until shown is set, which draws nothing (see [renderWindow.renderAsync]).
type occludedComposer struct {
	composer.Composer
	shown  *atomic.Bool
	checks *atomic.Int32
}

func (oc occludedComposer) Compose() {}

func (oc occludedComposer) Occluded() bool {
	oc.checks.Add(1)
	return !oc.shown.Load()
}

// TestOccludedRetry checks that a window whose render is not drawn, as it
// is occluded, is idle, checking every [occludedRetry] whether it still
// is, without rendering, until it is shown, when it renders again,
// without an update or an event.
func TestOccludedRetry(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("Hidden")
	b.runAndShowNewWindow()
	defer func() {
		rc := b.Scene.renderContext()
		rc.Lock()
		b.Close()
		rc.Unlock()
	}()
	rw := b.Scene.RenderWindow()
	sw, ok := rw.SystemWindow.(interface{ PaintIsIdle() bool })
	if !ok {
		t.Skip("the window does not report whether it is idle")
	}
	assert.Eventually(t, sw.PaintIsIdle, 2*time.Second, time.Millisecond, "idle")
	time.Sleep(50 * time.Millisecond) // (for the last paint event, sent as it goes idle)

	oc := occludedComposer{rw.SystemWindow.Composer(), &atomic.Bool{}, &atomic.Int32{}}
	rw.winRenderCounter.Add(1)
	rw.renderAsync(oc)
	assert.True(t, rw.flags.HasFlag(winRenderSkipped), "to render again")
	assert.True(t, sw.PaintIsIdle(), "idle until then")

	time.Sleep(5*occludedRetry + occludedRetry/2)
	assert.True(t, rw.flags.HasFlag(winRenderSkipped), "not rendered while occluded")
	assert.True(t, sw.PaintIsIdle(), "idle while occluded")
	assert.InDelta(t, 6, oc.checks.Load(), 1, "checked every occludedRetry")

	oc.shown.Store(true)
	assert.Eventually(t, func() bool { return !rw.flags.HasFlag(winRenderSkipped) }, 2*time.Second, time.Millisecond, "rendered once shown")
	assert.Eventually(t, sw.PaintIsIdle, 2*time.Second, time.Millisecond, "idle again")
	n := oc.checks.Load()
	time.Sleep(3 * occludedRetry)
	assert.Equal(t, n, oc.checks.Load(), "no more checks")
}

// TestRenderStillWorkingIdle checks that a render pass skipped as the last
// render is still being drawn does not mark the window to render again,
// so that a window that takes longer to draw than a frame does not draw
// over and over without a change (#1590), and that it is idle after.
func TestRenderStillWorkingIdle(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("Slow")
	b.runAndShowNewWindow()
	defer func() {
		rc := b.Scene.renderContext()
		rc.Lock()
		b.Close()
		rc.Unlock()
	}()
	rw := b.Scene.RenderWindow()
	sw, ok := rw.SystemWindow.(interface{ PaintIsIdle() bool })
	if !ok {
		t.Skip("the window does not report whether it is idle")
	}
	assert.Eventually(t, sw.PaintIsIdle, 2*time.Second, time.Millisecond, "idle")
	time.Sleep(50 * time.Millisecond) // (for the last paint event, sent as it goes idle)

	rw.winRenderCounter.Add(1) // (a render still being drawn)
	rw.renderWindow()
	rw.winRenderCounter.Add(-1)
	assert.False(t, rw.flags.HasFlag(winRenderSkipped), "not marked to render again")
	assert.True(t, sw.PaintIsIdle(), "still idle")
}

// TestIdleDeferredAgain checks that a deferred function that defers itself
// again until something happens, as until its window is shown, does not keep
// the window awake, whether it is shown or hidden, and that it still runs
// once the window is woken, as when it is shown again.
func TestIdleDeferredAgain(t *testing.T) {
	skipOnWeb(t, "there is one window, which is not hidden")
	b := NewBody()
	tx := NewText(b).SetText("Text")
	b.NewWindow().SetHideOnClose(true).Run()
	b.AsyncLock()
	rw := b.Scene.RenderWindow()
	b.AsyncUnlock()
	defer func() {
		rc := b.Scene.renderContext()
		rc.Lock()
		b.Close()
		rc.Unlock()
	}()
	sw, ok := rw.SystemWindow.(interface{ PaintIsIdle() bool })
	if !ok {
		t.Skip("the window does not report whether it is idle")
	}
	var runs atomic.Int32
	var ready, done atomic.Bool
	var wait func()
	wait = func() {
		runs.Add(1)
		if ready.Load() {
			done.Store(true)
			return
		}
		tx.Defer(wait)
	}
	// idle checks that the runs stop, once those that wake the window
	// (see [maxDeferredAgain]) are done.
	idle := func(msg string) {
		assert.Eventually(t, func() bool {
			n := runs.Load()
			time.Sleep(200 * time.Millisecond) // (many paint events)
			return runs.Load() == n && sw.PaintIsIdle()
		}, 5*time.Second, time.Millisecond, msg)
	}
	b.AsyncLock()
	tx.Defer(wait)
	b.AsyncUnlock()
	idle("idle while shown")
	assert.Positive(t, runs.Load())

	rw.SystemWindow.CloseReq() // hidden
	assert.False(t, rw.SystemWindow.IsVisible(), "hidden")
	idle("idle while hidden")

	ready.Store(true)
	rw.SystemWindow.Raise()
	assert.Eventually(t, done.Load, 2*time.Second, time.Millisecond, "ran once shown again")
	idle("idle again")
}

// TestWindowTitle tests that the title of the window is that of its main
// stage on top: snackbars, which have no title, do not change it, and a
// dialog has its title while it is open (#1515).
func TestWindowTitle(t *testing.T) {
	b := NewBody("App")
	NewButton(b).SetText("Button")
	title := func() string {
		return b.Scene.RenderWindow().SystemWindow.Title()
	}
	// waitTitle waits for the window to have the given title, which is set
	// when the stage is shown, after it is rendered
	waitTitle := func(want, what string) {
		t.Helper()
		for range 100 {
			if title() == want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		assert.Equal(t, want, title(), what)
	}
	var d *Body
	imagex.UpdateTestImagesFor(t) // the images are not compared
	AssertRender(t, b, "title", func() {
		waitTitle("App", "the title of the window")
		b.AsyncLock() // (it is rendered meanwhile)
		MessageSnackbar(b, "A message")
		b.AsyncUnlock()
	}, func() {
		time.Sleep(300 * time.Millisecond) // the snackbar is shown
		waitTitle("App", "a snackbar does not change the title")
		b.AsyncLock()
		d = NewBody("Dlg")
		NewText(d).SetText("A dialog")
		d.AddOKOnly().RunDialog(b)
		b.AsyncUnlock()
	}, func() {
		waitTitle("Dlg • App", "the title of the dialog")
		b.AsyncLock()
		d.Close()
		b.AsyncUnlock()
	}, Locked(b, func() {
		waitTitle("App", "back after the dialog")
	}))
}

// TestWindowTitleMenuSearch tests that the window gets its title back after
// the menu search dialog, whether it is canceled or an item is chosen in it,
// including one that runs a dialog, also in a window of its own, which is
// the current window when the menu search is closed.
func TestWindowTitleMenuSearch(t *testing.T) {
	skipOnWeb(t, "there is one window")
	b := NewBody("App")
	var winDlg *Body
	b.Scene.AddContextMenu(func(m *Scene, _ image.Point) {
		NewButton(m).SetText("Nothing")
		NewButton(m).SetText("Open dialog").OnClick(func(e events.Event) {
			d := NewBody("Opened")
			d.AddOKOnly().RunDialog(b)
		})
		NewButton(m).SetText("Open window dialog").OnClick(func(e events.Event) {
			winDlg = NewBody("Window dialog")
			winDlg.AddOKOnly().RunWindowDialog(b)
		})
	})
	title := func() string {
		return b.Scene.RenderWindow().SystemWindow.Title()
	}
	waitTitle := func(want, what string) {
		t.Helper()
		for range 100 {
			b.AsyncLock()
			tl := title()
			b.AsyncUnlock()
			if tl == want {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		b.AsyncLock()
		assert.Equal(t, want, title(), what)
		b.AsyncUnlock()
	}
	b.RunWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()
	waitTitle("App", "the title of the window")
	// search opens the menu search, and returns its chooser and dialog
	search := func() (*Chooser, *Scene) {
		b.AsyncLock()
		b.Scene.MenuSearchDialog("Menu search", "Search")
		b.AsyncUnlock()
		waitTitle("Menu search • App", "the title of the menu search")
		b.AsyncLock()
		defer b.AsyncUnlock()
		sc := b.Scene.Stage.Mains.top().Scene
		var ch *Chooser
		sc.WalkDown(func(n tree.Node) bool {
			if c, ok := n.(*Chooser); ok && ch == nil {
				ch = c
			}
			return ch == nil
		})
		ch.Items = nil
		ch.CallItemsFuncs()
		return ch, sc
	}
	choose := func(ch *Chooser, text string) {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for i, it := range ch.Items {
			if it.Text == text {
				ch.selectItemEvent(i)
				return
			}
		}
		t.Fatalf("no item %q in %v", text, ch.Items)
	}

	_, sc := search()
	b.AsyncLock()
	sc.Close()
	b.AsyncUnlock()
	waitTitle("App", "after canceling")

	ch, _ := search()
	choose(ch, "Nothing")
	waitTitle("App", "after choosing an item")

	ch, _ = search()
	choose(ch, "Open dialog")
	waitTitle("Opened • App", "the dialog of the item")
	b.AsyncLock()
	b.Scene.Stage.Mains.top().Scene.Close()
	b.AsyncUnlock()
	waitTitle("App", "after the dialog of the item")

	ch, _ = search()
	choose(ch, "Open window dialog")
	waitTitle("App", "after a dialog in a window of its own")
	if winDlg != nil {
		winDlg.AsyncLock()
		winDlg.Close()
		winDlg.AsyncUnlock()
	}
}
