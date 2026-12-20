// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"log"
	"log/slog"
	"reflect"
	"slices"
	"sort"
	"strconv"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/tree"
)

// List represents a slice value with a list of value widgets and optional index widgets.
// Use [ListBase.BindSelect] to make the list designed for item selection.
type List struct {
	ListBase

	// ListStyler is an optional styler for list items.
	ListStyler ListStyler `copier:"-" json:"-" xml:"-"`
}

// ListStyler is a styling function for custom styling and
// configuration of elements in the list.
type ListStyler func(w Widget, s *styles.Style, row int)

func (ls *List) HasStyler() bool {
	return ls.ListStyler != nil
}

func (ls *List) StyleRow(w Widget, idx, fidx int) {
	if ls.ListStyler != nil {
		ls.ListStyler(w, &w.AsWidget().Styles, idx)
	}
}

// note on implementation:
// * ListGrid handles all the layout logic to start with a minimum number of
//   rows and then computes the total number visible based on allocated size.

const (
	// ListRowProperty is the tree property name for the row of a list element.
	ListRowProperty = "ls-row"

	// ListColProperty is the tree property name for the column of a list element.
	ListColProperty = "ls-col"
)

// Lister is the interface used by [ListBase] to
// support any abstractions needed for different types of lists.
type Lister interface {
	tree.Node

	// AsListBase returns the base for direct access to relevant fields etc
	AsListBase() *ListBase

	// RowWidgetNs returns number of widgets per row and
	// offset for index label
	RowWidgetNs() (nWidgPerRow, idxOff int)

	// UpdateSliceSize updates the current size of the slice
	// and sets SliceSize if changed.
	UpdateSliceSize() int

	// UpdateMaxWidths updates the maximum widths per column based
	// on estimates from length of strings (for string values)
	UpdateMaxWidths()

	// SliceIndex returns the logical slice index: si = i + StartIndex,
	// the actual value index vi into the slice value (typically = si),
	// which can be different if there is an index indirection as in
	// tensorcore.Table), and a bool that is true if the
	// index is beyond the available data and is thus invisible,
	// given the row index provided.
	SliceIndex(i int) (si, vi int, invis bool)

	// MakeRow adds config for one row at given widget row index.
	// Plan must be the StructGrid Plan.
	MakeRow(p *tree.Plan, i int)

	// StyleValue performs additional value widget styling
	StyleValue(w Widget, s *styles.Style, row, col int)

	// HasStyler returns whether there is a custom style function.
	HasStyler() bool

	// StyleRow calls a custom style function on given row (and field)
	StyleRow(w Widget, idx, fidx int)

	// RowGrabFocus grabs the focus for the first focusable
	// widget in given row.
	// returns that element or nil if not successful
	// note: grid must have already rendered for focus to be grabbed!
	RowGrabFocus(row int) *WidgetBase

	// NewAt inserts a new blank element at the given index in the slice.
	// -1 indicates to insert the element at the end.
	NewAt(idx int)

	// DeleteAt deletes the element at the given index from the slice.
	DeleteAt(idx int)

	// MimeDataType returns the data type for mime clipboard
	// (copy / paste) data e.g., fileinfo.DataJson
	MimeDataType() string

	// CopySelectToMime copies selected rows to mime data
	CopySelectToMime() mimedata.Mimes

	// PasteAssign assigns mime data (only the first one!) to this idx
	PasteAssign(md mimedata.Mimes, idx int)

	// PasteAtIndex inserts object(s) from mime data at
	// (before) given slice index
	PasteAtIndex(md mimedata.Mimes, idx int)
}

var _ Lister = &List{}

// ListBase is the base for [List] and [Table] and any other displays
// of array-like data. It automatically computes the number of rows that fit
// within its allocated space, and manages the offset view window into the full
// list of items, and supports row selection, copy / paste, Drag-n-Drop, etc.
// Use [ListBase.BindSelect] to make the list designed for item selection.
type ListBase struct { //core:no-new
	Frame

	// Slice is the pointer to the slice that we are viewing.
	Slice any `set:"-"`

	// ShowIndexes is whether to show the indexes of rows or not (default false).
	ShowIndexes bool

	// MinRows specifies the minimum number of rows to display, to ensure
	// at least this amount is displayed.
	MinRows int `default:"4"`

	// SelectedValue is the current selection value.
	// If it is set, it is used as the initially selected value.
	SelectedValue any `copier:"-" display:"-" json:"-" xml:"-"`

	// SelectedIndex is the index of the currently selected item.
	SelectedIndex int `copier:"-" json:"-" xml:"-"`

	// InitSelectedIndex is the index of the row to select at the start.
	InitSelectedIndex int `copier:"-" json:"-" xml:"-"`

	// SelectedIndexes is a list of currently selected slice indexes.
	SelectedIndexes map[int]struct{} `set:"-" copier:"-"`

	// lastClick is the last row that has been clicked on.
	// This is used to prevent erroneous double click events
	// from being sent when the user clicks on multiple different
	// rows in quick succession.
	lastClick int

	// normalCursor is the cached cursor to display when there
	// is no row being hovered.
	normalCursor cursors.Cursor

	// currentCursor is the cached cursor that should currently be
	// displayed.
	currentCursor cursors.Cursor

	// sliceUnderlying is the underlying slice value.
	sliceUnderlying reflect.Value

	// currently hovered row
	hoverRow int

	// dropIndex is the index of the item highlighted as the target of a
	// drop in progress, or -1 (see [ListBase.SetDropIndex]).
	dropIndex int

	// draggedIndexes are the indexes of the items being dragged from
	// the list, which are deleted after a move (see [ListBase.dragStart]).
	draggedIndexes []int

	// VisibleRows is the number of rows of widgets, which is one more than
	// the rows that fit in the allocated display size (see
	// [ListBase.shownRows]), for the row partly shown at the bottom when
	// the top row is partly scrolled out of view.
	VisibleRows int `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// StartIndex is the starting slice index of visible rows.
	StartIndex int `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// SliceSize is the size of the slice.
	SliceSize int `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// MakeIter is the iteration through the configuration process,
	// which is reset when a new slice type is set.
	MakeIter int `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// temp idx state for e.g., dnd
	tmpIndex int

	// elementValue is a [reflect.Value] representation of the underlying element type
	// which is used whenever there are no slice elements available
	elementValue reflect.Value

	// maximum width of value column in chars, if string
	maxWidth int

	// ReadOnlyKeyNav is whether support key navigation when ReadOnly (default true).
	// It uses a capture of up / down events to manipulate selection, not focus.
	ReadOnlyKeyNav bool `default:"true"`

	// SelectMode is whether to be in select rows mode or editing mode:
	// clicks (taps) on the rows toggle their selection, instead of editing
	// their cells, and the keys that move the selection extend it, as for
	// selecting several rows on mobile. [keymap.CancelSelect] ends it.
	SelectMode bool `set:"-" copier:"-" json:"-" xml:"-"`

	// DragMoves is whether dragging rows moves them by default, instead of
	// copying them, in which case the modifier keys that otherwise move
	// them (Shift) copy them.
	DragMoves bool

	// ReadOnlyMultiSelect: if list is ReadOnly, default selection mode is to
	// choose one row only. If this is true, standard multiple selection logic
	// with modifier keys is instead supported.
	ReadOnlyMultiSelect bool

	// InFocusGrab is a guard for recursive focus grabbing.
	InFocusGrab bool `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// isArray is whether the slice is actually an array.
	isArray bool

	// noNew is whether new elements are not added, as their type has
	// only nil zero values (see [newableType]): functions, interfaces
	// and channels.
	noNew bool

	// ListGrid is the [ListGrid] widget.
	ListGrid *ListGrid `set:"-" edit:"-" copier:"-" json:"-" xml:"-"`

	// refresh is the function of [ListBase.OnRefresh], if any.
	refresh func()
}

func (lb *ListBase) WidgetValue() any { return &lb.Slice }

func (lb *ListBase) Init() {
	lb.Frame.Init()
	lb.AddContextMenu(lb.contextMenu)
	lb.InitSelectedIndex = -1
	lb.hoverRow = -1
	lb.dropIndex = -1
	lb.MinRows = 4
	lb.ReadOnlyKeyNav = true

	lb.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Clickable, abilities.DoubleClickable, abilities.TripleClickable)
		s.SetAbilities(!lb.IsReadOnly(), abilities.Draggable, abilities.Droppable)
		// read-only rows are not focusable, so the list takes the focus for
		// moving among them with the keys, as it does when it has no rows,
		// for the keys that insert them
		s.SetAbilities((lb.IsReadOnly() && lb.ReadOnlyKeyNav) || (!lb.IsReadOnly() && lb.SliceSize == 0), abilities.Focusable)
		s.Cursor = lb.currentCursor
		s.Direction = styles.Column
		// absorb horizontal here, vertical in view
		s.Overflow.X = styles.OverflowAuto
		s.Grow.Set(1, 1)
	})
	if !lb.IsReadOnly() {
		lb.On(events.DragStart, func(e events.Event) {
			lb.dragStart(e)
		})
		lb.On(events.DragEnter, func(e events.Event) {
			e.SetHandled()
		})
		lb.On(events.DragLeave, func(e events.Event) {
			e.SetHandled()
		})
		lb.On(events.Drop, func(e events.Event) {
			lb.dragDrop(e)
		})
		lb.On(events.DropDeleteSource, func(e events.Event) {
			lb.dropDeleteSource(e)
		})
	}
	lb.FinalStyler(func(s *styles.Style) {
		lb.normalCursor = s.Cursor
	})

	lb.OnFinal(events.KeyChord, func(e events.Event) {
		if lb.IsReadOnly() {
			if lb.ReadOnlyKeyNav {
				lb.keyInputReadOnly(e)
			}
		} else {
			lb.keyInputEditable(e)
		}
	})
	lb.On(events.MouseMove, func(e events.Event) {
		row, _, isValid := lb.rowFromEventPos(e)
		prevHoverRow := lb.hoverRow
		if !isValid || TheApp.SystemPlatform().IsMobile() { // (no hover for touch)
			lb.hoverRow = -1
			lb.Styles.Cursor = lb.normalCursor
		} else {
			lb.hoverRow = row
			lb.Styles.Cursor = cursors.Pointer
		}
		lb.currentCursor = lb.Styles.Cursor
		if lb.hoverRow != prevHoverRow {
			lb.NeedsRender()
		}
	})
	lb.On(events.MouseDrag, func(e events.Event) {
		row, _, isValid := lb.rowFromEventPos(e)
		if !isValid {
			return
		}
		pt := lb.PointToRelPos(e.Pos())
		lb.ListGrid.AutoScroll(math32.FromPoint(pt))
		prevHoverRow := lb.hoverRow
		if !isValid || TheApp.SystemPlatform().IsMobile() { // (no hover for touch)
			lb.hoverRow = -1
			lb.Styles.Cursor = lb.normalCursor
		} else {
			lb.hoverRow = row
			lb.Styles.Cursor = cursors.Pointer
		}
		lb.currentCursor = lb.Styles.Cursor
		if lb.hoverRow != prevHoverRow {
			lb.NeedsRender()
		}
	})
	lb.OnFirst(events.DoubleClick, func(e events.Event) {
		row, _, isValid := lb.rowFromEventPos(e)
		if !isValid {
			return
		}
		if lb.lastClick != row+lb.StartIndex {
			lb.ListGrid.Send(events.Click, e)
			e.SetHandled()
		}
	})
	// we must interpret triple click events as double click
	// events for rapid cross-row double clicking to work correctly
	lb.OnFirst(events.TripleClick, func(e events.Event) {
		lb.Send(events.DoubleClick, e)
	})

	lb.Maker(func(p *tree.Plan) {
		ls := lb.This.(Lister)
		ls.UpdateSliceSize()
		lb.UpdateMaxWidths() // (the slice can change after it is set, #954)

		scrollTo := -1
		if lb.SelectedValue != nil {
			idx, ok := sliceIndexByValue(lb.Slice, lb.SelectedValue)
			if ok {
				lb.SelectedIndex = idx
				scrollTo = lb.SelectedIndex
			}
			lb.SelectedValue = nil
			lb.InitSelectedIndex = -1
		} else if lb.InitSelectedIndex >= 0 {
			lb.SelectedIndex = lb.InitSelectedIndex
			lb.InitSelectedIndex = -1
			scrollTo = lb.SelectedIndex
		}
		if scrollTo >= 0 {
			lb.ScrollToIndex(scrollTo)
		}

		lb.Updater(func() {
			lb.UpdateStartIndex()
		})

		lb.MakeGrid(p, func(p *tree.Plan) {
			for i := 0; i < lb.VisibleRows; i++ {
				ls.MakeRow(p, i)
			}
		})
	})
}

func (lb *ListBase) SliceIndex(i int) (si, vi int, invis bool) {
	si = lb.StartIndex + i
	vi = si
	invis = si >= lb.SliceSize
	return
}

// StyleValue performs additional value widget styling
func (lb *ListBase) StyleValue(w Widget, s *styles.Style, row, col int) {
	if lb.maxWidth > 0 {
		hv := units.Ch(float32(lb.maxWidth))
		s.Min.X.Value = max(s.Min.X.Value, hv.Convert(s.Min.X.Unit, &s.UnitContext).Value)
	}
	s.Wrap = false // one line, as for the switches of bit flags
	s.SetTextWrap(false)
}

// DragMovesDefault returns [ListBase.DragMoves] (see [DragMover]).
func (lb *ListBase) DragMovesDefault() bool { return lb.DragMoves }

func (lb *ListBase) AsListBase() *ListBase {
	return lb
}

func (lb *ListBase) SetSliceBase() {
	lb.SelectMode = false
	lb.MakeIter = 0
	lb.StartIndex = 0
	lb.VisibleRows = lb.MinRows
	if !lb.IsReadOnly() {
		lb.SelectedIndex = -1
	}
	lb.ResetSelectedIndexes()
	lb.This.(Lister).UpdateMaxWidths()
}

// SetSlice sets the source slice that we are viewing.
// This ReMakes the view for this slice if different.
// Note: it is important to at least set an empty slice of
// the desired type at the start to enable initial configuration.
func (lb *ListBase) SetSlice(sl any) *ListBase {
	if reflectx.IsNil(reflect.ValueOf(sl)) {
		lb.Slice = nil
		return lb
	}
	// TODO: a lot of this garbage needs to be cleaned up.
	// New is not working!
	newslc := false
	if reflect.TypeOf(sl).Kind() != reflect.Pointer { // prevent crash on non-comparable
		newslc = true
	} else {
		newslc = lb.Slice != sl
	}
	if !newslc {
		lb.MakeIter = 0
		return lb
	}

	lb.Slice = sl
	lb.sliceUnderlying = reflectx.Underlying(reflect.ValueOf(lb.Slice))
	lb.isArray = reflectx.NonPointerType(reflect.TypeOf(sl)).Kind() == reflect.Array
	lb.noNew = !newableType(reflectx.SliceElementType(sl))
	lb.elementValue = reflectx.Underlying(reflectx.SliceElementValue(sl))
	lb.SetSliceBase()
	return lb
}

// rowFromEventPos returns the widget row, slice index, and
// whether the index is in slice range, for given event position.
func (lb *ListBase) rowFromEventPos(e events.Event) (row, idx int, isValid bool) {
	lg := lb.ListGrid
	row, _, isValid = lg.indexFromPixel(e.Pos())
	if !isValid {
		return
	}
	idx = row + lb.StartIndex
	if row < 0 || idx >= lb.SliceSize {
		isValid = false
	}
	return
}

// IndexFromEvent returns the index of the item under the position of the
// given event, as for a drop of something onto an item, and whether there
// is an item there.
func (lb *ListBase) IndexFromEvent(e events.Event) (int, bool) {
	_, idx, ok := lb.rowFromEventPos(e)
	return idx, ok
}

// clickSelectEvent is a helper for processing selection events
// based on a mouse click, which could be a double or triple
// in addition to a regular click.
// Returns false if no further processing should occur,
// because the user clicked outside the range of active rows.
func (lb *ListBase) clickSelectEvent(e events.Event) bool {
	row, _, isValid := lb.rowFromEventPos(e)
	if !isValid {
		e.SetHandled()
	} else {
		lb.updateSelectRow(row, e.SelectMode())
	}
	return isValid
}

// BindSelect makes the list a read-only selection list and then
// binds its events to its scene and its current selection index to the given value.
// It will send an [events.Change] event when the user changes the selection row.
func (lb *ListBase) BindSelect(val *int) *ListBase {
	lb.SetReadOnly(true)
	lb.OnSelect(func(e events.Event) {
		*val = lb.SelectedIndex
		lb.SendChange(e)
	})
	lb.OnDoubleClick(func(e events.Event) {
		if lb.clickSelectEvent(e) {
			*val = lb.SelectedIndex
			lb.Scene.sendKey(keymap.Accept, e) // activate OK button
			if lb.Scene.Stage.Type == DialogStage {
				lb.Scene.Close() // also directly close dialog for value dialogs without OK button
			}
		}
	})
	return lb
}

func (lb *ListBase) UpdateMaxWidths() {
	lb.maxWidth = 0
	ev := lb.elementValue
	isString := ev.Type().Kind() == reflect.String && ev.Type() != reflect.TypeFor[icons.Icon]()
	if !isString || lb.SliceSize == 0 {
		return
	}
	mxw := 0
	for rw := range lb.SliceSize {
		str := reflectx.ToString(lb.sliceElementValue(rw).Interface())
		mxw = max(mxw, len(str))
	}
	lb.maxWidth = mxw
}

// sliceElementValue returns an underlying non-pointer [reflect.Value]
// of slice element at given index or ElementValue if out of range.
func (lb *ListBase) sliceElementValue(si int) reflect.Value {
	var val reflect.Value
	if si < lb.SliceSize {
		elem := lb.sliceUnderlying.Index(si)
		val = reflectx.Underlying(elem) // deal with pointer lists
		if !val.CanAddr() {
			// the value in an interface, as in a []any, which is
			// set through the element itself
			val = elem
		}
	} else {
		val = lb.elementValue
	}
	if !val.IsValid() {
		val = lb.elementValue
	}
	return val
}

// OnRefresh sets the list to be refreshed by the given function when its
// rows are pulled down at their top, as for [Frame.OnRefresh]: by a slide
// of a touch on mobile, or by scrolling up past the top on a trackpad.
func (lb *ListBase) OnRefresh(refresh func()) *ListBase {
	lb.refresh = refresh
	if lb.ListGrid != nil {
		lb.ListGrid.OnRefresh(refresh)
	}
	return lb
}

func (lb *ListBase) MakeGrid(p *tree.Plan, maker func(p *tree.Plan)) {
	tree.AddAt(p, "grid", func(w *ListGrid) {
		lb.ListGrid = w
		if lb.refresh != nil {
			w.OnRefresh(lb.refresh)
		}
		w.Styler(func(s *styles.Style) {
			nWidgPerRow, _ := lb.This.(Lister).RowWidgetNs()
			w.minRows = lb.MinRows
			s.Display = styles.Grid
			s.Columns = nWidgPerRow
			s.Grow.Set(1, 1)
			s.Overflow.Y = styles.OverflowAuto
			s.Gap.Set(units.Em(0.5)) // note: match header
			s.Align.Items = styles.Center
			// baseline mins:
			s.Min.X.Ch(20)
			s.Min.Y.Em(6)
		})
		oc := func(e events.Event) {
			lb.focusReadOnly()
			row, _, isValid := w.indexFromPixel(e.Pos())
			if !isValid {
				return
			}
			mode := e.SelectMode()
			if lb.SelectMode && mode == events.SelectOne {
				mode = events.ExtendOne
			}
			if !lb.IsReadOnly() && (mode == events.ExtendOne || mode == events.ExtendContinuous) {
				lb.clickSelectRow(row, mode) // (see MakeValue)
				return
			}
			lb.updateSelectRow(row, e.SelectMode())
			lb.lastClick = row + lb.StartIndex
		}
		w.OnClick(oc)
		w.On(events.MouseDown, func(e events.Event) {
			// value widgets such as text fields handle the clicks into them
			// (the context menu selects for a right click, see contextSelectRow);
			// on mobile, a press can start a scroll, and a tap selects as a click
			if lb.IsReadOnly() || lb.SelectMode || e.SelectMode() != events.SelectOne || e.MouseButton() != events.Left || TheApp.SystemPlatform().IsMobile() {
				return
			}
			if row, _, isValid := w.indexFromPixel(e.Pos()); isValid {
				lb.selectIndexQuiet(row + lb.StartIndex)
			}
		})
		w.On(events.MouseUp, func(e events.Event) {
			// on mobile, a tap selects its row when it is released, unless
			// it was the slide of a scroll (see the MouseDown above)
			if !TheApp.SystemPlatform().IsMobile() || lb.IsReadOnly() || lb.SelectMode || e.MouseButton() != events.Left {
				return
			}
			if em := lb.Events(); em == nil || !tree.IsNil(em.slide) {
				return
			}
			if row, _, isValid := w.indexFromPixel(e.Pos()); isValid {
				lb.selectIndexQuiet(row + lb.StartIndex)
			}
		})
		w.On(events.ContextMenu, func(e events.Event) {
			// we must select the row on right click so that the context menu
			// corresponds to the right row
			lb.focusReadOnly()
			if row, _, isValid := w.indexFromPixel(e.Pos()); isValid {
				lb.contextSelectRow(row)
			}
			lb.HandleEvent(e)
		})
		w.Updater(func() {
			nWidgPerRow, _ := lb.This.(Lister).RowWidgetNs()
			w.Styles.Columns = nWidgPerRow
		})
		w.Maker(maker)
	})
}

func (lb *ListBase) MakeValue(w Value, i int) {
	ls := lb.This.(Lister)
	wb := w.AsWidget()
	wb.SetProperty(ListRowProperty, i)
	wb.Styler(func(s *styles.Style) {
		if lb.IsReadOnly() {
			s.SetAbilities(true, abilities.DoubleClickable)
			s.SetAbilities(false, abilities.Hoverable, abilities.Focusable, abilities.Activatable, abilities.TripleClickable)
			s.SetReadOnly(true)
		}
		row, col := lb.widgetIndex(w)
		row += lb.StartIndex
		ls.StyleValue(w, s, row, col)
		if row < lb.SliceSize {
			ls.StyleRow(w, row, col)
		}
	})
	wb.OnSelect(func(e events.Event) {
		e.SetHandled()
		lb.focusReadOnly()
		row, _ := lb.widgetIndex(w)
		lb.updateSelectRow(row, e.SelectMode())
		lb.lastClick = row + lb.StartIndex
	})
	wb.OnClick(func(e events.Event) {
		// a click with Shift or Command (Control), or any click in the
		// select mode, as on mobile, selects rows, instead of editing a cell,
		// except a Shift-click on a value that opens a dialog, which opens
		// it in a new window (see [InitValueButton])
		mode := e.SelectMode()
		if lb.SelectMode && mode == events.SelectOne {
			mode = events.ExtendOne
		}
		if mode == events.ExtendContinuous && wb.Property(valueDialogProperty) != nil {
			return // Shift opens the dialog of the value in a new window
		}
		if mode != events.ExtendOne && mode != events.ExtendContinuous {
			return
		}
		e.SetHandled()
		row, _ := lb.widgetIndex(w)
		lb.clickSelectRow(row, mode)
	})
	wb.OnDoubleClick(lb.HandleEvent)
	wb.On(events.ContextMenu, lb.HandleEvent)
	wb.OnFirst(events.ContextMenu, func(e events.Event) {
		// we must select the row for context menu actions
		lb.focusReadOnly()
		row, _ := lb.widgetIndex(w)
		lb.contextSelectRow(row)
	})
	if !lb.IsReadOnly() {
		wb.OnInput(lb.HandleEvent)
	}
}

// focusReadOnly focuses a read-only list when its rows are clicked,
// which are not focusable, so that the keys move among them. As for
// other clicked widgets, the focus is set quietly, without the focus style.
func (lb *ListBase) focusReadOnly() {
	if lb.CanFocus() && !lb.ContainsFocus() {
		lb.SetFocusQuiet()
	}
}

func (lb *ListBase) MakeRow(p *tree.Plan, i int) {
	ls := lb.This.(Lister)
	si, vi, invis := ls.SliceIndex(i)
	itxt := strconv.Itoa(i)
	val := lb.sliceElementValue(vi)

	if lb.ShowIndexes {
		lb.MakeGridIndex(p, i, si, itxt, invis)
	}

	// the variant re-makes the widget of an element that is no longer nil
	valnm := fmt.Sprintf("value-%s-%s%s", itxt, reflectx.ShortTypeName(lb.elementValue.Type()), valueVariant(val, ""))
	tree.AddNew(p, valnm, func() Value {
		return NewValue(val.Addr().Interface(), "")
	}, func(w Value) {
		wb := w.AsWidget()
		lb.MakeValue(w, i)
		if !lb.IsReadOnly() {
			variant := valueVariant(val, "")
			wb.OnChange(func(e events.Event) {
				lb.This.(Lister).UpdateMaxWidths()
				lb.SendChange(e)
				_, vi, _ := ls.SliceIndex(i)
				if valueVariant(lb.sliceElementValue(vi), "") != variant {
					lb.Update()
				}
			})
		}
		wb.Updater(func() {
			wb := w.AsWidget()
			_, vi, invis := ls.SliceIndex(i)
			val := lb.sliceElementValue(vi)
			Bind(val.Addr().Interface(), w)
			wb.SetReadOnly(lb.IsReadOnly())
			wb.SetState(!invis, states.Displayable)
			if lb.This.(Lister).HasStyler() {
				w.Style()
			}
			if invis {
				wb.SetSelected(false)
			}
		})
	})

}

func (lb *ListBase) MakeGridIndex(p *tree.Plan, i, si int, itxt string, invis bool) {
	ls := lb.This.(Lister)
	tree.AddAt(p, "index-"+itxt, func(w *Text) {
		w.SetProperty(ListRowProperty, i)
		w.Styler(func(s *styles.Style) {
			s.SetAbilities(true, abilities.DoubleClickable)
			s.SetAbilities(!lb.IsReadOnly(), abilities.Draggable, abilities.Droppable)
			s.Cursor = cursors.None
			nd := math32.Log10(float32(lb.SliceSize))
			nd = max(nd, 3)
			s.Min.X.Ch(nd + 2)
			s.Padding.Right.Dp(4)
			s.Text.Align = text.End
			s.Min.Y.Em(1)
			s.GrowWrap = false
		})
		w.OnSelect(func(e events.Event) {
			e.SetHandled()
			lb.updateSelectRow(i, e.SelectMode())
			lb.lastClick = si
		})
		w.OnDoubleClick(lb.HandleEvent)
		w.On(events.ContextMenu, lb.HandleEvent)
		if !lb.IsReadOnly() {
			w.On(events.DragStart, func(e events.Event) {
				lb.dragStart(e)
			})
			w.On(events.DragEnter, func(e events.Event) {
				e.SetHandled()
			})
			w.On(events.DragLeave, func(e events.Event) {
				e.SetHandled()
			})
			w.On(events.Drop, func(e events.Event) {
				lb.dragDrop(e)
			})
		}
		w.Updater(func() {
			si, _, invis := ls.SliceIndex(i)
			sitxt := strconv.Itoa(si)
			w.SetText(sitxt)
			w.SetReadOnly(lb.IsReadOnly())
			w.SetState(!invis, states.Displayable)
			if invis {
				w.SetSelected(false)
			}
		})
	})
}

// RowWidgetNs returns number of widgets per row and offset for index label
func (lb *ListBase) RowWidgetNs() (nWidgPerRow, idxOff int) {
	nWidgPerRow = 2
	idxOff = 1
	if !lb.ShowIndexes {
		nWidgPerRow -= 1
		idxOff = 0
	}
	return
}

// UpdateSliceSize updates and returns the size of the slice
// and sets SliceSize
func (lb *ListBase) UpdateSliceSize() int {
	sz := lb.sliceUnderlying.Len()
	lb.SliceSize = sz
	return sz
}

// widgetIndex returns the row and column indexes for given widget,
// from the properties set during construction.
func (lb *ListBase) widgetIndex(w Widget) (row, col int) {
	if rwi := w.AsTree().Property(ListRowProperty); rwi != nil {
		row = rwi.(int)
	}
	if cli := w.AsTree().Property(ListColProperty); cli != nil {
		col = cli.(int)
	}
	return
}

// shownRows returns the number of rows that fit in the allocated display
// size, the last one partly, which is one less than the
// [ListBase.VisibleRows] of widgets.
func (lb *ListBase) shownRows() int {
	return max(lb.VisibleRows-1, 1)
}

// UpdateStartIndex updates StartIndex to fit current view
func (lb *ListBase) UpdateStartIndex() {
	sz := lb.This.(Lister).UpdateSliceSize()
	if sz > lb.shownRows() {
		lastSt := sz - lb.shownRows()
		lb.StartIndex = min(lastSt, lb.StartIndex)
		lb.StartIndex = max(0, lb.StartIndex)
	} else {
		lb.StartIndex = 0
	}
}

// updateScroll updates the scroll value
func (lb *ListBase) updateScroll() {
	lg := lb.ListGrid
	if lg == nil {
		return
	}
	lg.updateScroll(lb.StartIndex)
}

// newAtRow inserts a new blank element at the given display row.
func (lb *ListBase) newAtRow(row int) {
	lb.This.(Lister).NewAt(lb.StartIndex + row)
}

// NewAt inserts a new blank element at the given index in the slice.
// -1 indicates to insert the element at the end.
func (lb *ListBase) NewAt(idx int) {
	if lb.isArray || lb.noNew {
		return
	}

	lb.NewAtSelect(idx)
	reflectx.SliceNewAt(lb.Slice, idx)
	if idx < 0 {
		idx = lb.SliceSize
	}

	lb.This.(Lister).UpdateSliceSize()
	lb.SelectIndexEvent(idx, events.SelectOne)
	lb.UpdateChange()
	lb.IndexGrabFocus(idx)
}

// deleteAtRow deletes the element at the given display row.
func (lb *ListBase) deleteAtRow(row int) {
	lb.This.(Lister).DeleteAt(lb.StartIndex + row)
}

// NewAtSelect updates the selected rows based on
// inserting a new element at the given index.
func (lb *ListBase) NewAtSelect(i int) {
	sl := lb.SelectedIndexesList(reflectx.Ascending)
	lb.ResetSelectedIndexes()
	for _, ix := range sl {
		if ix >= i {
			ix++
		}
		lb.SelectedIndexes[ix] = struct{}{}
	}
}

// DeleteAtSelect updates the selected rows based on
// deleting the element at the given index.
func (lb *ListBase) DeleteAtSelect(i int) {
	sl := lb.SelectedIndexesList(reflectx.Descending)
	lb.ResetSelectedIndexes()
	for _, ix := range sl {
		switch {
		case ix == i:
			continue
		case ix > i:
			ix--
		}
		lb.SelectedIndexes[ix] = struct{}{}
	}
}

// DeleteAt deletes the element at the given index from the slice.
func (lb *ListBase) DeleteAt(i int) {
	if lb.isArray {
		return
	}
	if i < 0 || i >= lb.SliceSize {
		return
	}
	lb.DeleteAtSelect(i)
	reflectx.SliceDeleteAt(lb.Slice, i)
	lb.This.(Lister).UpdateSliceSize()
	lb.UpdateChange()
}

func (lb *ListBase) MakeToolbar(p *tree.Plan) {
	if reflectx.IsNil(reflect.ValueOf(lb.Slice)) {
		return
	}
	if lb.isArray || lb.noNew || lb.IsReadOnly() {
		return
	}
	tree.Add(p, func(w *Button) {
		w.SetText("Add").SetIcon(icons.Add).SetTooltip("add a new element to the slice").
			OnClick(func(e events.Event) {
				lb.This.(Lister).NewAt(-1)
			})
	})
}

////////
//  Row access methods
//  NOTE: row = physical GUI display row, idx = slice index
//  not the same!

// sliceValue returns value interface at given slice index.
func (lb *ListBase) sliceValue(idx int) any {
	if idx < 0 || idx >= lb.SliceSize {
		fmt.Printf("core.ListBase: slice index out of range: %v\n", idx)
		return nil
	}
	val := reflectx.UnderlyingPointer(lb.sliceUnderlying.Index(idx)) // deal with pointer lists
	vali := val.Interface()
	return vali
}

// IsRowInBounds returns true if disp row is in bounds
func (lb *ListBase) IsRowInBounds(row int) bool {
	return row >= 0 && row < lb.VisibleRows
}

// rowFirstWidget returns the first widget for given row (could be index or
// not) -- false if out of range
func (lb *ListBase) rowFirstWidget(row int) (*WidgetBase, bool) {
	// (the first widget of a row is its value without indexes:
	// see RowWidgetNs)
	if !lb.IsRowInBounds(row) {
		return nil, false
	}
	nWidgPerRow, _ := lb.This.(Lister).RowWidgetNs()
	lg := lb.ListGrid
	w := lg.Children[row*nWidgPerRow].(Widget).AsWidget()
	return w, true
}

// RowGrabFocus grabs the focus for the first focusable widget
// in given row.  returns that element or nil if not successful
// note: grid must have already rendered for focus to be grabbed!
func (lb *ListBase) RowGrabFocus(row int) *WidgetBase {
	if !lb.IsRowInBounds(row) || lb.InFocusGrab { // range check
		return nil
	}
	nWidgPerRow, idxOff := lb.This.(Lister).RowWidgetNs()
	ridx := nWidgPerRow * row
	lg := lb.ListGrid
	w := lg.Child(ridx + idxOff).(Widget).AsWidget()
	if w.StateIs(states.Focused) {
		return w
	}
	lb.InFocusGrab = true
	w.SetFocus()
	lb.InFocusGrab = false
	return w
}

// IndexGrabFocus grabs the focus for the first focusable widget
// in given idx.  returns that element or nil if not successful.
func (lb *ListBase) IndexGrabFocus(idx int) *WidgetBase {
	lb.ScrollToIndex(idx)
	return lb.This.(Lister).RowGrabFocus(idx - lb.StartIndex)
}

// indexPos returns center of window position of index label for idx (ContextMenuPos)
func (lb *ListBase) indexPos(idx int) image.Point {
	row := min(max(idx-lb.StartIndex, 0), lb.VisibleRows-1)
	var pos image.Point
	w, ok := lb.rowFirstWidget(row)
	if ok {
		pos = w.ContextMenuPos(nil)
	}
	return pos
}

// rowFromPos returns the row that contains given vertical position, false if not found
func (lb *ListBase) rowFromPos(posY int) (int, bool) {
	// todo: could optimize search to approx loc, and search up / down from there
	for rw := 0; rw < lb.VisibleRows; rw++ {
		w, ok := lb.rowFirstWidget(rw)
		if ok {
			if w.Geom.TotalBBox.Min.Y < posY && posY < w.Geom.TotalBBox.Max.Y {
				return rw, true
			}
		}
	}
	return -1, false
}

// indexFromPos returns the idx that contains given vertical position, false if not found
func (lb *ListBase) indexFromPos(posY int) (int, bool) {
	row, ok := lb.rowFromPos(posY)
	if !ok {
		return -1, false
	}
	return row + lb.StartIndex, true
}

// ScrollToIndexNoUpdate ensures that given slice idx is visible
// by scrolling display as needed.
// This version does not update the slicegrid.
// Just computes the StartIndex and updates the scrollbar
func (lb *ListBase) ScrollToIndexNoUpdate(idx int) bool {
	if !lb.startIndexToShow(idx) {
		return false
	}
	lb.updateScroll()
	return true
}

// startIndexToShow sets the [ListBase.StartIndex] so that the given slice
// index is visible, returning whether it changed, without setting the
// scroll bar, as when the rows change in size, before the layout in
// which they do.
func (lb *ListBase) startIndexToShow(idx int) bool {
	if lb.VisibleRows == 0 {
		return false
	}
	if idx < lb.StartIndex {
		lb.StartIndex = max(0, idx)
		return true
	}
	if idx >= lb.StartIndex+(lb.shownRows()-1) {
		// not past the last start, from which the rows reach the end,
		// as the scroll bar does not go further (see [ListGrid.updateScroll])
		lb.StartIndex = idx - (lb.shownRows() - 4)
		lb.StartIndex = min(lb.StartIndex, lb.SliceSize-lb.shownRows())
		lb.StartIndex = max(0, lb.StartIndex)
		return true
	}
	return false
}

// ScrollToIndex ensures that given slice idx is visible
// by scrolling display as needed.
func (lb *ListBase) ScrollToIndex(idx int) bool {
	update := lb.ScrollToIndexNoUpdate(idx)
	if update {
		lb.Update()
	}
	return update
}

// sliceIndexByValue searches for first index that contains given value in slice;
// returns false if not found
func sliceIndexByValue(slc any, fldVal any) (int, bool) {
	svnp := reflectx.NonPointerValue(reflect.ValueOf(slc))
	sz := svnp.Len()
	for idx := range sz {
		rval := reflectx.NonPointerValue(svnp.Index(idx))
		if rval.Interface() == fldVal {
			return idx, true
		}
	}
	return -1, false
}

// moveDown moves the selection down to next row, using given select mode
// (from keyboard modifiers) -- returns newly selected row or -1 if failed
func (lb *ListBase) moveDown(selMode events.SelectModes) int {
	if lb.SelectedIndex >= lb.SliceSize-1 {
		lb.SelectedIndex = lb.SliceSize - 1
		return -1
	}
	lb.SelectedIndex++
	lb.SelectIndexEvent(lb.SelectedIndex, selMode)
	return lb.SelectedIndex
}

// moveDownEvent moves the selection down to next row, using given select
// mode (from keyboard modifiers) -- and emits select event for newly selected
// row
func (lb *ListBase) moveDownEvent(selMode events.SelectModes) int {
	nidx := lb.moveDown(selMode)
	if nidx >= 0 {
		lb.ScrollToIndex(nidx)
		lb.Send(events.Select) // todo: need to do this for the item?
	}
	return nidx
}

// moveUp moves the selection up to previous idx, using given select mode
// (from keyboard modifiers) -- returns newly selected idx or -1 if failed
func (lb *ListBase) moveUp(selMode events.SelectModes) int {
	if lb.SelectedIndex < 0 {
		lb.SelectedIndex = lb.lastClick
	}
	if lb.SelectedIndex <= 0 {
		lb.SelectedIndex = 0
		return -1
	}
	lb.SelectedIndex--
	lb.SelectIndexEvent(lb.SelectedIndex, selMode)
	return lb.SelectedIndex
}

// moveUpEvent moves the selection up to previous idx, using given select
// mode (from keyboard modifiers) -- and emits select event for newly selected idx
func (lb *ListBase) moveUpEvent(selMode events.SelectModes) int {
	nidx := lb.moveUp(selMode)
	if nidx >= 0 {
		lb.ScrollToIndex(nidx)
		lb.Send(events.Select)
	}
	return nidx
}

// movePageDown moves the selection down to next page, using given select mode
// (from keyboard modifiers) -- returns newly selected idx or -1 if failed
func (lb *ListBase) movePageDown(selMode events.SelectModes) int {
	if lb.SelectedIndex >= lb.SliceSize-1 {
		lb.SelectedIndex = lb.SliceSize - 1
		return -1
	}
	lb.SelectedIndex += lb.shownRows()
	lb.SelectedIndex = min(lb.SelectedIndex, lb.SliceSize-1)
	lb.SelectIndexEvent(lb.SelectedIndex, selMode)
	return lb.SelectedIndex
}

// movePageDownEvent moves the selection down to next page, using given select
// mode (from keyboard modifiers) -- and emits select event for newly selected idx
func (lb *ListBase) movePageDownEvent(selMode events.SelectModes) int {
	nidx := lb.movePageDown(selMode)
	if nidx >= 0 {
		lb.ScrollToIndex(nidx)
		lb.Send(events.Select)
	}
	return nidx
}

// movePageUp moves the selection up to previous page, using given select mode
// (from keyboard modifiers) -- returns newly selected idx or -1 if failed
func (lb *ListBase) movePageUp(selMode events.SelectModes) int {
	if lb.SelectedIndex <= 0 {
		lb.SelectedIndex = 0
		return -1
	}
	lb.SelectedIndex -= lb.shownRows()
	lb.SelectedIndex = max(0, lb.SelectedIndex)
	lb.SelectIndexEvent(lb.SelectedIndex, selMode)
	return lb.SelectedIndex
}

// movePageUpEvent moves the selection up to previous page, using given select
// mode (from keyboard modifiers) -- and emits select event for newly selected idx
func (lb *ListBase) movePageUpEvent(selMode events.SelectModes) int {
	nidx := lb.movePageUp(selMode)
	if nidx >= 0 {
		lb.ScrollToIndex(nidx)
		lb.Send(events.Select)
	}
	return nidx
}

////////  Selection: user operates on the index labels

// updateSelectRow updates the selection for the given row
func (lb *ListBase) updateSelectRow(row int, selMode events.SelectModes) {
	idx := row + lb.StartIndex
	if row < 0 || idx >= lb.SliceSize {
		return
	}
	sel := !lb.indexIsSelected(idx)
	lb.updateSelectIndex(idx, sel, selMode)
}

// updateSelectIndex updates the selection for the given index
func (lb *ListBase) updateSelectIndex(idx int, sel bool, selMode events.SelectModes) {
	if lb.IsReadOnly() && !lb.ReadOnlyMultiSelect {
		lb.unselectAllIndexes()
		if sel || lb.SelectedIndex == idx {
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
		}
		lb.Send(events.Select)
		lb.Restyle()
	} else {
		lb.SelectIndexEvent(idx, selMode)
	}
}

// clickSelectRow updates the selection for a click on the given row in the
// given mode: [events.ExtendOne] toggles its selection, and
// [events.ExtendContinuous] selects the rows from the one last clicked to
// it. Unlike [ListBase.SelectIndexEvent], the focus does not move to the
// row, as to a text field in it, which would show the keyboard on mobile.
func (lb *ListBase) clickSelectRow(row int, mode events.SelectModes) {
	idx := row + lb.StartIndex
	if row < 0 || idx >= lb.SliceSize {
		return
	}
	switch mode {
	case events.ExtendOne:
		if lb.indexIsSelected(idx) {
			lb.unselectIndex(idx)
			if lb.SelectedIndex == idx {
				lb.SelectedIndex = -1
				for i := range lb.SelectedIndexes {
					lb.SelectedIndex = max(lb.SelectedIndex, i)
				}
			}
		} else {
			lb.SelectIndex(idx)
			lb.SelectedIndex = idx
		}
		lb.lastClick = idx
	case events.ExtendContinuous:
		from := lb.lastClick
		if from < 0 || from >= lb.SliceSize {
			from = max(lb.SelectedIndex, idx)
		}
		for i := min(from, idx); i <= max(from, idx); i++ {
			lb.SelectIndex(i)
		}
		lb.SelectedIndex = idx
	}
	lb.Send(events.Select)
	lb.Restyle()
}

// contextSelectRow selects the given row for a context menu on it: only
// it, unless it is already selected, in which case the selection, as of
// several rows, is kept (as in file managers), with the row as the
// [ListBase.SelectedIndex], so that the context menu applies to all of them.
func (lb *ListBase) contextSelectRow(row int) {
	idx := row + lb.StartIndex
	if row < 0 || idx >= lb.SliceSize {
		return
	}
	lb.lastClick = idx
	if lb.indexIsSelected(idx) {
		lb.SelectedIndex = idx
		return
	}
	lb.updateSelectIndex(idx, true, events.SelectOne)
}

// selectIndexQuiet selects only the given slice index, if it is not
// already the selected one, without moving the focus, which is on that
// row or is going there, as for a click into a row.
func (lb *ListBase) selectIndexQuiet(idx int) {
	if idx < 0 || idx >= lb.SliceSize || (idx == lb.SelectedIndex && len(lb.SelectedIndexes) == 1 && lb.indexIsSelected(idx)) {
		return
	}
	lb.unselectAllIndexes()
	lb.SelectedIndex = idx
	lb.SelectIndex(idx)
	lb.lastClick = idx
	lb.Send(events.Select)
	lb.Restyle()
}

// selectFocusedRow selects the row with the focus, as after moving
// the focus there with the tab key, if it is not the selected one.
func (lb *ListBase) selectFocusedRow() {
	em := lb.Events()
	if em == nil || tree.IsNil(em.focus) || lb.ListGrid == nil {
		return
	}
	for n := em.focus.AsTree(); n != nil && n.This != lb.This; n = n.Parent.AsTree() {
		if n.Parent == lb.ListGrid.This {
			// a focused row that is selected keeps a multiple selection,
			// for the keys that act on it, such as copy.
			if row, ok := n.Property(ListRowProperty).(int); ok && !lb.indexIsSelected(row+lb.StartIndex) {
				lb.selectIndexQuiet(row + lb.StartIndex)
			}
			return
		}
		if n.Parent == nil {
			return
		}
	}
}

// indexIsSelected returns the selected status of given slice index
// SetDropIndex highlights the item at the given index as the target of
// a drop in progress, as for a folder that dragged files would be dropped
// into, or no item for -1.
func (lb *ListBase) SetDropIndex(idx int) {
	if lb.dropIndex == idx {
		return
	}
	lb.dropIndex = idx
	lb.NeedsRender()
}

// rowBackgroundOf returns the background of the row of the given item, at
// the given row of the grid.
func (lg *ListGrid) rowBackgroundOf(ls *ListBase, si, row int) image.Image {
	drop := si == ls.dropIndex
	return lg.rowBackground(ls.indexIsSelected(si) || drop, si%2 == 1, row == ls.hoverRow || drop)
}

func (lb *ListBase) indexIsSelected(idx int) bool {
	if lb.IsReadOnly() && !lb.ReadOnlyMultiSelect {
		return idx == lb.SelectedIndex
	}
	_, ok := lb.SelectedIndexes[idx]
	return ok
}

func (lb *ListBase) ResetSelectedIndexes() {
	lb.SelectedIndexes = make(map[int]struct{})
}

// SelectedIndexesList returns list of selected indexes,
// sorted either ascending or descending
func (lb *ListBase) SelectedIndexesList(order reflectx.SortOrder) []int {
	rws := make([]int, len(lb.SelectedIndexes))
	i := 0
	for r := range lb.SelectedIndexes {
		if r >= lb.SliceSize { // double safety check at this point
			delete(lb.SelectedIndexes, r)
			rws = rws[:len(rws)-1]
			continue
		}
		rws[i] = r
		i++
	}
	if order == reflectx.Descending {
		sort.Slice(rws, func(i, j int) bool {
			return rws[i] > rws[j]
		})
	} else {
		slices.Sort(rws)
	}
	return rws
}

// SelectIndex selects given idx (if not already selected) -- updates select
// status of index label
func (lb *ListBase) SelectIndex(idx int) {
	lb.SelectedIndexes[idx] = struct{}{}
}

// unselectIndex unselects given idx (if selected)
func (lb *ListBase) unselectIndex(idx int) {
	if lb.indexIsSelected(idx) {
		delete(lb.SelectedIndexes, idx)
	}
}

// unselectAllIndexes unselects all selected idxs
func (lb *ListBase) unselectAllIndexes() {
	lb.ResetSelectedIndexes()
}

// selectAllIndexes selects all idxs
func (lb *ListBase) selectAllIndexes() {
	lb.unselectAllIndexes()
	lb.SelectedIndexes = make(map[int]struct{}, lb.SliceSize)
	for idx := 0; idx < lb.SliceSize; idx++ {
		lb.SelectedIndexes[idx] = struct{}{}
	}
	lb.NeedsRender()
}

// SelectIndexEvent is called when a select event has been received (e.g., a
// mouse click) -- translates into selection updates -- gets selection mode
// from mouse event (ExtendContinuous, ExtendOne)
func (lb *ListBase) SelectIndexEvent(idx int, mode events.SelectModes) {
	if mode == events.NoSelect {
		return
	}
	idx = min(idx, lb.SliceSize-1)
	if idx < 0 {
		lb.ResetSelectedIndexes()
		return
	}
	// row := idx - sv.StartIndex // note: could be out of bounds

	switch mode {
	case events.SelectOne:
		if lb.indexIsSelected(idx) {
			if len(lb.SelectedIndexes) > 1 {
				lb.unselectAllIndexes()
			}
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
			lb.IndexGrabFocus(idx)
		} else {
			lb.unselectAllIndexes()
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
			lb.IndexGrabFocus(idx)
		}
		lb.Send(events.Select) //  sv.SelectedIndex)
	case events.ExtendContinuous:
		if len(lb.SelectedIndexes) == 0 {
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
			lb.IndexGrabFocus(idx)
			lb.Send(events.Select) //  sv.SelectedIndex)
		} else {
			minIndex := -1
			maxIndex := 0
			for r := range lb.SelectedIndexes {
				if minIndex < 0 {
					minIndex = r
				} else {
					minIndex = min(minIndex, r)
				}
				maxIndex = max(maxIndex, r)
			}
			cidx := idx
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
			if idx < minIndex {
				for cidx < minIndex {
					r := lb.moveDown(events.SelectQuiet) // just select
					cidx = r
				}
			} else if idx > maxIndex {
				for cidx > maxIndex {
					r := lb.moveUp(events.SelectQuiet) // just select
					cidx = r
				}
			}
			// the moves above change the selected index, which is where
			// the selection is extended from next, so it goes back to idx.
			lb.SelectedIndex = idx
			lb.IndexGrabFocus(idx)
			lb.Send(events.Select) //  sv.SelectedIndex)
		}
	case events.ExtendOne:
		if lb.indexIsSelected(idx) {
			lb.unselectIndexEvent(idx)
			lb.Send(events.Select) //  sv.SelectedIndex)
		} else {
			lb.SelectedIndex = idx
			lb.SelectIndex(idx)
			lb.IndexGrabFocus(idx)
			lb.Send(events.Select) //  sv.SelectedIndex)
		}
	case events.Unselect:
		lb.SelectedIndex = idx
		lb.unselectIndexEvent(idx)
	case events.SelectQuiet:
		lb.SelectedIndex = idx
		lb.SelectIndex(idx)
	case events.UnselectQuiet:
		lb.SelectedIndex = idx
		lb.unselectIndex(idx)
	}
	lb.Restyle()
}

// unselectIndexEvent unselects this idx (if selected) -- and emits a signal
func (lb *ListBase) unselectIndexEvent(idx int) {
	if lb.indexIsSelected(idx) {
		lb.unselectIndex(idx)
	}
}

////////  Copy / Cut / Paste

// mimeDataIndex adds mimedata for given idx: an application/json of the struct
func (lb *ListBase) mimeDataIndex(md *mimedata.Mimes, idx int) {
	val := lb.sliceValue(idx)
	b, err := json.MarshalIndent(val, "", "  ")
	if err == nil {
		*md = append(*md, &mimedata.Data{Type: fileinfo.DataJSON, Data: b})
	} else {
		log.Printf("ListBase MimeData JSON Marshall error: %v\n", err)
	}
}

// fromMimeData creates a slice of structs from mime data
func (lb *ListBase) fromMimeData(md mimedata.Mimes) []any {
	svtyp := lb.sliceUnderlying.Type()
	sl := make([]any, 0, len(md))
	for _, d := range md {
		if d.Type == fileinfo.DataJSON {
			nval := reflect.New(svtyp.Elem()).Interface()
			err := json.Unmarshal(d.Data, nval)
			if err == nil {
				sl = append(sl, nval)
			} else {
				log.Printf("ListBase FromMimeData: JSON load error: %v\n", err)
			}
		}
	}
	return sl
}

// MimeDataType returns the data type for mime clipboard (copy / paste) data
// e.g., fileinfo.DataJson
func (lb *ListBase) MimeDataType() string {
	return fileinfo.DataJSON
}

// CopySelectToMime copies selected rows to mime data
func (lb *ListBase) CopySelectToMime() mimedata.Mimes {
	nitms := len(lb.SelectedIndexes)
	if nitms == 0 {
		return nil
	}
	ixs := lb.SelectedIndexesList(reflectx.Ascending)
	md := make(mimedata.Mimes, 0, nitms)
	for _, i := range ixs {
		lb.mimeDataIndex(&md, i)
	}
	return md
}

// copyIndexes copies selected idxs to system.Clipboard, optionally resetting the selection
func (lb *ListBase) copyIndexes(reset bool) { //types:add
	nitms := len(lb.SelectedIndexes)
	if nitms == 0 {
		return
	}
	md := lb.This.(Lister).CopySelectToMime()
	if md != nil {
		lb.Clipboard().Write(md)
	}
	if reset {
		lb.unselectAllIndexes()
	}
}

// cutIndexes copies selected indexes to system.Clipboard and deletes selected indexes
func (lb *ListBase) cutIndexes() { //types:add
	if len(lb.SelectedIndexes) == 0 {
		return
	}

	lb.copyIndexes(false)
	ixs := lb.SelectedIndexesList(reflectx.Descending)
	idx := ixs[0]
	lb.unselectAllIndexes()
	for _, i := range ixs {
		lb.This.(Lister).DeleteAt(i)
	}
	lb.SendChange()
	lb.SelectIndexEvent(idx, events.SelectOne)
	lb.Update()
}

// pasteIndex pastes clipboard at given idx
func (lb *ListBase) pasteIndex(idx int) { //types:add
	lb.tmpIndex = idx
	dt := lb.This.(Lister).MimeDataType()
	md := lb.Clipboard().Read([]string{dt})
	if md != nil {
		lb.pasteMenu(md, lb.tmpIndex)
	}
}

// treeLister is implemented by lists of trees, such as [TreeTable], for
// the copy and paste operations that work differently on trees, where
// pasting is relative to the item at an index, and a move deletes the
// moved items wherever they are, not those at the indexes of the rows.
type treeLister interface {
	makeTreePasteMenu(m *Scene, md mimedata.Mimes, idx int, mod events.DropMods, fun func())
	dropDeleteItems()
}

// makePasteMenu makes the menu of options for paste events
func (lb *ListBase) makePasteMenu(m *Scene, _ image.Point, md mimedata.Mimes, idx int, mod events.DropMods, fun func()) {
	if tp, ok := lb.This.(treeLister); ok {
		tp.makeTreePasteMenu(m, md, idx, mod, fun)
		return
	}
	ls := lb.This.(Lister)
	if mod == events.DropCopy {
		NewButton(m).SetText("Assign to").OnClick(func(e events.Event) {
			ls.PasteAssign(md, idx)
			if fun != nil {
				fun()
			}
		})
	}
	NewButton(m).SetText("Insert before").OnClick(func(e events.Event) {
		ls.PasteAtIndex(md, idx)
		if fun != nil {
			fun()
		}
	})
	NewButton(m).SetText("Insert after").OnClick(func(e events.Event) {
		ls.PasteAtIndex(md, idx+1)
		if fun != nil {
			fun()
		}
	})
	NewButton(m).SetText("Cancel")
}

// pasteMenu performs a paste from the clipboard using given data -- pops up
// a menu to determine what specifically to do
func (lb *ListBase) pasteMenu(md mimedata.Mimes, idx int) {
	lb.unselectAllIndexes()
	mf := func(m *Scene, pos image.Point) {
		lb.makePasteMenu(m, pos, md, idx, events.DropCopy, nil)
	}
	pos := lb.indexPos(idx)
	NewMenu(mf, lb.This.(Widget), pos).Run()
}

// PasteAssign assigns mime data (only the first one!) to this idx
func (lb *ListBase) PasteAssign(md mimedata.Mimes, idx int) {
	sl := lb.fromMimeData(md)
	if len(sl) == 0 {
		return
	}
	ns := sl[0]
	lb.sliceUnderlying.Index(idx).Set(reflect.ValueOf(ns).Elem())
	lb.UpdateChange()
}

// PasteAtIndex inserts object(s) from mime data at (before) given slice index
func (lb *ListBase) PasteAtIndex(md mimedata.Mimes, idx int) {
	sl := lb.fromMimeData(md)
	if len(sl) == 0 {
		return
	}
	svl := reflect.ValueOf(lb.Slice)
	svnp := lb.sliceUnderlying

	for _, ns := range sl {
		sz := svnp.Len()
		svnp = reflect.Append(svnp, reflect.ValueOf(ns).Elem())
		svl.Elem().Set(svnp)
		if idx >= 0 && idx < sz {
			reflect.Copy(svnp.Slice(idx+1, sz+1), svnp.Slice(idx, sz))
			svnp.Index(idx).Set(reflect.ValueOf(ns).Elem())
			svl.Elem().Set(svnp)
		}
		idx++
	}

	lb.sliceUnderlying = reflectx.NonPointerValue(reflect.ValueOf(lb.Slice)) // need to update after changes

	lb.SendChange()
	lb.SelectIndexEvent(idx, events.SelectOne)
	lb.Update()
}

// duplicate copies selected items and inserts them after current selection --
// return idx of start of duplicates if successful, else -1
func (lb *ListBase) duplicate() int { //types:add
	nitms := len(lb.SelectedIndexes)
	if nitms == 0 {
		return -1
	}
	ixs := lb.SelectedIndexesList(reflectx.Descending) // last first
	pasteAt := ixs[0]
	lb.copyIndexes(true)
	dt := lb.This.(Lister).MimeDataType()
	md := lb.Clipboard().Read([]string{dt})
	lb.This.(Lister).PasteAtIndex(md, pasteAt)
	return pasteAt
}

//////// Drag-n-Drop

// dragSelectRow selects the row where the given drag started, where the
// mouse was pressed, if it is not selected already, so that the row that is
// dragged is the one that was pressed, and returns false if there is none.
// It replaces the selection, rather than extending it with the modifier
// keys of the drag, which choose whether the drop copies or moves.
func (lb *ListBase) dragSelectRow(e events.Event) bool {
	row, _, isValid := lb.ListGrid.indexFromPixel(e.StartPos())
	if !isValid {
		return false
	}
	if !lb.indexIsSelected(row + lb.StartIndex) {
		lb.updateSelectRow(row, events.SelectOne)
	}
	return true
}

func (lb *ListBase) dragStart(e events.Event) {
	if !lb.dragSelectRow(e) {
		return
	}
	ixs := lb.SelectedIndexesList(reflectx.Ascending)
	if len(ixs) == 0 {
		return
	}
	md := lb.This.(Lister).CopySelectToMime()
	// the list is the source of the drag, which gets the DropDeleteSource
	// of a move, with the image of the first row, and it keeps the indexes
	// of the dragged items, to delete them after a move
	w, ok := lb.rowFirstWidget(ixs[0] - lb.StartIndex)
	if ok {
		lb.draggedIndexes = ixs
		lb.Scene.Events.dragStartFrom(lb.This.(Widget), w, md, e)
		e.SetHandled()
	}
}

func (lb *ListBase) dragDrop(e events.Event) {
	de := e.(*events.DragDrop)
	if de.Data == nil || lb.IsReadOnly() { // (made read-only after Init)
		return
	}
	pos := de.Pos()
	idx, ok := lb.indexFromPos(pos.Y)
	if ok {
		lb.tmpIndex = idx
		if de.Source == lb.This {
			lb.shiftDraggedIndexes(idx)
		}
		md := de.Data.(mimedata.Mimes)
		mf := func(m *Scene, pos image.Point) {
			lb.Scene.Events.DragMenuAddModText(m, de.DropMod)
			lb.makePasteMenu(m, pos, md, idx, de.DropMod, func() {
				lb.dropFinalize(de)
			})
		}
		pos := lb.indexPos(lb.tmpIndex)
		NewMenu(mf, lb.This.(Widget), pos).Run()
	}
}

// dropFinalize is called to finalize Drop actions on the Source node.
// Only relevant for DropMod == DropMove.
func (lb *ListBase) dropFinalize(de *events.DragDrop) {
	lb.NeedsLayout()
	lb.unselectAllIndexes()
	lb.Scene.Events.DropFinalize(de) // sends DropDeleteSource to Source
}

// dropDeleteSource handles delete source event for DropMove case
func (lb *ListBase) dropDeleteSource(_ events.Event) {
	if tl, ok := lb.This.(treeLister); ok {
		tl.dropDeleteItems()
		return
	}
	if len(lb.draggedIndexes) == 0 {
		return
	}
	sort.Slice(lb.draggedIndexes, func(i, j int) bool {
		return lb.draggedIndexes[i] > lb.draggedIndexes[j]
	})
	idx := lb.draggedIndexes[0]
	for _, i := range lb.draggedIndexes {
		lb.This.(Lister).DeleteAt(i)
	}
	lb.draggedIndexes = nil
	lb.SelectIndexEvent(idx, events.SelectOne)
}

// shiftDraggedIndexes shifts the dragged indexes for the insertion of
// the dragged items at the given index of the same list, as for a move
// within it, so that they are the indexes of the items to delete after it.
func (lb *ListBase) shiftDraggedIndexes(idx int) {
	sz := len(lb.draggedIndexes)
	for i, ix := range lb.draggedIndexes {
		if ix > idx {
			lb.draggedIndexes[i] = ix + sz // make room for insertion
		}
	}
}

func (lb *ListBase) contextMenu(m *Scene, pos image.Point) {
	if lb.IsReadOnly() || lb.isArray {
		NewButton(m).SetText("Copy").SetIcon(icons.Copy).OnClick(func(e events.Event) {
			lb.copyIndexes(true)
		})
		NewSeparator(m)
		NewButton(m).SetText("Toggle indexes").SetIcon(icons.Numbers).OnClick(func(e events.Event) {
			lb.ShowIndexes = !lb.ShowIndexes
			lb.Update()
		})
		return
	}
	if !lb.noNew {
		NewButton(m).SetText("Add row").SetIcon(icons.Add).OnClick(func(e events.Event) {
			lb.newAtRow((lb.SelectedIndex - lb.StartIndex) + 1)
		})
	}
	NewButton(m).SetText("Delete row").SetIcon(icons.Delete).OnClick(func(e events.Event) {
		lb.deleteAtRow(lb.SelectedIndex - lb.StartIndex)
	})
	NewSeparator(m)
	NewButton(m).SetText("Copy").SetIcon(icons.Copy).OnClick(func(e events.Event) {
		lb.copyIndexes(true)
	})
	NewButton(m).SetText("Cut").SetIcon(icons.Cut).OnClick(func(e events.Event) {
		lb.cutIndexes()
	})
	NewButton(m).SetText("Paste").SetIcon(icons.Paste).OnClick(func(e events.Event) {
		lb.pasteIndex(lb.SelectedIndex)
	})
	NewButton(m).SetText("Duplicate").SetIcon(icons.Copy).OnClick(func(e events.Event) {
		lb.duplicate()
	})
	NewSeparator(m)
	NewButton(m).SetText("Toggle indexes").SetIcon(icons.Numbers).OnClick(func(e events.Event) {
		lb.ShowIndexes = !lb.ShowIndexes
		lb.Update()
	})
}

// keyInputNav supports multiple selection navigation keys
func (lb *ListBase) keyInputNav(kt events.Event) {
	kf := keymap.Of(kt.KeyChord())
	selMode := events.SelectModeBits(kt.Modifiers())
	if selMode == events.SelectOne {
		if lb.SelectMode {
			selMode = events.ExtendContinuous
		}
	}
	switch kf {
	case keymap.CancelSelect:
		lb.unselectAllIndexes()
		lb.SelectMode = false
		kt.SetHandled()
	case keymap.MoveDown:
		lb.moveDownEvent(selMode)
		kt.SetHandled()
	case keymap.MoveUp:
		lb.moveUpEvent(selMode)
		kt.SetHandled()
	case keymap.PageDown:
		lb.movePageDownEvent(selMode)
		kt.SetHandled()
	case keymap.PageUp:
		lb.movePageUpEvent(selMode)
		kt.SetHandled()
	case keymap.SelectMode:
		lb.SelectMode = !lb.SelectMode
		kt.SetHandled()
	case keymap.SelectAll:
		lb.selectAllIndexes()
		lb.SelectMode = false
		kt.SetHandled()
	}
}

func (lb *ListBase) keyInputEditable(kt events.Event) {
	lb.selectFocusedRow()
	lb.keyInputNav(kt)
	if kt.IsHandled() {
		return
	}
	idx := lb.SelectedIndex
	kf := keymap.Of(kt.KeyChord())
	if DebugSettings.KeyEventTrace {
		slog.Info("ListBase KeyInput", "widget", lb, "keyFunction", kf)
	}
	switch kf {
	// case keymap.Delete: // too dangerous
	// 	sv.This.(Lister).SliceDeleteAt(sv.SelectedIndex)
	// 	sv.SelectMode = false
	// 	sv.SelectIndexEvent(idx, events.SelectOne)
	// 	kt.SetHandled()
	case keymap.Duplicate:
		nidx := lb.duplicate()
		lb.SelectMode = false
		if nidx >= 0 {
			lb.SelectIndexEvent(nidx, events.SelectOne)
		}
		kt.SetHandled()
	case keymap.Insert:
		lb.This.(Lister).NewAt(idx)
		lb.SelectMode = false
		lb.SelectIndexEvent(idx+1, events.SelectOne) // todo: somehow nidx not working
		kt.SetHandled()
	case keymap.InsertAfter:
		lb.This.(Lister).NewAt(idx + 1)
		lb.SelectMode = false
		lb.SelectIndexEvent(idx+1, events.SelectOne)
		kt.SetHandled()
	case keymap.Copy:
		lb.copyIndexes(true)
		lb.SelectMode = false
		lb.SelectIndexEvent(idx, events.SelectOne)
		kt.SetHandled()
	case keymap.Cut:
		lb.cutIndexes()
		lb.SelectMode = false
		kt.SetHandled()
	case keymap.Paste:
		lb.pasteIndex(lb.SelectedIndex)
		lb.SelectMode = false
		kt.SetHandled()
	}
}

func (lb *ListBase) keyInputReadOnly(kt events.Event) {
	if lb.ReadOnlyMultiSelect {
		lb.keyInputNav(kt)
		if kt.IsHandled() {
			return
		}
	}
	selMode := kt.SelectMode()
	if lb.SelectMode {
		selMode = events.ExtendOne
	}
	kf := keymap.Of(kt.KeyChord())
	if DebugSettings.KeyEventTrace {
		slog.Info("ListBase ReadOnly KeyInput", "widget", lb, "keyFunction", kf)
	}
	idx := lb.SelectedIndex
	switch {
	case kf == keymap.MoveDown:
		ni := idx + 1
		if ni < lb.SliceSize {
			lb.ScrollToIndex(ni)
			lb.updateSelectIndex(ni, true, selMode)
			kt.SetHandled()
		}
	case kf == keymap.MoveUp:
		ni := idx - 1
		if ni >= 0 {
			lb.ScrollToIndex(ni)
			lb.updateSelectIndex(ni, true, selMode)
			kt.SetHandled()
		}
	case kf == keymap.PageDown:
		ni := min(idx+lb.shownRows()-1, lb.SliceSize-1)
		lb.ScrollToIndex(ni)
		lb.updateSelectIndex(ni, true, selMode)
		kt.SetHandled()
	case kf == keymap.PageUp:
		ni := max(idx-(lb.shownRows()-1), 0)
		lb.ScrollToIndex(ni)
		lb.updateSelectIndex(ni, true, selMode)
		kt.SetHandled()
	case kf == keymap.Enter || kf == keymap.Accept || kt.KeyRune() == ' ':
		lb.Send(events.DoubleClick, kt)
		kt.SetHandled()
	}
}

func (lb *ListBase) SizeFinal() {
	lg := lb.ListGrid
	if lg == nil {
		lb.Frame.SizeFinal()
		return
	}
	localIter := 0
	for (lb.MakeIter < 2 || lb.VisibleRows != lg.visibleRows) && localIter < 2 {
		if lb.VisibleRows != lg.visibleRows {
			lb.setVisibleRows(lg.visibleRows)
		} else {
			lg.StyleTree()
		}
		lg.sizeFinalUpdateChildrenSizes()
		lb.MakeIter++
		localIter++
	}
	lb.Frame.SizeFinal()
}

// setVisibleRows sets the number of visible rows and updates the list.
// The item of a cell with the focus stays focused, as when the virtual
// keyboard for typing into it shrinks the window: the rows are widgets
// for the items from the [ListBase.StartIndex], which can change, so the
// focus moves to the cell of the item in its row, after scrolling it into
// view if it is no longer in the rows (see [ListBase.keepFocusedItem]).
func (lb *ListBase) setVisibleRows(n int) {
	idx, pos, foc := lb.focusedCell()
	ed := saveEdit(foc)
	start := lb.StartIndex
	sel := lb.SelectedIndex
	selShown := sel >= start && sel < start+lb.shownRows()
	lb.VisibleRows = n
	lb.Update()
	switch {
	case foc != nil:
		lb.keepFocusedItem(idx, pos, ed, foc, true)
	case selShown && (sel < lb.StartIndex || sel >= lb.StartIndex+lb.shownRows()-1):
		// the selected item stays in view without the focus, as a new
		// item whose cell is focused once shown, which shows the virtual
		// keyboard that shrinks the rows
		if lb.startIndexToShow(sel) {
			lb.Update()
		}
	}
	if lb.StartIndex != start {
		// the scroll bar is set once laid out, before any scrolling
		// to the cell of the focus
		lb.Defer(lb.updateScroll)
	}
}

// keepFocusedItem keeps the focus on the cell at the given position in
// the row of the given slice index, which had the given focused widget,
// with the given edit in progress (see [saveEdit]), after the rows were
// updated, as the rows are widgets for the items from the
// [ListBase.StartIndex], which can change: if the item is no longer in
// the rows, it is scrolled into view if scroll, or else (when scrolled
// away from, after its edit is completed) the focus is cleared; if its
// cell is another widget, the focus moves there, without losing it in
// between, which would hide the virtual keyboard, as for a new focus.
// The edit continues in the cell (whose text the update set again).
func (lb *ListBase) keepFocusedItem(idx, pos int, ed *cellEdit, foc Widget, scroll bool) {
	em := lb.Events()
	if em == nil || em.focus != foc {
		return
	}
	if idx < lb.StartIndex || idx >= lb.StartIndex+lb.VisibleRows {
		if !scroll {
			em.setFocus(nil)
			return
		}
		// the scroll bar is set once laid out, as the rows may be
		// changing in size
		lb.startIndexToShow(idx)
		lb.Update()
		lb.Defer(lb.updateScroll)
	}
	cell := lb.cellOf(idx, pos)
	if cell == nil {
		return
	}
	if foc.AsTree().This == cell.This || (foc.AsTree().This != nil && isParentOf(cell.This.(Widget), foc)) {
		ed.restore(foc) // the same cell
		return
	}
	em.focus = nil // (without the focus lost event)
	if foc.AsTree().This != nil {
		foc.AsWidget().SetState(false, states.Focused)
		// the edit goes with the focus, so it must not stay in the
		// widget left behind, which is for another item now
		if tf, ok := foc.(*TextField); ok {
			tf.revert()
			tf.stopCursor()
		}
	}
	lb.Defer(func() { // (once it is laid out, for scrolling to it)
		lb.updateScroll()
		if em.focus != nil {
			return
		}
		cell := lb.cellOf(idx, pos)
		if cell == nil {
			return
		}
		cell.SetFocus()
		if em.focus != nil { // (the text field in the cell, as in a tree table)
			ed.restore(em.focus)
		}
	})
}

// cellOf returns the cell at the given position in the row of the given
// slice index, or nil if it is not in the rows.
func (lb *ListBase) cellOf(idx, pos int) *WidgetBase {
	nw, _ := lb.This.(Lister).RowWidgetNs()
	if lb.ListGrid == nil || idx < lb.StartIndex || idx >= lb.StartIndex+lb.VisibleRows || pos < 0 || pos >= nw {
		return nil
	}
	k := nw*(idx-lb.StartIndex) + pos
	if k >= lb.ListGrid.NumChildren() {
		return nil
	}
	return lb.ListGrid.Child(k).(Widget).AsWidget()
}

// cellEdit is the edit in progress in a [TextField] of a cell: its text
// and cursor, which are kept when the rows are updated, which sets the
// text of the cells from their items again, discarding any edit.
type cellEdit struct {
	text   []rune
	cursor int
	edited bool
}

// saveEdit returns the edit in progress in the given focused widget of a
// cell, if it is a [TextField], or nil.
func saveEdit(foc Widget) *cellEdit {
	tf, ok := foc.(*TextField)
	if !ok || tf.This == nil {
		return nil
	}
	return &cellEdit{text: slices.Clone(tf.editText), cursor: tf.cursorPos, edited: tf.edited}
}

// restore continues the edit in the given widget, which is a [TextField]
// of the cell of the same item.
func (ed *cellEdit) restore(w Widget) {
	tf, ok := w.(*TextField)
	if ed == nil || !ok {
		return
	}
	if ed.edited {
		tf.editText = slices.Clone(ed.text)
		tf.edited = true
		tf.renderVisible = nil
	}
	tf.cursorPos = min(ed.cursor, len(tf.editText))
	tf.NeedsRender()
}

// commitEdit completes any edit of the given focused widget of a cell,
// a [TextField], as before the rows are scrolled away from its item.
func commitEdit(foc Widget) {
	if tf, ok := foc.(*TextField); ok && tf.edited {
		tf.editDone()
	}
}

// focusedCell returns the slice index of the row of the cell of the grid
// with the focus (or containing it), and the position of the cell in its
// row, and the focused widget, which is nil if there is none in the grid.
func (lb *ListBase) focusedCell() (idx, pos int, foc Widget) {
	em := lb.Events()
	if em == nil || tree.IsNil(em.focus) || lb.ListGrid == nil {
		return
	}
	for n := em.focus.AsTree(); n != nil && n.This != lb.This; n = n.Parent.AsTree() {
		if n.Parent == lb.ListGrid.This {
			row, ok := n.Property(ListRowProperty).(int)
			if !ok {
				return
			}
			nw, _ := lb.This.(Lister).RowWidgetNs()
			return row + lb.StartIndex, n.IndexInParent() - nw*row, em.focus
		}
		if n.Parent == nil {
			return
		}
	}
	return
}

//////// Search interface

// TextRunes returns any text content associated with the widget, to be used
// for Search for example. If this is nil, then it is excluded from search.
func (lb *ListBase) TextRunes() []rune {
	return nil
}

// Search returns text search results for this widget, searching for
// the find string with given case sensitivity. It is up to each widget
// to define the meaning of the Region line, char values for the matches.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (lb *ListBase) Search(find string, useCase CaseSensitive) ([]textpos.Match, bool) {
	var results []textpos.Match
	for rw := range lb.SliceSize {
		val := lb.sliceElementValue(rw)
		str := reflectx.ToString(val.Interface())
		m := SearchRunes([]rune(str), find, useCase)
		if len(m) == 0 {
			continue
		}
		for i := range m {
			m[i].Region.Start.Line = rw
			m[i].Region.End.Line = rw
		}
		results = append(results, m...)
	}
	return results, true
}

// HighlightMatches does highlighting of the given matches within this widget,
// where the matches are as returned from the Search method.
// Passing a nil causes matches to be reset.
// Any existing highlighting should always be reset first regardless.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (lb *ListBase) HighlightMatches(matches []textpos.Match) bool {
	nWidgPerRow, idxOff := lb.RowWidgetNs()
	lg := lb.ListGrid
	for i := range lb.VisibleRows {
		ridx := nWidgPerRow * i
		w := lg.Child(ridx + idxOff).(Widget)
		w.SelectMatch(matches, 0, SelectNoScroll, SelectReset)
		w.HighlightMatches(nil) // reset
	}
	if matches == nil {
		return true
	}
	for _, m := range matches {
		rw := m.Region.Start.Line
		if rw < lb.StartIndex || rw >= lb.StartIndex+lb.VisibleRows {
			continue
		}
		ridx := nWidgPerRow * (rw - lb.StartIndex)
		w := lg.Child(ridx + idxOff).(Widget)
		w.HighlightMatches([]textpos.Match{m})
	}
	return true
}

// SelectMatch selects match at given index from among those returned
// from the Search method. scroll = scroll widget into view.
// reset = clear selection instead of selecting.
func (lb *ListBase) SelectMatch(matches []textpos.Match, index int, scroll SelectionScroll, reset SelectionReset) {
	nWidgPerRow, idxOff := lb.RowWidgetNs()
	match := matches[index]
	lg := lb.ListGrid
	rw := match.Region.Start.Line
	if rw < lb.StartIndex || rw >= lb.StartIndex+lb.VisibleRows {
		if reset == SelectReset || scroll == SelectNoScroll {
			return
		}
		lb.ScrollToIndex(rw)
		lb.HighlightMatches(matches)
	}
	if rw < lb.StartIndex || rw >= lb.StartIndex+lb.VisibleRows { // shouldn't happen
		return
	}
	ridx := nWidgPerRow * (rw - lb.StartIndex)
	w := lg.Child(ridx + idxOff).(Widget)
	w.SelectMatch(matches, index, SelectNoScroll, reset) // no scroll is key!
}

//////// ListGrid

// ListGrid handles the resizing logic for all [Lister]s.
type ListGrid struct { //core:no-new
	Frame

	// minRows is set from parent [List]
	minRows int

	// height of a single row, computed during layout
	rowHeight float32

	// total number of rows visible in allocated display size
	visibleRows int

	// Various computed backgrounds
	bgStripe, bgSelect, bgSelectStripe, bgHover, bgHoverStripe, bgHoverSelect, bgHoverSelectStripe image.Image

	// lastBackground is the background for which modified
	// backgrounds were computed -- don't update if same
	lastBackground image.Image
}

func (lg *ListGrid) Init() {
	lg.Frame.Init()
	lg.handleKeyNav = false
	lg.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
	})
	// (these run before the scrolling of the frame, added before them)
	lg.On(events.Scroll, func(e events.Event) {
		if lg.AbilityIs(abilities.ScrollableUnattended) || lg.StateIs(states.Focused) || lg.StateIs(states.Attended) {
			lg.endEdit()
		}
	})
	lg.On(events.SlideStart, func(e events.Event) {
		if touchScrolls() { // (a scroll on mobile)
			lg.endEdit()
		}
	})
}

// endEdit applies the edit of the text field of a cell with the focus,
// and clears the focus of any cell, as the user starts scrolling the rows:
// the rows are widgets for other items as they scroll, and the focus
// highlight of a cell (as of a check box, focused after the text field
// before it) would move with its item while scrolling.
func (lg *ListGrid) endEdit() {
	if !lg.HasScroll[math32.Y] {
		return
	}
	ls := lg.list()
	_, _, foc := ls.focusedCell()
	if foc == nil {
		return
	}
	commitEdit(foc)
	if em := ls.Events(); em != nil && em.focus == foc {
		em.setFocus(nil)
	}
}

func (lg *ListGrid) SizeFromChildren(iter int, pass LayoutPasses) math32.Vector2 {
	lg.fixColumnWidths()
	csz := lg.Frame.SizeFromChildren(iter, pass)
	rht, err := lg.layout.rowHeight(0, 0)
	rht += lg.layout.Gap.Y
	if err != nil {
		// fmt.Println("ListGrid Sizing Error:", err)
		lg.rowHeight = 42
	}
	lg.rowHeight = rht
	if lg.rowHeight == 0 {
		// fmt.Println("ListGrid Sizing Error: RowHeight should not be 0!", sg)
		lg.rowHeight = 42
	}
	// the rows that fit, the last one partly, and one more for the row
	// partly shown at the bottom when the top row is partly scrolled out
	// of view (see [ListBase.shownRows])
	allocHt := lg.Geom.Size.Alloc.Content.Y
	shown := lg.minRows
	if allocHt > lg.rowHeight {
		shown = max(int(math32.Ceil(allocHt/lg.rowHeight)), lg.minRows)
	}
	lg.visibleRows = shown + 1
	minHt := lg.rowHeight * float32(lg.minRows)
	// fmt.Println("VisRows:", sg.VisRows, "rh:", sg.RowHeight, "ht:", minHt)
	// visHt := sg.RowHeight * float32(sg.VisRows)
	csz.Y = minHt
	// room for the vertical scrollbar, which would otherwise be taken from
	// the width of the rows, which then overflow (see [Frame.ManageOverflow])
	if lg.HasScroll[math32.Y] {
		csz.X += math32.Ceil(lg.Styles.ScrollbarWidth.Dots)
	}
	return csz
}

// ColumnWidther is implemented by lists with columns whose widths
// can be set, such as [Table], for which the [ListGrid] makes the
// cells of the columns have those widths, with the [ListColProperty]
// of each cell as its column.
type ColumnWidther interface {
	// ColumnWidthDots returns the width of the given column in dots,
	// or 0 if it is automatic.
	ColumnWidthDots(col int) float32
}

// fixColumnWidths sets the widths of the cells in the columns whose
// widths are set, which do not grow. This is done in the layout, where
// the sizes of their padding, borders, and margins are known.
func (lg *ListGrid) fixColumnWidths() {
	cw, ok := lg.list().This.(ColumnWidther)
	if !ok {
		return
	}
	lg.forVisibleChildren(func(i int, w Widget, wb *WidgetBase) bool {
		col, ok := wb.Property(ListColProperty).(int)
		if !ok {
			return tree.Continue
		}
		width := cw.ColumnWidthDots(col)
		if width <= 0 {
			return tree.Continue
		}
		wb.Styles.Grow.X = 0
		sz := &wb.Geom.Size
		space := sz.Actual.Total.X - sz.Actual.Content.X
		sz.Actual.Total.X, sz.Actual.Content.X = width, max(width-space, 0)
		sz.Alloc.Total.X, sz.Alloc.Content.X = sz.Actual.Total.X, sz.Actual.Content.X
		return tree.Continue
	})
}

// layoutCells lays out the widgets in the cells of the grid again for the
// new values that the rows show after scrolling, without a layout of the
// scene, which takes much longer: each in its cell, whose allocation is
// kept, and then they are positioned in their cells again. The columns
// keep their widths, but the widgets in them get the sizes of their new
// values, as the icon and text of a file button that shows a longer file
// name than the one before it in its row (#1491).
func (lg *ListGrid) layoutCells() {
	// the passes of the layout of the grid, for its cells (see
	// [ListGrid.SizeFromChildren]), with their allocations kept
	lg.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		alloc := cwb.Geom.Size.Alloc
		cw.SizeUp()
		cwb.Geom.Size.Alloc = alloc
		return tree.Continue
	})
	lg.fixColumnWidths()
	lg.forVisibleChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		for iter := range layoutIters {
			if !cw.SizeDown(iter) {
				break
			}
		}
		cw.SizeFinal()
		return tree.Continue
	})
	lg.fixColumnWidths()
	lg.Position()
	lg.list().ApplyScenePos()
}

func (lg *ListGrid) list() *ListBase {
	ls := tree.ParentByType[Lister](lg)
	return ls.AsListBase()
}

func (lg *ListGrid) ScrollChanged(d math32.Dims, sb *Slider) {
	if d == math32.X {
		lg.Frame.ScrollChanged(d, sb)
		return
	}
	ls := lg.list()
	idx, pos, foc := ls.focusedCell()
	rht := lg.rowHeight
	quo := sb.Value / rht
	floor := math32.Floor(quo)
	if foc != nil && (idx < int(floor) || idx >= int(floor)+ls.VisibleRows) {
		commitEdit(foc) // (scrolled away from, so it is completed)
	}
	ed := saveEdit(foc)
	ls.StartIndex = int(floor)
	lg.Geom.Scroll.Y = (floor - quo) * rht
	ls.ApplyScenePos()
	// the row under the pointer is not highlighted while scrolling,
	// as it would show other items, until the pointer moves again
	ls.hoverRow = -1
	if tt, ok := ls.This.(*TreeTable); ok && tt.HideGroupValues {
		// the rows have other widgets for the items of groups,
		// whose values are hidden, which are new, so they need to be
		// styled and laid out
		ls.Update()
	} else {
		ls.UpdateTree()
		lg.layoutCells()
		ls.NeedsRender()
	}
	if foc != nil {
		ls.keepFocusedItem(idx, pos, ed, foc, false)
	}
}

func (lg *ListGrid) ScrollValues(d math32.Dims) (maxSize, visSize, visPct float32) {
	if d == math32.X {
		return lg.Frame.ScrollValues(d)
	}
	ls := lg.list()
	maxSize = float32(max(ls.SliceSize, 1)) * lg.rowHeight
	visSize = lg.Geom.Size.Alloc.Content.Y
	visPct = visSize / maxSize
	return
}

func (lg *ListGrid) updateScroll(idx int) {
	if !lg.HasScroll[math32.Y] || lg.Scrolls[math32.Y] == nil {
		return
	}
	sb := lg.Scrolls[math32.Y]
	// the range is for the current number of items, as for an item just
	// added, before the layout that sets it, so that the value is not
	// clamped to the end of the items before it, which would scroll the
	// rows away from the new item (and its focus)
	maxSize, _, visPct := lg.ScrollValues(math32.Y)
	sb.Max = maxSize
	sb.SetVisiblePercent(visPct)
	val := float32(idx) * lg.rowHeight
	// from the last start, the end of the rows is shown, including all of
	// the last row, which is only partly visible from the start of a row
	ls := lg.list()
	if idx > 0 && idx >= ls.SliceSize-ls.shownRows() {
		val = sb.Max
	}
	sb.SetValue(val)
	// the rows are offset by the part of a row that the value is past the
	// start, as by [ListGrid.ScrollChanged], which setting the value does
	// not call: all of the last row is shown at the end
	quo := sb.Value / lg.rowHeight
	if int(math32.Floor(quo)) == idx {
		lg.Geom.Scroll.Y = (float32(idx) - quo) * lg.rowHeight
		ls.ApplyScenePos()
		ls.NeedsRender()
	}
}

func (lg *ListGrid) updateBackgrounds() {
	bg := lg.Styles.ActualBackground
	if lg.lastBackground == bg {
		return
	}
	lg.lastBackground = bg

	// we take our zebra intensity applied foreground color and then overlay it onto our background color

	zclr := colors.WithAF32(colors.ToUniform(lg.Styles.Color), AppearanceSettings.ZebraStripesWeight())
	lg.bgStripe = gradient.Apply(bg, func(c color.Color) color.Color {
		return colors.AlphaBlend(c, zclr)
	})

	hclr := colors.WithAF32(colors.ToUniform(lg.Styles.Color), 0.08)
	lg.bgHover = gradient.Apply(bg, func(c color.Color) color.Color {
		return colors.AlphaBlend(c, hclr)
	})

	zhclr := colors.WithAF32(colors.ToUniform(lg.Styles.Color), AppearanceSettings.ZebraStripesWeight()+0.08)
	lg.bgHoverStripe = gradient.Apply(bg, func(c color.Color) color.Color {
		return colors.AlphaBlend(c, zhclr)
	})

	lg.bgSelect = colors.Scheme.Select.Container

	lg.bgSelectStripe = colors.Uniform(colors.AlphaBlend(colors.ToUniform(colors.Scheme.Select.Container), zclr))

	lg.bgHoverSelect = colors.Uniform(colors.AlphaBlend(colors.ToUniform(colors.Scheme.Select.Container), hclr))

	lg.bgHoverSelectStripe = colors.Uniform(colors.AlphaBlend(colors.ToUniform(colors.Scheme.Select.Container), zhclr))

}

func (lg *ListGrid) rowBackground(sel, stripe, hover bool) image.Image {
	switch {
	case sel && stripe && hover:
		return lg.bgHoverSelectStripe
	case sel && stripe:
		return lg.bgSelectStripe
	case sel && hover:
		return lg.bgHoverSelect
	case sel:
		return lg.bgSelect
	case stripe && hover:
		return lg.bgHoverStripe
	case stripe:
		return lg.bgStripe
	case hover:
		return lg.bgHover
	default:
		return lg.Styles.ActualBackground
	}
}

func (lg *ListGrid) ChildBackground(child Widget) image.Image {
	ls := lg.list()
	lg.updateBackgrounds()
	row, _ := ls.widgetIndex(child)
	si := row + ls.StartIndex
	return lg.rowBackgroundOf(ls, si, row)
}

func (lg *ListGrid) renderStripes() {
	pos := lg.Geom.Pos.Content
	sz := lg.Geom.Size.Actual.Content
	if lg.visibleRows == 0 || sz.Y == 0 {
		return
	}
	lg.updateBackgrounds()

	pc := &lg.Scene.Painter
	rows := lg.layout.Shape.Y
	cols := lg.layout.Shape.X
	st := pos
	ls := lg.list()
	startIndex := 0
	if ls != nil {
		startIndex = ls.StartIndex
	}
	for r := range rows {
		si := r + startIndex
		ht := lg.rowHeight
		miny := st.Y
		for c := range cols {
			ki := r*cols + c
			if ki < lg.NumChildren() {
				kw := lg.Child(ki).(Widget).AsWidget()
				pyi := math32.Floor(kw.Geom.Pos.Total.Y)
				if pyi < miny {
					miny = pyi
				}
			}
		}
		st.Y = miny
		ssz := sz
		ssz.Y = ht
		sbg := lg.rowBackgroundOf(ls, si, r)
		pc.BlitBox(st, ssz, sbg)
		st.Y += ht
	}
}

// mousePosInGrid returns true if the event mouse position is
// located within the slicegrid. It is false for a nil grid, as that of a
// list before it is first made, which can get events then.
func (lg *ListGrid) mousePosInGrid(pt image.Point) bool {
	if lg == nil {
		return false
	}
	ptrel := lg.PointToRelPos(pt)
	sz := lg.Geom.ContentBBox.Size()
	if lg.visibleRows == 0 || sz.Y == 0 {
		return false
	}
	if ptrel.Y < 0 || ptrel.Y >= sz.Y || ptrel.X < 0 || ptrel.X >= sz.X-50 { // leave margin on rhs around scroll
		return false
	}
	return true
}

// indexFromPixel returns the row, column indexes of given pixel point within grid.
// Takes a scene-level position.
func (lg *ListGrid) indexFromPixel(pt image.Point) (row, col int, isValid bool) {
	if !lg.mousePosInGrid(pt) {
		return
	}
	ptf := math32.FromPoint(lg.PointToRelPos(pt))
	sz := math32.FromPoint(lg.Geom.ContentBBox.Size())
	isValid = true
	rows := lg.layout.Shape.Y
	cols := lg.layout.Shape.X
	st := math32.Vector2{}
	st.Y = lg.Geom.Scroll.Y
	got := false
	for r := range rows {
		ht := lg.rowHeight
		miny := st.Y
		if r > 0 {
			for c := range cols {
				kwt := lg.Child(r*cols + c)
				if kwt == nil {
					continue
				}
				kw := kwt.(Widget).AsWidget()
				pyi := math32.Floor(kw.Geom.Pos.Total.Y)
				if pyi < miny {
					miny = pyi
				}
			}
		}
		st.Y = miny
		ssz := sz
		ssz.Y = ht
		if ptf.Y >= st.Y && ptf.Y < st.Y+ssz.Y {
			row = r
			got = true
			break
			// todo: col
		}
		st.Y += ht
	}
	if !got {
		row = rows - 1
	}
	return
}

func (lg *ListGrid) Render() {
	lg.WidgetBase.Render()
	lg.renderStripes()
}
