// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core_test

import (
	"strconv"
	"testing"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// The widgets of the custom widget docs page (docs/content/custom-widget.md).

// Counter is a widget with a count and a button that increments it.
type Counter struct {
	core.Frame

	// Count is the current count.
	Count int
}

func (c *Counter) Init() {
	c.Frame.Init()
	c.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
	})
	c.Maker(func(p *tree.Plan) {
		tree.Add(p, func(w *core.Text) {
			w.Updater(func() {
				w.SetText(strconv.Itoa(c.Count))
			})
		})
		tree.Add(p, func(w *core.Button) {
			w.SetText("Increment").SetIcon(icons.Add)
			w.OnClick(func(e events.Event) {
				c.Count++
				c.Update()
			})
		})
	})
}

// Dot is a widget that draws a dot.
type Dot struct {
	core.WidgetBase
}

func (d *Dot) Init() {
	d.WidgetBase.Init()
	d.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(2))
	})
}

func (d *Dot) Render() {
	d.WidgetBase.Render()
	pc := &d.Scene.Painter
	pos := d.Geom.Pos.Content
	sz := d.Geom.Size.Actual.Content
	pc.Circle(pos.X+sz.X/2, pos.Y+sz.Y/2, min(sz.X, sz.Y)/2)
	pc.Fill.Color = colors.Scheme.Primary.Base
	pc.Draw()
}

// Stars is a rating from 0 to 5.
type Stars int

// StarsValue represents a [Stars] value with five star buttons.
type StarsValue struct {
	core.Frame
	Stars Stars
}

func (sv *StarsValue) WidgetValue() any { return &sv.Stars }

func (sv *StarsValue) Init() {
	sv.Frame.Init()
	sv.Maker(func(p *tree.Plan) {
		for i := range 5 {
			tree.AddAt(p, strconv.Itoa(i), func(w *core.Button) {
				w.SetType(core.ButtonAction)
				w.Updater(func() {
					if Stars(i) < sv.Stars {
						w.SetIcon(icons.StarFill)
					} else {
						w.SetIcon(icons.Star)
					}
				})
				w.OnClick(func(e events.Event) {
					sv.Stars = Stars(i + 1)
					sv.SendChange(e)
					sv.Update()
				})
			})
		}
	})
}

func init() {
	core.AddValueType[Stars, StarsValue]()
}

func TestCustomWidgetDocs(t *testing.T) {
	type movie struct {
		Title  string
		Rating Stars
	}
	b := core.NewBody()
	c := tree.New[Counter](b)
	tree.New[Dot](b)
	mv := &movie{Title: "A movie", Rating: 3}
	fm := core.NewForm(b).SetStruct(mv)
	var sv *StarsValue
	core.RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, "0", c.Child(0).(*core.Text).Text)
		c.Child(1).(*core.Button).Send(events.Click)
		assert.Equal(t, 1, c.Count)
		assert.Equal(t, "1", c.Child(0).(*core.Text).Text)
		for w := range fm.AllWidgets() {
			if s, ok := w.(*StarsValue); ok {
				sv = s
			}
		}
		if assert.NotNil(t, sv, "a StarsValue for the rating") {
			assert.Equal(t, Stars(3), sv.Stars)
			assert.Equal(t, icons.StarFill, sv.Child(2).(*core.Button).Icon)
			assert.Equal(t, icons.Star, sv.Child(3).(*core.Button).Icon)
			sv.Child(4).(*core.Button).Send(events.Click)
			assert.Equal(t, Stars(5), mv.Rating, "bound")
		}
	})
}
