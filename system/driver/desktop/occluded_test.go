// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !(android || ios || js || windows)

package desktop

import (
	"image"
	"image/color"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"cogentcore.org/core/gpu/gpudraw"
	"cogentcore.org/core/system/composer"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/draw"
)

// rssMB returns the resident memory of the process in MB, from ps.
func rssMB(t *testing.T) int {
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
	require.NoError(t, err)
	kb, err := strconv.Atoi(strings.TrimSpace(string(out)))
	require.NoError(t, err)
	return kb / 1024
}

// TestOccludedNoLeak tests that drawing to an occluded window, which draws
// nothing, does not keep the writes of each frame to the GPU, as images
// uploaded to textures: they were kept by the queue until a submit, which
// never came while it was occluded, so memory grew by the size of the
// images with every frame (gigabytes in seconds, for a window updated
// continuously while covered by another).
func TestOccludedNoLeak(t *testing.T) {
	w := newTestWindow(t) // hidden, so occluded
	cd, ok := w.Composer().(*composer.ComposerDrawer)
	require.True(t, ok)
	dw, ok := cd.Drawer.(*gpudraw.Drawer)
	require.True(t, ok)
	img := image.NewRGBA(image.Rect(0, 0, 2000, 2000)) // 16 MB
	frame := func(i int) {
		img.Set(i%2000, 0, color.RGBA{uint8(i), 0, 0, 255}) // changed
		dw.Start()
		dw.Copy(image.Point{}, img, img.Bounds(), draw.Src, gpudraw.Changed)
		dw.End()
	}
	frame(0)
	if !dw.Occluded() {
		t.Skip("the hidden window is not occluded")
	}
	start := rssMB(t)
	for i := 1; i <= 100; i++ {
		frame(i)
	}
	grown := rssMB(t) - start
	t.Logf("resident memory grew by %d MB in 100 frames of 16 MB", grown)
	require.Less(t, grown, 500, "the writes of the frames are freed")
}
