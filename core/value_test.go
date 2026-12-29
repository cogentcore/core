// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"reflect"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/base/option"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBind(t *testing.T) {
	b := NewBody()
	Bind("Gopher", NewTextField(b))
	AssertRender(t, b, "bind/basic")
}

func TestBindUpdate(t *testing.T) {
	b := NewBody()
	name := "Gopher"
	tf := Bind(&name, NewTextField(b))
	AssertRender(t, b, "bind/update", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		name = "Cogent Core"
		tf.Update()
	})
}

func TestBindChange(t *testing.T) {
	b := NewBody()
	name := "Gopher"

	tf := Bind(&name, NewTextField(b))
	AssertRender(t, b, "bind/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.HandleEvent(events.NewKey(events.KeyChord, 'G', 0, 0))
		tf.HandleEvent(events.NewKey(events.KeyChord, 'o', 0, 0))
		tf.HandleEvent(events.NewKey(events.KeyChord, ' ', 0, 0))
		assert.Equal(t, "Gopher", name)
		tf.HandleEvent(events.NewKey(events.KeyChord, 0, key.CodeReturnEnter, 0))
		assert.Equal(t, "Go Gopher", name)
	})
}

func TestBindSpinner(t *testing.T) {
	b := NewBody()
	Bind("1.4", NewSpinner(b))
	AssertRender(t, b, "bind/spinner")
}

func TestBindSlider(t *testing.T) {
	b := NewBody()
	Bind(0.65, NewSpinner(b))
	AssertRender(t, b, "bind/slider")
}

func TestBindMeter(t *testing.T) {
	b := NewBody()
	Bind(15*time.Second, NewMeter(b)).SetMin(float32(time.Second)).SetMax(float32(time.Minute))
	AssertRender(t, b, "bind/meter")
}

func TestBindText(t *testing.T) {
	b := NewBody()
	Bind("Hello", NewText(b))
	AssertRender(t, b, "bind/text")
}

type validator string

func (v validator) Validate() error {
	if !strings.Contains(string(v), "@") {
		return errors.New("must have an @")
	}
	return nil
}

func TestValidatorValid(t *testing.T) {
	b := NewBody()
	tf := Bind(validator("my@string"), NewTextField(b))
	AssertRender(t, b, "bind/validator-valid", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tf.SendChange() // trigger validation
	})
}

func TestValidatorInvalid(t *testing.T) {
	b := NewBody()
	v := Bind(validator("my string"), NewTextField(b))
	AssertRender(t, b, "bind/validator-invalid", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		v.SendChange() // trigger validation
	})
}

// Accepting the dialog of the argument of a function called with CallFunc,
// as for a command run from a keyboard shortcut, calls the function: the
// argument value widget of the solo FuncButton is not in any window.
func TestCallFuncArgAccept(t *testing.T) {
	b := NewBody()
	ctx := NewText(b).SetText("Context")
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	called := make(chan callFuncItems, 1)
	b.AsyncLock()
	CallFunc(ctx, func(items callFuncItems) {
		called <- items
	})
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	// Closing the dialog of the argument accepts it.
	b.AsyncLock()
	d := rw.mains.top().Scene
	assert.NotEqual(t, b.Scene, d, "the dialog is not open")
	d.Close()
	b.AsyncUnlock()
	select {
	case <-called:
	case <-time.After(10 * time.Second):
		t.Fatal("the function was not called")
	}

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// Accepting the dialog of a value whose widget has been deleted meanwhile
// does nothing instead of crashing.
func TestValueDialogDeletedWidget(t *testing.T) {
	b := NewBody()
	fb := NewFileButton(b)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	accepted := false
	b.AsyncLock()
	openValueDialog(fb, func(d *Body) {
		NewText(d).SetText("Dialog")
	}, func() {
		accepted = true
	})
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	var ok *Button
	rw.mains.top().Scene.WalkDown(func(n tree.Node) bool {
		if bt := AsButton(n); bt != nil && bt.Text == "OK" {
			ok = bt
			return tree.Break
		}
		return tree.Continue
	})
	fb.Delete()
	if assert.NotNil(t, ok) {
		ok.Send(events.Click)
	}
	b.AsyncUnlock()
	b.waitNoEvents(rw)
	assert.False(t, accepted)

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// nilValue is a value widget whose value is a nil pointer.
type nilValue struct{ WidgetBase }

func (nv *nilValue) WidgetValue() any { return (*int)(nil) }

// TestResetWidgetValueNil tests that resetting a value widget whose
// value is a nil pointer does not panic, as when a field of a form
// is bound again (crashed the Tree tab of the demo).
func TestResetWidgetValueNil(t *testing.T) {
	ResetWidgetValue(&nilValue{})
}

func TestNewValue(t *testing.T) {
	type test struct {
		name  string
		value any
		tags  reflect.StructTag
	}
	values := []test{
		{"bool", true, ""},
		{"checkbox", true, `display:"checkbox"`},
		{"int", 3, ""},
		{"float", 6.7, ""},
		{"slider", 0.4, `display:"slider"`},
		{"enum", ButtonElevated, ""},
		{"bitflag", states.States(0), ""},
		{"type", types.For[Button](), ""},
		{"byte-slice", []byte("hello"), ""},
		{"rune-slice", []rune("hello"), ""},
		{"nil", (*int)(nil), ""},
		{"icon", icons.Add, ""},
		{"font", rich.FontName("Noto Sans"), ""}, // not a setting, which may not have its default yet
		{"file", Filename("README.md"), ""},
		{"func", SettingsWindow, ""},
		{"option", option.New("an option"), ""},
		{"colormap", ColorMapName("ColdHot"), ""},
		{"color", colors.Orange, ""},
		{"keychord", key.CodeReturnEnter, ""},
		{"keymap", keymap.AvailableMaps[0], ""},
		{"tree", NewButton(NewFrame()), ""},
		{"tree-nil", (*Button)(nil), ""},

		{"map", map[string]int{"Go": 1, "C++": 3, "Python": 5}, ""},
		{"map-inline", map[string]int{"Go": 1, "C++": 3}, ""},
		{"slice", []int{1, 3, 5, 7, 9}, ""},
		{"slice-inline", []int{1, 3, 5}, ""},
		{"struct", &morePerson{Name: "Go", Age: 35, Job: "Programmer", LikesGo: true}, ""},
		{"struct-inline", &person{Name: "Go", Age: 35}, ""},
		{"table", &[]language{{"Go", 10}, {"Python", 5}}, ""},
	}
	for _, value := range values {
		b := NewBody()
		NewValue(value.value, value.tags, b)
		AssertRender(t, b, "valuer/"+value.name)
	}
}

func TestAddValueType(t *testing.T) {
	type myType int
	type myValue struct {
		Text
	}
	AddValueType[myType, myValue]()
	assert.IsType(t, &myValue{}, toValue(myType(0), ""))
}

// TestNewValueStructHiddenFields tests that a struct is shown inline
// by the number of fields that are shown, not counting hidden ones (#669).
func TestNewValueStructHiddenFields(t *testing.T) {
	type hidden struct {
		Name string
		Age  int
		A    int `display:"-"`
		B    int `display:"-"`
		C    int `display:"-"`
	}
	assert.Equal(t, 2, numFormFields(reflect.ValueOf(hidden{})))
	fm, ok := NewValue(&hidden{}, "").(*Form)
	if assert.True(t, ok, "inline Form") {
		assert.True(t, fm.Inline)
	}
	_, ok = NewValue(&morePerson{}, "").(*FormButton)
	assert.True(t, ok, "five shown fields")
}

type nilFields struct {
	Ptr    *person
	IntPtr *int
	Any    any
	Err    error
	Func   func()
	Map    map[string]int
	Ptrs   []*person
}

// widgetsOf returns the widgets of type T in the given widget.
func widgetsOf[T Widget](w Widget) []T {
	var ws []T
	w.AsWidget().WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
		if t, ok := cw.(T); ok {
			ws = append(ws, t)
		}
		return true
	})
	return ws
}

func TestNilValueForm(t *testing.T) {
	b := NewBody()
	nf := &nilFields{}
	fm := NewForm(b).SetStruct(nf)
	AssertRender(t, b, "nil-value/form", Locked(b, func() {
		nvs := widgetsOf[*NilValue](fm)
		require.Len(t, nvs, 4) // Ptr, IntPtr, Any, Err
		// only pointers get a new button
		assert.Len(t, widgetsOf[*Button](nvs[0]), 1)
		assert.Len(t, widgetsOf[*Button](nvs[1]), 1)
		assert.Len(t, widgetsOf[*Button](nvs[2]), 0)
		assert.Len(t, widgetsOf[*Button](nvs[3]), 0)
	}))
}

func TestNilValueFormNew(t *testing.T) {
	b := NewBody()
	nf := &nilFields{}
	fm := NewForm(b).SetStruct(nf)
	AssertRender(t, b, "nil-value/form-new", Locked(b, func() {
		nvs := widgetsOf[*NilValue](fm)
		require.Len(t, nvs, 4)
		nvs[0].New()
		nvs[1].New()
		require.NotNil(t, nf.Ptr)
		require.NotNil(t, nf.IntPtr)
		// the new values have their own widgets
		assert.Len(t, widgetsOf[*NilValue](fm), 2)
		assert.Len(t, widgetsOf[*Spinner](fm), 2)

		// the nil map is made by adding to it
		kls := widgetsOf[*KeyedList](fm)
		require.Len(t, kls, 1)
		kls[0].AddItem()
		assert.Len(t, nf.Map, 1)
	}))
}

func TestNilValueReadOnly(t *testing.T) {
	b := NewBody()
	fm := NewForm(b).SetStruct(&nilFields{}).SetReadOnly(true)
	AssertRender(t, b, "nil-value/read-only", Locked(b, func() {
		for _, nv := range widgetsOf[*NilValue](fm) {
			assert.Len(t, widgetsOf[*Button](nv), 0)
		}
		assert.Len(t, widgetsOf[*KeyedList](fm)[0].Children, 0)
	}))
}

func TestNilValueList(t *testing.T) {
	b := NewBody()
	sl := []*person{nil, {Name: "Go", Age: 35}}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/list", Locked(b, func() {
		nvs := widgetsOf[*NilValue](ls)
		require.Len(t, nvs, 1)
		nvs[0].New()
		require.NotNil(t, sl[0])
		assert.Len(t, widgetsOf[*NilValue](ls), 0)
	}))
}

func TestNilValueInlineList(t *testing.T) {
	b := NewBody()
	sl := []*int{nil}
	il := NewInlineList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/inline-list", Locked(b, func() {
		nvs := widgetsOf[*NilValue](il)
		require.Len(t, nvs, 1)
		nvs[0].New()
		require.NotNil(t, sl[0])
		assert.Len(t, widgetsOf[*NilValue](il), 0)
		assert.Len(t, widgetsOf[*Spinner](il), 1)
	}))
}

// TestListAny tests a list of values of type any, which had panicked for
// values that are not nil (#679).
func TestListAny(t *testing.T) {
	b := NewBody()
	sl := []any{nil, 1, "a"}
	ls := NewList(b).SetSlice(&sl)
	AssertRender(t, b, "nil-value/list-any", Locked(b, func() {
		n := 0 // shown, not the blank rows after the elements
		for _, nv := range widgetsOf[*NilValue](ls) {
			if nv.StateIs(states.Displayable) {
				n++
			}
		}
		assert.Equal(t, 1, n)
		assert.Len(t, widgetsOf[*Spinner](ls), 1)
	}))
}

// TestNoNewElements tests that elements are not added to lists and maps
// of types whose zero values are nil.
func TestNoNewElements(t *testing.T) {
	b := NewBody()
	fs := []func(){nil}
	ls := NewList(b).SetSlice(&fs)
	ls.NewAt(-1)
	assert.Len(t, fs, 1)

	es := []error{nil}
	il := NewInlineList(b).SetSlice(&es)
	il.NewAt(-1)
	assert.Len(t, es, 1)

	m := map[string]func(){}
	kl := NewKeyedList(b).SetInline(true).SetMap(&m)
	kl.AddItem()
	assert.Len(t, m, 0)

	ma := map[string]any{}
	kla := NewKeyedList(b).SetInline(true).SetMap(&ma)
	kla.AddItem()
	assert.Len(t, ma, 1)

	AssertRender(t, b, "nil-value/no-new", Locked(b, func() {
		assert.Len(t, il.Children, 1) // no add button
		assert.Len(t, kl.Children, 0)
	}))
}

// TestValueDialogNewWindowSaved tests that the choice of the user to open
// the dialog of a value in a new window or not, with Shift-click, is
// saved by the title of the dialog, so that the dialogs of the values
// with that title open there after it, as in another run of the app (#1554).
func TestValueDialogNewWindowSaved(t *testing.T) {
	skipOnWeb(t, "there is one window")
	title := fmt.Sprintf("Dialog test %d", time.Now().UnixNano())
	ws := &theWindowGeometrySaver
	_, ok := ws.dialogNewWindow(title)
	assert.False(t, ok, "no choice yet")

	// click clicks a new list button with the title, with Shift or not,
	// and returns whether it opened its dialog in a new window.
	click := func(shift bool) bool {
		b := NewBody()
		sl := []int{1, 2, 3}
		lb := NewListButton(b).SetSlice(&sl)
		lb.ValueTitle = title
		var newWindow bool
		RenderImage(b, func() {
			b.AsyncLock()
			pt := lb.Geom.ContentBBox.Min.Add(image.Pt(4, 4))
			b.AsyncUnlock()
			var mods key.Modifiers
			mods.SetFlag(shift, key.Shift)
			src := b.Scene.RenderWindow().SystemWindow.Events()
			src.MouseButton(events.MouseDown, events.Left, pt, mods)
			src.MouseButton(events.MouseUp, events.Left, pt, mods)
			time.Sleep(300 * time.Millisecond)
			b.AsyncLock()
			newWindow = lb.hasFlag(widgetValueNewWindow)
			b.AsyncUnlock()
		})
		return newWindow
	}

	assert.False(t, click(false), "the same window by default")
	_, ok = ws.dialogNewWindow(title)
	assert.False(t, ok, "a click without Shift is not a choice")

	assert.True(t, click(true), "a new window with Shift")
	nw, ok := ws.dialogNewWindow(title)
	assert.True(t, ok)
	assert.True(t, nw, "saved")
	assert.True(t, click(false), "a new window, as last chosen")

	assert.False(t, click(true), "the same window with Shift again")
	nw, ok = ws.dialogNewWindow(title)
	assert.True(t, ok)
	assert.False(t, nw, "saved")
	assert.False(t, click(false), "the same window, as last chosen")
}

// TestIconChoices tests the order and filtering of the choices of the
// dialog of an IconButton.
func TestIconChoices(t *testing.T) {
	custom := icons.Icon("<svg>custom</svg>")
	choices := iconChoices(map[string]icons.Icon{"Add": icons.Add, "Abc": icons.Abc}, []icons.Icon{custom})
	require.Len(t, choices, 3)
	assert.Equal(t, []string{"Abc", "Add", ""}, []string{choices[0].Name, choices[1].Name, choices[2].Name})
	assert.Equal(t, custom, choices[2].Icon, "the icons of the app last")

	assert.Len(t, filterIconChoices(choices, ""), 3)
	shown := filterIconChoices(choices, " ADD ")
	require.Len(t, shown, 1)
	assert.Equal(t, icons.Add, shown[0].Icon)
	assert.Empty(t, filterIconChoices(choices, "zzz"))
}

// TestIconButtonAll tests that the dialog of an IconButton offers all of
// the icons once they are gotten, which can be searched and selected.
func TestIconButtonAll(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("LocalAppData", dir)
	old := icons.Fetch
	icons.Fetch = func(url string) ([]byte, error) {
		return json.Marshal(map[string]icons.Icon{"Abc": icons.Abc, "Add": icons.Add, "AddCircle": icons.AddCircle})
	}
	defer func() { icons.Fetch = old }()

	b := NewBody()
	ib := NewIconButton(b)
	ib.SetIcon(icons.Add)
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	b.AsyncLock()
	ib.Send(events.Click)
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	// The dialog gets all of the icons in a goroutine.
	var search *TextField
	var tb *Table
	var shown *[]iconChoice
	deadline := time.Now().Add(10 * time.Second)
	for {
		b.AsyncLock()
		d := rw.mains.top().Scene
		d.WalkDown(func(n tree.Node) bool {
			switch w := n.(type) {
			case *TextField:
				if search == nil { // (not those of the table)
					search = w
				}
			case *Table:
				tb = w
				return tree.Break
			}
			return tree.Continue
		})
		if tb != nil {
			shown = tb.Slice.(*[]iconChoice)
		}
		named := shown != nil && len(*shown) >= 3 && (*shown)[0].Name == "Abc"
		b.AsyncUnlock()
		if named {
			break
		}
		require.True(t, time.Now().Before(deadline), "all of the icons are not shown")
		time.Sleep(20 * time.Millisecond)
	}

	b.AsyncLock()
	assert.Equal(t, []string{"Abc", "Add", "AddCircle"}, []string{(*shown)[0].Name, (*shown)[1].Name, (*shown)[2].Name})
	assert.Equal(t, 1, tb.selectedSliceRow, "the icon of the button")
	search.SetText("circle")
	search.Send(events.Input)
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	b.AsyncLock()
	require.Len(t, *shown, 1)
	assert.Equal(t, "AddCircle", (*shown)[0].Name)
	tb.selectSliceRowEvent(0, events.SelectOne)
	assert.Equal(t, icons.AddCircle, ib.Icon)
	rw.mains.top().Scene.Close()
	b.AsyncUnlock()
	b.waitNoEvents(rw)

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}
