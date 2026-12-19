// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDequeMagnify tests that magnify events that have not been handled
// are merged into one with the product of their scale factors, even with
// the mouse drags of a pinch between them (#1411).
func TestDequeMagnify(t *testing.T) {
	var es Source
	es.Magnify(1.1, image.Pt(10, 10))
	es.Magnify(1.2, image.Pt(10, 10))
	es.MouseMove(image.Pt(12, 12))
	es.Magnify(0.5, image.Pt(10, 10))
	require.Equal(t, 2, es.Deque.Len())
	ev, ok := es.Deque.PollEvent()
	require.True(t, ok)
	assert.Equal(t, MouseMove, ev.Type())
	ev, ok = es.Deque.PollEvent()
	require.True(t, ok)
	assert.InDelta(t, 1.1*1.2*0.5, ev.(*TouchMagnify).ScaleFactor, 1e-6)

	// once handled, a new one is not merged with it
	es.Magnify(1.5, image.Pt(10, 10))
	ev, _ = es.Deque.PollEvent()
	assert.InDelta(t, 1.5, ev.(*TouchMagnify).ScaleFactor, 1e-6)
}
