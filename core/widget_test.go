// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnAddParentWithoutScene(t *testing.T) {
	// Adding a widget to a parent that has no scene, as generating HTML
	// does for a body, keeps the scenes of the widget's descendants.
	b := NewBody()
	fr := NewFrame(b)
	tx := NewText(fr)
	sc := tx.Scene
	assert.NotNil(t, sc)

	parent := NewFrame()
	parent.AddChild(fr)
	assert.Equal(t, sc, tx.Scene)
}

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

// TestInheritEnabled tests that the widgets in a widget that is not enabled
// are not either, at any depth, and that their own setting applies again
// when it is.
func TestInheritEnabled(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	in := NewFrame(fr)
	bt := NewButton(in).SetText("On")
	off := NewButton(in).SetText("Off")
	off.SetEnabled(false)
	out := NewButton(b).SetText("Out")
	clicked := 0
	bt.OnClick(func(e events.Event) { clicked++ })
	lock := func(f func()) {
		b.AsyncLock()
		defer b.AsyncUnlock()
		f()
	}
	// click clicks on the button with the mouse, and tests how many clicks
	// it got in all.
	click := func(want int) {
		var p image.Point
		lock(func() { p = bt.winBBox().Min.Add(bt.winBBox().Max).Div(2) })
		src := b.Scene.RenderWindow().SystemWindow.Events()
		src.MouseButton(events.MouseDown, events.Left, p, 0)
		src.MouseButton(events.MouseUp, events.Left, p, 0)
		time.Sleep(100 * time.Millisecond)
		lock(func() { assert.Equal(t, want, clicked) })
	}
	RenderImage(b, func() {}, func() {
		click(1)
		lock(func() {
			fr.SetEnabled(false).Restyle()
			assert.True(t, in.IsDisabled())
			assert.True(t, bt.IsDisabled())
			assert.True(t, off.IsDisabled())
			assert.False(t, out.IsDisabled())
			assert.Equal(t, float32(0.38), bt.Styles.Opacity)
			assert.False(t, tabFocusable(bt))
		})
		click(1)
		lock(func() {
			bt.SetEnabled(true).Update() // still in one that is not
			assert.True(t, bt.IsDisabled())

			fr.SetEnabled(true).Restyle()
			assert.False(t, bt.IsDisabled())
			assert.True(t, off.IsDisabled())
			assert.Equal(t, float32(1), bt.Styles.Opacity)
		})
		click(2)
	})
}

// TestInheritEnabledStyler tests that being enabled is inherited
// when it is set in a styler of the parent.
func TestInheritEnabledStyler(t *testing.T) {
	b := NewBody()
	on := false
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) { s.SetEnabled(on) })
	bt := NewButton(fr).SetText("Button")
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, bt.IsDisabled())
		on = true
		fr.Restyle()
		assert.False(t, bt.IsDisabled())
	})
}

// TestDisabledSelected tests that what is selected in a disabled widget is
// still shown, as the current one of disabled tabs.
func TestDisabledSelected(t *testing.T) {
	b := NewBody()
	ts := NewTabs(b)
	ts.NewTab("First")
	ts.NewTab("Second")
	ts.SetEnabled(false)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for i, sel := range []bool{true, false} {
			_, tb := ts.TabAtIndex(i)
			assert.True(t, tb.IsDisabled())
			assert.Equal(t, sel, tb.Styles.Background == colors.Scheme.Select.Container)
		}
	})
}

// TestInheritReadOnly tests that the widgets in a read-only widget are
// read-only, including those that make widgets, as a [Form], from the
// first time that they do.
func TestInheritReadOnly(t *testing.T) {
	type data struct {
		Name  string
		On    bool
		Items []string
	}
	b := NewBody()
	fr := NewFrame(b)
	fr.SetReadOnly(true)
	tf := NewTextField(fr).SetText("text")
	fm := NewForm(fr).SetStruct(&data{Name: "name", Items: []string{"a", "b"}})
	list := NewInlineList(fr).SetSlice(&[]int{1, 2})
	bt := NewButton(fr).SetText("Button")
	clicked := false
	bt.OnClick(func(e events.Event) { clicked = true })
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.True(t, tf.IsReadOnly())
		assert.False(t, tf.IsDisabled())
		assert.False(t, tf.AbilityIs(abilities.Focusable))
		n := 0
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			n++
			assert.True(t, cwb.IsReadOnly(), cwb.Path())
			return true
		})
		assert.Greater(t, n, 6)
		assert.Equal(t, 2, list.NumChildren(), "no button for adding items")
		bt.Send(events.Click) // a button can still be pressed
		assert.True(t, clicked)

		fr.SetReadOnly(false).Update()
		assert.False(t, tf.IsReadOnly())
		assert.True(t, tf.AbilityIs(abilities.Focusable))
		values := 0
		for _, kid := range fm.Children {
			if strings.HasPrefix(kid.AsTree().Name, "value-") {
				values++
				assert.False(t, AsWidget(kid).IsReadOnly(), kid.AsTree().Name)
			}
		}
		assert.Equal(t, 3, values)
		assert.Greater(t, list.NumChildren(), 2)
	})
}

// TestReadOnlyControls tests that the controls that do not change the content
// of a read-only widget still work: its scrollbars, its handles, and the
// branches of the trees.
func TestReadOnlyControls(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.SetReadOnly(true)
	sc := NewFrame(fr)
	sc.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Overflow.Y = styles.OverflowAuto
		s.Max.Y.Dp(100)
	})
	NewFrame(sc).Styler(func(s *styles.Style) { s.Min.Set(units.Dp(100), units.Dp(400)) })
	sp := NewSplits(fr)
	NewText(sp).SetText("A")
	NewText(sp).SetText("B")
	tr := NewTree(fr)
	NewTree(tr)
	items := []*readOnlyItem{{Name: "a", Kids: []*readOnlyItem{{Name: "b"}}}}
	tt := NewTreeTable(fr).SetItems(&items)
	RenderImage(b, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		sb := sc.Scrolls[math32.Y]
		require.NotNil(t, sb)
		assert.False(t, sb.IsReadOnly())
		sc.SetEnabled(false).Restyle()
		sb.Style()
		assert.False(t, sb.IsDisabled())
		sp.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if h, ok := cw.(*Handle); ok {
				assert.False(t, h.IsReadOnly())
			}
			return true
		})
		assert.True(t, tr.IsReadOnly())
		assert.False(t, tr.Closed)
		require.NotNil(t, tr.Branch)
		assert.True(t, tr.Branch.AbilityIs(abilities.Activatable))

		var branch *Switch
		tt.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if sw, ok := cw.(*Switch); ok && cwb.Name == "branch" && branch == nil {
				branch = sw
			}
			return true
		})
		if assert.NotNil(t, branch) {
			assert.False(t, branch.IsReadOnly())
			assert.True(t, tt.IsReadOnly())
		}
	}, func() {
		// the branch opens and closes with the mouse
		src := b.Scene.RenderWindow().SystemWindow.Events()
		for _, closed := range []bool{true, false} {
			b.AsyncLock()
			bb := tr.Branch.winBBox()
			b.AsyncUnlock()
			p := bb.Min.Add(bb.Max).Div(2)
			src.MouseButton(events.MouseDown, events.Left, p, 0)
			src.MouseButton(events.MouseUp, events.Left, p, 0)
			time.Sleep(700 * time.Millisecond) // (not a double click)
			b.AsyncLock()
			assert.Equal(t, closed, tr.Closed)
			assert.Equal(t, !closed, tr.Branch.StateIs(states.Checked))
			b.AsyncUnlock()
		}
	})
}

// readOnlyItem is an item of the tree table of [TestReadOnlyControls].
type readOnlyItem struct {
	Name string
	Kids []*readOnlyItem `treetable:"children"`
}

// TestAllWidgets tests that iterating over the widgets includes their
// parts, as WidgetWalkDown does, and that breaking out stops it.
func TestAllWidgets(t *testing.T) {
	b := NewBody()
	tr := NewTree(b).SetText("root") // a tree has parts
	NewTree(tr).SetText("child")
	NewText(b).SetText("after")
	RenderImage(b, Locked(b, func() {
		var walked, ranged []Widget
		b.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			walked = append(walked, cw)
			return true
		})
		for cw, cwb := range b.AllWidgets() {
			assert.Same(t, cw.AsWidget(), cwb)
			ranged = append(ranged, cw)
		}
		assert.Equal(t, walked, ranged, "the same widgets as WidgetWalkDown")
		hasPart := false
		for _, w := range ranged {
			if tr.Parts != nil && w.AsTree().Parent == tr.Parts.This {
				hasPart = true
			}
		}
		assert.True(t, hasPart, "the parts of the tree")

		n := 0
		for cw := range b.AllWidgets() {
			n++
			if cw == Widget(tr) {
				break
			}
		}
		assert.Less(t, n, len(ranged), "stops at the tree")
	}))
}

const (
	nButtons = 100
	nUpdates = 100
)

// This set of benchmarks highlights the negative performance impacts of an inefficient
// fully declarative updating approach relative to a [Plan] based updating approach.

func BenchmarkUpdateDeclarative(b *testing.B) {
	for b.Loop() {
		for range nUpdates {
			b := NewBody()
			for i := range nButtons {
				NewButton(b).SetText(strconv.Itoa(i)).SetIcon(icons.Download).Styler(func(s *styles.Style) {
					s.Min.Set(units.Em(5))
					s.CenterAll()
				})
			}
			for i := range nButtons {
				bt := b.Child(i)
				bt.CopyFieldsFrom(bt)
			}
		}
	}
}

func BenchmarkUpdatePlan(bn *testing.B) {
	b := NewBody()
	for bn.Loop() {
		for range nUpdates {
			p := &tree.Plan{}
			for i := range nButtons {
				tree.AddAt(p, strconv.Itoa(i), func(w *Button) {
					w.SetText(strconv.Itoa(i)).SetIcon(icons.Download).Styler(func(s *styles.Style) {
						s.Min.Set(units.Em(5))
						s.CenterAll()
					})
				})
			}
			p.Update(b)
		}
	}
}
