// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrapItems(t *testing.T) {
	wrap := func(gap float32) func(s *styles.Style) {
		return func(s *styles.Style) { flex(styles.Row, gap)(s); s.Wrap = true }
	}
	ct := newContainer(wrap(10), box(40, 10), box(40, 30), box(40, 20), box(40, 10), box(90, 10))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	require.True(t, ct.WrapItems(0))
	assert.Equal(t, []int{2, 2, 1}, ct.Wraps)
	assert.Equal(t, points(0, 0, 1, 0, 0, 1, 1, 1, 0, 2), ct.cells())
	assert.False(t, ct.WrapItems(1), "nothing changes the second time")
	assert.Equal(t, math32.Vec2(90, 30+20+10+2*10), ct.SizeCells(1, SizeDownPass))
	h, err := ct.RowHeight(0, 0)
	require.NoError(t, err)
	assert.Equal(t, float32(30), h)
	_, err = ct.RowHeight(3, 0)
	assert.Error(t, err)

	// their sizes are each rounded up to whole dots
	ct = newContainer(wrap(0), box(34, 10), box(34, 10), box(34, 10))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	ct.WrapItems(0)
	assert.Equal(t, []int{3}, ct.Wraps)
	assert.Equal(t, float32(100), ct.SizeCells(1, SizeDownPass).X, "it does not overflow")

	// each line has its own extra width
	ct = newContainer(wrap(0), box(60, 10, grow(1, 0)), box(80, 10), box(10, 10, grow(1, 0)))
	ct.Geom.Size.Alloc.Content.Set(100, 100)
	ct.WrapItems(0)
	assert.Equal(t, []int{1, 2}, ct.Wraps)
	ct.Geom.Size.Internal = ct.SizeCells(0, SizeDownPass)
	ct.allocate(100, 20)
	assert.Equal(t, []float32{100, 80, 20}, []float32{ct.allocs()[0].X, ct.allocs()[1].X, ct.allocs()[2].X})
}
