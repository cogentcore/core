// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// fillTest fills the paragraph at line ln of src, in a file of the given
// name, to the given width, and checks the result.
func fillTest(t *testing.T, name, src string, ln, width int, want string, wantOK bool) {
	t.Helper()
	lns, _ := NewLinesFromBytes(name, 80, []byte(src))
	_, ok := lns.FillParagraph(ln, width)
	assert.Equal(t, wantOK, ok)
	assert.Equal(t, want, lns.String())
}

func TestFillGoComment(t *testing.T) {
	src := `package main

// Fill rewraps the paragraph containing the given line so that its lines are at most the given width.
// It is like fill-paragraph
// in Emacs.
//
//go:generate core generate
func main() {
	// an indented comment that is long enough to need wrapping onto the next lines
	x := 1 // a trailing comment that is not filled
}
`
	want := `package main

// Fill rewraps the paragraph containing the
// given line so that its lines are at most the
// given width. It is like fill-paragraph in
// Emacs.
//
//go:generate core generate
func main() {
	// an indented comment that is long enough to need wrapping onto the next lines
	x := 1 // a trailing comment that is not filled
}
`
	for _, ln := range []int{2, 3, 4} {
		fillTest(t, "test.go", src, ln, 48, want, true)
	}
	// Tabs count as 4 columns here.
	want = strings.Replace(src, "	// an indented comment that is long enough to need wrapping onto the next lines",
		"	// an indented comment that is long\n	// enough to need wrapping onto the\n	// next lines", 1)
	fillTest(t, "test.go", src, 8, 40, want, true)

	// Not in a paragraph: blank comment, directive, code, trailing comment.
	for _, ln := range []int{0, 1, 5, 6, 7, 9} {
		fillTest(t, "test.go", src, ln, 48, src, false)
	}
}

func TestFillGoDocStructure(t *testing.T) {
	src := `// A list:
//   - first item that is long enough to wrap onto another line
//     and a continuation
//   - second item
//
// Code blocks are not filled:
//
//	x := Fill(a,
//		b)
//
// # Heading
// text after the heading
`
	want := `// A list:
//   - first item that is long enough to
//     wrap onto another line and a
//     continuation
//   - second item
//
// Code blocks are not filled:
//
//	x := Fill(a,
//		b)
//
// # Heading
// text after the heading
`
	fillTest(t, "test.go", src, 1, 40, want, true)
	fillTest(t, "test.go", src, 2, 40, want, true)

	// A single-line list item wraps to the item text.
	want2 := strings.Replace(src, "//   - second item", "//   - second\n//     item", 1)
	fillTest(t, "test.go", src, 3, 14, want2, true)

	for _, ln := range []int{7, 8, 10} {
		fillTest(t, "test.go", src, ln, 40, src, false)
	}
	// The heading is not joined with the text after it.
	fillTest(t, "test.go", src, 11, 80, src, true)
}

func TestFillLongWord(t *testing.T) {
	src := "// see https://example.com/a/very/long/url/that/does/not/fit for more\n"
	want := "// see\n// https://example.com/a/very/long/url/that/does/not/fit\n// for more\n"
	fillTest(t, "test.go", src, 0, 30, want, true)
}

func TestFillBlockComment(t *testing.T) {
	src := `/*
 * A block comment with stars that is long enough to wrap.
 * More text.
 */
package main
`
	want := `/*
 * A block comment with stars that is
 * long enough to wrap. More text.
 */
package main
`
	fillTest(t, "test.go", src, 1, 40, want, true)
}

func TestFillMarkdown(t *testing.T) {
	src := `# A heading that is not filled even though it is long

This is a paragraph of text
that was broken
into short lines.

- a list item with enough text to wrap onto the next line
- another

` + "```" + `
code is not
filled
` + "```" + `
`
	want := `# A heading that is not filled even though it is long

This is a paragraph of text that was
broken into short lines.

- a list item with enough text to wrap
  onto the next line
- another

` + "```" + `
code is not
filled
` + "```" + `
`
	lns, _ := NewLinesFromBytes("test.md", 80, []byte(src))
	reg, ok := lns.FillParagraph(3, 40)
	assert.True(t, ok)
	assert.Equal(t, 2, reg.Start.Line)
	assert.Equal(t, 3, reg.End.Line)
	assert.Equal(t, len("broken into short lines."), reg.End.Char)
	_, ok = lns.FillParagraph(5, 40)
	assert.True(t, ok)
	assert.Equal(t, want, lns.String())
	for _, ln := range []int{0, 1, 4, 8, 9, 10, 11, 12} {
		_, ok = lns.FillParagraph(ln, 40)
		assert.False(t, ok, "line %d", ln)
	}
	assert.Equal(t, want, lns.String())

	// Filling is one undo step.
	lns.Undo()
	assert.Equal(t, strings.Replace(want, "- a list item with enough text to wrap\n  onto the next line",
		"- a list item with enough text to wrap onto the next line", 1), lns.String())
	lns.Undo()
	assert.Equal(t, src, lns.String())
}

func TestFillUnchanged(t *testing.T) {
	src := "// already\n// filled\n"
	lns, _ := NewLinesFromBytes("test.go", 80, []byte(src))
	lns.SetChanged(false)
	reg, ok := lns.FillParagraph(1, 9)
	assert.True(t, ok)
	assert.Equal(t, 0, reg.Start.Line)
	assert.Equal(t, 1, reg.End.Line)
	assert.False(t, lns.IsChanged())
	assert.Equal(t, src, lns.String())
}
