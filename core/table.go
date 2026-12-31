// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"log/slog"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/textpos"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
)

// Table represents a slice of structs as a table, where the fields are
// the columns and the elements are the rows. It is a full-featured editor with
// multiple-selection, cut-and-paste, and drag-and-drop.
// Use [ListBase.BindSelect] to make the table designed for item selection.
type Table struct {
	ListBase

	// TableStyler is an optional styling function for table items.
	TableStyler TableStyler `copier:"-" json:"-" xml:"-"`

	// HeaderFunc, if set, is called with the header button of the column
	// of each field after its text (the label tag of the field, or its
	// name as a sentence) and its tooltip (the label and the docs of the
	// field) are set, so that it can set them, and an icon, to something
	// else: as for the labels in the language of the user (#1431), or an
	// icon instead of the label of a narrow column, whose label is still
	// in its tooltip. The width of the column fits what it sets.
	HeaderFunc func(field reflect.StructField, header *Button) `copier:"-" display:"-" json:"-" xml:"-"`

	// SelectedField is the current selection field; initially select value in this field.
	SelectedField string `copier:"-" display:"-" json:"-" xml:"-"`

	// ColumnWidths are the widths of the columns, in Dp, by field name,
	// for those whose widths are set, as the user does by dragging the
	// handles between the column headers, which sends a change event.
	// The other columns have automatic widths.
	ColumnWidths map[string]float32

	// ShowField, if set, returns whether to show the given field of the
	// structs, which is otherwise shown unless its tags hide it, as for
	// showing only some of the fields on a small screen. It must be set
	// before the slice or items.
	ShowField func(field reflect.StructField) bool `copier:"-" json:"-" xml:"-" display:"-"`

	// SortFunc, if set, sorts the given indexes of the items of the slice
	// (see [ListBase.SliceIndex]) by the field of the given name, up
	// (ascending) or down, instead of by the values of the field, and
	// returns whether it did (else they are sorted by their values). It is
	// only used when the table is sorted by one column.
	SortFunc func(field string, down bool, indexes []int) bool `copier:"-" json:"-" xml:"-" display:"-"`

	// OnSort, if set, is called when the user changes the sorting of the
	// slice by clicking on the headers of the columns: see
	// [Table.SortFieldName] for the new sorting.
	OnSort func() `copier:"-" json:"-" xml:"-" display:"-"`

	// rowButton is the button at the end of each row, if any
	// (see [Table.SetRowButton]).
	rowButton *tableRowButton

	// sorts are the columns that the rows are sorted by, the first first:
	// the rows with equal values in a column are sorted by the next one.
	sorts []tableSort

	// visibleFields are the visible fields.
	visibleFields []reflect.StructField

	// numVisibleFields is the number of visible fields.
	numVisibleFields int

	// headerWidths has the number of characters in each header, per visibleFields.
	headerWidths []int

	// colMaxWidths records maximum width in chars of string type fields.
	colMaxWidths []int

	header *Frame
}

// tableSort is a column that a [Table] is sorted by.
type tableSort struct {
	// index is the index of the visible field of the column.
	index int

	// down is whether it is sorted down (descending).
	down bool
}

// tableRowButton is the button at the end of each row of a [Table].
type tableRowButton struct {
	icon    icons.Icon
	tooltip string
	fun     func(item any)
}

// SetRowButton adds an icon button with the given icon and tooltip at
// the end of each row, which calls the given function with the item of
// the row, a pointer to its struct, as for editing it in a [Form] on a
// small screen, where the table shows only some of its fields. A nil
// function removes the button.
func (tb *Table) SetRowButton(icon icons.Icon, tooltip string, fun func(item any)) *Table {
	if fun == nil {
		tb.rowButton = nil
		return tb
	}
	tb.rowButton = &tableRowButton{icon: icon, tooltip: tooltip, fun: fun}
	return tb
}

// makeRowButton adds the button at the end of the given widget row
// index to the given plan, if there is one (see [Table.SetRowButton]).
func (tb *Table) makeRowButton(p *tree.Plan, i int) {
	rb := tb.rowButton
	if rb == nil {
		return
	}
	tree.AddAt(p, "row-button-"+strconv.Itoa(i), func(w *Button) {
		// its row, for its background (as selected; see
		// [ListGrid.ChildBackground]) and selecting its row when focused
		w.SetProperty(ListRowProperty, i)
		w.SetProperty(ListColProperty, tb.numVisibleFields)
		w.SetType(ButtonAction).SetIcon(rb.icon).SetTooltip(rb.tooltip)
		w.OnClick(func(e events.Event) {
			// the row has the item at the time of the click,
			// as the rows show other items as the list scrolls
			_, idx, invis := tb.This.(Lister).GridSliceRow(i)
			if !invis {
				rb.fun(reflectx.UnderlyingPointer(tb.sliceElementValue(idx)).Interface())
			}
		})
		w.Updater(func() {
			_, _, invis := tb.This.(Lister).GridSliceRow(i)
			w.SetState(!invis, states.Displayable)
		})
	})
}

// TableStyler is a styling function for custom styling and
// configuration of elements in the table.
type TableStyler func(w Widget, s *styles.Style, row, col int)

func (tb *Table) Init() {
	tb.ListBase.Init()
	tb.AddContextMenu(tb.contextMenu)

	tb.Makers.Normal[0] = func(p *tree.Plan) { // TODO: reduce redundancy with ListBase Maker
		svi := tb.This.(Lister)
		svi.UpdateSliceSize()
		tb.updateMaxWidths()

		tb.Sort()

		scrollTo := -1
		if tb.SelectedField != "" && tb.SelectedValue != nil {
			idx, _ := structSliceIndexByValue(tb.Slice, tb.SelectedField, tb.SelectedValue)
			tb.selectedSliceRow = tb.SliceRow(idx)
			tb.SelectedField = ""
			tb.SelectedValue = nil
			tb.InitSelectedIndex = -1
			scrollTo = tb.selectedSliceRow
		} else if tb.InitSelectedIndex >= 0 {
			tb.selectedSliceRow = tb.SliceRow(tb.InitSelectedIndex)
			tb.InitSelectedIndex = -1
			scrollTo = tb.selectedSliceRow
		}
		if scrollTo >= 0 {
			tb.scrollToSliceRow(scrollTo)
		}
		tb.UpdateStartSliceRow()

		tb.Updater(func() {
			tb.UpdateStartSliceRow()
		})

		tb.makeHeader(p)
		tb.MakeGrid(p, func(p *tree.Plan) {
			for i := range tb.VisibleRows {
				svi.MakeRow(p, i)
			}
		})
	}
}

// StyleValue performs additional value widget styling
func (tb *Table) StyleValue(w Widget, s *styles.Style, row, col int) {
	// one line, as for the switches of bit flags
	s.Wrap = false
	if tb.columnWidth(col) > 0 { // see ListGrid.fixColumnWidths
		s.SetTextWrap(false)
		return
	}
	// the header button has padding, the space of the sort indicator,
	// and the handle after it
	hw := float32(tb.headerWidths[col]) + 7
	if len(tb.colMaxWidths) > col {
		hw = max(float32(tb.colMaxWidths[col]), hw)
	}
	hv := units.Ch(hw)
	s.Min.X.Value = max(s.Min.X.Value, hv.Convert(s.Min.X.Unit, &s.UnitContext).Value)
	s.SetTextWrap(false)
}

// SetSlice sets the source slice that we are viewing.
func (tb *Table) SetSlice(sl any) *Table {
	if reflectx.IsNil(reflect.ValueOf(sl)) {
		tb.Slice = nil
		return tb
	}
	if tb.Slice == sl {
		tb.MakeIter = 0
		return tb
	}

	slpTyp := reflect.TypeOf(sl)
	if slpTyp.Kind() != reflect.Pointer {
		slog.Error("Table requires that you pass a pointer to a slice of struct elements, but type is not a Ptr", "type", slpTyp)
		return tb
	}
	if slpTyp.Elem().Kind() != reflect.Slice {
		slog.Error("Table requires that you pass a pointer to a slice of struct elements, but ptr doesn't point to a slice", "type", slpTyp.Elem())
		return tb
	}
	eltyp := reflectx.NonPointerType(reflectx.SliceElementType(sl))
	if eltyp.Kind() != reflect.Struct {
		slog.Error("Table requires that you pass a slice of struct elements, but type is not a Struct", "type", eltyp.String())
		return tb
	}

	tb.Slice = sl
	tb.sliceUnderlying = reflectx.Underlying(reflect.ValueOf(tb.Slice))
	tb.elementValue = reflectx.Underlying(reflectx.SliceElementValue(sl))
	tb.SetSliceBase()
	tb.cacheVisibleFields()
	return tb
}

// cacheVisibleFields caches the visible struct fields.
func (tb *Table) cacheVisibleFields() {
	tb.visibleFields = make([]reflect.StructField, 0)
	shouldShow := func(field reflect.StructField) bool {
		if tb.ShowField != nil && !tb.ShowField(field) {
			return false
		}
		tvtag := field.Tag.Get("table")
		switch {
		case tvtag == "+":
			return true
		case tvtag == "-":
			return false
		case tvtag == "-select" && tb.IsReadOnly():
			return false
		case tvtag == "-edit" && !tb.IsReadOnly():
			return false
		default:
			return field.Tag.Get("display") != "-"
		}
	}

	reflectx.WalkFields(tb.elementValue,
		func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool {
			return shouldShow(field)
		},
		func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value) {
			if parentField != nil {
				field.Index = slices.Concat(parentField.Index, field.Index)
			}
			tb.visibleFields = append(tb.visibleFields, field)
		})
	tb.numVisibleFields = len(tb.visibleFields)
	tb.headerWidths = make([]int, tb.numVisibleFields)
	tb.colMaxWidths = make([]int, tb.numVisibleFields)
}

func (tb *Table) UpdateMaxWidths() {
	if tb.updateMaxWidths() {
		tb.Update()
	}
}

// updateMaxWidths updates the maximum widths of the string columns, as
// [Table.UpdateMaxWidths] does, returning whether they changed, without
// updating the table, which also does it at each update, as the slice can
// be changed after it is set, as the files of a [FilePicker] (#954).
func (tb *Table) updateMaxWidths() bool {
	if tb.SliceSize == 0 || len(tb.colMaxWidths) < tb.numVisibleFields {
		return false
	}
	updated := false
	for fli := range tb.numVisibleFields {
		field := tb.visibleFields[fli]
		val := tb.sliceElementValue(0)
		fval := val.FieldByIndex(field.Index)
		isString := fval.Type().Kind() == reflect.String && fval.Type() != reflect.TypeFor[icons.Icon]()
		if !isString {
			tb.colMaxWidths[fli] = 0
			continue
		}
		// the width is of the characters shown: a file name is elided in its
		// button, of a path that can be much longer (#874)
		isFile := fval.Type() == reflect.TypeFor[Filename]()
		mxw := 0
		for rw := range tb.SliceSize {
			val := tb.sliceElementValue(rw)
			str := reflectx.ToString(val.FieldByIndex(field.Index).Interface())
			n := utf8.RuneCountInString(str)
			if isFile {
				n = min(n, fileButtonChars)
			}
			mxw = max(mxw, n)
		}
		if mxw != tb.colMaxWidths[fli] {
			tb.colMaxWidths[fli] = mxw
			updated = true
		}
	}
	return updated
}

func (tb *Table) makeHeader(p *tree.Plan) {
	tree.AddAt(p, "header", func(w *Frame) {
		tb.header = w
		ToolbarStyles(w)
		w.FinalStyler(func(s *styles.Style) {
			s.Padding.Zero()
			s.Grow.Set(0, 0)
			s.Gap.Zero() // the widths of the columns include the gaps (see SizeFinal)
		})
		w.Maker(func(p *tree.Plan) {
			if tb.ShowIndexes {
				tree.AddAt(p, "_head-index", func(w *Text) {
					w.SetType(TextBodyMedium)
					w.Styler(func(s *styles.Style) {
						s.Align.Self = styles.Center
					})
					w.SetText("Index")
				})
			}
			for fli := range tb.numVisibleFields {
				field := tb.visibleFields[fli]
				// the index is in the name, as it is in the closures, so that
				// the header is remade when its field has another index
				tree.AddAt(p, fmt.Sprintf("head-%d-%s", fli, field.Name), func(w *Button) {
					w.SetType(ButtonAction)
					w.Styler(func(s *styles.Style) {
						s.Justify.Content = styles.Start
						if tb.compactHeader() {
							s.Padding.SetHorizontal(units.Em(0.25))
						}
					})
					w.OnClick(func(e events.Event) {
						if e.SelectMode() == events.SelectOne {
							tb.SortColumn(fli)
						} else { // shift or command (control) click
							tb.AddSortColumn(fli)
						}
					})
					w.Updater(func() {
						htxt := ""
						if lbl, ok := field.Tag.Lookup("label"); ok {
							htxt = lbl
						} else {
							htxt = strcase.ToSentence(field.Name)
						}
						w.Tooltip = translate.Mark("(click to sort by; shift / ctrl to add to sort)") + " "
						doc, ok := types.GetDoc(reflect.Value{}, tb.elementValue, field, htxt)
						if ok && doc != "" {
							w.Tooltip += doc
						} else {
							w.Tooltip += htxt
						}
						w.SetIcon(icons.None).SetText(htxt)
						if tb.HeaderFunc != nil {
							tb.HeaderFunc(field, w)
						}
						rank, down := tb.sortOf(fli)
						if rank >= 0 && len(tb.sorts) > 1 { // the order of the sort
							w.SetText(w.Text + superscriptDigits(rank+1))
						}
						tb.headerWidths[fli] = utf8.RuneCountInString(w.Text)
						if w.Icon.IsSet() {
							tb.headerWidths[fli] += 2
						}
						if rank >= 0 {
							if down {
								w.SetIndicator(icons.KeyboardArrowDown)
							} else {
								w.SetIndicator(icons.KeyboardArrowUp)
							}
						} else if tb.compactHeader() {
							w.SetIndicator(icons.None) // with only the room of the text
						} else {
							w.SetIndicator(icons.Blank)
						}
					})
				})
				tb.makeColumnHandle(p, fli)
			}
		})
	})
}

// compactHeader returns whether the headers of the columns have only the
// room of their text, as for a [TreeTable] with [TreeTable.FitWidth],
// whose columns have the widths of their values.
func (tb *Table) compactHeader() bool {
	tt, ok := tb.This.(*TreeTable)
	return ok && tt.FitWidth
}

// makeColumnHandle adds the handle after the header of the column of the
// given visible field to the given plan, which sets its width by dragging,
// and makes it automatic again by double clicking.
func (tb *Table) makeColumnHandle(p *tree.Plan, fli int) {
	field := tb.visibleFields[fli]
	tree.AddAt(p, fmt.Sprintf("width-%d-%s", fli, field.Name), func(w *Handle) { // see head
		w.SetTooltip("Drag to set the width of the column, or double click for the automatic width")
		w.Styler(func(s *styles.Style) {
			s.Direction = styles.Row
			s.SetAbilities(false, abilities.Focusable)
			s.SetAbilities(true, abilities.DoubleClickable)
		})
		w.FinalStyler(func(s *styles.Style) {
			s.Min.X.Dp(3)
			s.Min.Y.Em(1.5)
			s.Margin.SetHorizontal(units.Dp(2))
		})
		var start float32 // the width of the column when the drag starts, in dots
		w.On(events.SlideStart, func(e events.Event) {
			start = tb.columnDots(fli)
		})
		w.On(events.SlideMove, func(e events.Event) {
			e.SetHandled()
			del := float32(e.Pos().X - e.StartPos().X)
			if w.rightToLeft() {
				del = -del
			}
			tb.setColumnWidth(fli, start+del)
		})
		w.On(events.SlideStop, func(e events.Event) {
			tb.SendChange(e)
		})
		w.OnDoubleClick(func(e events.Event) {
			delete(tb.ColumnWidths, field.Name)
			tb.Restyle()
			tb.NeedsLayout()
			tb.SendChange(e)
		})
	})
}

// columnWidth returns the width of the column of the given visible field,
// in Dp, if it is set, or else 0, for the automatic width.
func (tb *Table) columnWidth(fli int) float32 {
	if fli < 0 || fli >= len(tb.visibleFields) {
		return 0
	}
	return tb.ColumnWidths[tb.visibleFields[fli].Name]
}

// ColumnWidthDots returns the width of the given column in dots,
// or 0 if it is automatic (see [ColumnWidther]).
func (tb *Table) ColumnWidthDots(col int) float32 {
	return tb.columnWidth(col) * tb.Styles.UnitContext.Dots(units.UnitDp)
}

// columnCell returns the widget of the first row in the column of the
// given visible field, or nil if there is none.
func (tb *Table) columnCell(fli int) *WidgetBase {
	_, idxOff := tb.This.(Lister).RowWidgetNs()
	if tb.ListGrid == nil || idxOff+fli >= tb.ListGrid.NumChildren() {
		return nil
	}
	return AsWidget(tb.ListGrid.Child(idxOff + fli))
}

// columnDots returns the width of the column of the given visible
// field, in dots, without the gap after it.
func (tb *Table) columnDots(fli int) float32 {
	if c := tb.columnCell(fli); c != nil {
		return c.Geom.Size.Alloc.Total.X
	}
	return 0
}

// setColumnWidth sets the width of the column of the given visible field
// to the given width in dots, with a minimum of 16 Dp.
func (tb *Table) setColumnWidth(fli int, dots float32) {
	c := tb.columnCell(fli)
	if c == nil {
		return
	}
	if tb.ColumnWidths == nil {
		tb.ColumnWidths = map[string]float32{}
	}
	tb.ColumnWidths[tb.visibleFields[fli].Name] = max(dots/tb.Styles.UnitContext.Dots(units.UnitDp), 16)
	tb.Restyle()
	tb.NeedsLayout()
}

// RowWidgetNs returns number of widgets per row and offset for index label
func (tb *Table) RowWidgetNs() (nWidgPerRow, idxOff int) {
	nWidgPerRow = 1 + tb.numVisibleFields
	idxOff = 1
	if !tb.ShowIndexes {
		nWidgPerRow -= 1
		idxOff = 0
	}
	if tb.rowButton != nil {
		nWidgPerRow++
	}
	return
}

// valueChanger is a [Lister] that updates after the value of a cell in
// the given row is changed by the user, before its change event is sent.
type valueChanger interface {
	valueChanged(row int)
}

func (tb *Table) MakeRow(p *tree.Plan, i int) {
	svi := tb.This.(Lister)
	si, _, invis := svi.GridSliceRow(i)
	itxt := strconv.Itoa(i)

	if tb.ShowIndexes {
		tb.MakeGridIndex(p, i, si, itxt, invis)
	}

	for fli := range tb.numVisibleFields {
		tb.makeFieldValue(p, i, fli)
	}
	tb.makeRowButton(p, i)
}

// valueHider is implemented by tables such as [TreeTable] that do not show
// some of their values, which have empty frames in their place.
type valueHider interface {
	// hideValue returns whether to hide the value of the given visible
	// field at the given slice index.
	hideValue(si, fli int) bool
}

// makeFieldValue adds the value widget for the given visible field
// at the given widget row index to the given plan.
func (tb *Table) makeFieldValue(p *tree.Plan, i, fli int) {
	svi := tb.This.(Lister)
	_, idx, _ := svi.GridSliceRow(i)
	itxt := strconv.Itoa(i)
	val := tb.sliceElementValue(idx)
	valPtr := reflectx.UnderlyingPointer(val).Interface()

	field := tb.visibleFields[fli]
	uvp := reflectx.UnderlyingPointer(val.FieldByIndex(field.Index))
	uv := uvp.Elem()
	valnm := fmt.Sprintf("value-%d-%s-%s", fli, itxt, reflectx.ShortTypeName(field.Type))
	tags := field.Tag
	if uv.Kind() == reflect.Slice || uv.Kind() == reflect.Map {
		// after the field's own tags, which are kept and take precedence
		ni := reflect.StructTag(`display:"no-inline" new-window:"+"`)
		if tags == "" {
			tags = ni
		} else {
			tags += " " + ni
		}
	}
	readOnlyTag := tags.Get("edit") == "-"

	if vh, ok := tb.This.(valueHider); ok {
		if _, idx, invis := svi.GridSliceRow(i); !invis && vh.hideValue(idx, fli) {
			// an empty frame in its cell, with its name, so that the value
			// is made again for another item in the row
			tree.AddAt(p, "hidden-"+valnm, func(w *Frame) {
				w.SetProperty(ListRowProperty, i)
				w.SetProperty(ListColProperty, fli)
			})
			return
		}
	}

	tree.AddNew(p, valnm, func() Value {
		return NewFieldValue(field.Name, valPtr, uvp.Interface(), tags)
	}, func(w Value) {
		wb := w.AsWidget()
		tb.MakeValue(w, i)
		w.AsTree().SetProperty(ListColProperty, fli)
		if !tb.IsReadOnly() && !readOnlyTag {
			wb.OnChange(func(e events.Event) {
				tb.This.(Lister).UpdateMaxWidths()
				if vc, ok := tb.This.(valueChanger); ok {
					vc.valueChanged(i)
				}
				tb.SendChange()
			})
		}
		wb.Updater(func() {
			_, idx, invis := svi.GridSliceRow(i)
			val := tb.sliceElementValue(idx)
			Bind(bindPointer(val.FieldByIndex(field.Index)).Interface(), w)

			vc := tb.ValueTitle + "[" + strconv.Itoa(idx) + "]"
			if !invis {
				if lblr, ok := tb.Slice.(labels.SliceLabeler); ok {
					slbl := lblr.ElemLabel(idx)
					if slbl != "" {
						vc = joinValueTitle(tb.ValueTitle, slbl)
					}
				}
			}
			wb.ValueTitle = vc + " (" + wb.ValueTitle + ")"
			wb.SetReadOnly(readOnlyTag)
			wb.SetState(!invis, states.Displayable)
			if svi.HasStyler() {
				w.Style()
			}
			if invis {
				wb.SetSelected(false)
			}
		})
	})
}

func (tb *Table) HasStyler() bool {
	return tb.TableStyler != nil
}

func (tb *Table) StyleRow(w Widget, idx, fidx int) {
	if tb.TableStyler != nil {
		tb.TableStyler(w, &w.AsWidget().Styles, idx, fidx)
	}
}

// Sort sorts the rows of the table by the sort columns, without changing
// the order of the slice: the rows show the items in the sorted order of
// their indexes in the slice (see [ListBase.SliceIndex]), and in the order
// of the slice when the table is not sorted. The table sorts its rows at
// each update, so this is only needed to use the new order before that.
func (tb *Table) Sort() {
	tb.SetIndexes(tb.This.(indexSorter).sortIndexes())
}

// sortIndexes returns the indexes in the slice of the items in each row,
// as sorted by the sort columns, or nil if it is not sorted.
func (tb *Table) sortIndexes() []int {
	tb.validSorts()
	if len(tb.sorts) == 0 || tb.SliceSize == 0 {
		return nil
	}
	idxs := make([]int, tb.SliceSize)
	for i := range idxs {
		idxs[i] = i
	}
	if len(tb.sorts) == 1 && tb.SortFunc != nil {
		st := tb.sorts[0]
		if tb.SortFunc(tb.visibleFields[st.index].Name, st.down, idxs) {
			return idxs
		}
	}
	// stable sorts by the columns, the last first, so that the rows with
	// equal values in a column are in the order of the next one
	for _, st := range slices.Backward(tb.sorts) {
		reflectx.StructSliceSortIndexes(tb.Slice, idxs, tb.visibleFields[st.index].Index, reflectx.SortOrder(!st.down))
	}
	return idxs
}

// validSorts removes the sorts of columns that are not visible fields.
func (tb *Table) validSorts() {
	tb.sorts = slices.DeleteFunc(tb.sorts, func(st tableSort) bool {
		return st.index < 0 || st.index >= len(tb.visibleFields)
	})
}

// sortOf returns the rank of the column of the given visible field in the
// sorting, from 0, or -1 if it is not sorted by, and whether it is sorted
// down.
func (tb *Table) sortOf(fieldIndex int) (int, bool) {
	for i, st := range tb.sorts {
		if st.index == fieldIndex {
			return i, st.down
		}
	}
	return -1, false
}

// superscriptDigits returns the given number in superscript digits.
func superscriptDigits(n int) string {
	digits := []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")
	var b strings.Builder
	for _, c := range strconv.Itoa(n) {
		b.WriteRune(digits[c-'0'])
	}
	return b.String()
}

// SortColumn sorts the rows by the column of the given visible field
// alone, as by clicking on its header: it goes through the cycle of up
// (ascending), down, and not sorted, in which the rows are in the order
// of the slice. The slice is not changed (see [Table.Sort]).
func (tb *Table) SortColumn(fieldIndex int) {
	rank, down := tb.sortOf(fieldIndex)
	tb.sorts = nil
	switch {
	case rank < 0:
		tb.sorts = []tableSort{{index: fieldIndex}}
	case !down:
		tb.sorts = []tableSort{{index: fieldIndex, down: true}}
	}
	tb.sortChanged()
}

// AddSortColumn adds the column of the given visible field to the columns
// that the rows are sorted by, after them, as by shift (or command)
// clicking on its header, so that the rows with equal values in the other
// columns are sorted by it. If it is already sorted by, it goes through
// the cycle of up (ascending), down, and not sorted, in its place.
func (tb *Table) AddSortColumn(fieldIndex int) {
	rank, down := tb.sortOf(fieldIndex)
	switch {
	case rank < 0:
		tb.sorts = append(tb.sorts, tableSort{index: fieldIndex})
	case !down:
		tb.sorts[rank].down = true
	default:
		tb.sorts = slices.Delete(tb.sorts, rank, rank+1)
	}
	tb.sortChanged()
}

// sortChanged sorts the rows after the sorting is changed by the user.
func (tb *Table) sortChanged() {
	tb.Sort()
	if tb.OnSort != nil {
		// (before it is updated, which can be for the new sort order)
		tb.OnSort()
	}
	tb.Update()
	// a tree table sorts its items themselves
	if _, ok := tb.This.(*TreeTable); ok && !tb.IsReadOnly() {
		tb.SendChange()
	}
}

// SortFieldName returns the names of the fields that the rows are sorted
// by, each with :up or :down for ascending or descending sorting, separated
// by commas, as "Name:up" or "Kind:up,Size:down", or "" if it is not
// sorted.
func (tb *Table) SortFieldName() string {
	var names []string
	for _, st := range tb.sorts {
		if st.index < 0 || st.index >= tb.numVisibleFields {
			continue
		}
		nm := tb.visibleFields[st.index].Name
		if st.down {
			nm += ":down"
		} else {
			nm += ":up"
		}
		names = append(names, nm)
	}
	return strings.Join(names, ",")
}

// SetSortFieldName sets the sorting, as from [Table.SortFieldName]: the
// names of fields, each optionally with :up (the default) or :down,
// separated by commas. Fields that it does not have are ignored, and ""
// is no sorting.
func (tb *Table) SetSortFieldName(nm string) {
	tb.sorts = nil
	for _, f := range strings.Split(nm, ",") {
		name, dir, _ := strings.Cut(strings.TrimSpace(f), ":")
		for fli := range tb.numVisibleFields {
			if tb.visibleFields[fli].Name == name {
				if rank, _ := tb.sortOf(fli); rank < 0 {
					tb.sorts = append(tb.sorts, tableSort{index: fli, down: dir == "down"})
				}
				break
			}
		}
	}
	tb.Sort()
}

// GridRowGrabFocus grabs the focus for the first focusable widget in given row;
// returns that element or nil if not successful. Note: grid must have
// already rendered for focus to be grabbed!
func (tb *Table) GridRowGrabFocus(row int) *WidgetBase {
	if !tb.IsGridRowInBounds(row) || tb.InFocusGrab { // range check
		return nil
	}
	nWidgPerRow, idxOff := tb.RowWidgetNs()
	ridx := nWidgPerRow * row
	lg := tb.ListGrid
	// first check if we already have focus
	for fli := range tb.numVisibleFields {
		w := lg.Child(ridx + idxOff + fli).(Widget).AsWidget()
		if w.StateIs(states.Focused) || w.ContainsFocus() {
			return w
		}
	}
	tb.InFocusGrab = true
	defer func() { tb.InFocusGrab = false }()
	for fli := range tb.numVisibleFields {
		w := lg.Child(ridx + idxOff + fli).(Widget).AsWidget()
		if w.CanFocus() {
			w.SetFocus()
			return w
		}
	}
	return nil
}

// selectFieldValue sets SelectedField and SelectedValue and attempts to find
// corresponding row, setting SelectedIndex and selecting row if found; returns
// true if found, false otherwise.
func (tb *Table) selectFieldValue(fld, val string) bool {
	tb.SelectedField = fld
	tb.SelectedValue = val
	if tb.SelectedField != "" && tb.SelectedValue != nil {
		idx, _ := structSliceIndexByValue(tb.Slice, tb.SelectedField, tb.SelectedValue)
		if row := tb.SliceRow(idx); row >= 0 {
			tb.scrollToSliceRow(row)
			tb.updateSelectSliceRow(row, true, events.SelectOne)
			return true
		}
	}
	return false
}

// structSliceIndexByValue searches for first index that contains given value in field of
// given name.
func structSliceIndexByValue(structSlice any, fieldName string, fieldValue any) (int, error) {
	svnp := reflectx.NonPointerValue(reflect.ValueOf(structSlice))
	sz := svnp.Len()
	struTyp := reflectx.NonPointerType(reflect.TypeOf(structSlice).Elem().Elem())
	fld, ok := struTyp.FieldByName(fieldName)
	if !ok {
		err := fmt.Errorf("StructSliceRowByValue: field name: %v not found", fieldName)
		slog.Error(err.Error())
		return -1, err
	}
	fldIndex := fld.Index
	for idx := range sz {
		rval := reflectx.UnderlyingPointer(svnp.Index(idx))
		fval := rval.Elem().FieldByIndex(fldIndex)
		if !fval.IsValid() {
			continue
		}
		if fval.Interface() == fieldValue {
			return idx, nil
		}
	}
	return -1, nil
}

func (tb *Table) editIndex(idx int) {
	if idx < 0 || idx >= tb.sliceUnderlying.Len() {
		return
	}
	val := reflectx.UnderlyingPointer(tb.sliceUnderlying.Index(idx))
	stru := val.Interface()
	tynm := reflectx.NonPointerType(val.Type()).Name()
	lbl := labels.ToLabel(stru)
	if lbl != "" {
		tynm += ": " + lbl
	}
	d := NewBody(tynm)
	NewForm(d).SetStruct(stru).SetReadOnly(tb.IsReadOnly())
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar)
	})
	d.RunWindowDialog(tb)
}

func (tb *Table) contextMenu(m *Scene, pos image.Point) {
	e := NewButton(m)
	if tb.IsReadOnly() {
		e.SetText("View").SetIcon(icons.Visibility)
	} else {
		e.SetText("Edit").SetIcon(icons.Edit)
	}
	e.OnClick(func(e events.Event) {
		tb.editIndex(tb.SelectedIndex())
	})
}

// Header layout:

func (tb *Table) SizeFinal() {
	tb.ListBase.SizeFinal()
	sg := tb.ListGrid
	if sg == nil {
		return
	}
	sh := tb.header
	// the header of each column, with the handle after it, has the width
	// of the column, with the gap after it, as the header has no gaps;
	// without rows, the cells are invisible, without widths, so the header
	// keeps its own, of the names of the fields
	_, idxOff := tb.This.(Lister).RowWidgetNs()
	if sh == nil || tb.SliceSize == 0 || sh.NumChildren() != idxOff+2*tb.numVisibleFields || sg.NumChildren() < idxOff+tb.numVisibleFields {
		return
	}
	gap := sg.Styles.Gap.X.Dots
	setWidth := func(w *WidgetBase, width float32) {
		ksz := &w.Geom.Size
		d := width - ksz.Actual.Total.X
		ksz.Actual.Total.X += d
		ksz.Actual.Content.X += d
		ksz.Alloc.Total.X = ksz.Actual.Total.X
		ksz.Alloc.Content.X = ksz.Actual.Content.X
	}
	colWidth := func(i int) float32 {
		return AsWidget(sg.Child(i)).Geom.Size.Alloc.Total.X + gap
	}
	if idxOff > 0 {
		setWidth(AsWidget(sh.Child(0)), colWidth(0))
	}
	for fli := range tb.numVisibleFields {
		hi := idxOff + 2*fli
		handle := AsWidget(sh.Child(hi + 1)).Geom.Size.Actual.Total.X
		setWidth(AsWidget(sh.Child(hi)), colWidth(idxOff+fli)-handle)
	}
	gsz := &sg.Geom.Size
	ksz := &sh.Geom.Size
	ksz.Actual.Total.X = gsz.Actual.Total.X
	ksz.Actual.Content.X = gsz.Actual.Content.X
	ksz.Alloc.Total.X = gsz.Alloc.Total.X
	ksz.Alloc.Content.X = gsz.Alloc.Content.X
}

//////// Search interface

// TextRunes returns any text content associated with the widget, to be used
// for Search for example. If this is nil, then it is excluded from search.
func (tb *Table) TextRunes() []rune {
	return nil
}

// Search returns text search results for this widget, searching for
// the find string with given case sensitivity. It is up to each widget
// to define the meaning of the Region line, char values for the matches.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (tb *Table) Search(find string, useCase CaseSensitive) ([]textpos.Match, bool) {
	var results []textpos.Match
	for rw := range tb.SliceSize {
		val := tb.sliceElementValue(tb.SliceIndex(rw))
		for fli := range tb.numVisibleFields {
			field := tb.visibleFields[fli]
			fval := val.FieldByIndex(field.Index)
			if fval.Type() == reflect.TypeFor[icons.Icon]() {
				continue
			}
			str := reflectx.ToString(fval.Interface())
			m := SearchRunes([]rune(str), find, useCase)
			if len(m) == 0 {
				continue
			}
			ln := rw*tb.numVisibleFields + fli
			for i := range m {
				m[i].Region.Start.Line = ln
				m[i].Region.End.Line = ln
			}
			results = append(results, m...)
		}
	}
	return results, true
}

// HighlightMatches does highlighting of the given matches within this widget,
// where the matches are as returned from the Search method.
// Passing a nil causes matches to be reset.
// Any existing highlighting should always be reset first regardless.
// The bool return value indicates whether this widget handled the search,
// thereby excluding further searching within the elements under it.
func (tb *Table) HighlightMatches(matches []textpos.Match) bool {
	nWidgPerRow, idxOff := tb.RowWidgetNs()
	lg := tb.ListGrid
	for i := range tb.VisibleRows {
		ridx := nWidgPerRow * i
		for fli := range tb.numVisibleFields {
			w := lg.Child(ridx + idxOff + fli).(Widget)
			w.SelectMatch(matches, 0, SelectNoScroll, SelectReset)
			w.HighlightMatches(nil) // reset
		}
	}
	if matches == nil {
		return true
	}
	for _, m := range matches {
		ln := m.Region.Start.Line
		rw := ln / tb.numVisibleFields
		if rw < tb.StartSliceRow || rw >= tb.StartSliceRow+tb.VisibleRows {
			continue
		}
		ridx := nWidgPerRow * (rw - tb.StartSliceRow)
		fli := ln % tb.numVisibleFields
		w := lg.Child(ridx + idxOff + fli).(Widget)
		w.HighlightMatches([]textpos.Match{m})
	}
	return true
}

// SelectMatch selects match at given index from among those returned
// from the Search method. scroll = scroll widget into view.
// reset = clear selection instead of selecting.
func (tb *Table) SelectMatch(matches []textpos.Match, index int, scroll SelectionScroll, reset SelectionReset) {
	nWidgPerRow, idxOff := tb.RowWidgetNs()
	match := matches[index]
	lg := tb.ListGrid
	ln := match.Region.Start.Line
	rw := ln / tb.numVisibleFields
	if rw < tb.StartSliceRow || rw >= tb.StartSliceRow+tb.VisibleRows {
		if reset == SelectReset || scroll == SelectNoScroll {
			return
		}
		tb.scrollToSliceRow(rw)
		tb.HighlightMatches(matches)
	}
	if rw < tb.StartSliceRow || rw >= tb.StartSliceRow+tb.VisibleRows { // shouldn't happen
		return
	}
	ridx := nWidgPerRow * (rw - tb.StartSliceRow)
	fli := ln % tb.numVisibleFields
	w := lg.Child(ridx + idxOff + fli).(Widget)
	w.SelectMatch(matches, index, SelectNoScroll, reset)
}
