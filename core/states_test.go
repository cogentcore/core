// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// stateWidgets has a function making each widget tested in the normal,
// read-only and disabled states by [TestWidgetStates].
var stateWidgets = []struct {
	name string
	make func(parent Widget) Widget
}{
	{"button-filled", func(p Widget) Widget { return NewButton(p).SetText("Button").SetIcon(icons.Send) }},
	{"button-outlined", func(p Widget) Widget {
		return NewButton(p).SetType(ButtonOutlined).SetText("Button").SetIcon(icons.Send)
	}},
	{"button-text", func(p Widget) Widget { return NewButton(p).SetType(ButtonText).SetText("Button") }},
	{"button-action", func(p Widget) Widget { return NewButton(p).SetType(ButtonAction).SetText("Button") }},
	{"button-menu", func(p Widget) Widget {
		return NewButton(p).SetText("Menu").SetMenu(func(m *Scene, pos image.Point) { NewButton(m).SetText("Item") })
	}},
	{"checkbox", func(p Widget) Widget { return NewSwitch(p).SetType(SwitchCheckbox).SetText("Check").SetChecked(true) }},
	{"switch", func(p Widget) Widget { return NewSwitch(p).SetText("Switch").SetChecked(true) }},
	{"radio", func(p Widget) Widget {
		return NewSwitch(p).SetType(SwitchRadioButton).SetText("Radio").SetChecked(true)
	}},
	{"switches", func(p Widget) Widget {
		sw := NewSwitches(p).SetStrings("Go", "Python", "C++")
		sw.SelectValue("Python")
		return sw
	}},
	{"switches-chip", func(p Widget) Widget {
		sw := NewSwitches(p).SetType(SwitchChip).SetStrings("Go", "Python")
		sw.SelectValue("Go")
		return sw
	}},
	{"slider", func(p Widget) Widget { return NewSlider(p).SetValue(0.5) }},
	{"spinner", func(p Widget) Widget { return NewSpinner(p).SetValue(5) }},
	{"text-field", func(p Widget) Widget { return NewTextField(p).SetText("Text").SetPlaceholder("Name") }},
	{"text-field-outlined", func(p Widget) Widget { return NewTextField(p).SetType(TextFieldOutlined).SetText("Text") }},
	{"text-field-placeholder", func(p Widget) Widget { return NewTextField(p).SetPlaceholder("Name") }},
	{"chooser", func(p Widget) Widget { return NewChooser(p).SetStrings("Apple", "Orange") }},
	{"chooser-editable", func(p Widget) Widget {
		return NewChooser(p).SetEditable(true).SetStrings("Apple", "Orange").SetCurrentValue("Apple")
	}},
	{"color-button", func(p Widget) Widget { return NewColorButton(p).SetColor(colors.Orange) }},
	{"color-picker", func(p Widget) Widget { return NewColorPicker(p).SetColor(colors.Orange) }},
	{"meter", func(p Widget) Widget { return NewMeter(p).SetValue(0.7) }},
	{"meter-circle", func(p Widget) Widget { return NewMeter(p).SetType(MeterCircle).SetValue(0.7) }},
	{"text", func(p Widget) Widget { return NewText(p).SetText("Some text") }},
	{"icon", func(p Widget) Widget { return NewIcon(p).SetIcon(icons.Home) }},
	{"duration-input", func(p Widget) Widget { return NewDurationInput(p).SetDuration(90 * time.Second) }},
	{"time-input", func(p Widget) Widget {
		return NewTimeInput(p).SetTime(time.Date(2024, 3, 5, 14, 30, 0, 0, time.UTC))
	}},
	{"key-chord-button", func(p Widget) Widget { return NewKeyChordButton(p).SetChord("Control+S") }},
	{"func-button", func(p Widget) Widget { return NewFuncButton(p).SetFunc(stateTestFunc) }},
	{"file-button", func(p Widget) Widget { return NewFileButton(p).SetFilename("file.go") }},
	{"font-button", func(p Widget) Widget { return NewFontButton(p) }},
	{"tabs", func(p Widget) Widget {
		ts := NewTabs(p)
		NewText(ts.NewTab("First")).SetText("Tab content")
		ts.NewTab("Second")
		return ts
	}},
	{"tree", func(p Widget) Widget {
		tr := NewTree(p).SetText("Root")
		NewTree(tr).SetText("Child 1")
		NewTree(tr).SetText("Child 2")
		return tr
	}},
	{"list", func(p Widget) Widget { return NewList(p).SetSlice(&[]string{"a", "b", "c"}) }},
	{"inline-list", func(p Widget) Widget { return NewInlineList(p).SetSlice(&[]int{1, 2, 3}) }},
	{"keyed-list", func(p Widget) Widget { return NewKeyedList(p).SetMap(&map[string]int{"a": 1, "b": 2}) }},
	{"table", func(p Widget) Widget {
		return NewTable(p).SetSlice(&[]morePerson{{Name: "Go", Age: 35, LikesGo: true}})
	}},
	{"form", func(p Widget) Widget { return NewForm(p).SetStruct(&morePerson{Name: "Go", Age: 35, LikesGo: true}) }},
	{"form-inline", func(p Widget) Widget { return NewForm(p).SetInline(true).SetStruct(&person{Name: "Go", Age: 35}) }},
	{"toolbar", func(p Widget) Widget {
		tb := NewToolbar(p)
		tb.Maker(func(p *tree.Plan) {
			tree.Add(p, func(w *Button) { w.SetIcon(icons.Save).SetText("Save") })
			tree.Add(p, func(w *Button) { w.SetIcon(icons.Open) })
		})
		return tb
	}},
	{"image", func(p Widget) Widget {
		img := image.NewRGBA(image.Rect(0, 0, 40, 40))
		for i := range img.Pix {
			img.Pix[i] = uint8(i)
			if i%4 == 3 {
				img.Pix[i] = 255 // opaque
			}
		}
		return NewImage(p).SetImage(img)
	}},
}

// stateTestFunc is used by the func-button state test.
func stateTestFunc(name string) {}

// TestWidgetStates renders each widget in the normal, read-only and
// disabled states, next to each other, for checking that the read-only
// and disabled states look right.
func TestWidgetStates(t *testing.T) {
	for _, sw := range stateWidgets {
		t.Run(sw.name, func(t *testing.T) {
			b := NewBody()
			row := NewFrame(b)
			row.Styler(func(s *styles.Style) {
				s.Gap.X.Em(2)
				s.Align.Items = styles.Start
			})
			for _, state := range []string{"normal", "read-only", "disabled"} {
				col := NewFrame(row)
				col.Styler(func(s *styles.Style) { s.Direction = styles.Column })
				NewText(col).SetType(TextLabelSmall).SetText(state)
				w := sw.make(col).AsWidget()
				w.Styler(func(s *styles.Style) {
					s.Min.X.Em(10) // room for lists, tables and toolbars
				})
				switch state {
				case "read-only":
					w.SetReadOnly(true)
				case "disabled":
					w.SetEnabled(false)
				}
			}
			AssertRender(t, b, "states/"+sw.name)
		})
	}
}
