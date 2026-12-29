// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"image"
	"image/color"
	"reflect"
	"strings"
	"time"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
)

// Value is a widget that has an associated value representation.
// It can be bound to a value using [Bind].
type Value interface {
	Widget

	// WidgetValue returns the pointer to the associated value of the widget.
	WidgetValue() any
}

// ValueSetter is an optional interface that [Value]s can implement
// to customize how the associated widget value is set from the given value.
type ValueSetter interface {

	// SetWidgetValue sets the associated widget value from the given value.
	SetWidgetValue(value any) error
}

// OnBinder is an optional interface that [Value]s can implement to
// do something when the widget is bound to the given value.
type OnBinder interface {

	// OnBind is called when the widget is bound to the given value
	// with the given optional struct tags.
	OnBind(value any, tags reflect.StructTag)
}

// Bind binds the given value to the given [Value] such that the values of
// the two will be linked and updated appropriately after [events.Change] events
// and during [WidgetBase.UpdateWidget]. It returns the widget to enable method chaining.
// It also accepts an optional [reflect.StructTag], which is used to set properties
// of certain value widgets.
func Bind[T Value](value any, vw T, tags ...string) T {
	// TODO: make tags be reflect.StructTag (yaegi did not support that)
	wb := vw.AsWidget()
	alreadyBound := wb.ValueUpdate != nil
	wb.ValueUpdate = func() {
		if vws, ok := any(vw).(ValueSetter); ok {
			ErrorSnackbar(vw, vws.SetWidgetValue(value))
		} else {
			ErrorSnackbar(vw, reflectx.SetRobust(vw.WidgetValue(), value))
		}
	}
	wb.ValueOnChange = func() {
		ErrorSnackbar(vw, reflectx.SetRobust(value, vw.WidgetValue()))
	}
	if alreadyBound {
		ResetWidgetValue(vw)
	}
	wb.ValueTitle = labels.FriendlyTypeName(reflectx.NonPointerType(reflect.TypeOf(value)))
	if ob, ok := any(vw).(OnBinder); ok {
		tag := reflect.StructTag("")
		if len(tags) > 0 {
			tag = reflect.StructTag(tags[0])
		}
		ob.OnBind(value, tag)
	}
	wb.ValueUpdate() // we update it with the initial value immediately
	return vw
}

// ResetWidgetValue resets the [Value] if it was already bound to another value previously.
// We first need to reset the widget value to zero to avoid any issues with the pointer
// from the old value persisting and being updated. For example, that issue happened
// with slice and map pointers persisting in forms when a new struct was set.
// It should not be called by end-user code; it must be exported since it is referenced
// in a generic function that interpreters run from source ([Bind]).
func ResetWidgetValue(vw Value) {
	rv := reflect.ValueOf(vw.WidgetValue())
	if rv.IsValid() && rv.Type().Kind() == reflect.Pointer && !rv.IsNil() {
		rv.Elem().SetZero()
	}
}

// joinValueTitle returns a [WidgetBase.ValueTitle] string composed
// of two elements, with a • separator, handling the cases where
// either or both can be empty.
func joinValueTitle(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	default:
		return a + " • " + b
	}
}

const shiftNewWindow = "[Shift: new window]"

// valueDialogProperty is the property of a [Value] whose click opens a
// dialog (see [InitValueButton]): a [List] or [Table] leaves a Shift-click
// on it to the value, to open the dialog in a new window, instead of
// extending the selection of rows with it.
const valueDialogProperty = "value-dialog"

// InitValueButton configures the given [Value] to open a dialog representing
// its value in accordance with the given dialog construction function when clicked.
// It also sets the tooltip of the widget appropriately. If allowReadOnly is false,
// the dialog will not be opened if the widget is read only. It also takes an optional
// function to call after the dialog is accepted.
func InitValueButton(v Value, allowReadOnly bool, mkfun func(d *Body), after ...func()) {
	wb := v.AsWidget()
	wb.SetProperty(valueDialogProperty, true)
	// windows are never new on mobile
	if !TheApp.Platform().IsMobile() {
		wb.SetTooltip(shiftNewWindow)
	}
	wb.OnClick(func(e events.Event) {
		if allowReadOnly || !wb.IsReadOnly() {
			// the dialog opens where the user last chose to open it, with
			// Shift-click, which is saved with the window geometries by its
			// title (#1554), or else as set for the value
			if newWindow, ok := theWindowGeometrySaver.dialogNewWindow(wb.ValueTitle); ok {
				wb.setFlag(newWindow, widgetValueNewWindow)
			}
			if e.HasAnyModifier(key.Shift) {
				wb.setFlag(!wb.hasFlag(widgetValueNewWindow), widgetValueNewWindow)
				theWindowGeometrySaver.setDialogNewWindow(wb.ValueTitle, wb.hasFlag(widgetValueNewWindow))
			}
			openValueDialog(v, mkfun, after...)
		}
	})
}

// valueDialogConfirmer is a [Value] whose dialog can only be accepted
// after a confirmation, such as a [FileButton] asking whether to
// overwrite a file.
type valueDialogConfirmer interface {

	// confirmValueDialog returns whether the dialog can be accepted now.
	// If not, it can call the given function to accept it later, such as
	// after asking the user.
	confirmValueDialog(accept func()) bool
}

// openValueDialog opens a new value dialog for the given [Value] using the
// given function for constructing the dialog and the optional given function
// to call after the dialog is accepted.
func openValueDialog(v Value, mkfun func(d *Body), after ...func()) {
	opv := reflectx.UnderlyingPointer(reflect.ValueOf(v.WidgetValue()))
	if !opv.IsValid() {
		return
	}
	obj := opv.Interface()
	if RecycleDialog(obj) {
		return
	}
	wb := v.AsWidget()
	d := NewBody(wb.ValueTitle)
	if text := strings.ReplaceAll(wb.Tooltip, shiftNewWindow, ""); text != "" {
		NewText(d).SetType(TextSupporting).SetText(text)
	}
	mkfun(d)

	// if we don't have anything specific for ok events,
	// we just register an OnClose event and skip the
	// OK and Cancel buttons
	if len(after) == 0 {
		d.OnClose(func(e events.Event) {
			wb.runInWindow(d.AsWidget(), func() { wb.UpdateChange() })
		})
	} else {
		// otherwise, we have to make the bottom bar
		d.AddBottomBar(func(bar *Frame) {
			d.AddCancel(bar)
			ok := d.AddOK(bar)
			if c, isC := v.(valueDialogConfirmer); isC {
				confirmed := false
				ok.OnFirst(events.Click, func(e events.Event) {
					if confirmed {
						return
					}
					if !c.confirmValueDialog(func() {
						confirmed = true
						ok.Send(events.Click)
					}) {
						e.SetHandled() // (the dialog stays open)
					}
				})
			}
			ok.OnClick(func(e events.Event) {
				wb.runInWindow(d.AsWidget(), func() {
					after[0]()
					wb.UpdateChange()
				})
			})
		})
	}

	if wb.hasFlag(widgetValueNewWindow) {
		d.RunWindowDialog(v)
	} else {
		d.RunFullDialog(v)
	}
}

// Valuer is an interface that types can implement to specify the
// [Value] Widget that should be used to represent them in the GUI.
type Valuer interface {

	// Widget returns the [Value] Widget that should be used to represent
	// the value in the GUI. If it returns nil, then [ToValue] will
	// fall back onto the next step. This function must NOT call [Bind].
	Widget() Value
}

// ValueTypes is a map of functions that return a [Value]
// for a value of a certain fully package path qualified type name.
// It is used by [toValue]. If a function returns nil, it falls
// back onto the next step. You can add to this using the [AddValueType]
// helper function. These functions must NOT call [Bind].
var ValueTypes = map[string]func(value any) Value{}

// AddValueType binds the given value type to the given [Value] [tree.NodeValue]
// type, meaning that [toValue] will return a new [Value] of the given type
// when it receives values of the given value type. It uses [ValueTypes].
// This function is called with various standard types automatically.
func AddValueType[T any, W tree.NodeValue]() {
	var v T
	name := types.TypeNameValue(v)
	ValueTypes[name] = func(value any) Value {
		return any(tree.New[W]()).(Value)
	}
}

// NewValue converts the given value into an appropriate [Value]
// whose associated value is bound to the given value. The given value must
// be a pointer. It uses the given optional struct tags for additional context
// and to determine styling properties via [styleFromTags]. It also adds the
// resulting [Value] to the given optional parent if it specified. The specifics
// on how it determines what type of [Value] to make are further
// documented on [toValue].
func NewValue(value any, tags reflect.StructTag, parent ...tree.Node) Value {
	vw := toValue(value, tags)
	if tags != "" {
		styleFromTags(vw, tags)
	}
	Bind(value, vw, string(tags))
	if len(parent) > 0 {
		parent[0].AsTree().AddChild(vw)
	}
	return vw
}

// toValue converts the given value into an appropriate [Value],
// using the given optional struct tags for additional context.
// The given value should typically be a pointer. It does NOT call [Bind];
// see [NewValue] for a version that does. It first checks the
// [Valuer] interface, then the [ValueTypes], and finally it falls
// back on a set of default bindings. If any step results in nil,
// it falls back on the next step.
func toValue(value any, tags reflect.StructTag) Value {
	if vwr, ok := value.(Valuer); ok {
		if vw := vwr.Widget(); vw != nil {
			return vw
		}
	}
	rv := reflect.ValueOf(value)
	if !rv.IsValid() {
		return NewText()
	}
	uv := reflectx.Underlying(rv)
	typ := uv.Type()
	if vwt, ok := ValueTypes[types.TypeName(typ)]; ok {
		if vw := vwt(value); vw != nil {
			return vw
		}
	}

	// Default bindings:

	if _, ok := value.(enums.BitFlag); ok {
		return NewSwitches()
	}
	if enum, ok := value.(enums.Enum); ok {
		if len(enum.Values()) < 4 {
			return NewSwitches()
		}
		return NewChooser()
	}
	if _, ok := value.(color.Color); ok {
		return NewColorButton()
	}
	if _, ok := value.(tree.Node); ok {
		return NewTreeButton()
	}
	if _, ok := value.(image.Image); ok {
		return NewImageButton()
	}
	if _, ok := value.(*image.Image); ok {
		// a nil image (as a color of a style that is not set yet) is edited
		// as a color, which sets it to a uniform image of that color
		// (the image of a value that is not nil is its own type, above)
		return NewColorButton()
	}

	if isNilValue(uv) {
		return NewNilValue()
	}

	inline := tags.Get("display") == "inline"
	noInline := tags.Get("display") == "no-inline"

	kind := typ.Kind()
	switch {
	case kind >= reflect.Int && kind <= reflect.Float64:
		if _, ok := value.(fmt.Stringer); ok {
			return NewTextField()
		}
		return NewSpinner()
	case kind == reflect.Bool:
		return NewSwitch()
	case kind == reflect.Struct:
		num := numFormFields(uv)
		if !noInline && (inline || num <= AppearanceSettings.InlineLengths.Struct) {
			return NewForm().SetInline(true)
		}
		return NewFormButton()
	case kind == reflect.Map:
		len := uv.Len()
		if !noInline && (inline || len <= AppearanceSettings.InlineLengths.Map) {
			return NewKeyedList().SetInline(true)
		}
		return NewKeyedListButton()
	case kind == reflect.Array, kind == reflect.Slice:
		sz := uv.Len()
		elemType := reflectx.SliceElementType(value)
		if _, ok := value.([]byte); ok {
			return NewTextField()
		}
		if _, ok := value.([]rune); ok {
			return NewTextField()
		}
		if inlineSlice(sz, elemType, inline, noInline) {
			return NewInlineList()
		}
		return NewListButton()
	case kind == reflect.Func:
		return NewFuncButton()
	}

	return NewTextField() // final fallback
}

// inlineSlice returns whether a slice of the given length and type of
// element is shown in an [InlineList] instead of a [ListButton], with
// the given display tag settings: only when it is short enough to be shown
// in full, unless the tag says otherwise.
func inlineSlice(length int, elemType reflect.Type, inline, noInline bool) bool {
	if noInline {
		return false
	}
	if inline {
		return true
	}
	isStruct := reflectx.NonPointerType(elemType).Kind() == reflect.Struct
	return !isStruct && length <= AppearanceSettings.InlineLengths.Slice && !tree.IsNode(elemType)
}

// valueVariant returns a suffix for the name of the [Value] widget of the
// given value with the given tags, which differs for the different types
// of widget that its current state is shown with, so that the widget is
// re-made as another type when that changes: a slice that has become longer
// than the inline length is shown with a [ListButton], not an
// [InlineList], and one that has become shorter in an [InlineList].
func valueVariant(value reflect.Value, tags reflect.StructTag) string {
	uv := reflectx.Underlying(value)
	if isNilValue(uv) {
		return "-nil" // a [NilValue]
	}
	if !uv.IsValid() || uv.Kind() != reflect.Slice {
		return ""
	}
	if uv.Type().Elem().Kind() == reflect.Uint8 || uv.Type().Elem().Kind() == reflect.Int32 {
		return "" // []byte and []rune are text fields
	}
	display := tags.Get("display")
	if inlineSlice(uv.Len(), uv.Type().Elem(), display == "inline", display == "no-inline") {
		return ""
	}
	return "-button"
}

// FieldWidgeter is an interface that struct types can implement to specify the
// [Value] Widget that should be used to represent specific fields in the GUI,
// via the FieldWidget method. For [Form] and [Table] widgets.
type FieldWidgeter interface {

	// FieldWidget returns the [Value] that should be used to represent
	// the field with the given name in the GUI. If it returns nil, then
	// the default is used based on display tags, type, etc. This function
	// must NOT call [Bind].
	FieldWidget(field string) Value
}

// NewFieldValue converts the given value into an appropriate [Value] widget
// whose associated value is bound to the given value. The given value must
// be a pointer. It uses the given field name and parent struct pointer for
// context, such as if the parent struct implements [FieldWidgeter]. This
// function is used in [Form] and [Table] and generally should not be called
// by end users directly.
//
// It uses the given optional struct tags for additional context
// and to determine styling properties via [styleFromTags]. It also adds the
// resulting [Value] to the given optional parent if it specified.
func NewFieldValue(field string, str any, value any, tags reflect.StructTag, parent ...tree.Node) Value {
	if fw, ok := str.(FieldWidgeter); ok {
		v := fw.FieldWidget(field)
		if v != nil {
			return v
		}
	}
	return NewValue(value, tags, parent...)
}

func init() {
	AddValueType[icons.Icon, IconButton]()
	AddValueType[time.Time, TimeInput]()
	AddValueType[time.Duration, DurationInput]()
	AddValueType[types.Type, TypeChooser]()
	AddValueType[Filename, FileButton]()
	// AddValueType[FontName, FontButton]()
	AddValueType[FontName, TextField]()
	AddValueType[keymap.MapName, KeyMapButton]()
	AddValueType[key.Chord, KeyChordButton]()
	AddValueType[HighlightingName, HighlightingButton]()
}

// NilValue is the [Value] of a nil pointer or interface. It shows "nil",
// and for a pointer to a type that can be made, a button that sets the
// pointer to a new zero value, after which the value is shown with the
// [Value] for its type. It is bound to a pointer to the nil pointer or
// interface, such as the address of the field that has it.
type NilValue struct {
	Frame

	// value is the pointer to the nil pointer or interface.
	value any
}

func (nv *NilValue) WidgetValue() any { return nv.value }

func (nv *NilValue) SetWidgetValue(value any) error {
	nv.value = value
	return nil
}

func (nv *NilValue) Init() {
	nv.Frame.Init()
	nv.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
		s.Gap.X.Em(0.5)
	})
	nv.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "text", func(w *Text) {
			w.SetText("nil")
			w.Styler(func(s *styles.Style) {
				s.Color = colors.Scheme.OnSurfaceVariant
			})
		})
		typ := nv.newType()
		if typ == nil || nv.IsReadOnly() {
			return
		}
		tree.AddAt(p, "new", func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.Add)
			w.Updater(func() {
				if typ := nv.newType(); typ != nil {
					w.SetTooltip("New " + labels.FriendlyTypeName(typ))
				}
			})
			w.OnClick(func(e events.Event) {
				nv.New()
			})
		})
	})
}

// nilPointer returns the nil pointer or interface that the value points
// to, through any pointers and interfaces that are not nil, or an invalid
// value if there is none.
func (nv *NilValue) nilPointer() reflect.Value {
	v := reflect.ValueOf(nv.value)
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return v
		}
		v = v.Elem()
	}
	return reflect.Value{}
}

// newType returns the type of the value that [NilValue.New] makes, or
// nil if it cannot make one: the value is not a settable nil pointer, or
// it is an interface, or a pointer to an interface, function, channel or
// tree node (which has to be made by its parent).
func (nv *NilValue) newType() reflect.Type {
	v := nv.nilPointer()
	if !v.IsValid() || v.Kind() != reflect.Pointer || !v.CanSet() {
		return nil
	}
	typ := v.Type().Elem()
	if !newableType(typ) || tree.IsNode(v.Type()) {
		return nil
	}
	return typ
}

// New sets the nil pointer to a new zero value, if it can (see
// [NilValue.newType]), and sends a change event, after which the value
// is shown with the [Value] for its type.
func (nv *NilValue) New() {
	typ := nv.newType()
	if typ == nil {
		return
	}
	nv.nilPointer().Set(reflectx.NonNilNew(typ))
	nv.SendChange()
}

// newableType returns whether a useful new value of the given type can be
// made as a zero value: not an interface, function or channel, whose zero
// values are nil.
func newableType(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return false
	}
	return true
}

// isNilValue returns whether the given value is a nil pointer or
// interface, as [reflectx.Underlying] returns for a value that has one.
func isNilValue(v reflect.Value) bool {
	return v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil()
}
