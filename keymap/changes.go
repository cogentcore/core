// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package keymap

import (
	"maps"
	"slices"

	"cogentcore.org/core/events/key"
)

// KeyChanges returns the changes of the given keyboard shortcuts of an app
// from its defaults: the chords whose functions differ from their defaults,
// or that have none, and the chords of the defaults that are not in keys.
// Apps save these instead of all of their keyboard shortcuts, so that
// changes in their defaults apply to the shortcuts that were not changed
// (see [ApplyKeyChanges]).
func KeyChanges[M ~map[key.Chord]F, F comparable](keys, defaults M) (changed M, removed []key.Chord) {
	for c, f := range keys {
		if df, ok := defaults[c]; !ok || df != f {
			if changed == nil {
				changed = M{}
			}
			changed[c] = f
		}
	}
	for c := range defaults {
		if _, ok := keys[c]; !ok {
			removed = append(removed, c)
		}
	}
	slices.Sort(removed)
	return changed, removed
}

// ApplyKeyChanges returns the keyboard shortcuts of the given defaults with
// the given changes from them (see [KeyChanges]).
func ApplyKeyChanges[M ~map[key.Chord]F, F comparable](defaults, changed M, removed []key.Chord) M {
	keys := maps.Clone(defaults)
	if keys == nil {
		keys = M{}
	}
	for _, c := range removed {
		delete(keys, c)
	}
	maps.Copy(keys, changed)
	return keys
}
