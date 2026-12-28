// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"cogentcore.org/core/system/composer"
	"github.com/stretchr/testify/assert"
)

// countComposer is a [composer.Composer] that counts its compositions.
type countComposer struct{ n int }

func (cc *countComposer) Start()                         {}
func (cc *countComposer) Add(s composer.Source, ctx any) {}
func (cc *countComposer) Compose()                       { cc.n++ }
func (cc *countComposer) Redraw()                        {}

// TestRenderHidden tests that a render that was started before the window
// was hidden does not draw to it, which is an error on Wayland, and that the
// window is drawn again when it is shown.
func TestRenderHidden(t *testing.T) {
	skipOnWeb(t, "the window is the page, which cannot be hidden")
	b := NewBody()
	NewText(b).SetText("hidden")
	RenderImage(b, func() {
		rw := b.Scene.RenderWindow()
		cc := &countComposer{}
		render := func() {
			rw.winRenderCounter.Add(1)
			rw.renderAsync(cc)
		}
		render()
		assert.Equal(t, 1, cc.n)
		b.Scene.Hide()
		render()
		assert.Equal(t, 1, cc.n, "not drawn while hidden")
		assert.True(t, rw.flags.HasFlag(winRenderSkipped), "drawn when shown")
		b.Scene.Show()
		render()
		assert.Equal(t, 2, cc.n)
	})
}
