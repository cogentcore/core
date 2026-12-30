// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"encoding/binary"
	"image/color"

	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
)

// conicWedges is the number of wedges of a full turn of the colors of a
// conic gradient, in addition to those that start at its stops, and
// conicAlphaWedges that of its alphas, which are the same within each wedge.
const (
	conicWedges      = 180
	conicAlphaWedges = 720
)

// conicShading returns the shading of the given conic gradient, as of its
// last Update call, for all of the page, as PDF has no conic gradients: a mesh
// of triangles around its center, thin enough that the differences in color
// between the center and the edges of each do not show. If alphas is set, it
// is a gray shading of the alphas of the colors instead of the colors.
func (w *pdfPage) conicShading(g *gradient.Conic, alphas bool) pdfRef {
	ct := g.TransformedCenter()
	// the distance from the center that is outside of the page in any direction
	page := w.topBox()
	far := float32(0)
	for _, p := range []math32.Vector2{page.Min, page.Max, math32.Vec2(page.Min.X, page.Max.Y), math32.Vec2(page.Max.X, page.Min.Y)} {
		far = max(far, p.DistanceTo(ct))
	}
	// the smallest scale of the transform of the gradient, sampled around it
	scale := float32(math32.MaxFloat32)
	for i := range 36 {
		scale = min(scale, g.TransformedPoint(float32(i)/36, 1).DistanceTo(ct))
	}
	if scale <= 0 || math32.IsNaN(scale) {
		scale = 1
	}
	// a bit more, for the straight outer edges of the triangles
	dist := 1.05 * (far + 1) / scale

	// the starts of the wedges: evenly around, and at the stops
	starts := []float32{}
	stops := g.Stops
	n := conicWedges
	if alphas {
		n = conicAlphaWedges
	}
	for i := range n {
		pos := float32(i) / float32(n)
		for len(stops) > 0 && stops[0].Pos <= pos {
			if sp := stops[0].Pos; sp > 0 && sp < pos && sp > starts[len(starts)-1] {
				starts = append(starts, sp)
			}
			stops = stops[1:]
		}
		starts = append(starts, pos)
	}
	for _, st := range stops {
		if st.Pos < 1 && st.Pos > starts[len(starts)-1] {
			starts = append(starts, st.Pos)
		}
	}
	starts = append(starts, 1)

	// the coordinates are 32 bits within a box of all of the triangles
	box := math32.B2Empty()
	box.ExpandByPoint(ct)
	for _, pos := range starts {
		box.ExpandByPoint(g.TransformedPoint(pos, dist))
	}
	sz := box.Size()
	var b bytes.Buffer
	vertex := func(p math32.Vector2, clr color.Color) {
		const top = 1<<32 - 1
		b.WriteByte(0) // each vertex is of a new triangle
		x := math32.Clamp((p.X-box.Min.X)/sz.X, 0, 1)
		y := math32.Clamp((p.Y-box.Min.Y)/sz.Y, 0, 1)
		b.Write(binary.BigEndian.AppendUint32(nil, uint32(float64(x)*top)))
		b.Write(binary.BigEndian.AppendUint32(nil, uint32(float64(y)*top)))
		c := color.NRGBAModel.Convert(clr).(color.NRGBA)
		if alphas {
			b.WriteByte(c.A)
			return
		}
		b.Write([]byte{c.R, c.G, c.B})
	}
	for i, pos := range starts[:len(starts)-1] {
		next := starts[i+1]
		// just before the next wedge, whose color can start anew at a stop
		end := pos + 0.999*(next-pos)
		mid := g.ColorAt((pos + end) / 2)
		first, last := g.ColorAt(pos), g.ColorAt(end)
		if alphas {
			// some viewers draw lines within the triangles of a mask if
			// their alphas differ
			first, last = mid, mid
		}
		vertex(ct, mid)
		vertex(g.TransformedPoint(pos, dist), first)
		// it goes a bit under the next one, so that there are no gaps between
		// them in viewers that smooth the edges of the triangles
		if alphas && next < 1 {
			next += 0.2 * (next - pos)
		}
		vertex(g.TransformedPoint(next, dist), last)
	}

	space := pdfName("DeviceRGB")
	decode := pdfArray{dec(box.Min.X), dec(box.Max.X), dec(box.Min.Y), dec(box.Max.Y), 0, 1}
	if alphas {
		space = pdfName("DeviceGray")
	} else {
		decode = append(decode, 0, 1, 0, 1)
	}
	return w.pdf.writeObject(pdfStream{
		dict: pdfDict{
			"ShadingType":       4,
			"ColorSpace":        space,
			"BitsPerCoordinate": 32,
			"BitsPerComponent":  8,
			"BitsPerFlag":       8,
			"Decode":            decode,
			"Filter":            pdfFilterFlate,
		},
		stream: b.Bytes(),
	})
}
