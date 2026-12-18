// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"strings"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type person struct {
	Name string
	Age  int
}

type morePerson struct {
	Name        string
	Age         int
	Job         string
	LikesGo     bool
	LikesPython bool
}

func (mp *morePerson) FieldWidget(field string) Value {
	if field == "Job" {
		return NewChooser().SetStrings("plumber", "dentist", "other")
	}
	return nil
}

func TestForm(t *testing.T) {
	b := NewBody()
	NewForm(b).SetStruct(&person{Name: "Go", Age: 35})
	AssertRender(t, b, "form/basic")
}

func TestFormInline(t *testing.T) {
	b := NewBody()
	NewForm(b).SetInline(true).SetStruct(&person{Name: "Go", Age: 35})
	AssertRender(t, b, "form/inline")
}

func TestFormReadOnly(t *testing.T) {
	b := NewBody()
	NewForm(b).SetStruct(&person{Name: "Go", Age: 35}).SetReadOnly(true)
	AssertRender(t, b, "form/read-only")
}

func TestFormFieldValue(t *testing.T) {
	b := NewBody()
	NewForm(b).SetStruct(&morePerson{Name: "Go", Age: 35})
	AssertRender(t, b, "form/field-value")
}

func TestFormChange(t *testing.T) {
	b := NewBody()
	p := person{Name: "Go", Age: 35}

	n := 0
	value := person{}
	fm := NewForm(b).SetStruct(&p)
	fm.OnChange(func(e events.Event) {
		n++
		value = p
	})
	AssertRender(t, b, "form/change", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		// [3] is value of second row, which is Age
		fm.Child(3).(*Spinner).leadingIconButton.Send(events.Click)
		assert.Equal(t, 1, n)
		assert.Equal(t, p, value)
		assert.Equal(t, person{Name: "Go", Age: 34}, p)
	})
}

func TestFormStyle(t *testing.T) {
	b := NewBody()
	s := styles.NewStyle()
	s.SetState(true, states.Active)
	s.SetAbilities(true, abilities.Checkable)
	NewForm(b).SetStruct(s)
	AssertRender(t, b, "form/style")
}

// TestFormNilColor tests that a nil color of a style (as its Background,
// or its Color before it is styled) is edited with a color button, as a
// color that is set is, instead of being shown as text (which the form
// kept after the color was set).
func TestFormNilColor(t *testing.T) {
	b := NewBody()
	s := styles.NewStyle()
	s.Color = nil
	fm := NewForm(b).SetStruct(s)
	var buttons int
	RenderImage(b, func() {}, Locked(b, func() {
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if _, ok := cw.(*ColorButton); ok {
				buttons++
			}
			return true
		})
	}))
	assert.Equal(t, 2, buttons, "Color and Background")
}

type giveUpParams struct {
	ProbThr         float32
	MinGiveUpSum    float32
	Utility         float32
	Timing          float32
	Progress        float32
	MinUtility      float32
	ProgressRateTau float32
	ProgressRateDt  float32
}

type addFields struct {
	GiveUp giveUpParams `display:"add-fields"`
}

func TestFormAddFields(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Ch(100)
	})
	NewForm(b).SetStruct(&addFields{}).Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.SurfaceContainerLow
	})
	AssertRender(t, b, "form/addfields")
}

// TestFormTree tests a form of a tree, as in the demo, which has fields
// of nil pointers, set again for another tree, as when one is selected.
func TestFormTree(t *testing.T) {
	b := NewBody()
	tr := NewTree(b).SetText("Root")
	child := NewTree(tr).SetText("Child")
	fm := NewForm(b).SetStruct(tr)
	RenderImage(b, func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		fm.SetStruct(child).Update()
	})
}

// TestFormTextFieldWidth tests that the text fields of a form have no max
// width (not the 40ch of a TextField), so that they grow to the width of
// the form (with a margin at its right), other than spinners, which have
// their own.
func TestFormTextFieldWidth(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.X.Dp(1200) })
	st := &struct {
		Name  string
		Count int
	}{Name: "name"}
	fm := NewForm(b).SetStruct(st)
	AssertRender(t, b, "form/text-field-width", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		var tf *TextField
		var sp *Spinner
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			switch w := cw.(type) {
			case *TextField:
				tf = w
			case *Spinner:
				sp = w
			}
			return true
		})
		if assert.NotNil(t, tf) && assert.NotNil(t, sp) {
			assert.Zero(t, tf.Styles.Max.X.Value)
			assert.Greater(t, tf.Geom.Size.Actual.Total.X, sp.Geom.Size.Actual.Total.X*2, "wider than 40ch")
			assert.NotZero(t, sp.Styles.Max.X.Value, "a spinner has its own")
			assert.Less(t, tf.Geom.TotalBBox.Max.X, fm.Geom.TotalBBox.Max.X-2, "a margin at the right of the form")
		}
	})
}

// TestFormSkipTab tests the tab:"-" tag of a form, whose fields are skipped
// by Tab and Shift+Tab ([abilities.SkipTab]), with the widgets in them, as
// those of an inline list, but can still be focused by clicking them.
func TestFormSkipTab(t *testing.T) {
	type email struct {
		To      string
		Cc      []string `tab:"-"`
		Bcc     string   `tab:"-"`
		Subject string
	}
	v := &email{Cc: []string{"a@x.test"}}
	b := NewBody()
	fm := NewForm(b).SetStruct(v)
	field := func(name string) Widget {
		for w := range fm.AllWidgets() {
			if strings.HasPrefix(w.AsTree().Name, "value-"+name+"-") {
				return w
			}
		}
		return nil
	}
	focused := func() string {
		for _, name := range []string{"To", "Cc", "Bcc", "Subject"} {
			if f := field(name); f != nil && f.AsWidget().ContainsFocus() {
				return name
			}
		}
		return ""
	}
	RenderImage(b, Locked(b, func() {
		field("To").AsWidget().SetFocus()
		require.Equal(t, "To", focused())
		b.Events().focusNext()
		assert.Equal(t, "Subject", focused(), "Cc, its text field and add button, and Bcc skipped")
		b.Events().focusPrev()
		assert.Equal(t, "To", focused(), "back")
		field("Bcc").AsWidget().SetFocus()
		assert.Equal(t, "Bcc", focused(), "still focused by clicking")
	}))
}

type formDefaultA struct {
	Size int `default:"1"`
}

type formDefaultB struct {
	Size int `default:"2" edit:"-"`
}

// TestFormNewTags tests that the tags of a struct are used when the form is
// set to another struct with the same fields but different tags (#1098).
func TestFormNewTags(t *testing.T) {
	b := NewBody()
	fm := NewForm(b).SetStruct(&formDefaultA{Size: 3})
	value := func() *Spinner {
		for w := range fm.AllWidgets() {
			if s, ok := w.(*Spinner); ok {
				return s
			}
		}
		return nil
	}
	RenderImage(b, Locked(b, func() {
		require.NotNil(t, value())
		assert.Contains(t, value().Tooltip, "(Default: 1)")
		assert.False(t, value().IsReadOnly())
		fm.SetStruct(&formDefaultB{Size: 3})
		fm.Update()
		require.NotNil(t, value())
		assert.Contains(t, value().Tooltip, "(Default: 2)")
		assert.True(t, value().IsReadOnly())
	}))
}
