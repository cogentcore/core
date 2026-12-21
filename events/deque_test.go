// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"image"
	"testing"

	"cogentcore.org/core/math32"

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

// TestDequeCompress tests that pending events of the same kind are merged
// across other events that are not unique, accumulating their state, but
// not across unique events, and that custom events are never merged.
func TestDequeCompress(t *testing.T) {
	var es Source
	es.Scroll(image.Pt(5, 5), math32.Vec2(0, 10), 0)
	es.MouseMove(image.Pt(6, 6))
	es.Scroll(image.Pt(5, 5), math32.Vec2(0, 5), 0)
	require.Equal(t, 2, es.Deque.Len())
	ev, _ := es.Deque.PollEvent()
	assert.Equal(t, MouseMove, ev.Type())
	ev, _ = es.Deque.PollEvent()
	assert.Equal(t, math32.Vec2(0, 15), ev.(*MouseScroll).Delta)

	// a mouse button event is a barrier for the moves around it
	es.MouseMove(image.Pt(1, 1))
	es.MouseButton(MouseDown, Left, image.Pt(1, 1), 0)
	es.MouseMove(image.Pt(2, 2))
	es.MouseMove(image.Pt(3, 3))
	require.Equal(t, 3, es.Deque.Len())
	var types []Types
	for range 3 {
		ev, _ = es.Deque.PollEvent()
		types = append(types, ev.Type())
	}
	assert.Equal(t, []Types{MouseMove, MouseDown, MouseDrag}, types)

	es.Custom(1)
	es.Custom(2)
	assert.Equal(t, 2, es.Deque.Len())
}

// TestDequeWindowOrder tests that window events are returned in the order
// in which they were sent, before the other events: a window that loses
// the focus and gets it again ends up with it.
func TestDequeWindowOrder(t *testing.T) {
	var es Source
	es.MouseMove(image.Pt(1, 1))
	es.Window(WinFocusLost)
	es.Window(WinFocus)
	es.WindowResize()
	es.Window(WinMove)
	var got []string
	for {
		ev, ok := es.Deque.PollEvent()
		if !ok {
			break
		}
		if we, ok := ev.(*WindowEvent); ok && ev.Type() == Window {
			got = append(got, we.Action.String())
		} else {
			got = append(got, ev.Type().String())
		}
	}
	assert.Equal(t, []string{"FocusLost", "Focus", "WindowResize", "Move", "MouseMove"}, got)
}
