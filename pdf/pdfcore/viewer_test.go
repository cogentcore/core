// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdfcore

import (
	"bytes"
	"fmt"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/pdf"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// twoPages returns a PDF document with two pages: a red square,
// and a blue one.
func twoPages() []byte {
	var b bytes.Buffer
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.7\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 /MediaBox [0 0 200 100] >>")
	obj("<< /Type /Page /Parent 2 0 R /Contents 5 0 R >>")
	obj("<< /Type /Page /Parent 2 0 R /Contents 6 0 R >>")
	for _, c := range []string{"1 0 0 rg 20 20 60 60 re f", "0 0 1 rg 120 20 60 60 re f"} {
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(c), c))
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, x)
	return b.Bytes()
}

func TestViewer(t *testing.T) {
	doc, err := pdf.NewDocument(twoPages())
	require.NoError(t, err)
	b := core.NewBody()
	vw := NewViewer(b).SetDocument(doc)
	b.AddTopBar(func(bar *core.Frame) {
		core.NewToolbar(bar).Maker(vw.MakeToolbar)
	})
	core.AssertRender(t, b, "viewer", func() {
		assert.Equal(t, 2, vw.NumPages())
		vw.PreviousPage()
		assert.Equal(t, 0, vw.Page)
		vw.NextPage()
		vw.NextPage()
		assert.Equal(t, 1, vw.Page)
	})
}
