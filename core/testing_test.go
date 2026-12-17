// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"runtime"
	"testing"
	"time"
)

// TestRenderImageAbandonedLock tests that a function of [RenderImage]
// that ends its goroutine while holding the AsyncLock of its window (as
// a failed require does) does not leave the window locked.
func TestRenderImageAbandonedLock(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("abandoned lock")
	done := make(chan struct{})
	go func() {
		defer close(done)
		RenderImage(b, func() {
			b.AsyncLock()
			runtime.Goexit() // as t.FailNow does
		})
	}()
	<-done
	locked := make(chan struct{})
	go func() {
		b.AsyncLock()
		b.AsyncUnlock()
		close(locked)
	}()
	select {
	case <-locked:
	case <-time.After(5 * time.Second):
		t.Fatal("the window is still locked")
	}
	// RenderImage did not get to close the body
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}
