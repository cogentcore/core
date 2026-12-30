// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"slices"
	"strconv"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// renderCounter is a widget that records the size it has each time it renders.
type renderCounter struct {
	WidgetBase

	// sizes has the actual total size of the widget at each render.
	sizes []math32.Vector2
}

func (rc *renderCounter) Init() {
	rc.WidgetBase.Init()
	rc.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(10))
		s.Grow.Set(1, 1)
	})
}

func (rc *renderCounter) Render() {
	rc.sizes = append(rc.sizes, rc.Geom.Size.Actual.Total)
	rc.WidgetBase.Render()
}

// newOverflowToolbarBody returns a body of the given width in dp with a widget
// that counts its renders above a toolbar that has n buttons, which do not
// all fit in that width.
func newOverflowToolbarBody(width float32, n int) (*Body, *Toolbar, *renderCounter) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(width)
		s.Max.X.Dp(width)
		s.Min.Y.Dp(200)
	})
	rc := tree.New[renderCounter](b)
	tb := NewToolbar(b)
	tb.Maker(func(p *tree.Plan) {
		for i := range n {
			tree.AddAt(p, "button-"+strconv.Itoa(i), func(w *Button) {
				w.SetText("Button " + strconv.Itoa(i))
			})
		}
	})
	return b, tb, rc
}

// overflowNames returns the names of the items in the overflow menu.
func overflowNames(tb *Toolbar) []string {
	var names []string
	for _, it := range tb.overflowItems {
		names = append(names, it.Name)
	}
	return names
}

// childNames returns the names of the children of the toolbar.
func childNames(tb *Toolbar) []string {
	var names []string
	for _, k := range tb.Children {
		names = append(names, k.AsTree().Name)
	}
	return names
}

func TestToolbarOverflow(t *testing.T) {
	b, tb, _ := newOverflowToolbarBody(300, 10)
	AssertRender(t, b, "toolbar/overflow", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ch := childNames(tb)
		ov := overflowNames(tb)
		assert.Greater(t, len(ov), 0)
		assert.Greater(t, len(ch), 1)
		assert.Equal(t, "overflow-menu", ch[len(ch)-1])
		// all of the items are either in the toolbar or in the overflow menu, in order
		all := append(ch[:len(ch)-1:len(ch)-1], ov...)
		for i, nm := range all {
			assert.Equal(t, "button-"+strconv.Itoa(i), nm)
		}
		assert.Len(t, all, 10)
		assert.True(t, tb.overflowButton.IsVisible())

		// the overflow menu has the overflow items
		m := newMenuScene(tb.overflowButton.Menu, image.Point{})
		var mitems []string
		for _, k := range m.Children {
			if bt, ok := k.(*Button); ok {
				mitems = append(mitems, bt.Text)
			}
		}
		for i, nm := range ov {
			n, _ := strconv.Atoi(nm[len("button-"):])
			assert.Equal(t, "Button "+strconv.Itoa(n), mitems[i])
		}
	})
}

func TestToolbarOverflowMenuOpen(t *testing.T) {
	b, tb, _ := newOverflowToolbarBody(300, 10)
	AssertRender(t, b, "toolbar/overflow-menu-open", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		tb.overflowButton.Send(events.Click)
	})
}

func TestToolbarNoOverflow(t *testing.T) {
	b, tb, _ := newOverflowToolbarBody(800, 3)
	AssertRender(t, b, "toolbar/no-overflow", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Len(t, tb.overflowItems, 0)
		assert.Equal(t, 4, tb.NumChildren())
		assert.False(t, tb.overflowButton.IsVisible())
	})
}

// TestToolbarOverflowLayoutNoRender tests that a layout of a scene with
// an overflowing toolbar does not render anything, and that widgets are
// only ever rendered with their final size.
func TestToolbarOverflowLayoutNoRender(t *testing.T) {
	b, tb, rc := newOverflowToolbarBody(300, 10)
	AssertRender(t, b, "toolbar/overflow-layout", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		final := rc.Geom.Size.Actual.Total
		nov := len(tb.overflowItems)
		assert.Greater(t, nov, 0)
		for _, sz := range rc.sizes {
			assert.Equal(t, final, sz, "render at a transitional size")
		}
		n := len(rc.sizes)
		for range 5 {
			b.Scene.LayoutScene()
		}
		assert.Equal(t, n, len(rc.sizes), "render during layout")
		assert.Equal(t, final, rc.Geom.Size.Actual.Total)
		assert.Equal(t, nov, len(tb.overflowItems))
	})
}

// TestToolbarOverflowResize tests that resizing a scene with an overflowing
// toolbar puts the right items in the overflow menu, and that no widget is
// rendered with a transitional size during the resizing.
func TestToolbarOverflowResize(t *testing.T) {
	b, tb, rc := newOverflowToolbarBody(300, 10)
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(100)
		s.Max.X.Zero()
	})
	AssertRender(t, b, "toolbar/overflow-resize", func() {
		rw := b.Scene.RenderWindow()
		ht := b.Scene.SceneGeom.Size.Y
		b.AsyncLock()
		finals := map[math32.Vector2]bool{rc.Geom.Size.Actual.Total: true} // initial size
		b.AsyncUnlock()
		novs := map[int]int{}
		// end at the initial width, so that the window image is all current
		wd0 := b.Scene.SceneGeom.Size.X
		for _, wd := range []int{1200, 200, 600, 1200, 320, 900, 320, wd0} {
			b.AsyncLock()
			b.Scene.Resize(math32.Geom2DInt{Size: image.Pt(wd, ht)})
			b.AsyncUnlock()
			for range 6 {
				rw.waitRenderDone() // or the render is skipped
				rw.renderWindow()
			}
			b.AsyncLock()
			finals[rc.Geom.Size.Actual.Total] = true
			assert.Equal(t, float32(wd), b.Scene.Geom.Size.Actual.Total.X)
			ch := childNames(tb)
			ov := overflowNames(tb)
			all := append(ch[:len(ch)-1:len(ch)-1], ov...)
			assert.Len(t, all, 10)
			for i, nm := range all {
				assert.Equal(t, "button-"+strconv.Itoa(i), nm)
			}
			assert.Equal(t, len(ov) > 0, tb.overflowButton.IsVisible())
			if n, ok := novs[wd]; ok {
				assert.Equal(t, n, len(ov), "different overflow for same width")
			}
			novs[wd] = len(ov)
			// the toolbar items fit in the toolbar
			end := tb.Geom.Pos.Content.X + tb.Geom.Size.Actual.Content.X
			for _, k := range tb.Children {
				kb := AsWidget(k)
				if !kb.IsVisible() {
					continue
				}
				assert.LessOrEqual(t, kb.Geom.Pos.Total.X+kb.Geom.Size.Actual.Total.X, end+1, kb.Name)
			}
			b.AsyncUnlock()
		}
		assert.Equal(t, 0, novs[1200])
		assert.Greater(t, novs[200], novs[320])
		assert.Greater(t, novs[320], novs[600])
		assert.Greater(t, novs[600], novs[900])
		for _, sz := range rc.sizes {
			assert.True(t, finals[sz], "render at a transitional size %v", sz)
		}
	})
}

// TestToolbarSettlingKeepsItems tests that a toolbar in a top bar with an
// address field that grows (as in a web browser) keeps its items that fit
// when the toolbar is updated as content is added (as a page that has
// been opened): they are moved to the overflow menu only in the iterations
// of the layout that redo, not in those after them in which it settles.
func TestToolbarSettlingKeepsItems(t *testing.T) {
	b := NewBody()
	var tb *Toolbar
	b.AddTopBar(func(bar *Frame) {
		tb = NewToolbar(bar)
		tb.Maker(func(p *tree.Plan) {
			for _, name := range []string{"back", "forward", "reload"} {
				tree.AddAt(p, name, func(w *Button) { w.SetIcon(icons.Refresh) })
			}
			tree.AddAt(p, "url", func(w *TextField) {
				w.Styler(func(s *styles.Style) {
					s.Grow.Set(1, 0)
					s.Min.X.Em(30)
					s.Max.X.Ch(80)
				})
			})
		})
	})
	var names []string
	RenderImage(b, func() {
		// the content is added and the toolbar updated, as when a page opens
		b.AsyncLock()
		content := NewFrame(b)
		content.Styler(func(s *styles.Style) { s.Grow.Set(1, 1); s.Direction = styles.Column })
		NewText(content).SetText("A page")
		content.Update()
		tb.Update()
		b.Update()
		b.AsyncUnlock()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		for _, k := range tb.Children {
			names = append(names, k.AsTree().Name)
		}
	})
	assert.Contains(t, names, "url", "the address field is in the toolbar")
}

// TestToolbarMoveFunc tests that an item of a toolbar with a MoveFunc that
// is dragged onto another one moves to its place, with the items made
// from the moved data, and that the items of a toolbar without one are
// not draggable.
func TestToolbarMoveFunc(t *testing.T) {
	prev := DynamicsSettings.DragStartTime
	DynamicsSettings.DragStartTime = 0
	defer func() { DynamicsSettings.DragStartTime = prev }()
	names := []string{"One", "Two", "Three"}
	b := NewBody()
	tb := NewToolbar(b)
	tb.Maker(func(p *tree.Plan) {
		for _, n := range names {
			tree.AddAt(p, n, func(w *Button) { w.SetText(n) })
		}
	})
	var moves [][2]int
	tb.MoveFunc = func(from, to int) {
		moves = append(moves, [2]int{from, to})
		n := names[from]
		names = slices.Delete(names, from, from+1)
		names = slices.Insert(names, to, n)
	}
	texts := func() []string {
		var ts []string
		for _, k := range tb.Children {
			if bt, ok := k.(*Button); ok && bt.Name != "overflow-menu" {
				ts = append(ts, bt.Text)
			}
		}
		return ts
	}
	center := func(i int) image.Point {
		bb := AsWidget(tb.Child(i)).Geom.TotalBBox
		return bb.Min.Add(bb.Size().Div(2))
	}
	RenderImage(b, func() {
		b.AsyncLock()
		from, to := center(0), center(2)
		assert.True(t, AsWidget(tb.Child(0)).AbilityIs(abilities.Draggable))
		b.AsyncUnlock()
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		ev.MouseButton(events.MouseDown, events.Left, from, 0)
		time.Sleep(20 * time.Millisecond)
		for i := 1; i <= 10; i++ {
			ev.MouseMove(from.Add(to.Sub(from).Mul(i).Div(10)))
			time.Sleep(10 * time.Millisecond)
		}
		ev.MouseButton(events.MouseUp, events.Left, to, 0)
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.Equal(t, [][2]int{{0, 2}}, moves)
		assert.Equal(t, []string{"Two", "Three", "One"}, texts())
		tb.MoveFunc = nil
		tb.Restyle()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, AsWidget(tb.Child(0)).AbilityIs(abilities.Draggable), "not without a MoveFunc")
		tb.MoveFunc = func(from, to int) {}
		tb.CanMove = func(w Widget) bool { return w != tb.Child(0) }
		tb.Restyle()
	}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		assert.False(t, AsWidget(tb.Child(0)).AbilityIs(abilities.Draggable), "not without CanMove")
		assert.True(t, AsWidget(tb.Child(1)).AbilityIs(abilities.Draggable))
	})
}

// newStretchToolbarBody returns a body of the given width in dp with a
// toolbar that has two buttons on the left and, after a [Stretch] (with
// no minimum size if zeroMin), a text on the right (#1334).
func newStretchToolbarBody(width float32, zeroMin bool) (*Body, *Toolbar) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(width)
		s.Max.X.Dp(width)
	})
	tb := NewToolbar(b)
	tb.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "left", func(w *Button) { w.SetText("Left") })
		tree.AddAt(p, "another-left", func(w *Button) { w.SetText("Another left") })
		tree.AddAt(p, "stretch", func(w *Stretch) {
			if zeroMin {
				w.Styler(func(s *styles.Style) { s.Min.X.Zero() })
			}
		})
		tree.AddAt(p, "right", func(w *Text) { w.SetText("Right text") })
	})
	return b, tb
}

// shownToolbarItems returns the items of the toolbar that are shown, by
// name, with the end of the content of the toolbar, after asserting that
// they and the toolbar are within the body.
func shownToolbarItems(t *testing.T, b *Body, tb *Toolbar) (map[string]*WidgetBase, float32) {
	end := tb.Geom.Pos.Content.X + tb.Geom.Size.Actual.Content.X
	assert.LessOrEqual(t, tb.Geom.Pos.Total.X+tb.Geom.Size.Actual.Total.X, b.Geom.Pos.Content.X+b.Geom.Size.Actual.Content.X+1)
	items := map[string]*WidgetBase{}
	for _, k := range tb.Children {
		kb := AsWidget(k)
		if !kb.StateIs(states.Displayable) {
			continue
		}
		items[kb.Name] = kb
		assert.LessOrEqual(t, kb.Geom.Pos.Total.X+kb.Geom.Size.Actual.Total.X, end+1, kb.Name)
	}
	return items, end
}

// TestToolbarStretch tests that a [Stretch] in a toolbar takes only the
// free space, so that the items after it are at the right end of the
// toolbar (#1334), also with no minimum size.
func TestToolbarStretch(t *testing.T) {
	for _, zeroMin := range []bool{false, true} {
		b, tb := newStretchToolbarBody(700, zeroMin)
		name := "toolbar/stretch"
		if zeroMin {
			name += "-zero-min"
		}
		AssertRender(t, b, name, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			assert.Len(t, tb.overflowItems, 0)
			items, end := shownToolbarItems(t, b, tb)
			assert.NotContains(t, items, "overflow-menu")
			st, rt := items["stretch"], items["right"]
			if assert.NotNil(t, st) && assert.NotNil(t, rt) {
				used := float32(0)
				for _, kb := range items {
					used += kb.Geom.Size.Actual.Total.X
				}
				free := end - tb.Geom.Pos.Content.X - used
				assert.InDelta(t, 0, free, 1, "the stretch takes the free space")
				assert.InDelta(t, end, rt.Geom.Pos.Total.X+rt.Geom.Size.Actual.Total.X, 1, "right end of text")
			}
		})
	}
}

// TestToolbarStretchOverflow tests that the items of a toolbar with a
// [Stretch] that do not fit go to the overflow menu, that those that stay
// fit in the toolbar, and that the stretch then takes the space that is
// left before the overflow button, when it is not moved itself.
func TestToolbarStretchOverflow(t *testing.T) {
	for _, width := range []float32{200, 300} {
		b, tb := newStretchToolbarBody(width, false)
		AssertRender(t, b, "toolbar/stretch-overflow-"+strconv.Itoa(int(width)), func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			ov := overflowNames(tb)
			assert.Contains(t, ov, "right")
			ch := childNames(tb)
			all := append(ch[:len(ch)-1:len(ch)-1], ov...)
			assert.Equal(t, []string{"left", "another-left", "stretch", "right"}, all)
			assert.True(t, tb.overflowButton.IsVisible())
			items, end := shownToolbarItems(t, b, tb)
			ob := items["overflow-menu"]
			assert.NotNil(t, ob)
			if _, ok := items["stretch"]; ok && ob != nil {
				assert.InDelta(t, end, ob.Geom.Pos.Total.X+ob.Geom.Size.Actual.Total.X, 1, "right end of the overflow button")
			}
		})
	}
}

// assertOverflowShown asserts that the overflow button of the given toolbar
// is visible exactly when it has overflow items, and then fits in the toolbar.
func assertOverflowShown(t *testing.T, tb *Toolbar, msgs ...any) {
	ob := tb.overflowButton
	assert.Equal(t, len(tb.overflowItems) > 0, ob.IsVisible(), msgs...)
	if ob.IsVisible() {
		end := tb.Geom.Pos.Content.X + tb.Geom.Size.Actual.Content.X
		assert.LessOrEqual(t, ob.Geom.Pos.Total.X+ob.Geom.Size.Actual.Total.X, end+1, msgs...)
	}
}

// TestToolbarOverflowEveryWidth tests that the overflow button of an
// overflowing toolbar is shown and fits at every width of the window,
// including those at which one more item just fits without it (#1091).
func TestToolbarOverflowEveryWidth(t *testing.T) {
	b, tb, _ := newOverflowToolbarBody(300, 30)
	b.Styler(func(s *styles.Style) {
		s.Min.X.Dp(100)
		s.Max.X.Zero()
	})
	RenderImage(b, func() {
		rw := b.Scene.RenderWindow()
		ht := b.Scene.SceneGeom.Size.Y
		for wd := 150; wd <= 1300; wd++ {
			b.AsyncLock()
			b.Scene.Resize(math32.Geom2DInt{Size: image.Pt(wd, ht)})
			b.AsyncUnlock()
			for range 6 {
				rw.waitRenderDone() // or the render is skipped
				rw.renderWindow()
			}
			b.AsyncLock()
			assertOverflowShown(t, tb, "width", wd)
			b.AsyncUnlock()
		}
	})
}

// TestToolbarOverflowMax tests that a toolbar whose width is limited by its
// Max size moves the items that do not fit in that size to the overflow
// menu, and shows the overflow button (#1091).
func TestToolbarOverflowMax(t *testing.T) {
	for _, em := range []float32{4, 10, 25} {
		b, tb, _ := newOverflowToolbarBody(1300, 30)
		tb.Styler(func(s *styles.Style) {
			s.Max.X.Em(em)
		})
		RenderImage(b, func() {
			assert.NotEmpty(t, tb.overflowItems, em)
			assertOverflowShown(t, tb, em)
		})
	}
}

// TestToolbarOverflowSiblings tests that a toolbar in a row with other
// widgets, as with the window buttons in the top bar of a borderless
// window, moves the items that do not fit in the space left by them to the
// overflow menu, and stays within its parent, on both sides of them.
func TestToolbarOverflowSiblings(t *testing.T) {
	for _, before := range []bool{true, false} {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.X.Dp(300)
			s.Max.X.Dp(300)
		})
		row := NewFrame(b)
		row.Styler(func(s *styles.Style) {
			s.Align.Items = styles.Center
			s.Grow.Set(1, 0)
		})
		sibling := func() {
			fr := NewFrame(row)
			fr.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(80), units.Dp(20)) })
		}
		if before {
			sibling()
		}
		tb := NewToolbar(row)
		tb.Maker(func(p *tree.Plan) {
			for i := range 10 {
				tree.AddAt(p, "button-"+strconv.Itoa(i), func(w *Button) {
					w.SetText("Button " + strconv.Itoa(i))
				})
			}
		})
		if !before {
			sibling()
		}
		RenderImage(b, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			assertSiblings(t, row, tb, before)
		})
	}
}

// TestToolbarOverflowLayouts tests that toolbars get their size from the
// layout of their parent, whatever it is, and stay within it: in a row with
// another widget that grows, with another toolbar, and in a grid.
func TestToolbarOverflowLayouts(t *testing.T) {
	toolbar := func(row *Frame) {
		NewToolbar(row).Maker(func(p *tree.Plan) {
			for i := range 10 {
				tree.AddAt(p, "button-"+strconv.Itoa(i), func(w *Button) {
					w.SetText("Button " + strconv.Itoa(i))
				})
			}
		})
	}
	box := func(row *Frame, grow float32) {
		NewFrame(row).Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(80), units.Dp(20))
			s.Grow.Set(grow, 0)
		})
	}
	layouts := map[string]func(row *Frame){
		"grows":    func(row *Frame) { box(row, 1); toolbar(row) },
		"toolbars": func(row *Frame) { toolbar(row); toolbar(row) },
		"grid": func(row *Frame) {
			row.Styler(func(s *styles.Style) {
				s.Display = styles.Grid
				s.Columns = 2
			})
			box(row, 0)
			toolbar(row)
		},
	}
	for name, layout := range layouts {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.X.Dp(500)
			s.Max.X.Dp(500)
		})
		row := NewFrame(b)
		row.Styler(func(s *styles.Style) { s.Grow.Set(1, 0) })
		layout(row)
		RenderImage(b, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			end := row.Geom.ContentBBox.Min.X
			row.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
				tot := cwb.Geom.TotalRect() // (the bounding box is clipped)
				assert.GreaterOrEqual(t, tot.Min.X, end, "%s: after the last one", name)
				end = tot.Max.X
				if tb, ok := cw.(*Toolbar); ok {
					assertOverflowShown(t, tb, name)
				}
				return tree.Continue
			})
			// (equal shares are each rounded)
			assert.LessOrEqual(t, end, row.Geom.ContentBBox.Max.X+1, "%s: within the parent", name)
		})
	}
}

// assertSiblings asserts that the toolbar in the given row has overflow
// items and that it and the last widget of the row are within the row.
func assertSiblings(t *testing.T, row *Frame, tb *Toolbar, before bool) {
	{
		assert.NotEmpty(t, tb.overflowItems, "before: %v", before)
		assert.True(t, tb.overflowButton.IsVisible(), "before: %v", before)
		end := row.Geom.ContentBBox.Max.X
		assert.LessOrEqual(t, tb.Geom.TotalBBox.Max.X, end, "the toolbar is within its parent; before: %v", before)
		last := row.Child(row.NumChildren() - 1).(Widget).AsWidget()
		assert.LessOrEqual(t, last.Geom.TotalBBox.Max.X, end, "the last widget is within its parent; before: %v", before)
	}
}

// TestToolbarOverflowSiblingsEveryWidth tests that a toolbar after other
// widgets in a row, as after the window buttons in the top bar of a
// borderless window on macOS, shows its overflow button and stays within
// the row at every width of the window.
func TestToolbarOverflowSiblingsEveryWidth(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.X.Dp(100) })
	row := NewFrame(b)
	row.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
		s.Grow.Set(1, 0)
	})
	fr := NewFrame(row)
	fr.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(80), units.Dp(20)) })
	tb := NewToolbar(row)
	tb.Maker(func(p *tree.Plan) {
		for i := range 30 {
			tree.AddAt(p, "button-"+strconv.Itoa(i), func(w *Button) {
				w.SetText("Button " + strconv.Itoa(i))
			})
		}
	})
	RenderImage(b, func() {
		rw := b.Scene.RenderWindow()
		ht := b.Scene.SceneGeom.Size.Y
		step := 1
		if testing.Short() {
			step = 5 // (as in CI, whose package time is limited)
		}
		for wd := 150; wd <= 800; wd += step {
			b.AsyncLock()
			b.Scene.Resize(math32.Geom2DInt{Size: image.Pt(wd, ht)})
			b.AsyncUnlock()
			for range 6 {
				rw.waitRenderDone() // or the render is skipped
				rw.renderWindow()
			}
			b.AsyncLock()
			assertOverflowShown(t, tb, "width", wd)
			assert.LessOrEqual(t, tb.Geom.TotalBBox.Max.X, row.Geom.ContentBBox.Max.X, "width", wd)
			b.AsyncUnlock()
		}
	})
}
