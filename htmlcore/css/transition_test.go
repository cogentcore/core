// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"golang.org/x/net/html"
)

func TestTransitionsOf(t *testing.T) {
	const ms = time.Millisecond
	type trans struct {
		prop            string
		delay, duration time.Duration
	}
	n := &html.Node{}
	for _, tt := range []struct {
		name    string
		decls   map[string]string
		changed []string
		want    []trans
	}{
		{"shorthand", map[string]string{"transition": "opacity .3s ease-in 100ms, margin 1s"},
			[]string{"opacity", "margin-top", "color"}, []trans{{"opacity", 100 * ms, 300 * ms}, {"margin-top", 0, 1000 * ms}}},
		{"all", map[string]string{"transition": "200ms cubic-bezier(0,0,1,1)"},
			[]string{"color", "display", "--x", "transition"}, []trans{{"color", 0, 200 * ms}}},
		{"vendor prefix", map[string]string{"-webkit-transition": "color 1s"}, []string{"color"}, []trans{{"color", 0, 1000 * ms}}},
		{"longhands, with repeated times", map[string]string{"transition-property": "color, width, height",
			"transition-duration": "1s, 2s", "transition-delay": "5ms"}, []string{"height", "width"},
			[]trans{{"height", 5 * ms, 1000 * ms}, {"width", 5 * ms, 2000 * ms}}},
		{"longhand after the shorthand", map[string]string{"transition": "color 1s 2s", "transition-duration": "3s"},
			[]string{"color"}, []trans{{"color", 2000 * ms, 3000 * ms}}},
		{"delay after the shorthand", map[string]string{"transition": "color 1s, width 2s", "transition-delay": "5ms"},
			[]string{"width"}, []trans{{"width", 5 * ms, 2000 * ms}}},
		{"only a duration", map[string]string{"transition-duration": "3s"}, []string{"color"}, []trans{{"color", 0, 3000 * ms}}},
		{"no duration", map[string]string{"transition": "color"}, []string{"color"}, nil},
		{"not valid", map[string]string{"transition": "color xs"}, []string{"color"}, nil},
		{"none", nil, []string{"color"}, nil},
	} {
		var got []trans
		for _, tr := range TransitionsOf(n, tt.decls, tt.changed) {
			assert.Same(t, n, tr.Node)
			got = append(got, trans{tr.Property, tr.Delay, tr.Duration})
		}
		assert.Equal(t, tt.want, got, tt.name)
	}
}
