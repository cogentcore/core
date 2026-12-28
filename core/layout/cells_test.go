// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package layout

import (
	"testing"

	"cogentcore.org/core/styles"
	"github.com/stretchr/testify/assert"
)

func TestCellSizes(t *testing.T) {
	ct := newContainer(grid(2, 0), box(10, 5), box(20, 8), box(30, 6))
	w, err := ct.ColWidth(0, 0)
	assert.NoError(t, err)
	assert.Equal(t, float32(30), w)
	h, err := ct.RowHeight(0, 0)
	assert.NoError(t, err)
	assert.Equal(t, float32(8), h)
	_, err = ct.ColWidth(0, 2)
	assert.Error(t, err)
	_, err = ct.RowHeight(2, 0)
	assert.Error(t, err)
}

// TestCellSizesWrap has a row that wraps after two items.
func TestCellSizesWrap(t *testing.T) {
	ct := newContainer(func(s *styles.Style) {
		flex(styles.Row, 0)(s)
		s.Wrap = true
	}, box(40, 5), box(40, 8), box(30, 6))
	ct.Geom.Size.Alloc.Content.X = 90
	assert.True(t, ct.WrapItems(0))
	assert.True(t, ct.ShapeCheck())
	w, err := ct.ColWidth(1, 0)
	assert.NoError(t, err)
	assert.Equal(t, float32(30), w)
	_, err = ct.ColWidth(1, 1)
	assert.Error(t, err, "the second line has one item")
	_, err = ct.ColWidth(2, 0)
	assert.Error(t, err)
	_, err = ct.RowHeight(2, 0)
	assert.Error(t, err)
}
