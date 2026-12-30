// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/keymap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestList(t *testing.T) {
	b := NewBody()
	NewList(b).SetSlice(&[]int{1, 3, 5})
	AssertRender(t, b, "list/basic")
}

func TestListScroll(t *testing.T) {
	b := NewBody()
	NewList(b).SetSlice(&[]int{1, 3, 5, 8, 10, 20, 50})
	AssertRender(t, b, "list/scroll")
}

func TestListStrings(t *testing.T) {
	b := NewBody()
	NewList(b).SetSlice(&[]string{"a", "b", "c", "d", "e", "f", "g"})
	AssertRender(t, b, "list/strings")
}

func TestListReadOnly(t *testing.T) {
	b := NewBody()
	NewList(b).SetSlice(&[]int{1, 3, 5}).SetReadOnly(true)
	AssertRender(t, b, "list/read-only")
}

// TestListEventsBeforeGrid tests that the mouse events of a list before
// its grid is made, as before it is first rendered, do nothing, instead
// of crashing.
func TestListEventsBeforeGrid(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	require.Nil(t, ls.ListGrid, "not made yet")
	for _, typ := range []events.Types{events.MouseMove, events.MouseDrag, events.DoubleClick} {
		assert.NotPanics(t, func() {
			ls.HandleEvent(events.NewMouse(typ, events.Left, image.Pt(5, 5), 0))
		}, typ.String())
	}
}

// TestListDropIndex checks that [ListBase.setDropSliceRow] highlights the row
// of the item, as selected and hovered, until it is unset.
func TestListDropIndex(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	RenderImage(b, Locked(b, func() {
		lg := ls.ListGrid
		cell := func(row int) Widget {
			w, _ := ls.gridRowFirstWidget(row)
			return w
		}
		assert.Equal(t, lg.bgStripe, lg.ChildBackground(cell(1)))
		ls.setDropSliceRow(1)
		assert.Equal(t, lg.bgHoverSelectStripe, lg.ChildBackground(cell(1)))
		assert.Equal(t, lg.Styles.ActualBackground, lg.ChildBackground(cell(0)))
		ls.setDropSliceRow(-1)
		assert.Equal(t, lg.bgStripe, lg.ChildBackground(cell(1)))
	}))
}

// TestListHoverStripes tests that the background of a hovered row is not like
// that of a zebra stripe, in light and dark mode, for any weight of the stripes:
// it has the hue of the select color.
func TestListHoverStripes(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	RenderImage(b, Locked(b, func() {
		stripes, dark := AppearanceSettings.ZebraStripes, matcolor.SchemeIsDark
		defer func() {
			AppearanceSettings.ZebraStripes = stripes
			colors.SetScheme(dark)
		}()
		lg := ls.ListGrid
		// blueness is how much more blue than red there is in the color
		blueness := func(img image.Image) int {
			c := colors.ToUniform(img)
			return int(c.B) - int(c.R)
		}
		for _, dk := range []bool{false, true} {
			colors.SetScheme(dk)
			b.Scene.Update()
			for _, z := range []float32{0, 30, 40, 100} {
				AppearanceSettings.ZebraStripes = z
				lg.lastBackground = nil
				lg.updateBackgrounds()
				assert.Greater(t, blueness(lg.bgHover), blueness(lg.bgStripe)+10, "dark %v stripes %g", dk, z)
				assert.Greater(t, blueness(lg.bgHoverStripe), blueness(lg.bgStripe)+10, "dark %v stripes %g", dk, z)
				assert.NotEqual(t, lg.bgSelect, lg.bgHover)
			}
		}
	}))
}

// TestListPasteMenu tests the menu for pasting copied elements of a list:
// assigning, and inserting before and after an element.
func TestListPasteMenu(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	RenderImage(b, Locked(b, func() {
		ls.selectSliceRowEvent(2, events.SelectOne)
		md := ls.CopySelectToMime()
		require.Len(t, md, 1)
		done := 0
		menu := func() *Scene {
			m := NewScene()
			ls.makePasteMenu(m, image.Point{}, md, 0, events.DropCopy, func() { done++ })
			return m
		}
		ButtonByText(menu(), "Insert before").Send(events.Click)
		assert.Equal(t, []string{"c", "a", "b", "c"}, sl)
		ButtonByText(menu(), "Insert after").Send(events.Click)
		assert.Equal(t, []string{"c", "c", "a", "b", "c"}, sl)
		ButtonByText(menu(), "Assign to").Send(events.Click)
		assert.Equal(t, "c", sl[0])
		assert.Equal(t, 3, done)
		assert.NotNil(t, ButtonByText(menu(), "Cancel"))

		m := NewScene()
		ls.makePasteMenu(m, image.Point{}, md, 0, events.DropMove, nil)
		assert.Nil(t, ButtonByText(m, "Assign to"), "no assigning for a move")

		// pasting from the clipboard shows the menu
		ls.selectSliceRowEvent(1, events.SelectOne)
		ls.copyIndexes(false)
		ls.pasteSliceRow(0)
	}))
}

// TestListDragDrop tests dragging elements of a list and dropping them on
// another one, which moves them, as chosen in the drop menu.
func TestListDragDrop(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c", "d"}
	ls := NewList(b).SetSlice(&sl)
	RenderImage(b, Locked(b, func() {
		ls.selectSliceRowEvent(0, events.SelectOne)
		md := ls.CopySelectToMime()
		de := &events.DragDrop{DropMod: events.DropMove, Data: md, Source: ls.This}
		de.Typ = events.Drop
		w, ok := ls.gridRowFirstWidget(2) // the row of c
		require.True(t, ok)
		de.Where = w.Geom.TotalBBox.Min.Add(image.Pt(2, 2))
		idx, ok := ls.sliceRowFromPos(de.Where.Y)
		require.True(t, ok)
		assert.Equal(t, 2, idx)

		ls.draggedIndexes = []int{0} // as set by dragStart
		ls.shiftDraggedIndexes(idx)
		assert.Equal(t, []int{0}, ls.draggedIndexes, "before the drop, so not moved")
		m := NewScene()
		ls.makePasteMenu(m, image.Point{}, md, idx, de.DropMod, func() { ls.dropFinalize(de) })
		ButtonByText(m, "Insert after").Send(events.Click)
		assert.Equal(t, []string{"b", "c", "a", "d"}, sl, "moved after c")

		// a drop with no data does nothing
		ls.dragDrop(&events.DragDrop{})
		var empty mimedata.Mimes
		assert.Empty(t, ls.fromMimeData(empty))
	}))
}

// TestTreePasteMenu tests the menu for pasting copied tree nodes, and
// dropping a dragged node, which moves it.
func TestTreePasteMenu(t *testing.T) {
	b, root := newTestTree()
	RenderImage(b, Locked(b, func() {
		a := treeNode(root, "a")
		a.SelectEvent(events.SelectOne)
		var md mimedata.Mimes
		a.MimeData(&md)
		menu := func(tr *Tree, fun func()) *Scene {
			m := NewScene()
			mod := events.DropCopy
			if fun != nil {
				mod = events.DropMove
			}
			tr.makePasteMenu(m, image.Point{}, md, mod, fun)
			return m
		}
		c := treeNode(root, "c")
		ButtonByText(menu(c, nil), "Insert After").Send(events.Click)
		assert.Equal(t, 4, root.NumChildren())
		ButtonByText(menu(c, nil), "Insert Before").Send(events.Click)
		assert.Equal(t, 5, root.NumChildren())
		ButtonByText(menu(c, nil), "Add to Children").Send(events.Click)
		assert.Equal(t, 1, c.NumChildren())
		b1 := treeNode(root, "b1")
		ButtonByText(menu(b1, nil), "Assign To").Send(events.Click)
		assert.Equal(t, 2, b1.NumChildren(), "the children of a")
		assert.Nil(t, ButtonByText(menu(root, nil), "Insert Before"), "not for the root")

		// a drop of a moved node deletes its source after the paste
		n := root.NumChildren()
		aName := a.Name
		bb := treeNode(root, "b")
		de := &events.DragDrop{DropMod: events.DropMove, Data: md, Source: a.This}
		de.Typ = events.Drop
		ButtonByText(menu(bb, func() { bb.DropFinalize(de) }), "Insert After").Send(events.Click)
		assert.Equal(t, n, root.NumChildren(), "moved: added and deleted")
		assert.NotContains(t, root.Children, a.This, "the source is deleted")
		assert.Equal(t, bb.IndexInParent()+1, root.ChildByName(aName, 0).AsTree().IndexInParent(), "moved after b, keeping its name")

		c.SelectEvent(events.SelectOne)
		var cmd mimedata.Mimes
		c.MimeData(&cmd)
		cde := &events.DragDrop{DropMod: events.DropCopy, Data: cmd, Source: c.This}
		cde.Typ = events.Drop
		bb.DragDrop(cde) // shows the menu
		bb.dropExternal(cmd, events.DropCopy)
	}))
}

// dropMenuAfterDrag drags from the value of row 0 to row 2 of the given
// list, with mouse events in its window, and returns whether the drop menu
// appeared.
func dropMenuAfterDrag(_ *testing.T, b *Body, lb *ListBase) bool {
	prev := DynamicsSettings.DragStartTime
	DynamicsSettings.DragStartTime = 0
	defer func() { DynamicsSettings.DragStartTime = prev }()
	got := false
	RenderImage(b, func() {
		b.AsyncLock()
		nw, idx := lb.This.(Lister).RowWidgetNs()
		from := lb.ListGrid.Child(idx).(Widget).AsWidget().Geom.TotalBBox.Min.Add(image.Pt(3, 3))
		to := lb.ListGrid.Child(2*nw + idx).(Widget).AsWidget().Geom.TotalBBox.Min.Add(image.Pt(3, 3))
		b.AsyncUnlock()
		DragMouse(b, from, to)
	}, Locked(b, func() {
		for _, sc := range Popups(b) {
			if ButtonByText(sc, "Insert after") != nil {
				got = true
			}
		}
	}))
	return got
}

// TestListRowDrag tests that dragging a row of a list or a table by its
// value (not its index, which is not shown by default) drops it, with a
// menu (#1553).
func TestListRowDrag(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c", "d"}
	assert.True(t, dropMenuAfterDrag(t, b, NewList(b).SetSlice(&sl)), "list")
	b = NewBody()
	langs := []language{{"Go", 10}, {"Python", 5}, {"C", 3}, {"D", 1}}
	tb := NewTable(b).SetSlice(&langs)
	assert.True(t, dropMenuAfterDrag(t, b, &tb.ListBase), "table")
}

// listMenu returns the context menu of the given list.
func listMenu(lb *ListBase) *Scene {
	m := NewScene()
	lb.contextMenu(m, image.Point{})
	return m
}

// TestListContextMenu tests the actions of the context menu of an
// editable list and of a read-only one.
func TestListContextMenu(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "list/context-menu", Locked(b, func() {
		click := func(text string) {
			t.Helper()
			bt := ButtonByText(listMenu(ls), text)
			require.NotNil(t, bt, text)
			bt.Send(events.Click)
		}
		ls.selectSliceRowEvent(1, events.SelectOne)
		click("Add row")
		assert.Equal(t, []string{"a", "b", "", "c"}, sl)
		assert.Equal(t, 2, ls.selectedSliceRow, "the new row")
		click("Delete row")
		assert.Equal(t, []string{"a", "b", "c"}, sl)

		ls.selectSliceRowEvent(0, events.SelectOne)
		click("Duplicate")
		assert.Equal(t, []string{"a", "a", "b", "c"}, sl)
		ls.selectSliceRowEvent(1, events.SelectOne)
		click("Cut")
		assert.Equal(t, []string{"a", "b", "c"}, sl)
		ls.selectSliceRowEvent(2, events.SelectOne)
		click("Copy")
		click("Paste") // shows the paste menu
		click("Toggle indexes")
		assert.True(t, ls.ShowIndexes)

		ls.SetReadOnly(true)
		m := listMenu(ls)
		assert.Nil(t, ButtonByText(m, "Add row"), "read-only")
		ButtonByText(m, "Copy").Send(events.Click)
		ButtonByText(m, "Toggle indexes").Send(events.Click)
		assert.False(t, ls.ShowIndexes)
	}))
}

// TestListBindSelect tests a read-only selection list: the bound index,
// navigating with keys, the initially selected value, and toggling the
// selection of a row.
func TestListBindSelect(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	ls := NewList(b).SetSlice(&sl)
	ls.SetSelectedValue("c")
	sel := -1
	changes := 0
	ls.BindSelect(&sel)
	ls.OnChange(func(e events.Event) { changes++ })
	assert.True(t, ls.IsReadOnly())
	AssertRender(t, b, "list/bind-select", Locked(b, func() {
		assert.Equal(t, 2, ls.selectedSliceRow, "the selected value")
		assert.Nil(t, ls.SelectedValue)

		SendKeyFunction(ls, keymap.MoveDown)
		assert.Equal(t, 3, sel)
		SendKeyFunction(ls, keymap.MoveUp)
		assert.Equal(t, 2, sel)
		SendKeyFunction(ls, keymap.PageDown)
		assert.Greater(t, sel, 2)
		pg := sel
		SendKeyFunction(ls, keymap.PageUp)
		assert.Less(t, sel, pg)
		ls.selectSliceRowEvent(0, events.SelectOne)
		SendKeyFunction(ls, keymap.MoveUp)
		assert.Equal(t, 0, sel, "at the start")
		assert.Positive(t, changes)
		// accepting sends a double click, which is ignored without a
		// position on a row
		SendKeyFunction(ls, keymap.Accept)

		ls.ReadOnlyMultiSelect = true
		SendKeyFunction(ls, keymap.MoveDown) // with the editable key navigation
		assert.Equal(t, 1, sel)
		ls.selectSliceRowEvent(0, events.SelectOne)
		ls.selectSliceRowEvent(1, events.ExtendOne)
		assert.Equal(t, []int{0, 1}, ls.selectedSliceRowsList(reflectx.Ascending))
		ls.selectSliceRowEvent(1, events.ExtendOne)
		assert.Equal(t, []int{0}, ls.selectedSliceRowsList(reflectx.Ascending), "toggled off")
		ls.selectSliceRowEvent(0, events.Unselect)
		assert.Empty(t, ls.selectedSliceRowsList(reflectx.Ascending))
		assert.Nil(t, ls.TextRunes())
		assert.Equal(t, &ls.Slice, ls.WidgetValue())
	}))
	idx, ok := sliceIndexByValue(&sl, "z")
	assert.False(t, ok)
	assert.Equal(t, -1, idx)
}

// TestListKeyNavigation tests moving and extending the selection of a
// list with the keyboard.
func TestListKeyNavigation(t *testing.T) {
	b := NewBody()
	sl := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19}
	ls := NewList(b).SetSlice(&sl)
	sel := func() []int { return ls.selectedSliceRowsList(reflectx.Ascending) }
	AssertRender(t, b, "list/key-navigation", Locked(b, func() {
		ls.selectSliceRowEvent(0, events.SelectOne)
		SendKeyFunction(ls, keymap.MoveDown)
		SendKeyFunction(ls, keymap.MoveDown)
		assert.Equal(t, 2, ls.selectedSliceRow)
		SendKeyFunction(ls, keymap.MoveUp)
		assert.Equal(t, []int{1}, sel())

		SendKeyFunction(ls, keymap.PageDown)
		assert.Greater(t, ls.selectedSliceRow, 2, "page down moves by the visible rows")
		pg := ls.selectedSliceRow
		SendKeyFunction(ls, keymap.PageUp)
		assert.Less(t, ls.selectedSliceRow, pg)

		ls.selectSliceRowEvent(3, events.SelectOne)
		SendKey(ls, 0, key.CodeDownArrow, key.Shift)
		SendKey(ls, 0, key.CodeDownArrow, key.Shift)
		assert.Equal(t, []int{3, 4, 5}, sel(), "shift extends the selection")

		SendKeyFunction(ls, keymap.CancelSelect)
		assert.Empty(t, sel())
		SendKeyFunction(ls, keymap.SelectAll)
		assert.Len(t, sel(), len(sl))

		ls.selectSliceRowEvent(0, events.SelectOne)
		SendKeyFunction(ls, keymap.SelectMode)
		assert.True(t, ls.SelectMode)
		SendKeyFunction(ls, keymap.MoveDown)
		assert.Equal(t, []int{0, 1}, sel(), "select mode extends the selection")
	}))
}

// TestListInsertDelete tests inserting and deleting elements of a list,
// with the selection following the change.
func TestListInsertDelete(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c"}
	ls := NewList(b).SetSlice(&sl)
	changes := 0
	ls.OnChange(func(e events.Event) { changes++ })
	AssertRender(t, b, "list/insert-delete", Locked(b, func() {
		ls.selectSliceRowEvent(1, events.SelectOne)
		SendKeyFunction(ls, keymap.InsertAfter)
		assert.Equal(t, []string{"a", "b", "", "c"}, sl)
		assert.Equal(t, 2, ls.selectedSliceRow)

		SendKeyFunction(ls, keymap.Insert)
		assert.Equal(t, []string{"a", "b", "", "", "c"}, sl)

		ls.NewAt(-1)
		assert.Equal(t, 6, len(sl), "-1 appends")
		assert.Equal(t, 5, ls.selectedSliceRow)

		ls.selectSliceRowEvent(4, events.SelectOne)
		ls.DeleteAt(2)
		assert.Equal(t, []string{"a", "b", "", "c", ""}, sl)
		assert.Equal(t, []int{3}, ls.selectedSliceRowsList(reflectx.Ascending), "the selection moves up")
		ls.DeleteAt(10)
		ls.DeleteAt(-1)
		assert.Len(t, sl, 5, "out of range deletes do nothing")
		assert.Greater(t, changes, 0)
	}))
}

// TestListArrayFixed tests that an array, which has a fixed size,
// cannot have elements inserted or deleted.
func TestListArrayFixed(t *testing.T) {
	b := NewBody()
	arr := [3]int{1, 2, 3}
	ls := NewList(b).SetSlice(&arr)
	AssertRender(t, b, "list/array", Locked(b, func() {
		ls.NewAt(0)
		ls.DeleteAt(0)
		assert.Equal(t, [3]int{1, 2, 3}, arr)
	}))
}

// TestListCopyPaste tests copying, cutting, duplicating, and pasting
// the elements of a list, through the clipboard.
func TestListCopyPaste(t *testing.T) {
	b := NewBody()
	sl := []string{"a", "b", "c", "d"}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "list/copy-paste", Locked(b, func() {
		ls.selectSliceRowEvent(0, events.SelectOne)
		ls.selectSliceRowEvent(2, events.ExtendOne)
		SendKeyFunction(ls, keymap.Copy)
		md := ls.Clipboard().Read([]string{ls.MimeDataType()})
		assert.Len(t, md, 2)

		ls.PasteAtIndex(md, 4)
		assert.Equal(t, []string{"a", "b", "c", "d", "a", "c"}, sl)
		ls.PasteAtIndex(md, 1)
		assert.Equal(t, []string{"a", "a", "c", "b", "c", "d", "a", "c"}, sl)
		ls.PasteAssign(md, 7)
		assert.Equal(t, "a", sl[7], "assigns the first element")

		ls.selectSliceRowEvent(3, events.SelectOne)
		ls.selectSliceRowEvent(5, events.ExtendOne)
		ls.cutIndexes()
		assert.Equal(t, []string{"a", "a", "c", "c", "a", "a"}, sl)
		md = ls.Clipboard().Read([]string{ls.MimeDataType()})
		assert.Equal(t, 2, len(md))

		ls.selectSliceRowEvent(2, events.SelectOne)
		SendKeyFunction(ls, keymap.Duplicate)
		assert.Equal(t, []string{"a", "a", "c", "c", "c", "a", "a"}, sl)
	}))
}

// TestListSearch tests searching the elements of a list.
func TestListSearch(t *testing.T) {
	b := NewBody()
	sl := []string{"apple", "banana", "cherry", "grape"}
	ls := NewList(b).SetSlice(&sl)
	ls.SetReadOnly(true)
	AssertRender(t, b, "list/search", Locked(b, func() {
		res := SearchWidgets(b, "AP", IgnoreCase)
		assert.Equal(t, 2, res.Len(), "apple, grape")
		assert.Len(t, res, 1, "the list handles the search of all of its elements")
		r, i := res.AtIndex(1)
		assert.NotNil(t, r)
		assert.Equal(t, 1, i, "the local index in the matches of the list")
		r, i = res.AtIndex(5)
		assert.Nil(t, r)
		assert.Equal(t, -1, i)
		SearchHighlight(b, res)
		SearchSelect(res, 1, SelectSet)
		// highlights returns the highlights of the value widget of grape.
		highlights := func() int {
			n := -1
			ls.ListGrid.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
				if tf, ok := cw.(*TextField); ok && string(tf.TextRunes()) == "grape" {
					n = len(tf.highlights)
				}
				return true
			})
			return n
		}
		require.Equal(t, 1, highlights())
		SearchHighlight(b, nil)
		assert.Equal(t, 0, highlights(), "reset")
	}))
}
