// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMediaRangeMatches tests the range syntax of media features, in a
// viewport of 800x600.
func TestMediaRangeMatches(t *testing.T) {
	for f, want := range map[string]bool{
		"width >= 50rem": true, "width > 50rem": false, "width<801px": true, "width <= 799px": false,
		"height = 600px": true, "400px < width <= 800px": true, "400px < width < 800px": false,
		"aspect-ratio > 1": true, "width >= calc(40rem + 10px)": true,
		"width": false, "foo > 1px": false, "1px < 2px": false, "1px < width < 900px < 1000px": false,
	} {
		assert.Equal(t, want, MediaRangeMatches(f, 800, 600), f)
	}
}

func TestCalcPx(t *testing.T) {
	for v, want := range map[string]float32{
		"10px": 10, "2em": 32, "2REM": 32, "5": 5, "-5px": -5,
		"calc(1rem + 4px * 2)": 24, "calc((1rem + 4px) * 2)": 40, "calc(10px - 4px / 2)": 8,
	} {
		px, ok := CalcPx(v)
		assert.True(t, ok, v)
		assert.Equal(t, want, px, v)
	}
	for _, v := range []string{"", "auto", "10vw", "calc(1px", "calc(1px + )", "calc(1px * x)", "calc(1px / 0)", "1px 2px"} {
		_, ok := CalcPx(v)
		assert.False(t, ok, v)
	}
}
