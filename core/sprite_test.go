// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSprites tests adding, activating, and inactivating sprites, and
// sending events to them.
func TestSprites(t *testing.T) {
	b := NewBody()
	RenderImage(b, Locked(b, func() {
		ss := &b.Scene.Stage.Main.Sprites
		sp := NewSprite("test", nil)
		sp.EventBBox = image.Rect(0, 0, 10, 10)
		clicks, slides := 0, 0
		sp.OnClick(func(e events.Event) { clicks++ })
		sp.OnSlideStart(func(e events.Event) { slides++ }).OnSlideMove(func(e events.Event) { slides++ }).OnSlideStop(func(e events.Event) { slides++ })
		ss.Add(sp)
		got, ok := ss.SpriteByName("test")
		require.True(t, ok)
		assert.Same(t, sp, got)

		assert.False(t, sp.Active)
		ss.ActivateSprite("test", "missing")
		assert.True(t, sp.Active)
		ss.InactivateSprite("test")
		assert.False(t, sp.Active)

		sp.send(events.Click)
		sp.send(events.SlideStart, events.NewMouse(events.MouseDown, 0, image.Pt(1, 1), 0))
		sp.send(events.SlideMove)
		sp.send(events.SlideStop)
		assert.Equal(t, 1, clicks)
		assert.Equal(t, 3, slides)
		sp.SetPos(image.Pt(5, 5))
		assert.Equal(t, image.Rect(5, 5, 15, 15), sp.EventBBox)

		assert.True(t, ss.Delete("test"))
		_, ok = ss.SpriteByName("test")
		assert.False(t, ok)
	}))
}

// TestWidgetEventHelpers tests sending input and key events to widgets,
// updating values and sending changes on input, and moving the focus back.
func TestWidgetEventHelpers(t *testing.T) {
	b := NewBody()
	tf1 := NewTextField(b)
	tf2 := NewTextField(b)
	sr := NewSlider(b)
	RenderImage(b, Locked(b, func() {
		inputs, changes := 0, 0
		tf1.OnInput(func(e events.Event) { inputs++ })
		tf1.UpdateInput()
		assert.Equal(t, 1, inputs)

		tf1.SetFocus()
		tf1.sendKeyChordRune('x', 0, 0)
		assert.Equal(t, "x", string(tf1.editText))
		tf1.sendKey(keymap.SelectAll)
		assert.True(t, tf1.hasSelection(), "the key of select all is sent to it")

		tf2.SetFocus()
		tf2.focusPrev()
		assert.Same(t, tf1.AsWidget(), b.Scene.Events.focus.AsWidget(), "the previous focusable widget")
		assert.True(t, b.ContainsFocus())

		vals := 0
		sr.ValueOnChange = func() { vals++ }
		sr.HandleValueOnInput()
		sr.SendChangeOnInput()
		sr.OnChange(func(e events.Event) { changes++ })
		sr.Send(events.Input)
		assert.Equal(t, 2, vals, "the value is updated on the input, and on the change it sends")
		assert.Equal(t, 1, changes, "and a change is sent")
		sr.SetAttend()
	}))
}

// TestWindowZoomTitle tests the zoom, name, and title of a window, and
// recycling a main window by its data.
func TestWindowZoomTitle(t *testing.T) {
	zoom := AppearanceSettings.Zoom
	defer func() {
		AppearanceSettings.Zoom = zoom
		AppearanceSettings.Apply()
		UpdateAll() // (on the web, the next tests use the same window)
	}()
	data := &struct{ X int }{}
	b := NewBody("zoom").SetData(data)
	RenderImage(b, Locked(b, func() {
		w := b.Scene.RenderWindow()
		require.NotNil(t, w)
		assert.Same(t, b.Scene, w.MainScene())
		assert.True(t, RecycleMainWindow(data), "the window with the data")
		assert.False(t, RecycleMainWindow(&struct{ X int }{}))
		assert.False(t, RecycleMainWindow(nil))

		w.setZoom(120, "")
		assert.Equal(t, float32(120), AppearanceSettings.Zoom)
		w.setZoom(1000, "")
		assert.Equal(t, float32(500), AppearanceSettings.Zoom, "clamped")
		w.setZoom(100, "")
		w.stepZoom(1)
		assert.Equal(t, float32(110), AppearanceSettings.Zoom)

		w.setTitle("New Title")
		assert.Equal(t, "New Title", w.title)
		w.setNameTitle("newname")
		assert.Equal(t, "newname", w.name)
		assert.Equal(t, "newname", w.title)
	}))
}

// TestSpritesSceneOffset tests that sprites are drawn in window
// coordinates over all of a scene that is offset in its window, as by
// the safe area on mobile platforms: they were clipped at the height of
// the scene from the top of the window, as a text cursor on the lower
// lines of a text field.
func TestSpritesSceneOffset(t *testing.T) {
	sc := NewScene()
	sc.SceneGeom = math32.Geom2DInt{Pos: image.Pt(0, 100), Size: image.Pt(200, 200)}
	st := &Stage{}
	sp := NewSprite("box", func(pc *paint.Painter) {
		pc.Fill.Color = colors.Uniform(color.RGBA{255, 0, 0, 255})
		pc.Rectangle(10, 250, 20, 20) // in the scene, below its height
		pc.Draw()
	})
	sp.Active = true
	st.Sprites.Add(sp)
	src := SpritesSource(st, sc).(*paintSource)
	img := paint.NewImageRenderer(st.spritePainter.Size).Render(src.render).Image()
	assert.Equal(t, image.Rect(0, 0, 200, 300), img.Bounds())
	r, _, _, _ := img.At(20, 260).RGBA()
	assert.Equal(t, uint32(0xffff), r, "the sprite below the height of the scene is drawn")
}

// TestSpriteMouseEvents tests the events of a sprite from the mouse:
// entering and leaving it, clicking it, and sliding it.
func TestSpriteMouseEvents(t *testing.T) {
	b := NewBody()
	b.Styler(func(s *styles.Style) { s.Min.Set(units.Dp(200)) })
	got := map[events.Types]int{}
	count := func(e events.Event) { got[e.Type()]++ }
	sp := NewSprite("handle", nil)
	sp.EventBBox = image.Rect(20, 20, 40, 40)
	sp.OnClick(count).OnSlideStart(count).OnSlideMove(count).OnSlideStop(count)
	sp.On(events.MouseEnter, count).On(events.MouseLeave, count)
	in, out := image.Pt(30, 30), image.Pt(100, 100)
	mouse := func(typ events.Types, p image.Point) {
		ev := b.Scene.RenderWindow().SystemWindow.Events()
		if typ == events.MouseMove {
			ev.MouseMove(p)
		} else {
			ev.MouseButton(typ, events.Left, p, 0)
		}
		time.Sleep(20 * time.Millisecond)
	}
	RenderImage(b, Locked(b, func() {
		ss := &b.Scene.Stage.Main.Sprites
		sp.Active = true
		ss.Add(sp)
	}), func() {
		mouse(events.MouseMove, in)
		mouse(events.MouseMove, out)
		mouse(events.MouseDown, in)
		mouse(events.MouseUp, in)
		time.Sleep(DynamicsSettings.DoubleClickInterval)
		DragMouse(b, in, out)
	}, Locked(b, func() {
		assert.Positive(t, got[events.MouseEnter], "entered")
		assert.Positive(t, got[events.MouseLeave], "left")
		assert.Positive(t, got[events.Click], "clicked")
		// a sprite slides from the press, for the click as well as the drag
		assert.Equal(t, 2, got[events.SlideStart])
		assert.Positive(t, got[events.SlideMove])
		assert.Equal(t, 2, got[events.SlideStop])
	}))
}

// TestDragImage tests the images of a button and a tree node for the sprite
// of dragging them (see [Events.DragStart]), on all platforms, including the
// web (see the core:js-test directive in testing_test.go): they are the size
// of the widget, opaque, with the background of its parent at the corner,
// and with its text (#1552: on the web, the text was missing).
func TestDragImage(t *testing.T) {
	b := NewBody()
	bt := NewButton(b).SetText("Drag this text")
	tr := NewTree(b).SetText("Drag this node") // (as on the tree page of the docs)
	NewTree(tr).SetText("Child")
	b.runAndShowNewWindow()
	defer func() {
		rc := b.Scene.renderContext()
		rc.Lock()
		b.Close()
		rc.Unlock()
	}()
	b.waitNoEvents(b.Scene.RenderWindow())
	testDragImage(t, b, bt, bt.Text)
	testDragImage(t, b, tr, tr.Text)
}

// testDragImage tests the drag image of the given widget, with its text.
func testDragImage(t *testing.T, b *Body, w Widget, label string) {
	b.AsyncLock()
	img := grabRenderFrom(w)
	wb := w.AsWidget()
	size := wb.Geom.TotalBBox.Size()
	parent := colors.AsRGBA(colors.ToUniform(wb.parentActualBackground()))
	b.AsyncUnlock()
	require.NotNil(t, img, label)
	assert.Equal(t, size, img.Bounds().Size(), label)

	opaque := true
	for y := range size.Y {
		for x := range size.X {
			if img.RGBAAt(x, y).A != 255 {
				opaque = false
			}
		}
	}
	assert.True(t, opaque, "%s: opaque, as the widget is shown", label)
	assert.True(t, near(parent, img.RGBAAt(0, 0)), "%s: the background of the parent at the corner: %v, not %v", label, img.RGBAAt(0, 0), parent)

	// the text: pixels in the middle that are not the color of the background
	mid := image.Rect(size.X/4, size.Y/3, 3*size.X/4, 2*size.Y/3)
	bg := img.RGBAAt(size.X-2, size.Y/2)
	text := 0
	for y := mid.Min.Y; y < mid.Max.Y; y++ {
		for x := mid.Min.X; x < mid.Max.X; x++ {
			if !near(bg, img.RGBAAt(x, y)) {
				text++
			}
		}
	}
	assert.Greater(t, text, mid.Dx()*mid.Dy()/40, "%s: the text is drawn", label)
}

// near returns whether the given colors are nearly the same.
func near(a, b color.RGBA) bool {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B)+d(a.A, b.A) < 40
}
