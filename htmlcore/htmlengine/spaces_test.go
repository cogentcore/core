// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCollapseSpaces tests that the check for texts without runs of white
// space gives the same as replacing the runs.
func TestCollapseSpaces(t *testing.T) {
	for _, s := range []string{"", " ", "a b", "a  b", "a\tb", "\n", "a\r\nb", "a \f b", " a ", "a\u00a0 b"} {
		assert.Equal(t, spaceRun.ReplaceAllString(s, " "), collapseSpaces(s), "%q", s)
	}
}

// TestInlineContent tests which markup has content that makes a line.
func TestInlineContent(t *testing.T) {
	for s, want := range map[string]bool{"": false, " \n": false, "a": true, "&nbsp;": true, "<b></b>": false, "<b> </b>": false, "<b>x</b>": true, "<br>": true, "\u00a0": true} {
		assert.Equal(t, want, hasInlineContent(s), "%q", s)
	}
}
