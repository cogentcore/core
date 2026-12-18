// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package web

import (
	"image"
	"slices"
	"strings"
	"syscall/js"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
	"cogentcore.org/core/system/composer"
)

// AddEventListeners adds the event listeners of the app. Until the app has
// rendered, the page shows the HTML loader with the static preview of the
// page (see [composer.LoaderRemoved]), which the browser handles as a normal
// page: the input events are not handled or prevented, and the listeners
// that can prevent scrolling are only added once the loader is removed, so
// that the preview scrolls without waiting for the app, which is often busy
// starting.
func (a *App) AddEventListeners() {
	g := js.Global()
	AddEventListener(g, "mousedown", appInput(a.OnMouseDown))
	AddEventListener(g, "mouseup", appInput(a.OnMouseUp))
	AddEventListener(g, "touchend", appInput(a.OnTouchEnd))
	AddEventListener(g, "mousemove", appInput(a.OnMouseMove))
	AddEventListener(g, "contextmenu", appInput(a.OnContextMenu))
	AddEventListener(g, "keydown", appInput(a.OnKeyDown))
	AddEventListener(g, "keyup", appInput(a.OnKeyUp))
	AddEventListener(g, "beforeinput", appInput(a.OnBeforeInput))
	a.addCompositionListeners()
	AddEventListener(g.Get("visualViewport"), "resize", a.OnResize)
	AddEventListener(g, "blur", a.OnBlur)
	AddEventListener(g.Get("document"), "fullscreenchange", a.OnFullscreenChange)
	// See https://stackoverflow.com/a/57795495
	if g.Get("matchMedia").Truthy() {
		AddEventListener(g.Call("matchMedia", "(prefers-color-scheme: dark)"), "change", a.OnThemeChange)
	}
	composer.OnLoaderRemoved(func() {
		// see https://chromestatus.com/feature/5093566007214080
		AddEventListener(g, "touchstart", a.OnTouchStart, map[string]any{"passive": false})
		// see https://chromestatus.com/feature/5093566007214080
		AddEventListener(g, "touchmove", a.OnTouchMove, map[string]any{"passive": false})
		// see https://chromestatus.com/feature/6662647093133312
		AddEventListener(g, "wheel", a.OnWheel, map[string]any{"passive": false})
	})
}

// appInput returns an event listener that calls the given listener
// only once the HTML loader has been removed (see [App.AddEventListeners]).
func appInput(fn func(this js.Value, args []js.Value) any) func(this js.Value, args []js.Value) any {
	return func(this js.Value, args []js.Value) any {
		if !composer.LoaderRemoved() {
			return nil
		}
		return fn(this, args)
	}
}

func AddEventListener(v js.Value, nm string, fn func(this js.Value, args []js.Value) any, opts ...map[string]any) {
	if len(opts) > 0 {
		v.Call("addEventListener", nm, js.FuncOf(fn), opts[0])
	} else {
		v.Call("addEventListener", nm, js.FuncOf(fn))
	}
}

// EventPos returns the appropriate position for the given event,
// multiplying the x and y components by the device pixel ratio
// so that they line up correctly with the canvas.
func (a *App) EventPos(e js.Value) image.Point {
	return a.EventPosFor(e.Get("clientX"), e.Get("clientY"))
}

// EventPosFor transforms the given position by
// multiplying the x and y components by the device pixel ratio
// so that they line up correctly with the canvas.
func (a *App) EventPosFor(x, y js.Value) image.Point {
	xi, yi := x.Int(), y.Int()
	xi = int(float32(xi) * a.Scrn.DevicePixelRatio)
	yi = int(float32(yi) * a.Scrn.DevicePixelRatio)
	return image.Pt(xi, yi)
}

func (a *App) OnMouseDown(this js.Value, args []js.Value) any {
	e := args[0]
	but := e.Get("button").Int()
	var ebut events.Buttons
	switch but {
	case 0:
		ebut = events.Left
	case 1:
		ebut = events.Middle
	case 2:
		ebut = events.Right
	}
	where := a.EventPos(e)
	a.Event.MouseButton(events.MouseDown, ebut, where, a.KeyMods)
	e.Call("preventDefault")
	return nil
}

func (a *App) OnTouchStart(this js.Value, args []js.Value) any {
	e := args[0]
	touches := e.Get("changedTouches")
	for i := 0; i < touches.Length(); i++ {
		touch := touches.Index(i)
		where := a.EventPos(touch)
		a.Event.MouseButton(events.MouseDown, events.Left, where, 0)
	}
	e.Call("preventDefault")
	return nil
}

func (a *App) OnMouseUp(this js.Value, args []js.Value) any {
	e := args[0]
	but := e.Get("button").Int()
	var ebut events.Buttons
	switch but {
	case 0:
		ebut = events.Left
	case 1:
		ebut = events.Middle
	case 2:
		ebut = events.Right
	}
	where := a.EventPos(e)
	a.Event.MouseButton(events.MouseUp, ebut, where, a.KeyMods)
	e.Call("preventDefault")
	return nil
}

func (a *App) OnTouchEnd(this js.Value, args []js.Value) any {
	e := args[0]
	touches := e.Get("changedTouches")
	for i := 0; i < touches.Length(); i++ {
		touch := touches.Index(i)
		where := a.EventPos(touch)
		a.Event.MouseButton(events.MouseUp, events.Left, where, 0)
	}
	e.Call("preventDefault")
	return nil
}

func (a *App) OnMouseMove(this js.Value, args []js.Value) any {
	e := args[0]
	where := a.EventPos(e)
	a.Event.MouseMove(where)
	e.Call("preventDefault")
	return nil
}

func (a *App) OnTouchMove(this js.Value, args []js.Value) any {
	e := args[0]
	touches := e.Get("changedTouches")
	for i := 0; i < touches.Length(); i++ {
		touch := touches.Index(i)
		where := a.EventPos(touch)
		a.Event.MouseMove(where)
	}
	e.Call("preventDefault")
	return nil
}

func (a *App) OnWheel(this js.Value, args []js.Value) any {
	e := args[0]
	delta := a.EventPosFor(e.Get("deltaX"), e.Get("deltaY"))
	a.Event.Scroll(a.EventPos(e), math32.FromPoint(delta), wheelMods(e))
	e.Call("preventDefault")
	return nil
}

// wheelMods returns the modifier keys held during the given wheel event.
// They are read from the event itself, as no key event is sent for a
// modifier pressed or released while the page does not have focus.
func wheelMods(e js.Value) key.Modifiers {
	var m key.Modifiers
	m.SetFlag(e.Get("shiftKey").Bool(), key.Shift)
	m.SetFlag(e.Get("ctrlKey").Bool(), key.Control)
	m.SetFlag(e.Get("altKey").Bool(), key.Alt)
	m.SetFlag(e.Get("metaKey").Bool(), key.Meta)
	return m
}

func (a *App) OnContextMenu(this js.Value, args []js.Value) any {
	// no-op (we handle elsewhere), but needed to prevent browser
	// from making its own context menus on right clicks
	e := args[0]
	e.Call("preventDefault")
	return nil
}

// ShouldProcessKey returns whether the given key string should be processed by Cogent Core.
func (a *App) ShouldProcessKey(k string) bool {
	if k == "Unidentified" {
		return false
	}
	k = a.KeyMods.ModifiersString() + k
	if a.SystemPlatform() == system.MacOS {
		k = strings.ReplaceAll(k, "Meta", "Command")
	}
	if slices.Contains(system.ReservedWebShortcuts, k) {
		return false
	}
	if a.SystemPlatform() != system.MacOS {
		// system.ReservedWebShortcuts uses "Command", so also try that
		k = strings.ReplaceAll(k, "Control", "Command")
		if slices.Contains(system.ReservedWebShortcuts, k) {
			return false
		}
	}
	return true
}

// RuneAndCodeFromKey returns the rune and key code corresponding to the given key string.
// down is whether this is from a keyDown event (as opposed to a keyUp one)
func (a *App) RuneAndCodeFromKey(k string, down bool) (rune, key.Codes) {
	switch k {
	case "Shift":
		a.KeyMods.SetFlag(down, key.Shift)
		return 0, key.CodeLeftShift
	case "Control":
		a.KeyMods.SetFlag(down, key.Control)
		return 0, key.CodeLeftControl
	case "Alt":
		a.KeyMods.SetFlag(down, key.Alt)
		return 0, key.CodeLeftAlt
	case "Meta":
		a.KeyMods.SetFlag(down, key.Meta)
		return 0, key.CodeLeftMeta
	case "Enter":
		return 0, key.CodeReturnEnter
	case "ArrowDown":
		return 0, key.CodeDownArrow
	case "ArrowLeft":
		return 0, key.CodeLeftArrow
	case "ArrowRight":
		return 0, key.CodeRightArrow
	case "ArrowUp":
		return 0, key.CodeUpArrow
	case "Spacebar":
		return ' ', 0
	default:
		r := []rune(k)
		// if there is more than one rune, we assume it is a key code
		if len(r) > 1 {
			kc := key.Codes(0)
			err := kc.SetString(k)
			if errors.Log(err) == nil {
				return 0, kc
			}
		}
		return r[0], 0
	}
}

func (a *App) OnKeyDown(this js.Value, args []js.Value) any {
	e := args[0]
	if isComposing(e) { // for the input method
		return nil
	}
	k := e.Get("key").String()
	if !a.ShouldProcessKey(k) {
		return nil
	}
	r, c := a.RuneAndCodeFromKey(k, true)
	a.Event.Key(events.KeyDown, r, c, a.KeyMods)
	e.Call("preventDefault")
	return nil
}

func (a *App) OnKeyUp(this js.Value, args []js.Value) any {
	e := args[0]
	k := e.Get("key").String()
	if !a.ShouldProcessKey(k) {
		return nil
	}
	r, c := a.RuneAndCodeFromKey(k, false)
	a.Event.Key(events.KeyUp, r, c, a.KeyMods)
	e.Call("preventDefault")
	return nil
}

func (a *App) OnBeforeInput(this js.Value, args []js.Value) any {
	e := args[0]
	if isComposing(e) { // committed at compositionend
		return nil
	}
	data := e.Get("data").String()
	if data == "" {
		return nil
	}
	for _, r := range data {
		a.Event.KeyChord(r, 0, a.KeyMods)
	}
	e.Call("preventDefault")
	return nil
}

func (a *App) OnResize(this js.Value, args []js.Value) any {
	a.Resize()
	return nil
}

func (a *App) OnBlur(this js.Value, args []js.Value) any {
	a.KeyMods = 0
	return nil
}

// OnFullscreenChange is called when the page enters or exits fullscreen,
// including by the browser, as with the Escape key, so that the fullscreen
// state of the window stays current (#1536).
func (a *App) OnFullscreenChange(this js.Value, args []js.Value) any {
	if a.Win == nil {
		return nil
	}
	fs := js.Global().Get("document").Get("fullscreenElement").Truthy()
	a.Win.Flgs.SetFlag(fs, system.Fullscreen)
	return nil
}

// OnThemeChange is called when the system color theme changes. It sends an
// [events.ScreenUpdate] event, which updates the color scheme when the Auto
// theme is used.
func (a *App) OnThemeChange(this js.Value, args []js.Value) any {
	a.Event.Window(events.ScreenUpdate)
	return nil
}
