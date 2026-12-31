// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"reflect"
	"slices"
	"strings"

	"cogentcore.org/core/base/keylist"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
)

// Form represents a struct with rows of field names and editable values.
type Form struct {
	Frame

	// Struct is the pointer to the struct that we are viewing.
	Struct any

	// Inline is whether to display the form in one line.
	Inline bool

	// Modified optionally highlights and tracks fields that have been modified
	// through an OnChange event. If present, it replaces the default value highlighting
	// and resetting logic. Ignored if nil.
	Modified map[string]bool

	// structFields are the fields of the current struct, keys are field paths.
	structFields keylist.List[string, *structField]

	// isShouldDisplayer is whether the struct implements [ShouldDisplayer], which results
	// in additional updating being done at certain points.
	isShouldDisplayer bool

	// madeFor is the type of the struct that the widgets were made for:
	// they are re-made for a struct of another type, whose fields have
	// other docs and default, read-only and other tags, which are only
	// read when the widgets are made (#1098).
	madeFor reflect.Type
}

// structField represents the values of one struct field being viewed.
type structField struct {
	path          string
	field         reflect.StructField
	value, parent reflect.Value
}

// NoSentenceCaseFor indicates to not transform field names in
// [Form]s into "Sentence case" for types whose full,
// package-path-qualified name contains any of these strings.
// For example, this can be used to disable sentence casing
// for types with scientific abbreviations in field names,
// which are more readable when not sentence cased. However,
// this should not be needed in most circumstances.
var NoSentenceCaseFor []string

// noSentenceCaseForType returns whether the given fully
// package-path-qualified name contains anything in the
// [NoSentenceCaseFor] list.
func noSentenceCaseForType(tnm string) bool {
	return slices.ContainsFunc(NoSentenceCaseFor, func(s string) bool {
		return strings.Contains(tnm, s)
	})
}

// ShouldDisplayer is an interface that determines whether a named field
// should be displayed in [Form].
type ShouldDisplayer interface {

	// ShouldDisplay returns whether the given named field should be displayed.
	ShouldDisplay(field string) bool
}

func (fm *Form) WidgetValue() any { return &fm.Struct }

// formShouldShow returns whether the given field of the given parent struct
// is shown in a [Form], and whether the parent is a [ShouldDisplayer].
func formShouldShow(parent reflect.Value, field reflect.StructField) (show, isShouldDisplayer bool) {
	if field.Tag.Get("display") == "-" {
		return false, false
	}
	if ss, ok := reflect.TypeAssert[ShouldDisplayer](reflectx.UnderlyingPointer(parent)); ok {
		return ss.ShouldDisplay(field.Name), true
	}
	return true, false
}

// numFormFields returns the number of fields of the given struct
// that a [Form] shows, which, unlike [reflectx.NumAllFields], does not
// count the fields that are not shown, as with a display:"-" tag (#669).
func numFormFields(v reflect.Value) int {
	n := 0
	reflectx.WalkFields(v,
		func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool {
			show, _ := formShouldShow(parent, field)
			return show
		},
		func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value) {
			n++
		})
	return n
}

func (fm *Form) getStructFields() {
	var fields keylist.List[string, *structField]

	shouldShow := func(parent reflect.Value, field reflect.StructField) bool {
		show, isShouldDisplayer := formShouldShow(parent, field)
		if isShouldDisplayer {
			fm.isShouldDisplayer = true
		}
		return show
	}

	reflectx.WalkFields(reflectx.Underlying(reflect.ValueOf(fm.Struct)),
		func(parent reflect.Value, field reflect.StructField, value reflect.Value) bool {
			return shouldShow(parent, field)
		},
		func(parent reflect.Value, parentField *reflect.StructField, field reflect.StructField, value reflect.Value) {
			if field.Tag.Get("display") == "add-fields" && (field.Type.Kind() == reflect.Struct || (field.Type.Kind() == reflect.Pointer && !reflectx.IsNil(value))) {
				fldval := value
				if field.Type.Kind() == reflect.Pointer && !reflectx.IsNil(value) {
					fldval = value.Elem()
				}
				reflectx.WalkFields(fldval,
					func(parent reflect.Value, sfield reflect.StructField, value reflect.Value) bool {
						return shouldShow(parent, sfield)
					},
					func(parent reflect.Value, parentField *reflect.StructField, sfield reflect.StructField, value reflect.Value) {
						// if our parent field is read only, we must also be
						if field.Tag.Get("edit") == "-" && sfield.Tag.Get("edit") == "" {
							sfield.Tag += ` edit:"-"`
						}
						path := field.Name + " • " + sfield.Name
						fields.Add(path, &structField{path: path, field: sfield, value: value, parent: parent})
					})
			} else {
				fields.Add(field.Name, &structField{path: field.Name, field: field, value: value, parent: parent})
			}
		})
	fm.structFields = fields
}

// defaultNote returns the note about the given default value that the
// tooltip of a field starts with, which [WidgetBase.translateTooltip] translates.
func defaultNote(def string) string {
	return "(Default: " + def + ") "
}

func (fm *Form) Init() {
	fm.Frame.Init()
	fm.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
		if fm.Inline {
			return
		}
		s.Display = styles.Grid
		s.Grow.X = 1 // with the values, such as text fields, which fill it
		// a margin at the right, as the values (text fields) fill it
		s.Padding.Right = s.Gap.X
		if fm.SizeClass() == SizeCompact {
			s.Columns = 1
		} else {
			s.Columns = 2
		}
	})

	fm.Maker(func(p *tree.Plan) {
		if reflectx.IsNil(reflect.ValueOf(fm.Struct)) {
			return
		}

		fm.getStructFields()
		if typ := reflectx.NonPointerType(reflect.TypeOf(fm.Struct)); typ != fm.madeFor {
			if fm.madeFor != nil {
				fm.DeleteChildren()
			}
			fm.madeFor = typ
		}

		sc := true
		if len(NoSentenceCaseFor) > 0 {
			sc = !noSentenceCaseForType(types.TypeNameValue(fm.Struct))
		}

		for i := range fm.structFields.Len() {
			f := fm.structFields.Values[i]
			fieldPath := fm.structFields.Keys[i]
			label := f.path
			if sc {
				label = strcase.ToSentence(label)
			}
			if lt, ok := f.field.Tag.Lookup("label"); ok {
				label = lt
			}
			labnm := fmt.Sprintf("label-%s", fieldPath)
			// we must have a different name for different types
			// so that the widget can be re-made for a new type
			typnm := reflectx.ShortTypeName(f.field.Type)
			// we must have a different name for invalid values
			// so that the widget can be re-made for valid values
			if !reflectx.Underlying(f.value).IsValid() {
				typnm = "invalid"
			}
			// Using the type name ensures that widgets are specific to the type,
			// even if they happen to have the same name. Using the path to index
			// the structFields ensures safety against any [ShouldDisplayer]
			// updates (see #1390).
			// The variant re-makes the widget as another type when the value
			// is shown differently now, as a slice that has become too long
			// to be shown inline.
			valnm := fmt.Sprintf("value-%s-%s%s", fieldPath, typnm, valueVariant(f.value, f.field.Tag))
			readOnlyTag := f.field.Tag.Get("edit") == "-"
			def, hasDef := f.field.Tag.Lookup("default")

			var labelWidget *Text
			var valueWidget Value

			tree.AddAt(p, labnm, func(w *Text) {
				labelWidget = w
				w.Styler(func(s *styles.Style) {
					s.SetTextWrap(false)
				})
				doc, _ := types.GetDoc(f.value, f.parent, f.field, label)
				w.SetTooltip(doc)
				if hasDef || fm.Modified != nil {
					if hasDef {
						w.SetTooltip(defaultNote(def) + w.Tooltip)
					}
					var isDef bool
					w.Styler(func(s *styles.Style) {
						f := fm.structFields.At(fieldPath)
						dcr := translate.Mark("(Double click to reset to default)") + " "
						if fm.Modified != nil {
							isDef = !fm.Modified[f.path]
							dcr = translate.Mark("(Double click to mark as not modified)") + " "
						} else {
							isDef = reflectx.ValueIsDefault(f.value, def)
						}
						if !isDef {
							s.Color = colors.Scheme.Primary.Base
							s.Cursor = cursors.Poof
							if !strings.HasPrefix(w.Tooltip, dcr) {
								w.SetTooltip(dcr + w.Tooltip)
							}
						} else {
							w.SetTooltip(strings.TrimPrefix(w.Tooltip, dcr))
						}
					})
					w.OnDoubleClick(func(e events.Event) {
						f := fm.structFields.At(fieldPath)
						if isDef {
							return
						}
						e.SetHandled()
						var err error
						if fm.Modified != nil {
							fm.Modified[f.path] = false
						} else {
							err = reflectx.SetFromDefaultTag(f.value, def)
						}
						if err != nil {
							ErrorSnackbar(w, err, "Error setting default value")
						} else {
							w.Update()
							valueWidget.AsWidget().Update()
							if fm.Modified == nil {
								valueWidget.AsWidget().SendChange(e)
							}
						}
					})
				}
				w.Updater(func() {
					w.SetText(label)
				})
			})

			tree.AddNew(p, valnm, func() Value {
				return NewFieldValue(f.field.Name, reflectx.UnderlyingPointer(f.parent).Interface(), reflectx.UnderlyingPointer(f.value).Interface(), f.field.Tag)
			}, func(w Value) {
				valueWidget = w
				wb := w.AsWidget()
				if f.field.Tag.Get("tab") == "-" { // skipped by Tab
					wb.FirstStyler(func(s *styles.Style) {
						s.SetAbilities(true, abilities.SkipTab)
					})
				}
				wb.Styler(func(s *styles.Style) {
					// the values fill the width of a small screen, but for a
					// switch, which would be at the end of it
					if _, isSwitch := w.(*Switch); fm.SizeClass() == SizeCompact && !fm.Inline && !isSwitch {
						s.Grow.X = 1
						s.Max.X.Zero() // such as the 40ch of a TextField
					}
					// text fields grow to the width of the form, with no max
					// (the 40ch of a TextField), as the form is their space
					if _, isText := w.(*TextField); isText {
						s.Max.X.Zero()
					}
				})
				doc, _ := types.GetDoc(f.value, f.parent, f.field, label)
				// InitValueButton may set starting wb.Tooltip in Init
				if wb.Tooltip == "" {
					wb.SetTooltip(doc)
				} else if doc == "" {
					wb.SetTooltip(wb.Tooltip)
				} else {
					wb.SetTooltip(wb.Tooltip + " " + doc)
				}
				if hasDef {
					wb.SetTooltip(defaultNote(def) + wb.Tooltip)
				}
				wb.OnInput(func(e events.Event) {
					f := fm.structFields.At(fieldPath)
					fm.Send(events.Input, e)
					if f.field.Tag.Get("immediate") == "+" {
						wb.SendChange(e)
					}
				})
				if !fm.IsReadOnly() && !readOnlyTag {
					wb.OnChange(func(e events.Event) {
						if fm.Modified != nil {
							fm.Modified[f.path] = true
						}
						fm.SendChange(e)
						if hasDef || fm.Modified != nil {
							labelWidget.Update()
						}
						f := fm.structFields.At(fieldPath)
						if fm.isShouldDisplayer || fmt.Sprintf("value-%s-%s%s", fieldPath, typnm, valueVariant(f.value, f.field.Tag)) != valnm {
							fm.Update()
						}
					})
				}
				wb.Updater(func() {
					wb.SetReadOnly(readOnlyTag)
					f := fm.structFields.At(fieldPath)
					Bind(bindPointer(f.value).Interface(), w)
					vc := joinValueTitle(fm.ValueTitle, label)
					if vc != wb.ValueTitle {
						wb.ValueTitle = vc + " (" + wb.ValueTitle + ")"
					}
				})
			})
		}
	})
}

// imageType is the type of [image.Image].
var imageType = reflect.TypeFor[image.Image]()

// bindPointer returns the pointer to the given value of a field that its
// value widget is bound to: the underlying pointer of the value (as to a
// struct that an interface has, which is edited in place), except for an
// image, which is a color: the address of the field itself, so that a new
// image is set in the field, rather than the image that it has, which can
// be shared, as the colors of the color scheme are, being changed (#1394),
// and for a nil pointer or interface, which its [NilValue] sets.
func bindPointer(v reflect.Value) reflect.Value {
	if v.Type() == imageType && v.CanAddr() {
		return v.Addr()
	}
	// a nil pointer or interface is set by its [NilValue]
	if v.CanAddr() && isNilValue(reflectx.Underlying(v)) {
		return v.Addr()
	}
	return reflectx.UnderlyingPointer(v)
}
