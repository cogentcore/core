// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"bytes"
	"strings"

	"cogentcore.org/core/text/textindex"
	"golang.org/x/net/html"
)

// htmlSections returns the sections of the page with the given HTML, for
// [textindex.Index.AddDoc]: one for the text before the first heading, if there is any,
// and one for each heading. The captions of images are part of the text, and
// displayed math, scripts, and styles are not.
func htmlSections(b []byte) []textindex.Section {
	var secs []textindex.Section
	cur := textindex.Section{}
	var text, heading strings.Builder
	inHeading := false
	end := func() {
		cur.Text = strings.Join(strings.Fields(text.String()), " ")
		cur.Heading = strings.Join(strings.Fields(heading.String()), " ")
		if cur.Heading != "" || cur.Text != "" {
			secs = append(secs, cur)
		}
		text.Reset()
		heading.Reset()
		cur = textindex.Section{}
	}

	z := html.NewTokenizer(bytes.NewReader(b))
	skip := "" // the element being skipped
	depth := 0 // of elements with the same name in it
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			end()
			return secs
		case html.TextToken:
			if skip != "" {
				continue
			}
			if inHeading {
				heading.Write(z.Text())
			} else {
				text.Write(z.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			if skip != "" {
				if tok.Data == skip && tt == html.StartTagToken {
					depth++
				}
				continue
			}
			attr := func(key string) string {
				for _, a := range tok.Attr {
					if a.Key == key {
						return a.Val
					}
				}
				return ""
			}
			switch {
			case tt == html.StartTagToken && (tok.Data == "script" || tok.Data == "style" || attr("class") == "math display"):
				skip, depth = tok.Data, 1
			case isHeading(tok.Data):
				end()
				inHeading = true
				cur.ID = attr("id")
			case tok.Data == "img":
				text.WriteString(" " + attr("alt") + " ")
			case !inlineElements[tok.Data]:
				text.WriteByte(' ')
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			switch {
			case skip != "":
				if tag == skip {
					depth--
					if depth == 0 {
						skip = ""
					}
				}
			case isHeading(tag):
				inHeading = false
			case !inlineElements[tag]:
				text.WriteByte(' ')
			}
		}
	}
}

// isHeading returns whether the given HTML element is a heading.
func isHeading(tag string) bool {
	return len(tag) == 2 && tag[0] == 'h' && tag[1] >= '1' && tag[1] <= '6'
}

// inlineElements are the HTML elements that do not separate words.
var inlineElements = map[string]bool{"a": true, "abbr": true, "b": true, "cite": true, "code": true, "del": true, "em": true,
	"i": true, "ins": true, "kbd": true, "mark": true, "q": true, "s": true, "small": true, "span": true, "strong": true,
	"sub": true, "sup": true, "u": true, "var": true}
