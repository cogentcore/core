// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"strconv"
	"testing"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeSplits(n, w, h int) (*Body, *Splits) {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.X.Em(float32(w))
		s.Min.Y.Em(float32(h))
	})
	sp := NewSplits(b)
	for i := range n {
		f := NewFrame(sp)
		f.Styler(func(s *styles.Style) {
			s.Background = colors.Scheme.Select.Container
		})
		NewText(f).SetText(strconv.Itoa(i))
	}
	return b, sp
}

func TestSplitsRow2(t *testing.T) {
	b, _ := makeSplits(2, 40, 20)
	AssertRender(t, b, "splits/row-2")
}

func TestSplitsColumn2(t *testing.T) {
	b, _ := makeSplits(2, 20, 40)
	AssertRender(t, b, "splits/column-2")
}

func TestSplitsRow4(t *testing.T) {
	b, _ := makeSplits(4, 40, 20)
	AssertRender(t, b, "splits/row-4")
}

func TestSplitsColumn4(t *testing.T) {
	b, _ := makeSplits(4, 20, 40)
	AssertRender(t, b, "splits/column-4")
}

func TestSplitsRow2Set(t *testing.T) {
	b, sp := makeSplits(2, 40, 20)
	sp.SetSplits(0.2, 0.8)
	AssertRender(t, b, "splits/row-2-set")
}

func TestSplitsRow2Column(t *testing.T) {
	b, sp := makeSplits(2, 40, 20)
	sp.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
	})
	AssertRender(t, b, "splits/row-2-column")
}

func TestSplitsColumn2Row(t *testing.T) {
	b, sp := makeSplits(2, 20, 40)
	sp.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
	})
	AssertRender(t, b, "splits/column-2-row")
}

// For https://github.com/cogentcore/core/issues/850
func TestMixedVerticalSplits(t *testing.T) {
	b := NewBody()
	txt := "This is a long sentence that I wrote for the purpose of testing vertical splits behavior"
	NewText(b).SetText(txt)
	sp := NewSplits(b)
	sp.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
	})
	NewText(sp).SetText(txt)
	NewText(sp).SetText(txt)
	NewText(b).SetText(txt)
	AssertRender(t, b, "splits/mixed-vertical")
}

func TestSplitsTilesRowSpanFirst(t *testing.T) {
	b, sp := makeSplits(4, 40, 20)
	sp.SetTiles(TileSpan, TileFirstLong)
	AssertRender(t, b, "splits/tiles-row-span-first")
}

func TestSplitsTilesRowSpanSecond(t *testing.T) {
	b, sp := makeSplits(4, 40, 20)
	sp.SetTiles(TileSpan, TileSecondLong)
	AssertRender(t, b, "splits/tiles-row-span-second")
}

func TestSplitsTilesColumnSpanFirst(t *testing.T) {
	b, sp := makeSplits(4, 20, 40)
	sp.SetTiles(TileSpan, TileFirstLong)
	AssertRender(t, b, "splits/tiles-column-span-first")
}

func TestSplitsTilesColumnSpanSecond(t *testing.T) {
	b, sp := makeSplits(4, 20, 40)
	sp.SetTiles(TileSpan, TileSecondLong)
	AssertRender(t, b, "splits/tiles-column-span-second")
}

func TestSplitsTilesRowSplitSpanSplit(t *testing.T) {
	b, sp := makeSplits(5, 40, 20)
	sp.SetTiles(TileSplit, TileSpan, TileSplit)
	AssertRender(t, b, "splits/tiles-row-split-span-split")
}

func TestSplitsTilesRowSpanFirstSet(t *testing.T) {
	b, sp := makeSplits(4, 40, 20)
	sp.SetTiles(TileSpan, TileFirstLong)
	sp.SetSplits(0.2, 0.8, 0.4, 0.6)
	AssertRender(t, b, "splits/tiles-row-span-first-set")
}

func TestSplitsTilesRowSpanSecondSet(t *testing.T) {
	b, sp := makeSplits(4, 40, 20)
	sp.SetTiles(TileSpan, TileSecondLong)
	sp.SetSplits(0.2, 0.8, 0.2, 0.3)
	AssertRender(t, b, "splits/tiles-row-span-second-set")
}

func TestSplitsTilesRowSplitSpanSplitSet(t *testing.T) {
	b, sp := makeSplits(5, 40, 20)
	sp.SetTiles(TileSplit, TileSpan, TileSplit)
	sp.SetSplits(0.2, 0.8, 0.6, 0.6, 0.4)
	AssertRender(t, b, "splits/tiles-row-split-span-split-set")
}

func TestSplitsTilesRowSpanPlus(t *testing.T) {
	b, sp := makeSplits(5, 40, 20)
	sp.SetTiles(TileSpan, TilePlus)
	AssertRender(t, b, "splits/tiles-row-span-plus")
}

// TestSplitsPlanHandles tests that splits made by a plan, with children
// made by a plan, have the handles between them after one update, as before
// the first layout, which needs them.
func TestSplitsPlanHandles(t *testing.T) {
	b := NewBody()
	fr := NewFrame(b)
	tree.AddChildAt(fr, "splits", func(w *Splits) {
		tree.AddChildAt(w, "a", func(w *Text) { w.SetText("A") })
		tree.AddChildAt(w, "b", func(w *Text) { w.SetText("B") })
		tree.AddChildAt(w, "c", func(w *Text) { w.SetText("C") })
	})
	b.UpdateTree()
	sl := fr.Child(0).(*Splits)
	assert.Equal(t, 3, sl.NumChildren())
	assert.Equal(t, 2, sl.Parts.NumChildren(), "the handles")
	AssertRender(t, b, "splits/plan-handles")
}

// sendSplitsKey sends the platform's command chord for the given digit
// to the splits.
func sendSplitsKey(sp *Splits, digit int) {
	mod := key.Control
	if TheApp.Platform() == system.MacOS {
		mod = key.Meta
	}
	code := key.Code1 + key.Codes(digit-1)
	if digit == 0 {
		code = key.Code0
	}
	SendKey(sp, rune('0'+digit), code, mod)
}

// assertSplits asserts the splits of the children.
func assertSplits(t *testing.T, sp *Splits, want ...float32) {
	t.Helper()
	got := sp.Splits()
	require.Len(t, got, len(want))
	for i := range want {
		assert.InDelta(t, want[i], got[i], 0.001, "split %d: %v", i, got)
	}
}

// TestSplitsCollapseKeys tests collapsing and restoring tiles with the
// number keys, and saving and restoring splits.
func TestSplitsCollapseKeys(t *testing.T) {
	b, sp := makeSplits(3, 40, 20)
	AssertRender(t, b, "splits/collapse-keys", Locked(b, func() {
		assertSplits(t, sp, 1.0/3, 1.0/3, 1.0/3)
		sendSplitsKey(sp, 2)
		assertSplits(t, sp, 0.5, 0, 0.5)
		assert.Equal(t, map[splitSlot]float32{{-1, 1}: 1.0 / 3}, sp.collapsed)

		sendSplitsKey(sp, 2) // restores it, to the size that it had
		assertSplits(t, sp, 1.0/3, 1.0/3, 1.0/3)
		assert.Empty(t, sp.collapsed)
		sendSplitsKey(sp, 1)
		sendSplitsKey(sp, 3)
		assertSplits(t, sp, 0, 1, 0)
		sendSplitsKey(sp, 1) // (the other stays collapsed)
		assertSplits(t, sp, 1.0/3, 2.0/3, 0)
		sendSplitsKey(sp, 0)
		assertSplits(t, sp, 1.0/3, 1.0/3, 1.0/3)
		sendSplitsKey(sp, 9) // no tile
		assertSplits(t, sp, 1.0/3, 1.0/3, 1.0/3)
	}))
}

// TestSplitsToggleHandle tests collapsing and expanding the regions on
// either side of handles, as by double clicking on them.
func TestSplitsToggleHandle(t *testing.T) {
	b, sp := makeSplits(3, 40, 20)
	sp.SetSplits(0.2, 0.5, 0.3)
	sp.ToggleHandle(0) // the smaller, first one
	assertSplits(t, sp, 0, 0.7, 0.3)
	sp.ToggleHandle(1) // the last one
	assertSplits(t, sp, 0, 1, 0)
	sp.ToggleHandle(0) // expands the first one again
	assertSplits(t, sp, 0.2, 0.8, 0)
	sp.ToggleHandle(1)
	assertSplits(t, sp, 0.2, 0.5, 0.3)
	sp.ToggleHandle(9) // no handle

	// sub-splits of a tile
	sp.SetTiles(TileSpan, TileSplit)
	sp.updateSplits()
	sp.SubSplits[1][0], sp.SubSplits[1][1] = 0.4, 0.6
	sp.ToggleHandle(1) // the handle within the tile
	assert.Equal(t, []float32{0, 1}, sp.SubSplits[1])
	sp.ToggleHandle(1)
	assert.InDeltaSlice(t, []float32{0.4, 0.6}, sp.SubSplits[1], 1e-6)

	// with a double click on the handle
	sp.SetTiles(TileSpan, TileSpan, TileSpan).SetSplits(0.2, 0.5, 0.3)
	AssertRender(t, b, "splits/double-click", func() {
		b.AsyncLock()
		bb := sp.Parts.Child(1).(*Handle).Geom.TotalBBox
		b.AsyncUnlock()
		src := b.Scene.RenderWindow().SystemWindow.Events()
		pt := bb.Min.Add(bb.Size().Div(2))
		for range 2 {
			src.MouseButton(events.MouseDown, events.Left, pt, 0)
			src.MouseButton(events.MouseUp, events.Left, pt, 0)
		}
		time.Sleep(200 * time.Millisecond)
		b.AsyncLock()
		defer b.AsyncUnlock()
		assertSplits(t, sp, 0.2, 0.8, 0)
	})
}

// TestSplitsHandlePos tests moving the handles of tiles and of sub-splits.
func TestSplitsHandlePos(t *testing.T) {
	b, sp := makeSplits(3, 40, 20)
	sp.updateSplits() // (as it is before the first render)
	sp.setHandlePos(0, 0.5)
	assertSplits(t, sp, 0.5, 0.25, 0.25)
	sp.setHandlePos(1, 0.75)
	assertSplits(t, sp, 0.5, 0.25, 0.25)
	sp.setHandlePos(1, 1)
	assertSplits(t, sp, 0.5, 0.5, 0)
	sp.setHandlePos(1, 0.8)
	assertSplits(t, sp, 0.5, 0.3, 0.2)
	sp.setHandlePos(0, -1)
	assertSplits(t, sp, 0, 0.6, 0.4)

	// a change of a handle sets the position from where it is
	AssertRender(t, b, "splits/handle-pos", Locked(b, func() {
		h := sp.Parts.Child(0).(*Handle)
		h.SendChange()
		assert.InDelta(t, 0, sp.Splits()[0], 0.05)
	}))
}

// TestSplitsTilesOps tests setting the splits, handles, and split indexes
// of each kind of tile, and collapsing the tiles of more children than
// tiles with the number keys.
func TestSplitsTilesOps(t *testing.T) {
	_, sp := makeSplits(12, 40, 20)
	sp.SetTiles(TileSplit, TileFirstLong, TileSecondLong, TilePlus)
	sp.updateSplits()
	sum := func(s []float32) float32 {
		var t float32
		for _, v := range s {
			t += v
		}
		return t
	}
	for _, ss := range sp.SubSplits {
		assert.InDelta(t, 1, sum(ss[:2]), 0.001)
	}

	// handles: 3 between the tiles, then 1, 2, 2, and 3 within them
	for i := range 3 + 1 + 2 + 2 + 3 {
		sp.setHandlePos(i, 0.3)
	}
	assert.InDelta(t, 0.3, sp.TileSplits[0], 0.001)
	assert.InDelta(t, 1, sum(sp.TileSplits), 0.001)
	assert.InDelta(t, 0.3, sp.SubSplits[0][0], 0.001)
	assert.InDelta(t, 0.3, sp.SubSplits[1][2], 0.001)
	assert.InDelta(t, 0.3, sp.SubSplits[3][4], 0.001)

	// split indexes: 4 tiles, then 2, 3, 3, and 4 within them
	for i := range 4 + 2 + 3 + 3 + 4 {
		sp.setSplitIndex(i, 0.2)
	}
	assert.InDelta(t, 1, sum(sp.TileSplits), 0.001)
	for i, ss := range sp.SubSplits {
		assert.InDelta(t, 1, sum(ss[:2]), 0.001, i)
	}

	sp.SetSplits(0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 0.1, 0.2, 0.3)
	assert.Len(t, sp.Splits(), 12)
	sendSplitsKey(sp, 4) // the last of the 4 tiles
	assert.Equal(t, float32(0), sp.TileSplits[3])
	sendSplitsKey(sp, 4)
	assert.Greater(t, sp.TileSplits[3], float32(0), "restored")
	sendSplitsKey(sp, 5) // more than the tiles, which used to panic
	assert.Len(t, sp.TileSplits, 4)
}
