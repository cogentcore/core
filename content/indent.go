// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"strings"

	"cogentcore.org/core/core"
	"cogentcore.org/core/htmlcore"
	"cogentcore.org/core/styles"
	"golang.org/x/net/html"
)

// paragraphIndent is the indent of a paragraph for
// [SettingsData.IndentParagraphs].
type paragraphIndent int32

const (
	// noIndent is for the first paragraph after a heading or another
	// element, and for texts that are not paragraphs of the page itself.
	noIndent paragraphIndent = iota

	// firstLineIndent is for a paragraph after another one.
	firstLineIndent

	// hangingIndent is for a reference.
	hangingIndent
)

// indentParagraph adds a styler to the given text that indents its lines
// if it is a paragraph, for [SettingsData.IndentParagraphs].
func indentParagraph(tx *core.Text) {
	// the indent is found when it is first styled, as a PDF is
	// laid out with the texts moved out of the frames of their elements
	indent, found := noIndent, false
	tx.Styler(func(s *styles.Style) {
		if !Settings.IndentParagraphs {
			return
		}
		if n := htmlcore.NodeOf(tx); !found && n != nil {
			indent, found = indentOf(n), true
		}
		switch indent {
		case firstLineIndent:
			s.Text.Indent.Em(2)
		case hangingIndent:
			s.Text.Hanging.Em(2)
		}
	})
}

// indentOf returns the indent of the text of the given HTML node.
func indentOf(n *html.Node) paragraphIndent {
	if n.Data != "p" || n.Parent == nil || n.Parent.Data == "li" || n.Parent.Data == "blockquote" {
		return noIndent
	}
	prev := prevElement(n)
	for h := prev; h != nil; h = prevElement(h) {
		if len(h.Data) == 2 && h.Data[0] == 'h' && h.Data != "hr" {
			if headingText(h) == "References" {
				return hangingIndent
			}
			break
		}
	}
	if prev != nil && prev.Data == "p" {
		return firstLineIndent
	}
	return noIndent
}

// headingText returns the text of the given heading element.
func headingText(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return strings.TrimSpace(b.String())
}

// prevElement returns the element before the given one in its parent, or nil.
func prevElement(n *html.Node) *html.Node {
	for n = n.PrevSibling; n != nil; n = n.PrevSibling {
		if n.Type == html.ElementNode {
			return n
		}
	}
	return nil
}
