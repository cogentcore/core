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
