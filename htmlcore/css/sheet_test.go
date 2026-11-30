// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestLayerRules tests that the rules in @layer, @container, @scope, and
// @starting-style blocks apply, including those nested in each other (as
// in the style sheet of github.com, whose @container rules in its @layer
// made the parser fail on the whole style sheet).
func TestLayerRules(t *testing.T) {
	ss := Parse("@layer base, brand;" +
		"@layer brand{.a{color:red}@container (width>=1280px){.b{color:blue}}.c{color:green}}" +
		"@scope (.x){.d{color:red}}@starting-style{.e{opacity:0}}.f{color:red}")
	var sels []string
	for _, r := range ss.Rules {
		sels = append(sels, r.Name+r.Prelude)
		for _, k := range r.Rules {
			sels = append(sels, "  "+k.Name+k.Prelude)
			for _, k2 := range k.Rules {
				sels = append(sels, "    "+k2.Prelude)
			}
		}
	}
	assert.Equal(t, []string{"@layerbase, brand", "@supportsbrand", "  .a", "  @supports--container: (width>=1280px)", "    .b", "  .c",
		"@supports(.x)", "  .d", "@supports", "  .e", ".f"}, sels)
}

func TestSupportsMatches(t *testing.T) {
	for cond, want := range map[string]bool{
		"(display: grid)":                               true,
		"not (display:grid)":                            false,
		"(display: grid) and (not (display: flex))":     false,
		"not ((display: grid) or (x: y))":               false,
		"(-moz-appearance: none)":                       false,
		"not (-moz-appearance: none)":                   true,
		"(-webkit-touch-callout: none)":                 false,
		"(position: -moz-sticky) or (position: sticky)": true,
		"selector(:has(a))":                             true,
		"not selector(:has(a))":                         false,
		"base":                                          true,
		"":                                              true,
	} {
		assert.Equal(t, want, SupportsMatches(cond), cond)
	}
}

// hangCSS are style sheets that made the parser loop forever, where a
// rule is expected but a semicolon follows: an @media rule cut short by
// the semicolon of an escaped &lt; in its condition (in the style sheet of
// an email), which made its rules nested in declarations, and others found
// by [FuzzParseCSS].
var hangCSS = []string{
	"@media only screen and (width&lt;=596px) {\n  .a {\n    float: none;\n  }\n  .b {\n    color: red;\n  }\n}\n.c { color: blue; }",
	"){{:};", "@;", "@-;", "\\\";", "url({);", "0}@A;", "@media x{a}@import y;",
}

// parseQuick parses the given style sheet, failing if it takes too long.
func parseQuick(t *testing.T, style string) {
	done := make(chan bool, 1)
	go func() {
		parseCSSText(style)
		done <- true
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("parsing did not end: %q", style)
	}
}

func TestParseNoHang(t *testing.T) {
	for _, style := range hangCSS {
		parseQuick(t, style)
	}
}

// TestNestedRules tests that a rule nested in declarations, which the
// parser does not support, is skipped, keeping the other declarations of
// its rule and the rules after it.
func TestNestedRules(t *testing.T) {
	assert.Equal(t, "a { color: red; margin: 0; }\n.b { color: blue; }",
		RemoveStray("a { color: red; &:hover { color: blue; } margin: 0; }\n.b { color: blue; }"))
	ss := parseCSSText("a { color: red; &:hover, &:focus { text-decoration: underline; } }\n.b { color: blue; }")
	var sels []string
	for _, r := range ss.Rules {
		sels = append(sels, r.Prelude)
	}
	assert.Equal(t, []string{"a", ".b"}, sels)
}

func FuzzParseCSS(f *testing.F) {
	for _, style := range hangCSS {
		f.Add(style)
	}
	f.Add("a{b:'x;y'}/*c;*/@import url(x);@media (x){.c{d:e}}")
	f.Fuzz(parseQuick)
}
