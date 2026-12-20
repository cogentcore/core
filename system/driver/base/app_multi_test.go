// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package base

import (
	"testing"

	"cogentcore.org/core/system"
	"github.com/stretchr/testify/assert"
)

// TestAppMultiScreen tests that the screens of an app can be read when
// there are none, as when they are gone while remote desktop sessions are
// switched on Windows (#1467), which panicked.
func TestAppMultiScreen(t *testing.T) {
	a := NewAppMulti[system.Window]()
	assert.Nil(t, a.Screen(0))
	assert.Nil(t, a.Screen(1))
	assert.Equal(t, 0, a.NScreens())
	sc0, sc1 := &system.Screen{Name: "a"}, &system.Screen{Name: "b"}
	a.SetScreens([]*system.Screen{sc0, sc1})
	assert.Same(t, sc1, a.Screen(1))
	assert.Same(t, sc0, a.Screen(5), "the first one for a screen that is not there")
	assert.Same(t, sc1, a.ScreenByName("b"))
}
