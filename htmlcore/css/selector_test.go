// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"golang.org/x/net/html"
)

const selectorHTML = `<div id="main" class="a b"><p class="x">1</p><p class="y x x" title="t">2</p>
<ul><li>3</li><li class="x"><a href="u">4</a></li></ul></div><dialog ` + ModalAttr + `>5</dialog><p>6</p>`

func parseHTML(t *testing.T, s string) *html.Node {
	n, err := html.Parse(strings.NewReader(s))
	assert.NoError(t, err)
	return n
}

// nodesText returns the text in each of the given nodes.
func nodesText(ns []*html.Node) string {
	var ts []string
	for _, n := range ns {
		s := ""
		for c := range n.Descendants() {
			if c.Type == html.TextNode {
				s += strings.TrimSpace(c.Data)
			}
		}
		ts = append(ts, s)
	}
	return strings.Join(ts, " ")
}

func TestSelectNodes(t *testing.T) {
	root := parseHTML(t, selectorHTML)
	for sel, want := range map[string]string{
		"p": "1 2 6", "li": "3 4", ".x": "1 2 4", "p.x": "1 2", "#main > p": "1 2", "#main .x a": "4",
		"p:is(.y, .z)": "2", ":where(ul) li": "3 4", "p:not(:is(.x, .y))": "6",
		"[title=t]": "2", "p + p": "2", ":modal": "5", "p:hover": "", "a:focus-within": "",
		"p::before": "", "p:foo(": "",
	} {
		assert.Equal(t, want, nodesText(SelectNodes(root, sel)), sel)
	}
	assert.Nil(t, CompileSelector("p:foo("))
	assert.Same(t, CompileSelector("p.x"), CompileSelector("p.x"), "cached")
}

// TestSelectorIndex tests that each element that a selector selects has
// the key of the selector, so that it is found in the index with it.
func TestSelectorIndex(t *testing.T) {
	root := parseHTML(t, selectorHTML)
	ix := NewSelectorIndex(root)
	assert.Equal(t, "1 2 4", nodesText(ix.ByClass["x"]))
	assert.Equal(t, "1234", nodesText(ix.ByID["main"]))
	assert.Equal(t, "1 2 6", nodesText(ix.ByTag["p"]))
	for _, sel := range []string{"p", ".x", "#main", "ul > li.x", "div#main.a", "*", "[title]"} {
		cs := CompileSelector(sel)
		ns := SelectNodes(root, sel)
		assert.NotEmpty(t, ns, sel)
		for _, n := range ns {
			assert.True(t, cs.KeyIn(n), sel)
		}
	}
	assert.False(t, CompileSelector(".x").KeyIn(ix.ByID["main"][0]))
}

func TestSelectorKey(t *testing.T) {
	for sel, want := range map[string]string{
		"p": "tp", "DIV": "tdiv", ".a.b": ".a", "p.a#id": "#id", "#x .a": ".a", ".a>p": "tp",
		"p:not(.a)": "tp", ":not(.a)": "", "[title='.a']": "", "*": "", `.a\:b`: "",
	} {
		kind, key := SelectorKey(sel)
		got := key
		if kind != 0 {
			got = string(rune(kind)) + key
		}
		assert.Equal(t, want, got, sel)
	}
}

func TestSpecificity(t *testing.T) {
	for sel, want := range map[string]int{
		"*": 0, "p": 1, "ul li": 2, ".a": 100, "p.a": 101, "#a": 10000, "#a .b p": 10101,
		"[title=x]": 100, "a:hover": 101, "p::before": 2, "ul > li + li": 3,
	} {
		assert.Equal(t, want, Specificity(sel), sel)
	}
}

func TestSplitSelectors(t *testing.T) {
	assert.Equal(t, []string{"a", ":is(b, c)", `[d="e,f"]`, `[g='h\',i']`}, SplitSelectors(`a, :is(b, c), [d="e,f"],[g='h\',i']`))
	assert.Equal(t, []string{""}, SplitSelectors(""))
}

func TestPseudoSelector(t *testing.T) {
	for sel, want := range map[string][]any{
		"p::before": {"p", "before", true}, "p:AFTER": {"p", "after", true}, "::before": {"*", "before", true},
		"p > ::after": {"p >*", "after", true}, "p": {"", "", false},
	} {
		base, kind, ok := PseudoSelector(sel)
		assert.Equal(t, want, []any{base, kind, ok}, sel)
	}
}

func TestScopedSelector(t *testing.T) {
	type scoped struct {
		sel  string
		host string
		kind ScopeKind
		ok   bool
	}
	for sel, want := range map[string]scoped{
		".a p":                         {".a p", "", ScopeAll, true},
		":host":                        {"*", "", ScopeHost, true},
		":host(.open)":                 {".open", "", ScopeHost, true},
		":host(.open):hover":           {".open:hover", "", ScopeHost, true},
		":host(.open) .a":              {".open .a", ".open", ScopeAll, true},
		":host(:not([a],:focus)) slot": {":not([a],:focus) slot", ":not([a],:focus)", ScopeAll, true},
		":host > p":                    {"* > p", "", ScopeAll, true},
		"::slotted(p)":                 {"slot > p", "", ScopeSlotted, true},
		"slot.x::slotted(p)":           {"slot.x > p", "", ScopeSlotted, true},
		"p::before":                    {"p::before", "", ScopeAll, true},
		":host-context(.dark) .a":      {"", "", 0, false},
		"a::part(b)":                   {"", "", 0, false},
		"p :host":                      {"", "", 0, false},
		"p::marker":                    {"", "", 0, false},
	} {
		s, host, kind, ok := ScopedSelector(sel)
		assert.Equal(t, want, scoped{s, host, kind, ok}, sel)
	}
}
