// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"sync/atomic"
	"testing"
	"time"

	"cogentcore.org/core/system/composer"

	"github.com/stretchr/testify/assert"
)

// TestIdleWake checks that the paint events of a window with nothing to
// update are paused (see idle.go), and that it is woken to render a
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
