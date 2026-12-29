// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
)

// For https://github.com/cogentcore/core/issues/614
func TestRenderOneSideBorder(t *testing.T) {
	b := NewBody()
	NewWidgetBase(b).Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(100))
		s.Border.Width.Bottom.Dp(10)
		s.Background = colors.Scheme.SurfaceContainerHigh
	})
	AssertRender(t, b, "render/one-side-border")
}

// For https://github.com/cogentcore/core/issues/660
func TestRenderParentBorderRadius(t *testing.T) {
	b := NewBody()
	NewButton(b).SetText("Test").Styler(func(s *styles.Style) {
		s.Padding.Zero()
	})
	AssertRender(t, b, "render/parent-border-radius")
}

// For https://github.com/cogentcore/core/issues/989
func TestRenderParentBorderRadiusVerticalToolbar(t *testing.T) {
	b := NewBody()
	// b.Scene.renderBBoxes = true
	b.Styler(func(s *styles.Style) {
		s.Min.Y.Em(10)
	})
	tb := NewToolbar(b)
	tb.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Background = colors.Scheme.Select.Container
	})
	tree.AddChild(tb, func(w *Button) {
		w.SetIcon(icons.Close)
		w.Styler(func(s *styles.Style) {
			s.Background = colors.Scheme.Error.Base
			s.Border.Radius.Zero()
		})
	})
	AssertRender(t, b, "render/parent-border-radius-vertical-toolbar")
}

// For https://github.com/cogentcore/core/issues/989
func TestRenderParentBorderRadiusHorizontalToolbar(t *testing.T) {
	b := NewBody()
	// b.Scene.renderBBoxes = true
	b.Styler(func(s *styles.Style) {
		s.Min.X.Em(10)
	})
	tb := NewToolbar(b)
	tb.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Background = colors.Scheme.Select.Container
	})
	tree.AddChild(tb, func(w *Button) {
		w.SetIcon(icons.Close)
		w.Styler(func(s *styles.Style) {
			s.Background = colors.Scheme.Error.Base
			s.Border.Radius.Zero()
		})
	})
	AssertRender(t, b, "render/parent-border-radius-horizontal-toolbar")
}

func TestRenderBorderLeak(t *testing.T) {
	b := NewBody()
	NewFrame(b).Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(5))
		s.Border.Width.Set(units.Dp(4))
		s.Border.Color.Set(colors.Scheme.Outline)
	})
	NewFrame(b).Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(5))
		s.Border.Style.Set(styles.BorderDotted)
		s.Border.Width.Set(units.Dp(4))
		s.Border.Color.Set(colors.Scheme.Error.Base)
	})
	NewFrame(b).Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(5))
		s.Border.Width.Set(units.Dp(4))
		s.Border.Color.Set(colors.Scheme.Outline)
	})
	AssertRender(t, b, "render/border-leak")
}

// For https://github.com/cogentcore/core/issues/810
func TestRenderButtonAlignment(t *testing.T) {
	b := NewBody()
	bt := NewButton(b).SetType(ButtonAction).SetIcon(icons.Square)
	bt.Styler(func(s *styles.Style) {
		s.Background = colors.Scheme.SurfaceContainerHighest
		s.Border = styles.Border{}
		s.MaxBorder = styles.Border{}
	})
	AssertRender(t, b, "render/button-alignment")
}

// For https://github.com/cogentcore/core/issues/810
func TestRenderFrameAlignment(t *testing.T) {
	b := NewBody()
	outer := NewFrame(b)
	outer.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Orange)
		s.Min.Set(units.Dp(30))
		s.Padding.Zero()
		s.Gap.Zero()
	})
	NewWidgetBase(outer).Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Blue)
		s.Grow.Set(1, 1)
	})
	AssertRender(t, b, "render/frame-alignment")
}

// For https://github.com/cogentcore/core/issues/810
func TestRenderFrameAlignmentCenter(t *testing.T) {
	b := NewBody()
	outer := NewFrame(b)
	outer.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Orange)
		s.Min.Set(units.Dp(30))
		s.Padding.Zero()
		s.Gap.Zero()
		s.CenterAll()
	})
	NewWidgetBase(outer).Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Blue)
		s.Min.Set(units.Dp(15))
	})
	AssertRender(t, b, "render/frame-alignment-center")
}

// For https://github.com/cogentcore/core/issues/808
func TestOverflowAutoDefinedMax(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(100))
		s.Overflow.Set(styles.OverflowAuto)
	})
	NewText(fr).SetText("This is long text that I have written for the purpose of demonstrating an issue with overflow auto on elements with a defined max")
	AssertRender(t, b, "render/overflow-auto-defined-max")
}

// For https://github.com/cogentcore/core/issues/615
func TestRenderNestedScroll(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Max.Set(units.Dp(300))
		s.Background = colors.Uniform(colors.Orange)
		s.Overflow.Set(styles.OverflowAuto)
		s.Direction = styles.Row
	})
	fr := NewFrame(b)
	fr.Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Blue)
		s.Min.Set(units.Dp(200))
		s.Max.Set(units.Dp(200))
		s.Overflow.Set(styles.OverflowAuto)
	})
	NewFrame(fr).Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Red)
		s.Min.Set(units.Dp(400))
	})
	NewFrame(b).Styler(func(s *styles.Style) {
		s.Background = colors.Uniform(colors.Purple)
		s.Min.Set(units.Dp(300))
	})
	AssertRender(t, b, "render/nested-scroll")
}

// For https://github.com/cogentcore/core/issues/1011
func TestRenderElementCutOff(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Em(50)
	})
	sp := NewSplits(b)
	NewFrame(sp)
	fr := NewFrame(sp)
	NewTextField(fr).Styler(func(s *styles.Style) {
		s.Max.X.Zero()
	})
	NewButton(fr).SetIcon(icons.Send)
	AssertRender(t, b, "render/element-cut-off")
}

// For https://github.com/cogentcore/core/issues/1012
func TestRenderGridCenteredFrame(t *testing.T) {
	b := NewBody()
	grid := NewFrame(b)
	grid.Styler(func(s *styles.Style) {
		s.Display = styles.Grid
		s.Columns = 2
	})
	nameLabel := NewText(grid).SetText("Name")
	nameLabel.Styler(func(s *styles.Style) {
		s.SetTextWrap(false)
	})
	NewTextField(grid).SetText("widget-base")
	label := NewText(grid).SetText("Children")
	label.Styler(func(s *styles.Style) {
		s.SetTextWrap(false)
	})
	fr := NewFrame(grid)
	fr.Styler(func(s *styles.Style) {
		s.Justify.Content = styles.Center
		s.Align.Items = styles.Center
		s.Background = colors.Scheme.Select.Container
	})
	tx := NewText(fr).SetText("0 nodes").SetType(TextLabelLarge)
	tx.Styler(func(s *styles.Style) {
		s.SetTextWrap(false)
	})
	AssertRender(t, b, "render/grid-centered-frame")
}

// For https://github.com/cogentcore/core/issues/1034
func TestRenderParentGradient(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Background = gradient.NewLinear().AddStop(colors.White, 0).AddStop(colors.Black, 1)
	})
	for range 3 {
		NewFrame(b).Styler(func(s *styles.Style) {
			s.Min.Set(units.Em(2))
		})
	}
	AssertRender(t, b, "render/parent-gradient")
}

func TestNeedsRenderChild(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	tx := NewText(fr).SetText("Hello")
	b.runAndShowNewWindow()
	sc := b.Scene
	rc := sc.renderContext()
	rc.Lock()
	defer func() {
		b.Close()
		rc.Unlock()
	}()
	sc.doNeedsRender()

	// A widget that needs to be rendered marks all of its parents.
	tx.NeedsRender()
	assert.True(t, tx.hasFlag(widgetNeedsRender))
	assert.True(t, fr.hasFlag(widgetChildNeedsRender))
	assert.True(t, sc.AsWidget().hasFlag(widgetChildNeedsRender))

	// The render iteration renders it and clears the marks on the way.
	sc.doNeedsRender()
	assert.False(t, tx.hasFlag(widgetNeedsRender))
	assert.False(t, fr.hasFlag(widgetChildNeedsRender))
	assert.False(t, sc.AsWidget().hasFlag(widgetChildNeedsRender))

	// A widget that needs to be rendered when it is added marks its new parents.
	added := NewText()
	added.NeedsRender()
	fr.AddChild(added)
	assert.True(t, fr.hasFlag(widgetChildNeedsRender))
	assert.True(t, sc.AsWidget().hasFlag(widgetChildNeedsRender))
}

// AsyncLockIfShown locks only for a widget that is shown, and it does not
// block for a widget that is not shown yet, has been deleted, or whose
// scene has been closed.
func TestAsyncLockIfShown(t *testing.T) {
	lockIfShown := func(w Widget) bool {
		locked := make(chan bool)
		go func() {
			locked <- w.AsWidget().AsyncLockIfShown()
		}()
		select {
		case ok := <-locked:
			if ok {
				w.AsWidget().AsyncUnlock()
			}
			return ok
		case <-time.After(5 * time.Second):
			t.Fatal("AsyncLockIfShown blocked")
			return false
		}
	}

	b := NewBody()
	bt := NewButton(b)
	other := NewButton(b)
	assert.False(t, lockIfShown(bt), "not shown yet")
	b.runAndShowNewWindow()
	assert.True(t, lockIfShown(bt), "shown")

	b.AsyncLock()
	other.Delete()
	b.AsyncUnlock()
	assert.False(t, lockIfShown(other), "deleted")

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
	assert.False(t, lockIfShown(bt), "closed")
}

type benchTableStruct struct {
	Icon  icons.Icon
	Age   int
	Score float32
	Name  string
	File  Filename
}

// Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
func BenchmarkTable(bm *testing.B) {
	b := NewBody()
	table := make([]benchTableStruct, 50)
	NewTable(b).SetSlice(&table)
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(1280), units.Dp(720))
	})
	AssertRender(bm, b, "table/benchmark", Locked(b, func() {
		w := b.Scene.RenderWindow()
		for range bm.N {
			b.Scene.NeedsRender()
			w.renderWindow() // Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
		}
	}))
	if !profileRenderBench {
		return
	}
	AssertRender(bm, b, "table/profile", Locked(b, func() {
		w := b.Scene.RenderWindow()
		// startCPUMemoryProfile()
		startTargetedProfile()
		for range 200 {
			b.Scene.NeedsRender()
			w.renderWindow() // Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
		}
		endTargetedProfile()
		// endCPUMemoryProfile()
	}))
}

// Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
func BenchmarkForm(bm *testing.B) {
	b := NewBody()
	s := styles.NewStyle()
	s.SetState(true, states.Active)
	s.SetAbilities(true, abilities.Checkable)
	NewForm(b).SetStruct(s)
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(1280), units.Dp(720))
	})
	AssertRender(bm, b, "form/benchmark", Locked(b, func() {
		w := b.Scene.RenderWindow()
		for range bm.N {
			b.Scene.NeedsRender()
			w.renderWindow() // Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
		}
	}))
	if !profileRenderBench {
		return
	}
	AssertRender(bm, b, "form/profile", Locked(b, func() {
		w := b.Scene.RenderWindow()
		// startCPUMemoryProfile()
		startTargetedProfile()
		for range 200 {
			b.Scene.NeedsRender()
			w.renderWindow() // Note: MUST remove "go" in renderwindow.go call to w.renderAsync!
		}
		endTargetedProfile()
		// endCPUMemoryProfile()
	}))
}

// profileRenderBench is whether the render benchmarks also profile the
// rendering (set it to true to do so).
var profileRenderBench = false

// TestIsInvisibleCovered tests that a widget is invisible when a widget
// that paints is rendered over most of it (as a dialog in a page over a
// video), and not when that one is transparent, small, under it, or hidden.
func TestIsInvisibleCovered(t *testing.T) {
	check := func(name string, want bool, bg image.Image, z int, hidden bool) {
		b := NewBody()
		b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
		target := NewFrame(b)
		target.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(100)) })
		inner := NewFrame(target) // (its own children never cover it)
		inner.Styler(func(s *styles.Style) {
			s.Position = styles.PositionContainer
			s.Inset.Set(units.Zero())
			s.Background = colors.Uniform(colors.Black)
		})
		overlay := NewFrame(b)
		overlay.Styler(func(s *styles.Style) {
			s.Position = styles.PositionScene
			s.Inset.Set(units.Zero())
			s.Background = bg
			s.ZIndex = z
		})
		if hidden {
			overlay.SetState(false, states.Displayable)
		}
		RenderImage(b, func() {}, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			assert.True(t, target.IsVisible(), name)
			assert.Equal(t, want, target.IsInvisible(), name)
		})
	}
	black := colors.Uniform(colors.Black)
	check("opaque overlay", true, black, 0, false)
	// (a fixed overlay is in the layer of the scene, through which a
	// translucent one is seen, see sceneLayer)
	check("translucent overlay", false, colors.Uniform(colors.WithAF32(colors.Black, 0.5)), 0, false)
	check("transparent overlay", false, nil, 0, false)
	check("overlay under it", false, black, -1, false)
	check("hidden overlay", false, black, 0, true)
}

// testGroup is a widget rendered as a whole (as a video), which counts its
// renders.
type testGroup struct {
	Frame
	renders int
}

func (tg *testGroup) RenderGroup() bool { return true }

func (tg *testGroup) Render() {
	tg.renders++
	tg.Frame.Render()
}

// TestRenderGroupCovered tests that a widget rendered as a whole (as a
// video) is not rendered for a change in it while it is covered by a
// widget rendered over it, which it would paint over (as the videos of the
// search page of pexels.com, under the dialog of one of them), and is once
// it is not. The overlay is absolute, so it is not in the layer of the
// scene (see sceneLayer), but in its image, which the group would paint over.
func TestRenderGroupCovered(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	tg := tree.New[testGroup](b)
	tg.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200), units.Dp(100)) })
	child := NewText(tg).SetText("time")
	overlay := NewFrame(b)
	overlay.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Set(units.Zero())
		s.Background = colors.Uniform(colors.WithAF32(colors.Black, 0.5))
	})
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		n := tg.renders
		child.NeedsRender()
		b.Scene.doNeedsRender()
		assert.Equal(t, n, tg.renders, "not rendered while covered")
		overlay.SetState(false, states.Displayable)
		child.NeedsRender()
		b.Scene.doNeedsRender()
		assert.Equal(t, n+1, tg.renders, "rendered once not covered")
	})
}

// testOverlay is a frame that counts its renders.
type testOverlay struct {
	Frame
	renders int
}

func (to *testOverlay) Render() {
	to.renders++
	to.Frame.Render()
}

// TestRenderGroupOverlay tests that the widgets that are over a part of a
// widget rendered as a whole (as the controls of a player of a page over
// its playing video) are rendered again after it, which it paints over.
func TestRenderGroupOverlay(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	box := NewFrame(b)
	box.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative
		s.Min.Set(units.Dp(300), units.Dp(200))
	})
	tg := tree.New[testGroup](box)
	tg.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(300), units.Dp(200)) })
	child := NewText(tg).SetText("frame")
	bar := tree.New[testOverlay](box)
	bar.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Bottom = units.Zero()
		s.Inset.Left = units.Zero()
		s.Min.Set(units.Dp(300), units.Dp(30))
		s.Background = colors.Uniform(colors.WithAF32(colors.Black, 0.5))
	})
	RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		n, bn := tg.renders, bar.renders
		child.NeedsRender()
		b.Scene.doNeedsRender()
		assert.Equal(t, n+1, tg.renders, "the group is rendered")
		assert.Equal(t, bn+1, bar.renders, "and the bar over it after it")
	})
}

// TestRenderGroupOverlayTransparent tests that an overlay with a
// transparent background over all of a render group (as the controls of
// the video players of npr.org), rendered again after it, does not paint
// the background of its parent (the black of the player) over it.
func TestRenderGroupOverlayTransparent(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(400), units.Dp(300)) })
	player := NewFrame(b)
	player.Styler(func(s *styles.Style) {
		s.Position = styles.PositionRelative
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Background = colors.Uniform(colors.Black)
	})
	tg := tree.New[testGroup](player)
	tg.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300), units.Dp(200))
		s.Background = colors.Uniform(colors.White)
	})
	controls := NewFrame(player)
	controls.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Set(units.Zero())
		s.Background = colors.Uniform(colors.Transparent)
	})
	bar := NewFrame(controls)
	bar.Styler(func(s *styles.Style) {
		s.Position = styles.PositionContainer
		s.Inset.Bottom = units.Zero()
		s.Min.Set(units.Dp(300), units.Dp(30))
		s.Background = colors.Uniform(colors.WithAF32(colors.Black, 0.5))
	})
	var bb image.Rectangle
	im := RenderImage(b, func() {}, func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		bb = tg.Geom.TotalBBox
	})
	c := bb.Min.Add(bb.Size().Div(2))
	assert.Equal(t, color.RGBA{255, 255, 255, 255}, colors.AsRGBA(im.At(c.X, c.Y)), "the group is seen through its overlay")
}

// TestRenderTransparentOverlapAgain tests that a widget that does not
// paint an opaque background and is painted over the widgets that it
// overlaps, when it is rendered again alone (as for a change of its hover
// state), is rendered with what is under it, not over the pixels of its
// last render, which accumulated: the anti-aliased text of the items of
// the sidebar of MDN (by a negative margin, with a transparent background)
// and of the menus of Wikipedia (absolute) grew bold as they were hovered.
func TestRenderTransparentOverlapAgain(t *testing.T) {
	t.Run("negative margin", func(t *testing.T) {
		testRenderAgain(t, func(b *Body) *Text {
			NewText(b).SetText("before")
			tx := NewText(b).SetText("Anchor positioning")
			tx.Styler(func(s *styles.Style) {
				s.Margin.Top = units.Dp(-2)
				s.Background = colors.Uniform(colors.Transparent)
			})
			return tx
		})
	})
	t.Run("absolute menu", func(t *testing.T) {
		testRenderAgain(t, func(b *Body) *Text {
			b.Styler(func(s *styles.Style) { s.Position = styles.PositionRelative })
			NewText(b).SetText("under the menu")
			menu := NewFrame(b)
			menu.Styler(func(s *styles.Style) {
				s.Position = styles.PositionContainer
				s.Inset.Top, s.Inset.Left = units.Dp(10), units.Dp(10)
				s.Background = colors.Uniform(colors.White)
			})
			tx := NewText(menu).SetText("Menu item")
			tx.Styler(func(s *styles.Style) { s.Background = colors.Uniform(colors.Transparent) })
			return tx
		})
	})
}

// testRenderAgain renders the body that make makes, renders the text that
// it returns again alone a few times, and tests that the text is as in a
// fresh render.
func testRenderAgain(t *testing.T, make func(b *Body) *Text) {
	t.Helper()
	newBody := func() (*Body, *Text) {
		b := NewBody()
		b.Styler(func(s *styles.Style) {
			s.Min.Set(units.Dp(300), units.Dp(200))
			s.Background = colors.Uniform(colors.White)
		})
		return b, make(b)
	}
	b, tx := newBody()
	var bb image.Rectangle
	again := func() {
		rw := b.Scene.RenderWindow()
		b.AsyncLock()
		tx.NeedsRender()
		bb = tx.Geom.TotalBBox
		b.AsyncUnlock()
		rw.waitRenderDone()
		rw.renderWindow()
		rw.waitRenderDone()
	}
	got := RenderImage(b, func() {}, again, again, again, again)
	fresh, _ := newBody()
	want := RenderImage(fresh)
	assert.False(t, bb.Empty())
	for y := bb.Min.Y; y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			if g, w := got.RGBAAt(x, y), want.RGBAAt(x, y); g != w {
				t.Fatalf("pixel %d,%d of the text rendered again is %v, not %v", x, y, g, w)
			}
		}
	}
}
