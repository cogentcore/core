// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/base/profile"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInspectorTreeWidth tests that the nodes of the tree of an inspector
// are as wide as its panel, so that long names are not cut short.
func TestInspectorTreeWidth(t *testing.T) {
	inspected := NewBody()
	NewText(inspected).SetName("a-text-with-a-long-name-that-is-not-cut-short-anymore")
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(1200), units.Dp(600)) })
	is := NewInspector(b)
	is.SetRoot(inspected)
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		var frame *Frame
		var node *Tree
		is.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if f, ok := cw.(*Frame); ok && f.Name == "tree-frame" {
				frame = f
			}
			if tr, ok := cw.(*Tree); ok && tr.SyncNode != nil && tr.SyncNode.AsTree().Name == "a-text-with-a-long-name-that-is-not-cut-short-anymore" {
				node = tr
			}
			return tree.Continue
		})
		require.NotNil(t, frame)
		require.NotNil(t, node)
		em := frame.Styles.UnitContext.Dots(units.UnitEm)
		assert.Greater(t, node.Geom.Size.Actual.Total.X, 20*em, "wider than the old limit of 20em")
		assert.InDelta(t, frame.Geom.Size.Actual.Content.X, node.Geom.Size.Actual.Total.X, float64(frame.Geom.Size.Actual.Content.X/4), "about as wide as its panel")
	})
}

// TestInspectorTreeNodeSaveOpen tests finding the tree node of the
// inspector for a selected widget (for a part, its widget, not the root),
// toggling the selection mode, and saving and opening the tree.
func TestInspectorTreeNodeSaveOpen(t *testing.T) {
	skipOnWeb(t, "it saves the tree in a file of a temporary directory")
	inspected := NewBody()
	tr := NewTree(inspected).SetText("inspected tree") // a tree has parts
	NewText(inspected).SetText("text")
	b := NewBody()
	is := NewInspector(b)
	is.SetRoot(inspected)
	RenderImage(b, Locked(b, func() {
		tv := is.treeNodeOf(tr)
		require.NotNil(t, tv)
		assert.Same(t, tr.This, tv.SyncNode)
		inspected.Update() // makes the parts of the tree
		require.NotNil(t, tr.Parts)
		part := tr.Parts.Child(0).(Widget)
		tv = is.treeNodeOf(part)
		require.NotNil(t, tv, "the widget of the part")
		assert.Same(t, tr.This, tv.SyncNode, "the tree that has the part, not the root")
		assert.Nil(t, is.treeNodeOf(NewText()), "not in the inspected tree")

		is.toggleSelectionMode() // not a scene: nothing
		fn := Filename(filepath.Join(t.TempDir(), "tree.json"))
		require.NoError(t, is.saveAs(fn))
		assert.Equal(t, fn, is.filename)
		require.NoError(t, is.save())
		assert.Error(t, is.open(Filename(filepath.Join(t.TempDir(), "missing.json"))))
	}))
}

// TestInspectorSelectElement tests selecting a widget of a window by
// clicking it in the selection mode of an inspector of the window, in
// which the boxes of the widgets are rendered, and the toolbar and the
// window of an inspector.
func TestInspectorSelectElement(t *testing.T) {
	skipOnWeb(t, "it inspects a window from the window of an inspector")
	b := NewBody()
	target := NewButton(b).SetText("Target")
	b.runAndShowNewWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()

	ib := NewBody()
	makeInspector(ib, b.Scene)
	var is *Inspector
	RenderImage(ib, Locked(ib, func() {
		is = tree.ChildByType[*Inspector](ib)
		require.NotNil(t, ButtonByText(ib.Scene, "Select element"), "the toolbar")
		is.toggleSelectionMode()
	}), func() {
		// the selection mode is turned on in the window of the scene
		require.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return b.Scene.renderBBoxes
		}, 5*time.Second, 10*time.Millisecond)
		b.AsyncLock()
		b.Scene.NeedsRender() // with the boxes of the widgets
		bb := target.Geom.TotalBBox
		b.AsyncUnlock()
		time.Sleep(100 * time.Millisecond)
		p := bb.Min.Add(bb.Max).Div(2)
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, p, 0)
		ev.MouseButton(events.MouseUp, events.Left, p, 0)
		assert.Eventually(t, func() bool {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return !b.Scene.renderBBoxes
		}, 5*time.Second, 10*time.Millisecond, "the selection mode ends with the click")
	}, Locked(ib, func() {
		// the deepest widget clicked, the button or its text, is selected
		sels := is.treeWidget.GetSelectedNodes()
		require.Len(t, sels, 1)
		sn := sels[0].AsCoreTree().SyncNode
		assert.True(t, sn == tree.Node(target) || sn.AsTree().Parent == tree.Node(target), "%v", sn)
	}))
}

// TestInspectorWindowProfile tests opening an inspector window, which is
// recycled for the same tree, and toggling profiling.
func TestInspectorWindowProfile(t *testing.T) {
	skipOnWeb(t, "it opens an inspector window, and profiles in files")
	closeWindows := TrackWindows()
	defer closeWindows()
	b := NewBody("inspected")
	NewText(b).SetText("Inspect me")
	// inspectors returns the number of inspector windows of the body (by
	// title, as other windows can open and close meanwhile)
	inspectors := func() int {
		n := 0
		for _, w := range AllRenderWindows.windows() {
			if w.title == "Inspector: inspected" {
				n++
			}
		}
		return n
	}
	RenderImage(b, Locked(b, func() {
		InspectorWindow(b)
	}), func() {
		require.Eventually(t, func() bool { return inspectors() == 1 }, 5*time.Second, 10*time.Millisecond)
	}, Locked(b, func() {
		InspectorWindow(b) // recycled
	}), func() {
		time.Sleep(100 * time.Millisecond)
		assert.Equal(t, 1, inspectors(), "recycled")
	})

	closeWindows() // rendering uses the state of profiling
	t.Chdir(t.TempDir())
	ProfileToggle()
	assert.True(t, profile.Profiling)
	ProfileToggle()
	assert.False(t, profile.Profiling)
	for _, f := range []string{"cpu.prof", "mem.prof"} {
		_, err := os.Stat(filepath.Join(".", f))
		assert.NoError(t, err, f)
	}
}

// TestAsyncLockBeforeShown tests that the AsyncLock of a widget whose
// scene is not shown yet waits until it is shown.
func TestAsyncLockBeforeShown(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("later")
	locked := make(chan bool, 1)
	go func() {
		tx.AsyncLock()
		locked <- true
		tx.AsyncUnlock()
	}()
	time.Sleep(50 * time.Millisecond)
	assert.Zero(t, len(locked), "not shown yet") // (goscript has no reflect Len of a channel)
	RenderImage(b, func() {
		select {
		case <-locked:
		case <-time.After(5 * time.Second):
			t.Error("not locked when shown")
		}
	})
}

// TestInspectorWindowSharesLock tests that the window of an inspector
// shares the lock of the window that it inspects, as it reads and edits
// its widgets in its own goroutine (#1327).
func TestInspectorWindowSharesLock(t *testing.T) {
	skipOnWeb(t, "it opens an inspector window")
	defer TrackWindows()()
	b := NewBody("shared-lock")
	NewText(b).SetText("Inspect me")
	b.runAndShowNewWindow()
	defer func() {
		b.AsyncLock()
		b.Close()
		b.AsyncUnlock()
	}()
	b.AsyncLock()
	InspectorWindow(b)
	b.AsyncUnlock()
	var iw *renderWindow
	require.Eventually(t, func() bool {
		for _, w := range AllRenderWindows.windows() {
			if w.title == "Inspector: shared-lock" {
				iw = w
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond)
	assert.Same(t, b.Scene.renderContext().Mutex, iw.renderContext().Mutex)
	b.AsyncLock()
	iw.mains.top().Scene.Close()
	b.AsyncUnlock()
}
