// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/events"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCallFunc(t *testing.T) {
	called := false
	myFunc := func() {
		called = true
	}
	CallFunc(nil, myFunc)
	assert.True(t, called)
}

func TestCallFuncArgs(t *testing.T) {
	b := NewBody()
	myFunc := func(a int, b string) {}
	CallFunc(b, myFunc)
	AssertRender(t, b, "func-button/args")
}

// callFuncItem is a struct type, so that a slice of it ([callFuncItems],
// which is named to name the argument) is edited with a [ListButton],
// which opens a dialog.
type callFuncItem struct {
	A, B int
}

type callFuncItems []callFuncItem

// A function with a single argument that has a value button, called with
// a context in another window, is called in the event loop of that window,
// instead of locking it from the event loop of the button, which could
// deadlock. This test is also for the race detector.
func TestCallFuncArgOtherWindow(t *testing.T) {
	skipOnWeb(t, "there is one window")
	a := NewBody()
	fb := NewFuncButton(a)
	a.runAndShowNewWindow()
	b := NewBody()
	ctx := NewText(b).SetText("Context")
	b.runAndShowNewWindow()

	called := make(chan struct{})
	fb.SetFunc(func(items callFuncItems) {
		ctx.SetText("Called").Update() // needs the lock of the window of b
		close(called)
	}).SetContext(ctx)

	// The button opens the dialog of the argument in the window of a.
	a.AsyncLock()
	fb.CallFunc()
	a.AsyncUnlock()
	rwa := a.Scene.RenderWindow()
	a.waitNoEvents(rwa)

	// Closing the dialog accepts it.
	a.AsyncLock()
	d := rwa.mains.top().Scene
	assert.NotEqual(t, a.Scene, d, "the dialog is not open")
	d.Close()
	a.AsyncUnlock()
	select {
	case <-called:
	case <-time.After(10 * time.Second):
		t.Fatal("the function was not called")
	}

	b.AsyncLock()
	assert.Equal(t, "Called", ctx.Text)
	b.AsyncUnlock()
	for _, bd := range []*Body{a, b} {
		rc := bd.Scene.renderContext()
		rc.Lock()
		bd.Close()
		rc.Unlock()
	}
}

// callFuncSyntax is a named bool type, as textpos.MatchSyntax.
type callFuncSyntax bool

// callFuncNames is a named slice type.
type callFuncNames []string

// TestCallFuncNamedTypes tests that a function with arguments of named
// types is called with the values of the underlying types that the value
// widgets of the arguments set (as a bool from a switch), and with nil
// values, which was a panic in the Find of Cogent Code.
func TestCallFuncNamedTypes(t *testing.T) {
	var gotSyntax callFuncSyntax
	var gotNames callFuncNames
	gotN := -1
	myFunc := func(s callFuncSyntax, names callFuncNames, n int) {
		gotSyntax, gotNames, gotN = s, names, n
	}
	fb := NewFuncButton(NewBody()).SetFunc(myFunc)
	fb.Args[0].Value = true          // a bool, not a callFuncSyntax
	fb.Args[1].Value = []string{"a"} // a []string, not a callFuncNames
	fb.Args[2].Value = nil           // the zero value
	assert.NotPanics(t, fb.callFuncShowReturns)
	assert.Equal(t, callFuncSyntax(true), gotSyntax)
	assert.Equal(t, callFuncNames{"a"}, gotNames)
	assert.Equal(t, 0, gotN)
}

// newFolderFunc is a named function with an argument, for
// [TestFuncButtonIconOnlyDialog].
func newFolderFunc(name string) {}

// TestFuncButtonIconOnlyDialog tests that the argument dialog of a func
// button with only an icon is titled by the name of its function, which
// is also the text of its OK button, instead of an empty one.
func TestFuncButtonIconOnlyDialog(t *testing.T) {
	b := NewBody()
	fb := NewFuncButton(b).SetFunc(newFolderFunc)
	fb.SetText("")
	b.runAndShowNewWindow()
	b.AsyncLock()
	fb.CallFunc()
	b.AsyncUnlock()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	b.AsyncLock()
	d := rw.mains.top().Scene
	assert.NotEqual(t, b.Scene, d, "the dialog is not open")
	var texts []string
	d.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if bt, ok := cw.(*Button); ok {
			texts = append(texts, bt.Text)
		}
		return tree.Continue
	})
	assert.Equal(t, "New folder func", d.Body.Title)
	assert.Contains(t, texts, "New folder func")
	d.Close()
	b.AsyncUnlock()
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

func TestCallRenameFunc(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	fn := filepath.Join(t.TempDir(), "old-name.txt")
	require.NoError(t, os.WriteFile(fn, []byte("x"), 0666))
	fi, err := fileinfo.NewFileInfo(fn)
	require.NoError(t, err)

	b := NewBody()
	b.runAndShowNewWindow()
	b.AsyncLock()
	CallRenameFunc(b, fi.Rename, fi.Name, nil)
	b.AsyncUnlock()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	// the new name starts as the current name
	b.AsyncLock()
	d := rw.mains.top().Scene
	assert.NotEqual(t, b.Scene, d, "the dialog is not open")
	var texts []string
	d.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if tf, ok := cw.(*TextField); ok {
			texts = append(texts, tf.Text())
		}
		return tree.Continue
	})
	assert.Equal(t, []string{"old-name.txt"}, texts)
	d.Close()
	b.AsyncUnlock()
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// A function with a single Filename argument opens the file picker in its own
// window; accepting it with the OK button calls the function with the file.
func TestCallFuncFilenameOK(t *testing.T) {
	skipOnWeb(t, "there is one window")
	testCallFuncFilename(t, false)
}

// The same, with the function button in a menu, as in the Save menus of
// plots and network views: the menu is closed (and deleted) when the
// button is clicked, before the file picker is accepted.
func TestCallFuncFilenameMenu(t *testing.T) {
	skipOnWeb(t, "there is one window")
	testCallFuncFilename(t, true)
}

func testCallFuncFilename(t *testing.T, menu bool) {
	defer TrackWindows()()
	a := NewBody()
	want := filepath.Join(t.TempDir(), "weights.wts.gz")
	got := make(chan string, 1)
	save := func(filename Filename) { got <- string(filename) }
	var fb *FuncButton
	var mb *Button
	if menu {
		mb = NewButton(a).SetText("Weights").SetMenu(func(m *Scene, pos image.Point) {
			NewFuncButton(m).SetFunc(save)
		})
	} else {
		fb = NewFuncButton(a).SetFunc(save)
	}
	a.runAndShowNewWindow()
	rwa := a.Scene.RenderWindow()

	a.AsyncLock()
	if menu {
		mb.Send(events.Click)
	} else {
		fb.CallFunc()
	}
	a.AsyncUnlock()
	a.waitNoEvents(rwa)
	if menu {
		a.AsyncLock()
		ms := rwa.mains.top().popups.top().Scene
		var mfb *FuncButton
		ms.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if f, ok := cw.(*FuncButton); ok {
				mfb = f
			}
			return tree.Continue
		})
		if mfb == nil {
			a.AsyncUnlock()
			t.Fatal("no func button in the menu")
		}
		mfb.Send(events.Click)
		a.AsyncUnlock()
		a.waitNoEvents(rwa)
	}
	time.Sleep(200 * time.Millisecond)

	var dw *renderWindow
	for _, w := range AllRenderWindows.Windows() {
		if w != rwa {
			dw = w
		}
	}
	if dw == nil {
		t.Fatal("no file picker window")
	}
	d := dw.mains.top().Scene
	rc := d.renderContext()
	rc.Lock()
	var fp *FilePicker
	var ok *Button
	d.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if f, isfp := cw.(*FilePicker); isfp {
			fp = f
		}
		if b, isb := cw.(*Button); isb && b.Text == "OK" {
			ok = b
		}
		return tree.Continue
	})
	if fp == nil || ok == nil {
		rc.Unlock()
		t.Fatalf("file picker %v, OK %v", fp != nil, ok != nil)
	}
	fp.SetFilename(want)
	fp.selectField.SetText(filepath.Base(want))
	ok.Send(events.Click)
	rc.Unlock()

	select {
	case g := <-got:
		if g != want {
			t.Errorf("called with %q, want %q", g, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the function was not called")
	}
}
