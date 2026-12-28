// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"bytes"
	"image"
	"os"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSaveSnapshot tests that a snapshot of a scene is saved in each
// format, from the Snapshot menu of the Window menu (#1637).
func TestSaveSnapshot(t *testing.T) {
	b := NewBody()
	NewText(b).SetText("Snapshot")
	NewButton(b).SetText("A button")
	RenderImage(b, Locked(b, func() {
		m := NewScene()
		b.Scene.standardContextMenu(m, image.Point{})
		var win *Button
		for _, c := range m.Children {
			if bt, ok := c.(*Button); ok && bt.Text == "Window" {
				win = bt
			}
		}
		require.NotNil(t, win)
		wm := NewScene()
		win.Menu(wm, image.Point{})
		var snap *Button
		for _, c := range wm.Children {
			if bt, ok := c.(*Button); ok && bt.Text == "Snapshot" {
				snap = bt
			}
		}
		require.NotNil(t, snap, "a Snapshot menu")
		sm := NewScene()
		snap.Menu(sm, image.Point{})
		var items []string
		for _, c := range sm.Children {
			items = append(items, c.(*Button).Text)
		}
		assert.Equal(t, []string{"PNG", "PDF", "SVG"}, items)

		if runtime.GOOS == "js" {
			// The browser of the tests has no files to write, so only the
			// image that is saved is checked.
			img := b.Scene.snapshotImage()
			require.NotNil(t, img, "the image of the scene")
			assert.Equal(t, b.Scene.SceneGeom.Size, img.Bounds().Size())
			return
		}
		magic := map[string]string{"png": "\x89PNG", "pdf": "%PDF", "svg": "<svg"}
		for format, start := range magic {
			fnm, err := b.Scene.SaveSnapshot(format)
			require.NoError(t, err, format)
			data, err := os.ReadFile(fnm)
			require.NoError(t, err, format)
			assert.True(t, bytes.Contains(data[:min(len(data), 200)], []byte(start)), "%s starts with %q", format, start)
			os.Remove(fnm)
		}
		_, err := b.Scene.SaveSnapshot("gif")
		assert.Error(t, err)
	}))
}
