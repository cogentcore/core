// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type language struct {
	Name   string
	Rating int
}

func (l *language) FieldWidget(field string) Value {
	if field == "Rating" {
		return NewSlider().SetMin(1).SetMax(10).SetStep(1)
	}
	return nil
}

func TestTable(t *testing.T) {
	b := NewBody()
	NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
	AssertRender(t, b, "table/basic")
}

func TestTableReadOnly(t *testing.T) {
	b := NewBody()
	NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}}).SetReadOnly(true)
	AssertRender(t, b, "table/read-only")
}

// TestTableReadOnlyFocus tests that a read-only table takes the focus when
// its rows are clicked, as they are not focusable, and that the keys then
// move the selection among them.
func TestTableReadOnlyFocus(t *testing.T) {
	b := NewBody()
	tf := NewTextField(b)
	tb := NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}, {"C", 3}})
	tb.SetReadOnly(true)
	AssertRender(t, b, "table/read-only-focus", func() {
		b.AsyncLock()
		tf.SetFocus()
		assert.True(t, tb.CanFocus())
		pt := tb.ListGrid.Child(tb.numVisibleFields + 1).(Widget).AsWidget().Geom.ContentBBox.Min.Add(image.Pt(4, 4))
		b.AsyncUnlock()
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		src.MouseButton(events.MouseUp, events.Left, pt, 0)
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.True(t, tb.ContainsFocus(), "the table has the focus")
		assert.Equal(t, 1, tb.selectedSliceRow)
		b.AsyncUnlock()
		src.Key(events.KeyDown, 0, key.CodeDownArrow, 0)
		src.Key(events.KeyUp, 0, key.CodeDownArrow, 0)
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.Equal(t, 2, tb.selectedSliceRow, "down arrow")
		tf.SetFocus()
		tb.Events().FocusNextFrom(tf) // tab into the table
		assert.True(t, tb.StateIs(states.Focused), "tab into the table, with the focus style")
		b.AsyncUnlock()
	})
}

// TestTableColumnWidths tests setting the width of a column by dragging
// the handle after its header, after holding the mouse down, and making
// it automatic again.
func TestTableColumnWidths(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(600), units.Dp(300)) })
	tb := NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
	changes := 0
	tb.OnChange(func(e events.Event) { changes++ })
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "table/column-widths", func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		dp := func(dots float32) float32 { return dots / tb.Styles.UnitContext.Dots(units.UnitDp) }
		b.AsyncLock()
		auto := tb.columnDots(0)
		hb := AsWidget(tb.header.Child(1)).Geom.TotalBBox // the handle of Name
		header := AsWidget(tb.header.Child(0)).Geom.TotalBBox
		b.AsyncUnlock()
		assert.InDelta(t, header.Dx()+hb.Dx(), int(auto+tb.ListGrid.Styles.Gap.X.Dots), 2, "the header and handle have the width of the column")

		pt := hb.Min.Add(hb.Size().Div(2))
		src.MouseButton(events.MouseDown, events.Left, pt, 0)
		// held longer than the drag start time, after which the table, which
		// is draggable, would drag, except that the handle has SlidePriority
		time.Sleep(2 * DynamicsSettings.DragStartTime)
		for i := 1; i <= 10; i++ {
			src.MouseMove(pt.Add(image.Pt(5*i, 0)))
			time.Sleep(20 * time.Millisecond)
		}
		src.MouseButton(events.MouseUp, events.Left, pt.Add(image.Pt(50, 0)), 0)
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		assert.InDelta(t, dp(auto+50), tb.ColumnWidths["Name"], 1)
		assert.InDelta(t, auto+50, tb.columnDots(0), 2, "the column has the width")
		assert.Equal(t, 1, changes, "a change at the end")
		hb = AsWidget(tb.header.Child(1)).Geom.TotalBBox
		b.AsyncUnlock()

		pt = hb.Min.Add(hb.Size().Div(2))
		for range 2 {
			src.MouseButton(events.MouseDown, events.Left, pt, 0)
			src.MouseButton(events.MouseUp, events.Left, pt, 0)
		}
		time.Sleep(300 * time.Millisecond)
		b.AsyncLock()
		assert.NotContains(t, tb.ColumnWidths, "Name", "double click for automatic")
		assert.InDelta(t, auto, tb.columnDots(0), 2)
		b.AsyncUnlock()
	})
}

// TestTableContextMenuSelect tests that a right click (a context menu) on
// a row of a read-only, multi-select table keeps the selection of several
// rows when the row is one of them, and otherwise selects only that row.
func TestTableContextMenuSelect(t *testing.T) {
	b := NewBody()
	tb := NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}, {"C", 3}})
	tb.SetReadOnly(true)
	tb.ReadOnlyMultiSelect = true
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tb.selectSliceRowEvent(0, events.SelectOne)
		tb.selectSliceRowEvent(1, events.ExtendContinuous)
	}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		rightClick := func(row int) {
			b.AsyncLock()
			n, _ := tb.RowWidgetNs()
			pt := tb.ListGrid.Child(row * n).(Widget).AsWidget().Geom.ContentBBox.Min.Add(image.Pt(4, 4))
			b.AsyncUnlock()
			src.MouseButton(events.MouseDown, events.Right, pt, 0)
			src.MouseButton(events.MouseUp, events.Right, pt, 0)
			time.Sleep(200 * time.Millisecond)
			src.Key(events.KeyDown, 0, key.CodeEscape, 0) // (closes the menu)
			src.Key(events.KeyUp, 0, key.CodeEscape, 0)
			time.Sleep(100 * time.Millisecond)
		}
		selected := func() []int {
			b.AsyncLock()
			defer b.AsyncUnlock()
			return tb.selectedSliceRowsList(reflectx.Ascending)
		}
		rightClick(1)
		assert.Equal(t, []int{0, 1}, selected(), "on a selected row")
		b.AsyncLock()
		assert.Equal(t, 1, tb.selectedSliceRow)
		b.AsyncUnlock()
		rightClick(2)
		assert.Equal(t, []int{2}, selected(), "on another row")
	})
}

// TestTableFocusShrink tests that the item of a focused text field of a
// table stays focused and visible when the table gets fewer rows, as when
// the virtual keyboard shrinks the window on mobile, with the text typed
// before and after going to it, in order, not to the item that the
// removed or rebound row shows.
func TestTableFocusShrink(t *testing.T) {
	type item struct{ Name string }
	items := make([]item, 12)
	b := NewBody()
	ht := float32(600)
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(ht))
		s.Max.Set(units.Dp(300), units.Dp(ht))
	})
	tb := NewTable(b).SetSlice(&items)
	focusedItem := func() int {
		idx, _, foc := tb.focusedCell()
		if _, ok := foc.(*TextField); !ok {
			return -1
		}
		return idx
	}
	last := 0
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		last = tb.StartSliceRow + tb.shownRows() - 2 // the last fully visible one
		tb.focusSliceRow(last)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, last, focusedItem())
		_, _, foc := tb.focusedCell()
		if tf, ok := foc.(*TextField); ok {
			tf.HandleEvent(events.NewKey(events.KeyChord, 'a', key.CodeA, 0))
			tf.HandleEvent(events.NewKey(events.KeyChord, 'b', key.CodeB, 0))
		}
		ht = 250
		b.Restyle()
		b.NeedsLayout()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Less(t, tb.VisibleRows, last, "fewer rows")
		assert.Equal(t, last, focusedItem(), "the same item is focused")
		assert.GreaterOrEqual(t, last, tb.StartSliceRow)
		assert.Less(t, last, tb.StartSliceRow+tb.VisibleRows, "in view")
		_, _, foc := tb.focusedCell()
		if tf, ok := foc.(*TextField); ok {
			tf.HandleEvent(events.NewKey(events.KeyChord, 'x', key.CodeX, 0))
		}
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		_, _, foc := tb.focusedCell()
		if tf, ok := foc.(*TextField); ok {
			tf.editDone()
		}
		assert.Equal(t, "abx", items[last].Name, "typed into the focused item, at the end")
	})
}

// TestTableRowButtonBackground tests that the buttons of the rows (see
// [Table.SetRowButton]) have the background of their own rows: that of
// the selected row only for the button of that row.
func TestTableRowButtonBackground(t *testing.T) {
	type item struct{ Name string }
	items := []item{{"a"}, {"b"}, {"c"}}
	b := NewBody()
	tb := NewTable(b).SetSlice(&items)
	tb.SetRowButton(icons.Edit, "Edit", func(item any) {})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tb.selectSliceRow(0)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		lg := tb.ListGrid
		var buttons []*Button
		for _, c := range lg.Children {
			if bt, ok := c.(*Button); ok && bt.Icon == icons.Edit {
				buttons = append(buttons, bt)
			}
		}
		if assert.GreaterOrEqual(t, len(buttons), 3) { // (and empty rows)
			sel := lg.ChildBackground(buttons[0])
			assert.Equal(t, lg.bgSelect, sel, "the selected row")
			assert.NotEqual(t, sel, lg.ChildBackground(buttons[1]), "not the selected row")
			assert.NotEqual(t, sel, lg.ChildBackground(buttons[2]), "not the selected row")
		}
	})
}

// TestTableEmptyHeader tests that the header of an empty table has the
// names of its fields, with their widths, as its cells are invisible,
// and that of a table with rows the widths of its columns.
func TestTableEmptyHeader(t *testing.T) {
	imagex.UpdateTestImagesFor(t) // the image is not compared
	b := NewBody()
	var sl []language
	tb := NewTable(b).SetSlice(&sl)
	headWidth := func(fli int) float32 {
		return AsWidget(tb.header.Child(2 * fli)).Geom.Size.Actual.Total.X
	}
	AssertRender(t, b, "table/empty-header", func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		for fli := range 2 {
			assert.Greater(t, headWidth(fli), float32(40), "the name of the field")
		}
		sl = append(sl, language{Name: "Go", Rating: 10})
		tb.Update()
	}, func() {
		// (laid out with the row, which can be after the window has
		// handled its events, as on a slower machine)
		b.AsyncLock()
		defer b.AsyncUnlock()
		b.Scene.LayoutScene()
		gap := tb.ListGrid.Styles.Gap.X.Dots
		for fli := range 2 {
			col := AsWidget(tb.ListGrid.Child(fli)).Geom.Size.Alloc.Total.X + gap
			handle := AsWidget(tb.header.Child(2*fli + 1)).Geom.Size.Actual.Total.X
			assert.Equal(t, col-handle, headWidth(fli), "the width of the column")
		}
	})
}

// keyBinding has a bit flag field, for [TestTableBitFlags].
type keyBinding struct {
	Name      string
	Modifiers key.Modifiers
}

// TestTableBitFlags tests that the switches of a bit flag field are on one
// line in a table, in a column that is wide enough for all of them to be
// checked, as the chips of checked flags are wider, with their check icons:
// checking all of the flags of a row does not change the width of the column.
func TestTableBitFlags(t *testing.T) {
	b := NewBody()
	all := key.Modifiers(0)
	for _, m := range key.ModifiersValues() {
		all.SetFlag(true, m)
	}
	some := key.Modifiers(0)
	some.SetFlag(true, key.Control, key.Shift)
	bindings := []keyBinding{{"Copy", some}, {"None", 0}}
	tb := NewTable(b).SetSlice(&bindings)
	// checks that the switches of each row are on one line, within the column
	check := func(msg string) {
		_, idxOff := tb.RowWidgetNs()
		nw, _ := tb.RowWidgetNs()
		for row := range len(bindings) {
			sw := tb.ListGrid.Child(row*nw + idxOff + 1).(*Switches)
			sb := sw.Geom.TotalBBox
			y := -1
			for _, c := range sw.Children {
				cb := AsWidget(c).Geom.TotalBBox
				if y < 0 {
					y = cb.Min.Y
				}
				assert.Equal(t, y, cb.Min.Y, "%s: row %d: %s on the same line", msg, row, AsWidget(c).Name)
				assert.LessOrEqual(t, cb.Max.X, sb.Max.X, "%s: row %d: %s within the switches", msg, row, AsWidget(c).Name)
			}
		}
	}
	AssertRender(t, b, "table/bit-flags", func() {
		b.AsyncLock()
		check("some checked")
		width := tb.columnDots(1)
		bindings[0].Modifiers = all
		bindings[1].Modifiers = all
		tb.Update()
		b.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		check("all checked")
		assert.Equal(t, width, tb.columnDots(1), "the width of the column")
	})
}

// dragRow drags the given row of the given table to the given row of the
// other given table (which can be the same), with the given modifier keys,
// by its index if they are shown, and otherwise by the gap after its first
// value, and inserts it after that row with the menu of the drop, returning
// whether the drag image showed a copy.
func dragRow(t *testing.T, b *Body, tb *Table, from int, totb *Table, to int, mods key.Modifiers) (dragCopy bool) {
	src := b.Scene.RenderWindow().SystemWindow.Events()
	b.AsyncLock()
	cell := func(tb *Table, row int) image.Rectangle {
		nw, _ := tb.RowWidgetNs()
		return tb.ListGrid.Child(row * nw).(Widget).AsWidget().Geom.TotalBBox
	}
	fb, tbb := cell(tb, from), cell(totb, to)
	b.AsyncUnlock()
	fp := fb.Min.Add(fb.Size().Div(2))
	if !tb.ShowIndexes {
		fp.X = fb.Max.X + 1 // in the gap after the value, as pressing it edits it
	}
	tp := tbb.Min.Add(tbb.Size().Div(2))
	src.MouseButton(events.MouseDown, events.Left, fp, mods)
	for i := 1; i <= 10; i++ {
		src.MouseMove(fp.Add(tp.Sub(fp).Mul(i).Div(10)))
		time.Sleep(20 * time.Millisecond)
	}
	waitDragOver(b, src, tp)
	b.AsyncLock()
	dragCopy = b.Scene.Events.dragCopy
	b.AsyncUnlock()
	src.MouseButton(events.MouseUp, events.Left, tp, mods)

	var menu *Stage
	for range 100 {
		b.AsyncLock()
		menu = b.Scene.Stage.popups.top()
		b.AsyncUnlock()
		if menu != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NotNil(t, menu, "the drop menu")
	b.AsyncLock()
	var after *Button
	menu.Scene.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if bt, ok := cw.(*Button); ok && bt.Text == "Insert after" {
			after = bt
		}
		return after == nil
	})
	require.NotNil(t, after)
	after.Send(events.Click)
	b.AsyncUnlock()
	time.Sleep(200 * time.Millisecond)
	return
}

// bindingNames returns the names of the given key bindings.
func bindingNames(b *Body, bindings []*keyBinding) []string {
	b.AsyncLock()
	defer b.AsyncUnlock()
	var names []string
	for _, kb := range bindings {
		names = append(names, kb.Name)
	}
	return names
}

// TestTableDragMoves tests dragging a row of a table by its index, with
// DragMoves, which moves it without modifier keys and copies it with
// Shift, in a table with the switches of bit flags, as in the editor of
// the list types of Cogent Lists.
func TestTableDragMoves(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(700), units.Dp(400)) })
	bindings := []*keyBinding{{"A", 0}, {"B", 0}, {"C", 0}, {"D", 0}}
	tb := NewTable(b).SetSlice(&bindings)
	tb.SetShowIndexes(true)
	tb.DragMoves = true
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "table/drag-moves", func() {
		assert.False(t, dragRow(t, b, tb, 0, tb, 2, 0), "no plus for a move")
		assert.Equal(t, []string{"B", "C", "A", "D"}, bindingNames(b, bindings), "A moved after C")
		var shift key.Modifiers
		shift.SetFlag(true, key.Shift)
		assert.True(t, dragRow(t, b, tb, 3, tb, 0, shift), "a plus for a copy")
		assert.Equal(t, []string{"B", "D", "C", "A", "D"}, bindingNames(b, bindings), "D copied after B")
	})
}

// TestTableDragShiftMoves tests moving a row of a table without indexes
// (for which its first value is the source of the drag) and without DragMoves, by dragging it with
// Shift, which moves the row that is pressed, and not the row under the
// mouse when the drag starts or the selected row, extended with Shift.
func TestTableDragShiftMoves(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(700), units.Dp(400)) })
	bindings := []*keyBinding{{"A", 0}, {"B", 0}, {"C", 0}, {"D", 0}, {"E", 0}}
	tb := NewTable(b).SetSlice(&bindings)
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "table/drag-shift-moves", func() {
		b.AsyncLock()
		tb.selectSliceRow(1) // another row is selected
		b.AsyncUnlock()
		var shift key.Modifiers
		shift.SetFlag(true, key.Shift)
		assert.False(t, dragRow(t, b, tb, 4, tb, 0, shift), "no plus for a move")
		assert.Equal(t, []string{"A", "E", "B", "C", "D"}, bindingNames(b, bindings), "E moved after A")
		assert.True(t, dragRow(t, b, tb, 3, tb, 4, 0), "a plus for a copy")
		assert.Equal(t, []string{"A", "E", "B", "C", "D", "C"}, bindingNames(b, bindings), "C copied after D")
	})
}

// TestTableDragBetween tests moving a row from one table to another,
// which deletes the row that was dragged from the first table.
func TestTableDragBetween(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(700), units.Dp(500)) })
	from := []*keyBinding{{"A", 0}, {"B", 0}, {"C", 0}, {"D", 0}}
	to := []*keyBinding{{"X", 0}, {"Y", 0}}
	ftb := NewTable(b).SetSlice(&from)
	ftb.SetShowIndexes(true)
	ftb.DragMoves = true
	ttb := NewTable(b).SetSlice(&to)
	ttb.SetShowIndexes(true)
	imagex.UpdateTestImagesFor(t) // the image is not compared
	AssertRender(t, b, "table/drag-between", func() {
		b.AsyncLock()
		ftb.selectSliceRow(3) // another row is selected
		b.AsyncUnlock()
		assert.False(t, dragRow(t, b, ftb, 1, ttb, 0, 0), "no plus for a move")
		assert.Equal(t, []string{"X", "B", "Y"}, bindingNames(b, to), "B moved after X")
		assert.Equal(t, []string{"A", "C", "D"}, bindingNames(b, from), "B deleted")
	})
}

// TestDragMovesTag tests the drag-moves:"+" struct tag, which sets
// DragMoves for the list or table of a slice opened with its button,
// as for the fields of a type in a table of types.
func TestDragMovesTag(t *testing.T) {
	var bindings []*keyBinding
	lb, ok := NewValue(&bindings, `drag-moves:"+"`).(*ListButton)
	require.True(t, ok)
	assert.True(t, lb.DragMoves)
	lb, ok = NewValue(&bindings, "").(*ListButton)
	require.True(t, ok)
	assert.False(t, lb.DragMoves, "not by default")

	// the table of the dialog of the button
	b := NewBody()
	lb = NewValue(&bindings, `drag-moves:"+"`, b).(*ListButton)
	AssertRender(t, b, "table/drag-moves-tag", func() {
		b.AsyncLock()
		lb.Send(events.Click)
		b.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
		var tb *Table
		for _, rw := range AllRenderWindows.Windows() {
			sc := rw.MainScene()
			sc.AsyncLock()
			sc.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
				if x, ok := cw.(*Table); ok {
					tb = x
				}
				return tb == nil
			})
			sc.AsyncUnlock()
		}
		require.NotNil(t, tb, "the table of the dialog")
		assert.True(t, tb.DragMoves)
	})
}

// keyMap has a slice field with the drag-moves tag, for [TestTableSliceTags].
type keyMap struct {
	Name     string
	Bindings []*keyBinding `drag-moves:"+"`
}

// TestTableSliceTags tests that the struct tags of a slice field in a
// table are kept for its value, a button that opens its table, along with
// the tags of the table for slices.
func TestTableSliceTags(t *testing.T) {
	b := NewBody()
	maps := []keyMap{{Name: "A"}}
	tb := NewTable(b).SetSlice(&maps)
	AssertRender(t, b, "table/slice-tags", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		var lb *ListButton
		tb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if x, ok := cw.(*ListButton); ok {
				lb = x
			}
			return lb == nil
		})
		require.NotNil(t, lb)
		assert.True(t, lb.DragMoves, "the drag-moves tag of the field")
		assert.True(t, lb.AsWidget().hasFlag(widgetValueNewWindow), "the new-window tag of the table")
	})
}

// TestTableHeaderIcons tests showing an icon in the header of a column
// instead of its label, with [Table.HeaderFunc], whose label is then
// still in its tooltip.
func TestTableHeaderIcons(t *testing.T) {
	type row struct {
		Name        string
		Attachments int
	}
	rows := []row{{"a", 1}, {"b", 0}}
	b := NewBody()
	tb := NewTable(b)
	tb.SetHeaderFunc(func(field reflect.StructField, header *Button) {
		if field.Name == "Attachments" {
			header.SetIcon(icons.AttachFile).SetText("")
		}
	})
	tb.SetSlice(&rows)
	RenderImage(b, Locked(b, func() {
		var head, name *Button
		for w := range tb.AllWidgets() {
			if bt, ok := w.(*Button); ok && strings.HasPrefix(bt.Name, "head-") {
				if bt.Icon == icons.AttachFile {
					head = bt
				} else if bt.Text == "Name" {
					name = bt
				}
			}
		}
		require.NotNil(t, head, "the icon")
		assert.Empty(t, head.Text)
		assert.Contains(t, head.Tooltip, "Attachments", "the label in the tooltip")
		assert.NotNil(t, name, "the other columns have their labels")
	}))
}

// TestTableHeaderFunc tests setting the text, tooltip, and icon of the
// headers of the columns with [Table.HeaderFunc], as for labels in
// another language, which can be changed later, and the widths of the
// columns for them (#1431).
func TestTableHeaderFunc(t *testing.T) {
	type row struct {
		Name        string `label:"lang_name"`
		Rating      int
		Attachments int
	}
	rows := []row{{"Go", 10, 0}, {"Python", 5, 1}}
	lang := map[string]string{"lang_name": "Nom", "Rating": "Évaluation"}
	b := NewBody()
	tb := NewTable(b)
	tb.SetHeaderFunc(func(field reflect.StructField, header *Button) {
		key := field.Name
		if lbl, ok := field.Tag.Lookup("label"); ok {
			key = lbl
		}
		if tr, ok := lang[key]; ok {
			header.SetText(tr)
			header.Tooltip = tr
		}
		if field.Name == "Attachments" {
			header.SetIcon(icons.AttachFile).SetText("")
		}
	})
	tb.SetSlice(&rows)
	headers := func() []string {
		var texts []string
		for w := range tb.AllWidgets() {
			if bt, ok := w.(*Button); ok && strings.HasPrefix(bt.Name, "head-") {
				texts = append(texts, bt.Text+"|"+bt.Tooltip)
			}
		}
		return texts
	}
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, []string{"Nom|Nom", "Évaluation|Évaluation", "|(click to sort by; shift / ctrl to add to sort) Attachments"}, headers())
		assert.Equal(t, []int{3, 10, 2}, tb.headerWidths, "the widths of the texts")
		lang["lang_name"] = "Name"
		tb.Update()
	}), Locked(b, func() {
		assert.Equal(t, "Name|Name", headers()[0], "changed later")
	}))
}

// TestTableTimeOneLine checks that the cells of a time column of a table
// too narrow for it stay one line high, instead of wrapping the time,
// which made their rows taller than the others.
func TestTableTimeOneLine(t *testing.T) {
	type row struct {
		Name    string
		ModTime time.Time
	}
	rows := []row{{"a", time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}, {"b", time.Date(2026, 11, 28, 23, 42, 0, 0, time.UTC)}}
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(300)
		s.Max.X.Dp(300)
	})
	tb := NewTable(b).SetSlice(&rows)
	tb.SetReadOnly(true)
	RenderImage(b, Locked(b, func() {
		name := AsWidget(tb.ListGrid.Child(0))
		h := name.Geom.Size.Actual.Total.Y
		n := 0
		for _, c := range tb.ListGrid.Children {
			ti, ok := c.(*TimeInput)
			if !ok || ti.Property(ListRowProperty).(int) >= len(rows) {
				continue
			}
			for _, f := range ti.Children {
				n++
				assert.Equal(t, h, AsWidget(f).Geom.Size.Actual.Total.Y, "the height of a name")
			}
		}
		assert.Equal(t, 2*len(rows), n, "a date and a time per row")
	}))
}

// TestTableAddAtEndShown tests that an item added at the end of a table
// whose rows scroll is shown in full, with the focus in its cell, as the
// last row (the scroll bar was clamped to the end of the items before it,
// which scrolled the rows away from it, clearing its focus), and that it
// stays shown, selected, when the rows shrink without the focus in it, as
// for the virtual keyboard that its focus shows.
func TestTableAddAtEndShown(t *testing.T) {
	type item struct{ Name string }
	items := make([]item, 40)
	b := NewBody()
	ht := float32(600)
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(ht))
		s.Max.Set(units.Dp(300), units.Dp(ht))
	})
	tb := NewTable(b).SetSlice(&items)
	last := 0
	shown := func(msg string) {
		lg := tb.ListGrid
		assert.LessOrEqual(t, tb.StartSliceRow, tb.SliceSize-tb.shownRows(), msg+": not past the last start")
		assert.GreaterOrEqual(t, last, tb.StartSliceRow, msg)
		assert.Less(t, last, tb.StartSliceRow+tb.VisibleRows, msg)
		sb := lg.Scrolls[math32.Y]
		require.NotNil(t, sb)
		assert.InDelta(t, sb.effectiveMax(), sb.Value, 0.5, msg+": scrolled to the end")
		rht := lg.rowHeight
		assert.InDelta(t, float32(tb.StartSliceRow)-sb.Value/rht, lg.Geom.Scroll.Y/rht, 0.01, msg+": rows offset as the scroll bar")
	}
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tb.NewAt(-1)
		last = len(items) - 1
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		shown("added")
		idx, _, foc := tb.focusedCell()
		assert.NotNil(t, foc, "focused")
		assert.Equal(t, last, idx, "the new item is focused")
		tb.Events().setFocus(nil) // (as before it is focused)
		ht = 250
		b.Restyle()
		b.NeedsLayout()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, last, tb.selectedSliceRow)
		shown("shrunk")
	})
}

// TestTableScrollClearsFocus tests that scrolling the rows clears the
// focus of any cell, not only of a text field, as of a check box, whose
// focus highlight would otherwise move with its item.
func TestTableScrollClearsFocus(t *testing.T) {
	type item struct {
		Name string
		Done bool
	}
	items := make([]item, 40)
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(400))
		s.Max.Set(units.Dp(300), units.Dp(400))
	})
	tb := NewTable(b).SetSlice(&items)
	RenderImage(b, Locked(b, func() {
		cell := tb.cellOf(2, 1)
		require.NotNil(t, cell)
		cell.SetFocus()
		_, _, foc := tb.focusedCell()
		require.NotNil(t, foc, "the check box is focused")
		tb.ListGrid.endEdit()
		_, _, foc = tb.focusedCell()
		assert.Nil(t, foc, "no focus once scrolling")
	}))
}

// TestTableScrollRowsCoverView tests that the rows of widgets reach the
// bottom of the view when the top row is partly scrolled out of it, by
// most of a row, instead of leaving a gap where the row partly shown at
// the bottom has no widget (see [ListBase.shownRows]).
func TestTableScrollRowsCoverView(t *testing.T) {
	type item struct{ Name string }
	items := make([]item, 40)
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(400))
		s.Max.Set(units.Dp(300), units.Dp(400))
	})
	tb := NewTable(b).SetSlice(&items)
	RenderImage(b, Locked(b, func() {
		lg := tb.ListGrid
		sb := lg.Scrolls[math32.Y]
		require.NotNil(t, sb)
		rht := lg.rowHeight
		view := lg.Geom.Size.Alloc.Content.Y
		for _, frac := range []float32{0, 0.3, 0.6, 0.9, 0.99} {
			sb.SetValue((10 + frac) * rht)
			lg.ScrollChanged(math32.Y, sb)
			rowsEnd := float32(tb.StartSliceRow+tb.VisibleRows) * rht
			assert.GreaterOrEqual(t, rowsEnd, sb.Value+view, "rows reach the bottom, scrolled %v of a row", frac)
		}
	}))
}

// TestTableInsertDeleteSearch tests inserting, deleting, selecting by a
// field value, and searching the rows of a table.
func TestTableInsertDeleteSearch(t *testing.T) {
	b := NewBody()
	langs := []language{{"Go", 10}, {"Python", 5}, {"C", 3}}
	tb := NewTable(b).SetSlice(&langs)
	RenderImage(b, Locked(b, func() {
		tb.NewAt(1)
		assert.Equal(t, []language{{"Go", 10}, {}, {"Python", 5}, {"C", 3}}, langs)
		assert.Equal(t, 1, tb.selectedSliceRow)
		tb.NewAt(-1)
		assert.Len(t, langs, 5, "-1 appends")
		tb.DeleteAt(4)
		tb.DeleteAt(1)
		tb.DeleteAt(9)
		assert.Equal(t, []language{{"Go", 10}, {"Python", 5}, {"C", 3}}, langs)

		assert.True(t, tb.selectFieldValue("Name", "C"))
		assert.Equal(t, 2, tb.selectedSliceRow)
		assert.False(t, tb.selectFieldValue("Name", "Rust"))
		assert.False(t, tb.selectFieldValue("NoField", "C"))

		res := SearchWidgets(b, "o", IgnoreCase)
		assert.Equal(t, 2, res.Len(), "Go, Python")
		r, _ := res.AtIndex(1)
		assert.Equal(t, 2, r.Matches[1].Region.Start.Line, "the line of the name of Python (row 1, field 0, of 2 fields)")
		SearchHighlight(b, res)
		SearchSelect(res, 1, SelectSet)
		SearchHighlight(b, nil)
		assert.Nil(t, tb.TextRunes())
	}))
}

// TestScrollDims tests scrolling a frame to the start, end, and center
// of its content, and to positions.
func TestScrollDims(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(200), units.Dp(200))
		s.Max.Set(units.Dp(200), units.Dp(200))
	})
	fr := scrollFrame(b)
	for range 20 {
		f := NewFrame(fr)
		f.Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(100), units.Dp(50))
		})
	}
	y := math32.Y
	RenderImage(b, Locked(b, func() {
		assert.True(t, fr.HasScroll[y])
		assert.False(t, fr.HasScroll[math32.X])
		// (note: the initial scroll value is 0.5, not 0)
		assert.True(t, fr.ScrollDimToContentStart(y))
		assert.True(t, fr.IsDimAtContentStart(y))
		assert.False(t, fr.IsDimAtContentEnd(y))
		assert.True(t, fr.ScrollDimToContentEnd(y))
		assert.True(t, fr.IsDimAtContentEnd(y))
		assert.False(t, fr.IsDimAtContentStart(y))
		assert.True(t, fr.ScrollDimToContentStart(y))
		assert.True(t, fr.IsDimAtContentStart(y))

		cmin, cmax := fr.Geom.ContentRangeDim(y)
		assert.False(t, fr.ScrollDimToStart(y, int(cmin)), "already at the start")
		assert.True(t, fr.ScrollDimToStart(y, int(cmin)+100))
		assert.InDelta(t, 100, fr.Scrolls[y].Value, 1)
		assert.True(t, fr.ScrollDimToEnd(y, int(cmax)+50))
		assert.InDelta(t, 150, fr.Scrolls[y].Value, 1)
		mid := 0.5 * (cmin + cmax)
		assert.True(t, fr.ScrollDimToCenter(y, int(mid)-150))
		assert.InDelta(t, 0, fr.Scrolls[y].Value, 1, "clamped at the start")

		x := math32.X
		assert.False(t, fr.ScrollDimToContentEnd(x), "no scrolling in x")
		assert.False(t, fr.IsDimAtContentStart(x))
		assert.False(t, fr.ScrollDimToCenter(x, 10))
	}))
}

// TestTableShiftClickValueDialog tests that a Shift-click on a value of a
// table that opens a dialog opens the dialog in a new window, instead of
// extending the selection of rows, as for a *table.Table in a table of
// lab, which opens in the same window without Shift.
func TestTableShiftClickValueDialog(t *testing.T) {
	type link struct {
		Name string
		Lang *language `display:"no-inline"`
	}
	b := NewBody()
	tb := NewTable(b).SetSlice(&[]link{{"a", &language{"Go", 10}}, {"b", &language{"C", 3}}, {"c", &language{"Python", 5}}})
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tb.selectSliceRowEvent(0, events.SelectOne)
	}, func() {
		src := b.Scene.RenderWindow().SystemWindow.Events()
		b.AsyncLock()
		n, idxOff := tb.RowWidgetNs()
		lang := tb.ListGrid.Child(2*n + idxOff + 1).(Widget).AsWidget()
		assert.Equal(t, true, lang.Property(valueDialogProperty), "%T", lang.This)
		assert.False(t, lang.hasFlag(widgetValueNewWindow), "the same window without Shift")
		pt := lang.Geom.ContentBBox.Min.Add(image.Pt(4, 4))
		b.AsyncUnlock()
		var shift key.Modifiers
		shift.SetFlag(true, key.Shift)
		src.MouseButton(events.MouseDown, events.Left, pt, shift)
		src.MouseButton(events.MouseUp, events.Left, pt, shift)
		time.Sleep(300 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, []int{0}, tb.selectedSliceRowsList(reflectx.Ascending), "the selection is the same")
		assert.True(t, lang.hasFlag(widgetValueNewWindow), "a new window with Shift")
	})
}

type TableDeep struct {
	Deep int
}

type TableMid struct {
	Mid int
	TableDeep
}

type tableNested struct {
	Name string
	TableMid
}

// TestTableNestedEmbed tests a table of structs that embed a struct
// that embeds another struct (#1338).
func TestTableNestedEmbed(t *testing.T) {
	b := NewBody()
	sl := []tableNested{{Name: "a", TableMid: TableMid{Mid: 2, TableDeep: TableDeep{Deep: 3}}}}
	tb := NewTable(b).SetSlice(&sl)
	RenderImage(b, Locked(b, func() {
		var names []string
		var values []any
		for _, f := range tb.visibleFields {
			names = append(names, f.Name)
			values = append(values, reflect.ValueOf(sl[0]).FieldByIndex(f.Index).Interface())
		}
		assert.Equal(t, []string{"Name", "Mid", "Deep"}, names)
		assert.Equal(t, []any{"a", 2, 3}, values)
	}))
}

// TestTableScrollSiblings tests that a table with siblings in its body
// scrolls with the scroll wheel, as it does without them, instead of the
// slider of a cell that the pointer is over changing its value (#1256).
func TestTableScrollSiblings(t *testing.T) {
	for _, siblings := range []bool{false, true} {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Max.Y.Dp(250) })
		if siblings {
			NewText(b).SetText("A table with siblings")
		}
		sl := make([]language, 200)
		for i := range sl {
			sl[i] = language{Name: "Go", Rating: i}
		}
		tb := NewTable(b).SetSlice(&sl)
		if siblings {
			NewButton(b).SetText("After the table")
		}
		RenderImage(b, func() {}, func() {
			b.AsyncLock()
			bb := tb.ListGrid.Geom.TotalBBox
			b.AsyncUnlock()
			pt := bb.Min.Add(bb.Size().Div(2))
			ev := b.Scene.RenderWindow().SystemWindow.Events()
			ev.MouseMove(pt)
			for range 5 {
				ev.Scroll(pt, math32.Vec2(0, 40), 0)
				time.Sleep(100 * time.Millisecond)
			}
		}, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			assert.Greater(t, tb.StartSliceRow, 0, "the rows scroll, siblings: %v", siblings)
			for i := range 3 {
				assert.Equal(t, i, sl[i].Rating, "unchanged, siblings: %v", siblings)
			}
		})
	}
}

// TestTableAddRowsSiblings tests that a table with siblings in a frame,
// as in the report of #1256, scrolls to rows added after it is shown,
// which it did not then.
func TestTableAddRowsSiblings(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Max.Y.Dp(300) })
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 0)
	})
	sl := []language{{"Go", 0}, {"Python", 1}}
	tb := NewTable(fr).SetSlice(&sl)
	other := []language{{"C", 2}}
	NewTable(fr).SetSlice(&other)
	NewTextField(fr).SetPlaceholder("Test")
	RenderImage(b, Locked(b, func() {
		for i := range 15 {
			sl = append(sl, language{"Added", 10 + i})
		}
		tb.Update()
	}), func() {
		b.AsyncLock()
		bb := tb.ListGrid.Geom.TotalBBox
		b.AsyncUnlock()
		pt := bb.Min.Add(bb.Size().Div(2))
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseMove(pt)
		for range 5 {
			ev.Scroll(pt, math32.Vec2(0, 40), 0)
			time.Sleep(100 * time.Millisecond)
		}
	}, Locked(b, func() {
		assert.Equal(t, 17, tb.SliceSize, "the added rows")
		assert.Greater(t, tb.StartSliceRow, 0, "scrolls to the added rows")
	}))
}

// TestTableColumnCharWidths tests that the widths of the columns of strings
// are of the characters that they show, not the bytes, and for a file
// name, of its elided name in its button, not of its whole path (#874).
func TestTableColumnCharWidths(t *testing.T) {
	type row struct {
		Name string
		File Filename
	}
	rows := []row{
		{"ééééé", Filename("/" + strings.Repeat("directory/", 20) + "file.go")},
		{"abc", "a.go"},
	}
	b := NewBody()
	tb := NewTable(b).SetSlice(&rows)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		require.Len(t, tb.colMaxWidths, 2)
		tb.UpdateMaxWidths() // as after a value is edited
		assert.Equal(t, 5, tb.colMaxWidths[0], "characters, not bytes")
		assert.Equal(t, fileButtonChars, tb.colMaxWidths[1], "the elided file name")
	})
}

// TestTableScrollCellLayout tests that the widgets in the cells of the rows
// shown after scrolling, which are updated without a layout of the scene,
// are laid out for their new values within their cells, as a layout would
// do, as a file button that shows a longer file name than the one before
// it in its row (#1491).
func TestTableScrollCellLayout(t *testing.T) {
	for _, width := range []float32{0, 250} {
		t.Run(fmt.Sprint("width ", width), func(t *testing.T) { testTableScrollCellLayout(t, width) })
	}
}

func testTableScrollCellLayout(t *testing.T, width float32) {
	type item struct {
		Name string
		File Filename
	}
	items := make([]item, 40)
	for i := range items {
		items[i].Name = "item"
	}
	// a long file name is shown before and after scrolling, as the column
	// is as wide as the widest of the cells shown in it
	items[1].File = "/a/long/directory/name/with/a/file.go"
	items[12].File = items[1].File
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(600), units.Dp(400))
		s.Max.Set(units.Dp(600), units.Dp(400))
	})
	tb := NewTable(b).SetSlice(&items)
	if width > 0 { // a width of the column set by the user
		tb.ColumnWidths = map[string]float32{"File": width}
	}
	type geom struct{ size, pos math32.Vector2 }
	geoms := func() map[Widget]geom {
		g := map[Widget]geom{}
		tb.ListGrid.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			g[cw] = geom{cwb.Geom.Size.Actual.Content, cwb.Geom.Pos.Content}
			return tree.Continue
		})
		return g
	}
	RenderImage(b, Locked(b, func() {
		lg := tb.ListGrid
		sb := lg.Scrolls[math32.Y]
		require.NotNil(t, sb)
		b.Scene.LayoutScene() // (the first one is different)
		sb.SetValue(8 * lg.rowHeight)
		lg.ScrollChanged(math32.Y, sb)
		require.Equal(t, 8, tb.StartSliceRow)
		scrolled := geoms()
		b.Scene.LayoutScene()
		laid := geoms()
		for w, g := range laid {
			assert.Equal(t, g, scrolled[w], "%s", w.AsTree().Path())
		}
	}))
}

// TestTableMaxWidthsFilled tests that the string columns of a table whose
// slice is filled after it is set (as the files of a file picker) are as
// wide as their longest strings (#954).
func TestTableMaxWidthsFilled(t *testing.T) {
	type file struct {
		Name string `width:"10"`
		Size int
	}
	var files []file
	b := NewBody()
	tb := NewTable(b).SetSlice(&files)
	RenderImage(b, Locked(b, func() {
		files = append(files, file{Name: "a_file_name_that_is_much_longer_than_ten_chars.txt", Size: 1})
		tb.Update()
		assert.Equal(t, 50, tb.colMaxWidths[0])
	}), Locked(b, func() {
		var name *TextField
		tb.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if tx, ok := cw.(*TextField); ok && tx.Text() == files[0].Name {
				name = tx
			}
			return name == nil
		})
		if assert.NotNil(t, name) {
			assert.Greater(t, name.Geom.Size.Actual.Content.X, 30*name.Styles.Font.Size.Dots/2, "wider than 10 chars")
		}
	}))
}

// sortRow is a row of a table for TestTableMultiSort.
type sortRow struct {
	Group string
	Size  int
	Name  string
}

// TestTableSortIndexes tests that sorting a table sorts the indexes of
// its rows, not the slice, and that the selection and the edits are of
// the items at their indexes in the slice (#1079).
func TestTableSortIndexes(t *testing.T) {
	rows := []sortRow{{"b", 2, "w"}, {"a", 2, "x"}, {"b", 1, "y"}}
	b := NewBody()
	tb := NewTable(b).SetSlice(&rows)
	shown := func() string {
		var s []string
		for row := range len(rows) {
			s = append(s, rows[tb.SliceIndex(row)].Name)
		}
		return strings.Join(s, "")
	}
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Nil(t, tb.Indexes(), "not sorted")
		tb.SelectIndex(2) // y
		tb.SortColumn(1)  // Size:up
		assert.Equal(t, "ywx", shown())
		assert.Equal(t, "wxy", rows[0].Name+rows[1].Name+rows[2].Name, "the slice is not sorted")
		assert.Equal(t, 2, tb.SelectedIndex(), "the same item")
		assert.Equal(t, 0, tb.SliceRow(2))
		assert.Equal(t, 2, tb.SliceIndex(0))

		tb.NewAt(-1) // appended, then sorted to the first row (size 0)
		require.Len(t, rows, 4)
		assert.Equal(t, "ywx", shown(), "with the new item with no name first")
		assert.Equal(t, 3, tb.SelectedIndex(), "the new item")
		assert.Equal(t, 0, tb.SliceRow(3))

		tb.ResetSelection()
		tb.SelectIndex(0) // w
		tb.DeleteAt(2)    // y
		require.Len(t, rows, 3)
		assert.Equal(t, "wx", shown())
		assert.Equal(t, 0, tb.SelectedIndex(), "still w")
		assert.Equal(t, []int{0}, tb.SelectedIndexes())

		tb.SortColumn(1) // Size:down
		tb.SortColumn(1) // not sorted: the order of the slice
		assert.Nil(t, tb.Indexes())
		assert.Equal(t, "wx", shown())
		assert.Equal(t, "w", rows[0].Name)
		assert.Equal(t, 0, tb.SelectedIndex(), "still w")
	})
}

// TestTableMultiSort tests sorting by more than one column: clicking on
// a header sorts by it alone (up, down, not sorted), and shift clicking
// adds it to the sort.
func TestTableMultiSort(t *testing.T) {
	rows := []sortRow{{"b", 2, "w"}, {"a", 2, "x"}, {"b", 1, "y"}, {"a", 1, "z"}, {"a", 2, "v"}}
	b := NewBody()
	tb := NewTable(b).SetSlice(&rows)
	names := func() string { // in the order of the rows
		var s []string
		for row := range rows {
			s = append(s, rows[tb.SliceIndex(row)].Name)
		}
		return strings.Join(s, "")
	}
	sliceNames := func() string {
		var s []string
		for _, r := range rows {
			s = append(s, r.Name)
		}
		return strings.Join(s, "")
	}
	RenderImage(b, func() {
		b.AsyncLock()
		group, size := 0, 1
		tb.SortColumn(group)
		assert.Equal(t, "Group:up", tb.SortFieldName())
		assert.Equal(t, "xzvwy", names(), "stable within a group")
		tb.AddSortColumn(size)
		assert.Equal(t, "Group:up,Size:up", tb.SortFieldName())
		assert.Equal(t, "zxvyw", names())
		hdr := tb.header.Child(2).(*Button) // the header of Size, after the handle of Group
		assert.Equal(t, "Size²", hdr.Text, "the order of the sort")
		tb.AddSortColumn(size) // down
		assert.Equal(t, "Group:up,Size:down", tb.SortFieldName())
		assert.Equal(t, "xvzwy", names())
		tb.AddSortColumn(size) // not sorted
		assert.Equal(t, "Group:up", tb.SortFieldName())
		assert.Equal(t, "Size", tb.header.Child(2).(*Button).Text)
		tb.SortColumn(group) // down
		assert.Equal(t, "Group:down", tb.SortFieldName())
		assert.Equal(t, "wxyzv", sliceNames(), "the slice is not sorted")
		tb.SortColumn(group) // not sorted
		assert.Equal(t, "", tb.SortFieldName())
		assert.Equal(t, "wxyzv", names(), "back to the order of the slice")
		assert.Nil(t, tb.Indexes())
		tb.SetSortFieldName("Size:down, Name")
		assert.Equal(t, "Size:down,Name:up", tb.SortFieldName())
		assert.Equal(t, "vwxyz", names())
		tb.SortColumn(group) // alone
		bb := AsWidget(tb.header.Child(2)).Geom.TotalBBox
		b.AsyncUnlock()

		// shift click on the header of Size
		src := b.Scene.RenderWindow().SystemWindow.Events()
		pt := bb.Min.Add(bb.Size().Div(2))
		src.MouseButton(events.MouseDown, events.Left, pt, key.Shift)
		src.MouseButton(events.MouseUp, events.Left, pt, key.Shift)
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, "Group:up,Size:up", tb.SortFieldName())
	})
}
