// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
	assert.Contains(t, AllRenderWindows, w, "still a window")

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
