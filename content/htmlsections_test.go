// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"testing"

	"cogentcore.org/core/text/textindex"
	"github.com/stretchr/testify/assert"
)

func TestHTMLSections(t *testing.T) {
	secs := htmlSections([]byte(`<p>The <b>le</b>ad &amp; more.</p>
<h2 id="first-one">First <code>one</code></h2><p>Text</p><ul><li>a</li><li>b</li></ul>
<style>p { }</style><span class="math inline">\(x\)</span><p><span class="math display">\[ y <span>z</span> \]</span></p>
<img src="x.png" alt="A caption"><h3 id="empty">Empty</h3><h2 id="last">Last</h2>end`))
	assert.Equal(t, []textindex.Section{
		{Text: "The lead & more."},
		{Heading: "First one", ID: "first-one", Text: `Text a b \(x\) A caption`},
		{Heading: "Empty", ID: "empty"},
		{Heading: "Last", ID: "last", Text: "end"},
	}, secs)
}
