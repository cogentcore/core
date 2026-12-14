// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestDeferAgain tests that a function deferred by a deferred function, as
// to try again after the next render, runs then, instead of being dropped.
func TestDeferAgain(t *testing.T) {
	b := NewBody()
	tx := NewText(b).SetText("Hi")
	first, again := 0, 0
	RenderImage(b, Locked(b, func() {
		tx.Defer(func() {
			first++
			tx.Defer(func() { again++ })
		})
	}))
	assert.Equal(t, 1, first)
	assert.Equal(t, 1, again, "deferred again")
}
