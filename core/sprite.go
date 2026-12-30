// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"sync"
	"time"

	"cogentcore.org/core/base/keylist"
	"cogentcore.org/core/base/tiered"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"golang.org/x/image/draw"
)

// A Sprite is a top-level rendering element that paints onto a transparent
// layer that is cleared every render pass. Sprites are used for text cursors/carets
// and for dynamic editing / interactive GUI elements (e.g., drag-n-drop elements).
// To support cursor sprites and other animations, the sprites are redrawn at a
// minimum update rate that is at least as fast as CursorBlinkTime.
// Sprites can also receive mouse events, within their event bounding box.
// It is basically like a [Canvas] element over the entire screen, with no constraints
// on where you can draw.
type Sprite struct {

	// Active is whether this sprite is Active now or not.
	// Active sprites Draw and can receive events.
	Active bool

	// Name is the unique name of the sprite.
	Name string

	// properties for sprite, which allow for user-extensible data
	Properties map[string]any

	// Draw is the function that is called for Active sprites on every render pass
	// to draw the sprite onto the top-level transparent layer.
	Draw func(pc *paint.Painter)

	// EventBBox is the bounding box for this sprite to receive mouse events.
	// Typically this is the region in which it renders.
	EventBBox image.Rectangle

	// listeners are event listener functions for processing events on this widget.
	// They are called in sequential descending order (so the last added listener
	// is called first). They should be added using the On function. FirstListeners
	// and FinalListeners are called before and after these listeners, respectively.
	listeners events.Listeners
}

// NewSprite returns a new [Sprite] with the given name, which must remain
// invariant and unique among all sprites in use, and is used for all access;
// prefix with package and type name to ensure uniqueness. Starts out in
// inactive state; must call ActivateSprite.
func NewSprite(name string, draw func(pc *paint.Painter)) *Sprite {
	sp := &Sprite{Name: name, Draw: draw}
	return sp
}

// InitProperties ensures that the Properties map exists.
func (sp *Sprite) InitProperties() {
	if sp.Properties != nil {
		return
	}
	sp.Properties = make(map[string]any)
}

// SetPos sets the position of the sprite EventBBox, keeping the same size.
func (sp *Sprite) SetPos(pos image.Point) {
	sp.EventBBox = sp.EventBBox.Add(pos.Sub(sp.EventBBox.Min))
}

// On adds the given event handler to the sprite's Listeners for the given event type.
// Listeners are called in sequential descending order, so this listener will be called
// before all of the ones added before it.
func (sp *Sprite) On(etype events.Types, fun func(e events.Event)) *Sprite {
	sp.listeners.Add(etype, fun)
	return sp
}

// OnClick adds an event listener function for [events.Click] events
func (sp *Sprite) OnClick(fun func(e events.Event)) *Sprite {
	return sp.On(events.Click, fun)
}

// OnSlideStart adds an event listener function for [events.SlideStart] events
func (sp *Sprite) OnSlideStart(fun func(e events.Event)) *Sprite {
	return sp.On(events.SlideStart, fun)
}

// OnSlideMove adds an event listener function for [events.SlideMove] events
func (sp *Sprite) OnSlideMove(fun func(e events.Event)) *Sprite {
	return sp.On(events.SlideMove, fun)
}

// OnSlideStop adds an event listener function for [events.SlideStop] events
func (sp *Sprite) OnSlideStop(fun func(e events.Event)) *Sprite {
	return sp.On(events.SlideStop, fun)
}

// HandleEvent sends the given event to all listeners for that event type.
func (sp *Sprite) handleEvent(e events.Event) {
	sp.listeners.Call(e)
}

// send sends an new event of the given type to this sprite,
// optionally starting from values in the given original event
// (recommended to include where possible).
// Do not send an existing event using this method if you
// want the Handled state to persist throughout the call chain;
// call [Sprite.handleEvent] directly for any existing events.
func (sp *Sprite) send(typ events.Types, original ...events.Event) {
	var e events.Event
	if len(original) > 0 && original[0] != nil {
		e = original[0].NewFromClone(typ)
	} else {
		e = &events.Base{Typ: typ}
		e.Init()
	}
	sp.handleEvent(e)
}

// NewImageSprite returns a new Sprite that draws the given image
// in the given location, which is stored in the Min of the EventBBox.
// Move the EventBBox to move the render location.
// The image is stored as "image" in Properties.
func NewImageSprite(name string, pos image.Point, img image.Image) *Sprite {
	sp := &Sprite{Name: name}
	sp.InitProperties()
	sp.Properties["image"] = img
	sp.EventBBox = img.Bounds().Add(pos)
	sp.Draw = func(pc *paint.Painter) {
		pc.DrawImage(img, nil, sp.EventBBox, image.Point{}, draw.Over)
	}
	return sp
}

////////  Sprites

type SpriteList = keylist.List[string, *Sprite]

// Sprites manages a collection of Sprites, with unique name ids within each
// of three priority lists: Normal, First and Final. The convenience API adds to
// the Normal list, while First and Final are available for more advanced cases
// where rendering order needs to be controlled. First items are rendered first
// (so they can be overwritten) and processed last for event handling,
// and vice-versa for Final.
type Sprites struct {
	tiered.Tiered[SpriteList]

	// set to true if sprites have been modified since last config
	modified bool

	// stage is the main stage that has these sprites, whose window is
	// woken when they are modified (see [renderWindow.goIdle]).
	stage *Stage

	sync.Mutex
}

// SetModified sets the sprite modified flag, which will
// drive a render to reflect the updated sprite.
// This version locks the sprites: see also [Sprites.SetModifiedNoLock].
func (ss *Sprites) SetModified() {
	ss.Lock()
	ss.setModifiedNoLock()
	ss.Unlock()
}

// SetModifiedNoLock sets the sprite modified flag, which will
// drive a render to reflect the updated sprite.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) SetModifiedNoLock() {
	ss.setModifiedNoLock()
}

// IsModified returns whether the sprites have been modified, under lock.
func (ss *Sprites) IsModified() bool {
	ss.Lock()
	defer ss.Unlock()
	return ss.modified
}

// hasActive returns whether any sprite is active, under lock.
func (ss *Sprites) hasActive() bool {
	ss.Lock()
	defer ss.Unlock()
	active := false
	ss.Do(func(sl *SpriteList) {
		for _, sp := range sl.Values {
			if sp.Active {
				active = true
				return
			}
		}
	})
	return active
}

// Add adds sprite to the Normal list of sprites, updating if already there.
// This version locks the sprites: see also [Sprites.AddNoLock].
func (ss *Sprites) Add(sp *Sprite) {
	ss.Lock()
	ss.AddNoLock(sp)
	ss.Unlock()
}

// AddNoLock adds sprite to the Normal list of sprites, updating if already there.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) AddNoLock(sp *Sprite) {
	ss.Normal.Set(sp.Name, sp)
	ss.setModifiedNoLock()
}

// Delete deletes given sprite by name, returning true if found and deleted.
// This version locks the sprites: see also [Sprites.DeleteNoLock].
func (ss *Sprites) Delete(name string) bool {
	ss.Lock()
	defer ss.Unlock()
	return ss.DeleteNoLock(name)
}

// DeleteNoLock deletes given sprite by name, returning true if found and deleted.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) DeleteNoLock(name string) bool {
	got := false
	ss.Do(func(sl *SpriteList) {
		d := sl.DeleteByKey(name)
		if d {
			got = true
		}
	})
	if got {
		ss.setModifiedNoLock()
	}
	return got
}

// SpriteByName returns the sprite by name.
// This version locks the sprites: see also [Sprites.SpriteByNameNoLock].
func (ss *Sprites) SpriteByName(name string) (*Sprite, bool) {
	ss.Lock()
	defer ss.Unlock()
	return ss.SpriteByNameNoLock(name)
}

// SpriteByNameNoLock returns the sprite by name.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) SpriteByNameNoLock(name string) (sp *Sprite, ok bool) {
	ss.Do(func(sl *SpriteList) {
		if ok {
			return
		}
		sp, ok = sl.AtTry(name)
		if ok {
			return
		}
	})
	return
}

// reset removes all sprites.
func (ss *Sprites) reset() {
	ss.Lock()
	ss.Do(func(sl *SpriteList) {
		sl.Reset()
	})
	ss.setModifiedNoLock()
	ss.Unlock()
}

// ActivateSprite flags sprite(s) as active, setting Modified if wasn't before.
// This version locks the sprites: see also [Sprites.ActivateSpriteNoLock].
func (ss *Sprites) ActivateSprite(name ...string) {
	ss.Lock()
	ss.ActivateSpriteNoLock(name...)
	ss.Unlock()
}

// ActivateSpriteNoLock flags the sprite(s) as active,
// setting Modified if wasn't before.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) ActivateSpriteNoLock(name ...string) {
	for _, nm := range name {
		sp, ok := ss.SpriteByNameNoLock(nm)
		if ok && !sp.Active {
			sp.Active = true
			ss.setModifiedNoLock()
		}
	}
}

// InactivateSprite flags the Normal sprite(s) as inactive,
// setting Modified if wasn't before.
// This version locks the sprites: see also [Sprites.InactivateSpriteNoLock].
func (ss *Sprites) InactivateSprite(name ...string) {
	ss.Lock()
	ss.InactivateSpriteNoLock(name...)
	ss.Unlock()
}

// InactivateSpriteNoLock flags the Normal sprite(s) as inactive,
// setting Modified if wasn't before.
// This version assumes Sprites are already locked, which is better for
// doing multiple coordinated updates at the same time.
func (ss *Sprites) InactivateSpriteNoLock(name ...string) {
	for _, nm := range name {
		sp, ok := ss.SpriteByNameNoLock(nm)
		if ok && sp.Active {
			sp.Active = false
			ss.setModifiedNoLock()
		}
	}
}

// TextCursorOwner returns the widget whose cursor of [TextCursor] with
// the given name is in the window of the given widget, or nil.
func TextCursorOwner(w *WidgetBase, name string) tree.Node {
	sc := w.Scene
	if sc == nil || sc.Stage == nil || sc.Stage.Main == nil {
		return nil
	}
	ms := sc.Stage.Main
	ms.Sprites.Lock()
	defer ms.Sprites.Unlock()
	if sp, ok := ms.Sprites.SpriteByNameNoLock(name); ok {
		owner, _ := sp.Properties["owner"].(tree.Node)
		return owner
	}
	return nil
}

// TextCursorPoint returns the position of a text cursor (see [TextCursor])
// for the given exact (fractional) position between two characters. The
// cursor line is centered on its X position, which is the Ceil of the exact
// one: the space between the ink of two characters is about half a pixel to
// the right of the exact position, as their left side bearings are bigger
// than their right ones, so that the cursor is centered in that space,
// where it was about a pixel to the left of it, touching the character
// before it, with Floor (see TestTextFieldCursorPosition). Y is the top of
// the line, which is floored.
func TextCursorPoint(pos math32.Vector2) image.Point {
	return image.Pt(int(math32.Ceil(pos.X)), int(math32.Floor(pos.Y)))
}

// TextCursor implements a blinking text cursor using a [Sprite], which
// is shared by the text widgets of a type in a window, and owned by the
// one that last turned it on.
//   - on determines whether the cursor should be turned on or off,
//   - w is the text widget the cursor belongs to
//   - name is the unique name of the cursor (shared among all of same type)
//   - width, height are size of cursor line to render
//   - color is the color to render.
//   - pos is a function that returns the current top-left position of cursor
func TextCursor(on bool, w *WidgetBase, name string, width, height float32, color image.Image, pos func() image.Point) {
	sc := w.Scene
	if sc == nil || sc.Stage == nil || sc.Stage.Main == nil {
		return
	}
	ms := sc.Stage.Main
	ms.Sprites.Lock()
	defer ms.Sprites.Unlock()

	activate := func(sp *Sprite) {
		sp.EventBBox.Min = pos()
		sp.Active = true
		sp.Properties["turnOn"] = true
		sp.Properties["on"] = true
		sp.Properties["lastSwitch"] = time.Now()
		ms.Sprites.SetModifiedNoLock()
	}

	// The sprite of the cursor is turned on or off if it is owned by the
	// widget; a widget only turns off its own cursor.
	if sp, ok := ms.Sprites.SpriteByNameNoLock(name); ok && sp.Properties["owner"] == w.This {
		if on {
			activate(sp)
		} else {
			sp.Active = false
			ms.Sprites.SetModifiedNoLock()
		}
		return
	}
	if !on {
		return
	}
	var sp *Sprite
	sp = NewSprite(name, func(pc *paint.Painter) {
		if !sp.Active || w == nil || w.This == nil || !w.IsVisible() {
			return
		}
		turnOn := sp.Properties["turnOn"].(bool) // force on
		if !turnOn {
			isOn := sp.Properties["on"].(bool)
			lastSwitch := sp.Properties["lastSwitch"].(time.Time)
			if TheApp.Platform() != system.Offscreen && DynamicsSettings.CursorBlinkTime > 0 && time.Since(lastSwitch) > DynamicsSettings.CursorBlinkTime {
				isOn = !isOn
				sp.Properties["on"] = isOn
				sp.Properties["lastSwitch"] = time.Now()
			}
			if !isOn {
				return
			}
		}
		bbsz := math32.Vec2(math32.Ceil(width), math32.Ceil(height))
		if bbsz.X < 2 { // at least 2
			bbsz.X = 2
		}
		sp.Properties["turnOn"] = false
		pos := math32.FromPoint(sp.EventBBox.Min)
		if !pos.AddScalar(3).ToPointCeil().Sub(sc.SceneGeom.Pos).In(w.Geom.ContentBBox) {
			return
		}
		pc.Fill.Color = nil
		pc.Stroke.Color = color
		pc.Stroke.Width.Dot(bbsz.X)
		pc.Line(pos.X, pos.Y, pos.X, pos.Y+bbsz.Y)
		pc.Draw()
	})
	sp.InitProperties()
	sp.Properties["owner"] = w.This
	activate(sp)
	ms.Sprites.AddNoLock(sp)
}
