// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

import (
	"image"
	"os/user"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/gpu"
	"cogentcore.org/core/system"
	"github.com/stretchr/testify/assert"
)

// displayAvailable returns whether there is a display, which there always
// is on Windows (except in a service: set CORE_NO_GUI_TESTS there).
func displayAvailable() bool { return true }

func TestPlatformWindows(t *testing.T) {
	assert.Equal(t, system.Windows, TheApp.Platform())
	usr, err := user.Current()
	if assert.NoError(t, err) {
		assert.Equal(t, filepath.Join(usr.HomeDir, "AppData", "Roaming"), TheApp.DataDir())
	}
}

// TestTitleBarDark tests setting the dark mode of the title bar of a
// window (with DwmSetWindowAttribute), which must not fail on Windows 10
// or 11.
func TestTitleBarDark(t *testing.T) {
	requireGUI(t)
	gpu.SkipIfNoGPU(t)
	sw, err := TheApp.NewWindow(&system.NewWindowOptions{Title: "title bar", Size: image.Pt(200, 100)})
	if err != nil {
		t.Fatal(err)
	}
	w := sw.(*Window)
	defer w.Close()
	assert.NotPanics(t, func() {
		w.SetTitleBarIsDark(true)
		w.SetTitleBarIsDark(false)
	})
}

// TestBorderlessShadow tests that a borderless window has the shadow of the
// system, other than while it is maximized.
func TestBorderlessShadow(t *testing.T) {
	requireGUI(t)
	gpu.SkipIfNoGPU(t)
	opts := &system.NewWindowOptions{Title: "shadow", Size: image.Pt(300, 200)}
	opts.Flags.SetFlag(true, system.Borderless)
	sw, err := TheApp.NewWindow(opts)
	if err != nil {
		t.Fatal(err)
	}
	w := sw.(*Window)
	defer w.Close()
	shadow := func(want bool) {
		t.Helper()
		assert.Eventually(t, func() bool { return w.shadow.Load() == want }, 5*time.Second, 10*time.Millisecond)
	}
	shadow(true)
	w.SetMaximized(true)
	shadow(false)
	w.SetMaximized(false)
	shadow(true)
}
