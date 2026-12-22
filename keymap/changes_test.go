// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package keymap

import (
	"testing"

	"cogentcore.org/core/events/key"
	"github.com/stretchr/testify/assert"
)

func TestKeyChanges(t *testing.T) {
	type km map[key.Chord]int
	defaults := km{"Control+A": 1, "Control+B": 2, "Control+C": 3}
	keys := km{"Control+A": 1, "Control+B": 5, "Control+D": 4}
	changed, removed := KeyChanges(keys, defaults)
	assert.Equal(t, km{"Control+B": 5, "Control+D": 4}, changed)
	assert.Equal(t, []key.Chord{"Control+C"}, removed)
	assert.Equal(t, keys, ApplyKeyChanges(defaults, changed, removed))

	// new and changed defaults apply to the shortcuts that were not changed
	defaults2 := km{"Control+A": 6, "Control+B": 2, "Control+C": 3, "Control+E": 7}
	assert.Equal(t, km{"Control+A": 6, "Control+B": 5, "Control+D": 4, "Control+E": 7}, ApplyKeyChanges(defaults2, changed, removed))

	changed, removed = KeyChanges(defaults, defaults)
	assert.Nil(t, changed)
	assert.Nil(t, removed)
}
