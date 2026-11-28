// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package web

import (
	"strconv"
	"syscall/js"
)

// pageTitle returns the title of the page for the given badge (see
// [App.SetBadge]) and window title: the badge in parentheses before the
// title, as "(3) Inbox", as web mail apps show the number of unread
// messages, or just the title without a badge.
func pageTitle(badge, title string) string {
	if badge == "" {
		return title
	}
	return "(" + badge + ") " + title
}

// SetBadge shows the given badge in parentheses before the title of the
// page (see [pageTitle]), as web mail apps do, and, for a number, as the
// badge of the app's icon when it is installed, where the browser supports
// that (navigator.setAppBadge).
func (a *App) SetBadge(label string) {
	a.badge = label
	title := ""
	if w := a.Window(0); w != nil {
		title = w.Title()
	}
	js.Global().Get("document").Set("title", pageTitle(label, title))
	nav := js.Global().Get("navigator")
	if label == "" {
		if nav.Get("clearAppBadge").Truthy() {
			ignorePromise(nav.Call("clearAppBadge"))
		}
		return
	}
	if n, err := strconv.Atoi(label); err == nil && nav.Get("setAppBadge").Truthy() {
		ignorePromise(nav.Call("setAppBadge", n))
	}
}

// ignoreRejection is the catch handler of [ignorePromise].
var ignoreRejection = js.FuncOf(func(this js.Value, args []js.Value) any { return nil })

// ignorePromise ignores the rejection of the given promise, as of
// navigator.setAppBadge when the app is not installed.
func ignorePromise(p js.Value) {
	if p.Truthy() && p.Get("catch").Truthy() {
		p.Call("catch", ignoreRejection)
	}
}
