// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

// The tests are run compiled to JavaScript by core test js, in a browser:
// on the web, which has one window, the size of a desktop window (see
// viewport_js_test.go), with its own test images in testdata/js, and the
// tests that do not apply there skipped (see skipOnWeb).
//
//core:js-test browser timeout=20m browser-arg=--js-flags=--expose-gc

import (
	"image"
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

// TestMain runs the tests, which can show their windows with the
// inspector, with CORE_TEST_INSPECT set (see [RunTests]).
func TestMain(m *testing.M) { RunTests(m) }

// skipOnWeb skips the test on the web (see the core:js-test directive
// above), as one that does not apply there, for the given reason,
// such as that it uses the files of the operating system, or more than one
// window.
func skipOnWeb(t *testing.T, reason string) {
	t.Helper()
	if runtime.GOOS == "js" {
		t.Skip("not on the web: " + reason)
	}
}

// These are for the tests of package core_test, which can use other
// packages that use package core, such as htmlcore.

// TextRunePoint returns the window position of the middle of the rune of
// the given index of the given text.
func TextRunePoint(tx *Text, i int) image.Point { return runePoint(tx, i) }

// TextSelected returns the text that is selected, in the texts of the
// selection of the scene of the given text (see [Text.selectedText]).
func TextSelected(tx *Text) string { return tx.selectedText() }

// TextOwnSelection returns the text that is selected in the given text.
func TextOwnSelection(tx *Text) string {
	return string(tx.richText.Join()[tx.selectRange.Start:tx.selectRange.End])
}
