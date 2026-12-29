// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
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
