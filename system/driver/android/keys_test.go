// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package android

import (
	"testing"

	"cogentcore.org/core/events/key"
	"github.com/stretchr/testify/assert"
)

// TestSkipKey tests that the key event of a backspace is not sent while
// the text edit of the keyboard is shown, which sends it, so that a
// backspace deletes one character, not two (#764), and that it is sent
// otherwise, as are other keys.
func TestSkipKey(t *testing.T) {
	defer textEditing.Store(false)
	textEditing.Store(true)
	assert.True(t, skipKey(key.CodeBackspace))
	assert.False(t, skipKey(key.CodeReturnEnter))
	assert.False(t, skipKey(key.CodeLeftArrow))
	textEditing.Store(false)
	assert.False(t, skipKey(key.CodeBackspace))
}
