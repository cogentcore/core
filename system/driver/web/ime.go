// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package web

import (
	"fmt"
	"syscall/js"

	"cogentcore.org/core/events/key"
	"cogentcore.org/core/system"
)

// Input methods (IME) compose text in the hidden app-text-field input,
// which has the focus while a text widget is focused (see
// [App.ShowVirtualKeyboard]). Its composition events are sent as
// Composition events, and the committed text as KeyChord events, and it
// is moved to the caret of the text widget, so that the browser shows
// the candidate window of the input method there.

// passwordManagerIgnore are the attributes of the app-text-field input (as
// in the HTML of the app) by which password managers (Bitwarden,
// 1Password, LastPass, Dashlane) and the browser do not offer to fill it,
// as its value is not used: they showed their popups for it in the corner
// of the page (#1422).
var passwordManagerIgnore = [][2]string{
	{"autocomplete", "off"},
	{"data-bwignore", "true"},
	{"data-1p-ignore", "true"},
	{"data-lpignore", "true"},
	{"data-form-type", "other"},
}

// textField returns the hidden app-text-field input, which is in the HTML
// of the app, making it if there is none, as in a page of the tests.
func textField() js.Value {
	document := js.Global().Get("document")
	tf := document.Call("getElementById", "app-text-field")
	if !tf.IsNull() {
		return tf
	}
	tf = document.Call("createElement", "input")
	tf.Set("id", "app-text-field")
	tf.Set("type", "text")
	for _, at := range passwordManagerIgnore {
		tf.Call("setAttribute", at[0], at[1])
	}
	style := tf.Get("style") // (as in app.css)
	style.Set("position", "absolute")
	style.Set("opacity", "0")
	style.Set("top", "-10px")
	style.Set("left", "-10px")
	style.Set("width", "0")
	style.Set("height", "0")
	document.Get("body").Call("appendChild", tf)
	return tf
}

// addCompositionListeners adds the listeners for input method compositions.
func (a *App) addCompositionListeners() {
	g := js.Global()
	AddEventListener(g, "compositionstart", appInput(a.onCompositionUpdate))
	AddEventListener(g, "compositionupdate", appInput(a.onCompositionUpdate))
	AddEventListener(g, "compositionend", appInput(a.onCompositionEnd))
}

func (a *App) onCompositionUpdate(this js.Value, args []js.Value) any {
	data := args[0].Get("data")
	txt := ""
	if data.Truthy() {
		txt = data.String()
	}
	n := len([]rune(txt))
	if txt == "" {
		a.composing = false
	} else {
		a.composing = true
	}
	a.Event.Composition(txt, n, n)
	return nil
}

func (a *App) onCompositionEnd(this js.Value, args []js.Value) any {
	if a.composing {
		a.composing = false
		a.Event.Composition("", 0, 0)
	}
	if data := args[0].Get("data"); data.Truthy() {
		for _, r := range data.String() {
			a.Event.KeyChord(r, key.CodeUnknown, 0)
		}
	}
	textField().Set("value", "")
	return nil
}

// isComposing returns whether the given keyboard or input
// event is part of an input method composition.
func isComposing(e js.Value) bool {
	if e.Get("isComposing").Truthy() {
		return true
	}
	if kc := e.Get("keyCode"); kc.Truthy() && kc.Int() == 229 { // Safari, older browsers
		return true
	}
	switch e.Get("inputType").String() {
	case "insertCompositionText", "insertFromComposition", "deleteCompositionText", "deleteByComposition":
		return true
	}
	return false
}

func (w *Window) SetTextInput(ti *system.TextInput) {
	tf := textField()
	st := tf.Get("style")
	if ti == nil {
		st.Set("left", "-10px")
		st.Set("top", "-10px")
		st.Set("height", "0")
		return
	}
	// window coordinates are canvas pixels
	dpr := w.App.Scrn.DevicePixelRatio
	r := ti.Caret
	st.Set("left", fmt.Sprintf("%gpx", float32(r.Min.X)/dpr))
	st.Set("top", fmt.Sprintf("%gpx", float32(r.Min.Y)/dpr))
	st.Set("width", "1px")
	st.Set("height", fmt.Sprintf("%gpx", float32(r.Dy())/dpr))
}
