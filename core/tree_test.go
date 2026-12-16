// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/events"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTree(t *testing.T) {
	b := NewBody()

	fr := NewFrame()
	NewButton(fr)
	NewText(fr)
	NewButton(NewFrame(fr))

	NewTree(b).SyncTree(fr)
	AssertRender(t, b, "tree/basic")
}

func TestTreeReadOnly(t *testing.T) {
	b := NewBody()

	fr := NewFrame()
	NewButton(fr)
	NewText(fr)
	NewButton(NewFrame(fr))

	NewTree(b).SyncTree(fr).SetReadOnly(true)
	AssertRender(t, b, "tree/read-only")
}

func TestTreeDuplicate(t *testing.T) {
	b := NewBody()
	root := NewTree(b).SetText("root")
	a := NewTree(root).SetText("a")
	a1 := NewTree(a).SetText("a1")
	NewTree(a1).SetText("a1x")
	NewTree(a).SetText("a2")
	NewTree(root).SetText("b")

	// The duplicate is checked once its events are handled, before the
	// window is closed and the tree destroyed.
	AssertRender(t, b, "tree/duplicate", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		a.Duplicate()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		if n := root.NumChildren(); n != 3 {
			t.Fatalf("root has %d children after Duplicate, want 3", n)
		}
		dup := AsTree(root.Child(1))
		if dup == a || dup.Name != a.Name+"_Copy" {
			t.Fatalf("duplicate is %q, want a new node named %q", dup.Name, a.Name+"_Copy")
		}
		if dup.Parent != root.This {
			t.Errorf("duplicate parent is %v, want root", dup.Parent)
		}
		if dup.NumChildren() != 2 || AsTree(dup.Child(0)).NumChildren() != 1 {
			t.Fatalf("duplicate structure differs from the original")
		}
		if AsTree(dup.Child(0)).Child(0) == AsTree(a.Child(0)).Child(0) {
			t.Errorf("duplicate shares children with the original")
		}
		dup.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if cwb.Scene != b.Scene {
				t.Errorf("node %q is not in the scene of the tree", cwb.Name)
			}
			if ct := AsTree(cw); ct != nil && ct.Root != root.This {
				t.Errorf("node %q has root %v, want the original root", ct.Name, ct.Root)
			}
			return true
		})
	})
}

// TestTreeNewNodeType tests that inserting and adding nodes adds one
// of the NewNodeType, without a dialog, for a sync tree and a tree.
func TestTreeNewNodeType(t *testing.T) {
	b := NewBody()
	fr := NewFrame()
	NewButton(fr)
	NewText(fr)
	st := NewTree(b).SyncTree(fr)
	st.NewNodeType = types.For[Text]()
	root := NewTree(b).SetText("root")
	a := NewTree(root).SetText("a")
	root.NewNodeType = types.For[Tree]()
	AssertRender(t, b, "tree/new-node-type", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		AsTree(st.Child(0)).InsertAfter()
		assert.Equal(t, 3, fr.NumChildren())
		assert.IsType(t, &Text{}, fr.Child(1))
		a.InsertBefore()
		a.AddChildNode()
		assert.Equal(t, 2, root.NumChildren())
		assert.Equal(t, 1, a.NumChildren(), "added at once, without a dialog")
	})
}

// newDnDTree returns a tree of root with children a, b, and c.
func newDnDTree() (*Body, *Tree, []*Tree) {
	b := NewBody()
	root := NewTree(b).SetText("root")
	var kids []*Tree
	for _, s := range []string{"a", "b", "c"} {
		kids = append(kids, NewTree(root).SetText(s))
	}
	return b, root, kids
}

// treeTexts returns the texts of the children of the tree.
func treeTexts(tr *Tree) []string {
	var ts []string
	for _, k := range tr.Children {
		if kt := AsTree(k); kt != nil {
			ts = append(ts, kt.Text)
		}
	}
	return ts
}

// rowCenter returns the window position of the middle of the row of a tree
// node (its parts), not including its children.
func rowCenter(tr *Tree) image.Point {
	bb := tr.Parts.Geom.TotalBBox
	return bb.Min.Add(bb.Max).Div(2)
}

// popupButton returns the button with the given text in a popup of the
// window of the body, or nil.
func popupButton(b *Body, text string) *Button {
	for _, sc := range Popups(b) {
		if bt := ButtonByText(sc, text); bt != nil {
			return bt
		}
	}
	return nil
}

// TestTreeDragDrop tests dragging a node of a tree with the mouse and
// dropping a copy of it after another one, chosen in the drop menu.
func TestTreeDragDrop(t *testing.T) {
	b, root, kids := newDnDTree()
	var from, to image.Point
	AssertRender(t, b, "tree/drag-drop", Locked(b, func() {
		from, to = rowCenter(kids[0]), rowCenter(kids[2])
	}), func() {
		DragMouse(b, from, to)
	}, Locked(b, func() {
		bt := popupButton(b, "Insert After")
		require.NotNil(t, bt, "the drop menu")
		bt.Send(events.Click)
	}), Locked(b, func() {
		assert.Equal(t, []string{"a", "b", "c", "a"}, treeTexts(root), "copied after c (dragging copies by default)")
	}))
}

// TestTreePasteClipboard tests pasting a copied node through the paste menu,
// and the context menus of editable and read-only trees.
func TestTreePasteClipboard(t *testing.T) {
	b, root, kids := newDnDTree()
	AssertRender(t, b, "tree/paste-menu", Locked(b, func() {
		m := NewScene()
		kids[0].contextMenu(m, image.Point{})
		assert.NotNil(t, ButtonByText(m, "Add child"))
		assert.NotNil(t, ButtonByText(m, "Delete"))

		kids[0].SelectEvent(events.SelectOne)
		kids[0].Copy()
		kids[2].Paste()
	}), Locked(b, func() {
		bt := popupButton(b, "Add to Children")
		require.NotNil(t, bt, "the paste menu")
		bt.Send(events.Click)
	}), Locked(b, func() {
		assert.Equal(t, []string{"a"}, treeTexts(kids[2]), "pasted as a child of c")
		assert.Equal(t, []string{"a", "b", "c"}, treeTexts(root))

		root.SetReadOnly(true)
		m := NewScene()
		kids[1].contextMenu(m, image.Point{})
		assert.Nil(t, ButtonByText(m, "Delete"), "read-only")
		assert.NotNil(t, ButtonByText(m, "View"))
		assert.Nil(t, kids[1].TextRunes())
	}))
}

// newTestTree makes a tree in a new body with this structure:
//
//	root
//	  a
//	    a1
//	    a2
//	  b
//	    b1
//	  c
func newTestTree() (*Body, *Tree) {
	b := NewBody()
	root := NewTree(b).SetText("root")
	a := NewTree(root).SetText("a")
	NewTree(a).SetText("a1")
	NewTree(a).SetText("a2")
	bb := NewTree(root).SetText("b")
	NewTree(bb).SetText("b1")
	NewTree(root).SetText("c")
	return b, root
}

// treeNode returns the node of the given tree with the given label.
func treeNode(root *Tree, label string) *Tree {
	var found *Tree
	root.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if tr := AsTree(cw); tr != nil && tr.Label() == label {
			found = tr
			return false
		}
		return true
	})
	return found
}

// selectedLabels returns the labels of the selected nodes of the tree,
// in their selection order.
func selectedLabels(tr *Tree) []string {
	var labels []string
	for _, n := range tr.GetSelectedNodes() {
		labels = append(labels, n.AsCoreTree().Label())
	}
	return labels
}

// treeLabels returns the labels of all of the nodes of the tree, in order.
func treeLabels(root *Tree) []string {
	var labels []string
	root.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if tr := AsTree(cw); tr != nil {
			labels = append(labels, tr.Label())
			return true
		}
		return false
	})
	return labels
}

// TestTreeKeyNavigation tests moving the selection with the arrow, page,
// home, and end keys, and opening and closing nodes with the keyboard.
func TestTreeKeyNavigation(t *testing.T) {
	b, root := newTestTree()
	sel := func() []string { return selectedLabels(root) }
	focused := func() *Tree { return AsTree(b.Scene.Events.focus) }
	key := func(kf keymap.Functions) {
		SendKeyFunction(focused(), kf)
	}
	AssertRender(t, b, "tree/key-navigation", Locked(b, func() {
		root.SelectEvent(events.SelectOne)
		root.SetFocus()
		assert.True(t, root.IsRootSelected())
		assert.True(t, root.HasSelection())

		key(keymap.MoveDown)
		assert.Equal(t, []string{"a"}, sel())
		key(keymap.MoveDown)
		assert.Equal(t, []string{"a1"}, sel())
		key(keymap.MoveDown)
		key(keymap.MoveDown)
		assert.Equal(t, []string{"b"}, sel(), "moves out of a to its next sibling")
		key(keymap.MoveUp)
		assert.Equal(t, []string{"a2"}, sel(), "moves up into the last child of a")

		key(keymap.End)
		assert.Equal(t, []string{"c"}, sel())
		key(keymap.Home)
		assert.Equal(t, []string{"root"}, sel())
		key(keymap.PageDown)
		assert.Equal(t, []string{"c"}, sel(), "page down stops at the last node")
		key(keymap.PageUp)
		assert.Equal(t, []string{"root"}, sel(), "page up stops at the root")

		a := treeNode(root, "a")
		a.SelectEvent(events.SelectOne)
		a.SetFocus()
		key(keymap.MoveLeft)
		assert.True(t, a.Closed, "left closes")
		key(keymap.MoveDown)
		assert.Equal(t, []string{"b"}, sel(), "skips the children of a closed node")
		key(keymap.MoveUp)
		assert.Equal(t, []string{"a"}, sel())
		key(keymap.MoveRight)
		assert.False(t, a.Closed, "right opens")
		key(keymap.Enter)
		assert.True(t, a.Closed, "enter toggles")
		key(keymap.Enter)
		assert.False(t, a.Closed)
	}))
}

// TestTreeSelectExtend tests extending the selection, selecting all, and
// cancelling the selection.
func TestTreeSelectExtend(t *testing.T) {
	b, root := newTestTree()
	sel := func() []string { return selectedLabels(root) }
	AssertRender(t, b, "tree/select-extend", Locked(b, func() {
		a1 := treeNode(root, "a1")
		a1.SelectEvent(events.SelectOne)
		treeNode(root, "b1").SelectEvent(events.ExtendContinuous)
		assert.ElementsMatch(t, []string{"a1", "a2", "b", "b1"}, sel())

		treeNode(root, "c").SelectEvent(events.ExtendOne)
		assert.Len(t, sel(), 5)
		treeNode(root, "c").SelectEvent(events.ExtendOne)
		assert.Len(t, sel(), 4, "extending one toggles a selected node")

		a1.SelectEvent(events.SelectOne)
		assert.Equal(t, []string{"a1"}, sel(), "selecting a selected node of many keeps only it")

		a1.SetFocus()
		SendKeyFunction(a1, keymap.SelectAll)
		assert.Len(t, sel(), 7)
		SendKeyFunction(a1, keymap.CancelSelect)
		assert.Empty(t, sel())
		assert.False(t, root.HasSelection())
	}))
}

// TestTreeOpenCloseAll tests opening and closing all of the nodes of a
// tree, and opening the parents of a node.
func TestTreeOpenCloseAll(t *testing.T) {
	b, root := newTestTree()
	closed := func() []string {
		var labels []string
		root.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if tr := AsTree(cw); tr != nil {
				if tr.Closed && tr.HasChildren() {
					labels = append(labels, tr.Label())
				}
				return true
			}
			return false
		})
		return labels
	}
	AssertRender(t, b, "tree/close-all", Locked(b, func() {
		root.CloseAll()
		assert.Equal(t, []string{"root", "a", "b"}, closed(), "(leaves are not counted)")
		treeNode(root, "a1").OpenParents()
		assert.Equal(t, []string{"b"}, closed())
		root.OpenAll()
		assert.Empty(t, closed())
		treeNode(root, "b").ToggleClose()
		assert.Equal(t, []string{"b"}, closed())
		root.Close()
		assert.Equal(t, []string{"root", "b"}, closed())
	}))
}

// TestTreeCopyPaste tests copying nodes to the clipboard and pasting them
// before, after, and as children of other nodes, and assigning them.
func TestTreeCopyPaste(t *testing.T) {
	b, root := newTestTree()
	AssertRender(t, b, "tree/copy-paste", Locked(b, func() {
		a := treeNode(root, "a")
		a.SelectEvent(events.SelectOne)
		a.Copy()
		md := a.Clipboard().Read([]string{fileinfo.DataJSON})
		assert.Len(t, md, 2, "a path and the json of the node")

		c := treeNode(root, "c")
		c.PasteAfter(md, events.DropCopy)
		pasted := AsTree(root.Child(3))
		assert.Equal(t, []string{"root", "a", "a1", "a2", "b", "b1", "c", "a", "a1", "a2"}, treeLabels(root), "the pasted node keeps its label")
		assert.Equal(t, []string{"a"}, selectedLabels(root), "the pasted node is selected")
		assert.NotEqual(t, a.Name, pasted.Name, "the pasted node gets a unique name")

		treeNode(root, "b").PasteBefore(md, events.DropCopy)
		assert.Equal(t, 5, root.NumChildren())
		assert.Equal(t, "a", AsTree(root.Child(1)).Label(), "a copy of a")

		b1 := treeNode(root, "b1")
		b1.PasteChildren(md, events.DropCopy)
		assert.Equal(t, 1, b1.NumChildren())
		assert.Equal(t, []string{"b1", "a", "a1", "a2"}, treeLabels(b1))

		c.PasteAssign(md)
		assert.Equal(t, 2, c.NumChildren(), "assigned the children of a")
	}))
}

// TestTreeCutDelete tests cutting and deleting the selected nodes,
// with the keyboard, which the root does not allow.
func TestTreeCutDelete(t *testing.T) {
	b, root := newTestTree()
	AssertRender(t, b, "tree/cut-delete", Locked(b, func() {
		changes := 0
		root.OnChange(func(e events.Event) { changes++ })

		a := treeNode(root, "a")
		a.SelectEvent(events.SelectOne)
		treeNode(root, "c").SelectEvent(events.ExtendOne)
		a.SetFocus()
		SendKeyFunction(a, keymap.Cut)
		assert.Equal(t, []string{"root", "b", "b1"}, treeLabels(root))
		assert.Equal(t, 1, changes)
		md := root.Clipboard().Read([]string{fileinfo.DataJSON})
		assert.Len(t, md, 4, "both cut nodes are on the clipboard")

		b1 := treeNode(root, "b1")
		b1.SelectEvent(events.SelectOne)
		b1.SetFocus()
		SendKeyFunction(b1, keymap.Delete)
		assert.Equal(t, []string{"root", "b"}, treeLabels(root))
		assert.Equal(t, 2, changes)

		root.SelectEvent(events.SelectOne)
		root.Cut()
		root.DeleteSelected()
		assert.Equal(t, []string{"root", "b"}, treeLabels(root), "the root is not cut or deleted")
	}))
}

// TestTreeReadOnlyKeys tests that the editing keys do nothing in a
// read-only tree, while copy still works.
func TestTreeReadOnlyKeys(t *testing.T) {
	b, root := newTestTree()
	root.SetReadOnly(true)
	AssertRender(t, b, "tree/read-only-keys", Locked(b, func() {
		a := treeNode(root, "a")
		a.SelectEvent(events.SelectOne)
		a.SetFocus()
		a.Clipboard().Write(mimedata.NewText("none"))
		for _, kf := range []keymap.Functions{keymap.Delete, keymap.Cut, keymap.Duplicate, keymap.InsertAfter} {
			SendKeyFunction(a, kf)
		}
		assert.Len(t, treeLabels(root), 7)
		SendKeyFunction(a, keymap.Copy)
		md := a.Clipboard().Read([]string{fileinfo.DataJSON})
		assert.Len(t, md, 2)
	}))
}

// TestTreeSearch tests searching the labels of the nodes of a tree,
// highlighting the matches, and selecting one in a closed node.
func TestTreeSearch(t *testing.T) {
	b, root := newTestTree()
	AssertRender(t, b, "tree/search", Locked(b, func() {
		treeNode(root, "a").Close()
		res := SearchWidgets(b, "A", IgnoreCase)
		assert.Equal(t, 3, res.Len(), "a, a1, a2")
		assert.Len(t, res, 1, "the tree handles the search of all of its nodes")
		assert.Empty(t, SearchWidgets(b, "A", UseCase))
		SearchHighlight(b, res)
		SearchSelect(res, 2, SelectSet)
		assert.False(t, treeNode(root, "a").Closed, "selecting a match opens its parents")
	}))
}

// embedTree is a type that embeds [Tree], whose This is not the *Tree.
type embedTree struct {
	Tree
}

// TestTreeUnselectEmbedded checks that unselecting a node of a type that
// embeds [Tree] removes it from the selected nodes.
func TestTreeUnselectEmbedded(t *testing.T) {
	b := NewBody()
	root := tree.New[embedTree](b)
	root.SetText("root")
	for _, lb := range []string{"a", "b", "c"} {
		tree.New[embedTree](root).SetText(lb)
	}
	rt := &root.Tree
	RenderImage(b, Locked(b, func() {
		a, c := treeNode(rt, "a"), treeNode(rt, "c")
		a.SelectEvent(events.SelectOne)
		assert.Equal(t, []string{"a"}, selectedLabels(rt))
		a.Unselect()
		assert.Empty(t, selectedLabels(rt), "Unselect removes the node")

		a.SelectEvent(events.SelectOne)
		c.SelectEvent(events.ExtendOne)
		assert.Equal(t, []string{"a", "c"}, selectedLabels(rt))
		a.SelectEvent(events.ExtendOne) // toggles a off
		assert.Equal(t, []string{"c"}, selectedLabels(rt))
		c.UnselectEvent()
		assert.Empty(t, selectedLabels(rt))

		rt.SelectEvent(events.SelectOne)
		assert.True(t, rt.IsRootSelected())
		assert.Nil(t, rt.moveUp(events.SelectOne), "cannot move up from the root")
		assert.Nil(t, rt.moveDownSibling(events.SelectOne))
	}))
}

// TestTreeKeySelectEvents checks that keyboard moves send the select event
// on the newly selected node (as well as on the root).
func TestTreeKeySelectEvents(t *testing.T) {
	b, root := newTestTree()
	var got []string
	rootEvents := 0
	root.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		tr := AsTree(cw)
		if tr == nil {
			return false
		}
		if tr == root {
			tr.OnSelect(func(e events.Event) { rootEvents++ })
			return true
		}
		tr.OnSelect(func(e events.Event) { got = append(got, tr.Label()) })
		return true
	})
	focused := func() *Tree { return AsTree(b.Scene.Events.focus) }
	key := func(kf keymap.Functions) {
		got = nil
		rootEvents = 0
		SendKeyFunction(focused(), kf)
	}
	RenderImage(b, Locked(b, func() {
		root.SelectEvent(events.SelectOne)
		root.SetFocus()

		key(keymap.MoveDown)
		assert.Equal(t, []string{"a"}, got)
		assert.Equal(t, 1, rootEvents)
		key(keymap.MoveDown)
		assert.Equal(t, []string{"a1"}, got)
		key(keymap.MoveUp)
		assert.Equal(t, []string{"a"}, got)
		assert.Equal(t, 1, rootEvents)
		key(keymap.End)
		assert.Equal(t, []string{"c"}, got)
		key(keymap.PageUp)
		assert.Equal(t, []string{"root"}, selectedLabels(root))
		assert.Empty(t, got, "root gets only its own event")
		assert.Equal(t, 1, rootEvents)
		key(keymap.PageDown)
		assert.Equal(t, []string{"c"}, got)
		key(keymap.Home)
		assert.Empty(t, got)
		assert.Equal(t, 1, rootEvents)
	}))
}

// newSyncTestTree returns a new sync tree in a new body, of a source
// frame with a button, a text, and a frame with a button.
func newSyncTestTree() (*Body, *Frame, *Tree) {
	b := NewBody()
	src := NewFrame()
	NewButton(src).SetName("bt")
	NewText(src).SetName("tx")
	sub := NewFrame(src).SetName("sub")
	NewButton(sub).SetName("sbt")
	st := NewTree(b).SyncTree(src)
	return b, src, st
}

// childNames returns the names of the children of the given node.
func treeChildNames(n tree.Node) []string {
	var names []string
	for _, c := range n.AsTree().Children {
		names = append(names, c.AsTree().Name)
	}
	return names
}

// TestTreeSyncFind tests finding the tree nodes of source nodes, and
// the source nodes of the selected tree nodes.
func TestTreeSyncFind(t *testing.T) {
	b, src, st := newSyncTestTree()
	AssertRender(t, b, "tree/sync-find", Locked(b, func() {
		sbt := src.Child(2).AsTree().Child(0)
		tn := st.FindSyncNode(sbt)
		require.NotNil(t, tn)
		assert.Equal(t, "sbt", tn.Label())
		assert.Nil(t, st.FindSyncNode(NewButton()), "not in the tree")

		tn.SelectEvent(events.SelectOne)
		st.FindSyncNode(src.Child(0)).SelectEvent(events.ExtendOne)
		assert.ElementsMatch(t, []tree.Node{sbt, src.Child(0)}, st.selectedSyncNodes())
	}))
}

// TestTreeSyncEdit tests deleting, duplicating, and cutting nodes of a
// sync tree, which edit the source tree.
func TestTreeSyncEdit(t *testing.T) {
	b, src, st := newSyncTestTree()
	changes := 0
	st.OnChange(func(e events.Event) { changes++ })
	AssertRender(t, b, "tree/sync-edit", Locked(b, func() {
		st.FindSyncNode(src.Child(1)).DeleteNode()
		assert.Equal(t, []string{"bt", "sub"}, treeChildNames(src))
		assert.Equal(t, 2, st.NumChildren(), "resynced")

		bt := st.FindSyncNode(src.Child(0))
		bt.SelectEvent(events.SelectOne)
		bt.SetFocus()
		SendKeyFunction(bt, keymap.Duplicate)
		assert.Equal(t, []string{"bt", "bt_Copy", "sub"}, treeChildNames(src))

		st.FindSyncNode(src.Child(1)).SelectEvent(events.SelectOne)
		st.FindSyncNode(src.Child(2)).SelectEvent(events.ExtendOne)
		st.FindSyncNode(src.Child(1)).Cut()
		assert.Equal(t, []string{"bt"}, treeChildNames(src))
		md := st.Clipboard().Read([]string{fileinfo.DataJSON})
		assert.Len(t, md, 4, "a path and json for each node")

		st.FindSyncNode(src.Child(0)).SelectEvent(events.SelectOne)
		st.FindSyncNode(src.Child(0)).DeleteSelected()
		assert.Empty(t, treeChildNames(src))
		assert.Greater(t, changes, 3)
	}))
}

// TestTreeSyncPaste tests pasting copied nodes into a sync tree, which
// edits the source tree.
func TestTreeSyncPaste(t *testing.T) {
	b, src, st := newSyncTestTree()
	AssertRender(t, b, "tree/sync-paste", Locked(b, func() {
		bt := st.FindSyncNode(src.Child(0))
		bt.SelectEvent(events.SelectOne)
		bt.Copy()
		md := st.Clipboard().Read([]string{fileinfo.DataJSON})
		require.Len(t, md, 2)

		st.FindSyncNode(src.Child(1)).PasteAfter(md, events.DropCopy)
		assert.Len(t, src.Children, 4)
		assert.IsType(t, &Button{}, src.Child(2))
		assert.NotEqual(t, "bt", src.Child(2).AsTree().Name, "a unique name")

		st.FindSyncNode(src.Child(0)).PasteBefore(md, events.DropCopy)
		assert.Len(t, src.Children, 5)
		assert.Equal(t, 0, st.FindSyncNode(src.Child(0)).SyncNode.AsTree().IndexInParent())

		sub := src.ChildByName("sub", 0)
		st.FindSyncNode(sub).PasteChildren(md, events.DropCopy)
		assert.Len(t, sub.AsTree().Children, 2)
		assert.IsType(t, &Button{}, sub.AsTree().Child(1))

		tx := st.FindSyncNode(src.ChildByName("tx", 0))
		tx.PasteAssign(md)
		assert.IsType(t, &Text{}, tx.SyncNode, "assigning keeps the type of the node")
		assert.Equal(t, st.NumChildren(), len(src.Children), "resynced")
	}))
}

// TestTreeMoveKeepsName tests that moving a node within its parent by
// drag-and-drop keeps its name, in a plain and a sync tree, and that moving
// a copy of it still gives a unique name.
func TestTreeMoveKeepsName(t *testing.T) {
	// move drags a node and drops it after another one, deleting the source
	move := func(from, to *Tree, mod events.DropMods) {
		var md mimedata.Mimes
		from.MimeData(&md)
		to.PasteAfter(md, mod)
		if mod == events.DropMove {
			from.DropDeleteSource(&events.DragDrop{Data: md, DropMod: mod})
		}
	}
	_, root, kids := newDnDTree()
	for i, k := range kids {
		k.SetName([]string{"a", "b", "c"}[i])
	}
	move(kids[0], kids[2], events.DropMove)
	assert.Equal(t, []string{"b", "c", "a"}, treeChildNames(root))
	move(AsTree(root.Child(0)), AsTree(root.Child(2)), events.DropCopy)
	assert.Equal(t, "b", root.Child(0).AsTree().Name)
	assert.NotEqual(t, "b", root.Child(3).AsTree().Name, "a copy has a unique name")

	_, src, st := newSyncTestTree()
	move(st.FindSyncNode(src.Child(0)), st.FindSyncNode(src.Child(2)), events.DropMove)
	assert.Equal(t, []string{"tx", "sub", "bt"}, treeChildNames(src))
	assert.Equal(t, st.NumChildren(), len(src.Children), "resynced")

	// a sync tree of nodes that are not widgets, as for the lists of Lists
	data := tree.NewNodeBase()
	for _, nm := range []string{"a", "b", "c"} {
		tree.NewNodeBase(data).SetName(nm)
	}
	dt := NewTree(NewBody()).SyncTree(data)
	var changed [][]string // the names when changed
	dt.OnChange(func(e events.Event) {
		changed = append(changed, treeChildNames(data))
	})
	move(dt.FindSyncNode(data.Child(0)), dt.FindSyncNode(data.Child(2)), events.DropMove)
	assert.Equal(t, []string{"b", "c", "a"}, treeChildNames(data))
	assert.Equal(t, [][]string{{"b", "c", "a"}}, changed, "one change, after the source is deleted")

	changed = nil
	_, root, kids = newDnDTree()
	root.OnChange(func(e events.Event) {
		changed = append(changed, treeTexts(root))
	})
	move(kids[0], kids[2], events.DropMove)
	assert.Equal(t, [][]string{{"b", "c", "a"}}, changed, "in a plain tree too")
}
