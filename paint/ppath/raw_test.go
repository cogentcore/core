// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ppath

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRaw(t *testing.T) {
	p := Path{}
	p.RawClose() // (nothing to close)
	assert.Empty(t, p)

	p.MoveTo(1, 2)
	p.RawLineTo(1, 2) // no length
	p.RawLineTo(3, 2)
	p.RawLineTo(5, 2) // the same direction
	p.RawLineTo(1, 2) // to the start
	p.RawClose()
	p.RawClose()
	p.RawQuadTo(1, 2, 1, 2) // starts at the start of the closed subpath
	p.RawCubeTo(1, 2, 1, 2, 1, 2)
	p.MoveTo(7, 8)
	p.RawClose()
	assert.Equal(t, Path{
		MoveTo, 1, 2, MoveTo,
		LineTo, 1, 2, LineTo,
		LineTo, 3, 2, LineTo,
		LineTo, 5, 2, LineTo,
		LineTo, 1, 2, LineTo,
		Close, 1, 2, Close,
		MoveTo, 1, 2, MoveTo,
		QuadTo, 1, 2, 1, 2, QuadTo,
		CubeTo, 1, 2, 1, 2, 1, 2, CubeTo,
		MoveTo, 7, 8, MoveTo,
		Close, 7, 8, Close,
	}, p)
	n := 0
	for s := p.Scanner(); s.Scan(); {
		n++
	}
	assert.Equal(t, p.Len(), n)

	p = Path{}
	p.RawLineTo(0, 0)
	assert.Equal(t, Path{MoveTo, 0, 0, MoveTo, LineTo, 0, 0, LineTo}, p)
}
