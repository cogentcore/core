// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (darwin && !ios) || windows || (linux && !android) || freebsd || netbsd || openbsd

package systray

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/system"
	fsystray "fyne.io/systray"
)

var (
	// mu protects the state of the tray below.
	mu sync.Mutex

	// current is the tray that is shown.
	current *Tray

	// started is whether the tray has been started.
	started bool

	// ready is whether the tray is ready for its icon and menu.
	ready bool

	// menuDone is closed when the items of the menu are replaced, which
	// stops the goroutines that wait for them to be chosen.
	menuDone chan struct{}
)

// Run shows the icon in the system tray, once the app is running.
// Only one [Tray] is shown: running another one replaces it.
func (t *Tray) Run() {
	mu.Lock()
	current = t
	st := started
	started = true
	mu.Unlock()
	if st {
		t.Update()
		return
	}
	// The tray starts on the main thread, once the main loop runs, after
	// the windowing system is initialized: on macOS, the status item
	// needs the app, and on Windows, its window gets its messages from the
	// message loop of the main thread, which is that of glfw.
	go system.TheApp.RunOnMain(func() {
		start, end := fsystray.RunWithExternalLoop(onReady, nil)
		start()
		system.TheApp.AddQuitCleanFunc(end)
	})
}

// onReady is called by systray once it is ready, in its own goroutine.
func onReady() {
	mu.Lock()
	ready = true
	t := current
	mu.Unlock()
	if t != nil {
		t.Update()
	}
}

// Update updates the icon, tooltip, and menu in the tray, as after any of
// them have been changed.
func (t *Tray) Update() {
	mu.Lock()
	defer mu.Unlock()
	if !ready || current != t {
		return
	}
	t.setIcon()
	fsystray.SetTooltip(t.Tooltip)
	if t.OnClick != nil {
		fun := t.OnClick
		fsystray.SetOnTapped(func() { go fun() })
		fsystray.SetOnSecondaryTapped(nil)
	} else {
		fsystray.SetOnTapped(nil)
	}
	if menuDone != nil {
		close(menuDone)
	}
	menuDone = make(chan struct{})
	fsystray.ResetMenu()
	addItems(menuItems(t.Menu), nil, menuDone)
}

// addItems adds the given items to the menu of the tray, or to the
// submenu of the given parent if it is not nil.
func addItems(its []*item, parent *fsystray.MenuItem, done chan struct{}) {
	for _, it := range its {
		if it.separator {
			if parent == nil {
				fsystray.AddSeparator()
			} else {
				parent.AddSeparator()
			}
			continue
		}
		var mi *fsystray.MenuItem
		switch {
		case parent == nil && it.checkable:
			mi = fsystray.AddMenuItemCheckbox(it.text, it.tooltip, it.checked)
		case parent == nil:
			mi = fsystray.AddMenuItem(it.text, it.tooltip)
		case it.checkable:
			mi = parent.AddSubMenuItemCheckbox(it.text, it.tooltip, it.checked)
		default:
			mi = parent.AddSubMenuItem(it.text, it.tooltip)
		}
		if it.disabled {
			mi.Disable()
		}
		if len(it.items) > 0 {
			addItems(it.items, mi, done)
			continue
		}
		go func() {
			for {
				select {
				case <-done:
					return
				case <-mi.ClickedCh:
					// a checkable button toggles its checked state
					it.button.Send(events.Click)
					if it.checkable {
						if it.button.StateIs(checked) {
							mi.Check()
						} else {
							mi.Uncheck()
						}
					}
				}
			}
		}()
	}
}

// iconSize is the size of the image of the icon, in pixels.
const iconSize = 64

// setIcon sets the icon of the tray from [Tray.Icon].
func (t *Tray) setIcon() {
	if t.Icon == "" {
		return
	}
	sv := svg.NewSVG(math32.Vec2(iconSize, iconSize))
	fill := color.RGBA{66, 133, 244, 255} // Google Blue, as for the app icon
	if t.Template {
		fill = color.RGBA{0, 0, 0, 255}
		if whiteIcon(runtime.GOOS, os.Getenv("XDG_CURRENT_DESKTOP"), system.TheApp.IsDark()) {
			fill = color.RGBA{255, 255, 255, 255}
		}
	}
	sv.DefaultFill = colors.Uniform(fill)
	if errors.Log(sv.ReadXML(strings.NewReader(string(t.Icon)))) != nil {
		return
	}
	var b bytes.Buffer
	if errors.Log(png.Encode(&b, sv.RenderImage())) != nil {
		return
	}
	data := b.Bytes()
	if runtime.GOOS == "windows" {
		data = icoFromPNG(data, iconSize)
	}
	if t.Template {
		fsystray.SetTemplateIcon(data, data)
	} else {
		fsystray.SetIcon(data)
	}
}

// whiteIcon returns whether an icon with one color is drawn in white
// instead of black, on the given operating system and desktop (the value of
// XDG_CURRENT_DESKTOP), with a dark or light system theme. The top bar of
// GNOME is dark with a light theme too, and macOS colors the icon itself.
func whiteIcon(goos, desktop string, dark bool) bool {
	switch goos {
	case "darwin":
		return false
	case "linux", "freebsd", "netbsd", "openbsd":
		if slices.Contains(strings.Split(desktop, ":"), "GNOME") {
			return true
		}
	}
	return dark
}

// icoFromPNG returns an ICO file with the given PNG image of the given
// size, which Windows reads (since Vista).
func icoFromPNG(data []byte, size int) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	binary.Write(&b, le, [3]uint16{0, 1, 1}) // reserved, type icon, 1 image
	sz := uint8(size)
	if size >= 256 {
		sz = 0
	}
	b.Write([]byte{sz, sz, 0, 0})                          // width, height, colors, reserved
	binary.Write(&b, le, [2]uint16{1, 32})                 // planes, bits per pixel
	binary.Write(&b, le, [2]uint32{uint32(len(data)), 22}) // size, offset
	b.Write(data)
	return b.Bytes()
}
