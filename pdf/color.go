// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"image/color"
	"math"
)

// colorSpace is a PDF color space.
type colorSpace interface {
	// ncomp returns the number of color components.
	ncomp() int

	// rgba returns the color of the given components.
	rgba(c []float64) color.RGBA

	// initial returns the initial color components.
	initial() []float64
}

func clamp8(v float64) uint8 {
	return uint8(math.Round(clip(v, 0, 1) * 255))
}

type deviceGray struct{}

func (deviceGray) ncomp() int         { return 1 }
func (deviceGray) initial() []float64 { return []float64{0} }
func (deviceGray) rgba(c []float64) color.RGBA {
	g := clamp8(at(c, 0))
	return color.RGBA{g, g, g, 255}
}

type deviceRGB struct{}

func (deviceRGB) ncomp() int         { return 3 }
func (deviceRGB) initial() []float64 { return []float64{0, 0, 0} }
func (deviceRGB) rgba(c []float64) color.RGBA {
	return color.RGBA{clamp8(at(c, 0)), clamp8(at(c, 1)), clamp8(at(c, 2)), 255}
}

type deviceCMYK struct{}

func (deviceCMYK) ncomp() int         { return 4 }
func (deviceCMYK) initial() []float64 { return []float64{0, 0, 0, 1} }
func (deviceCMYK) rgba(c []float64) color.RGBA {
	k := at(c, 3)
	return color.RGBA{clamp8((1 - at(c, 0)) * (1 - k)), clamp8((1 - at(c, 1)) * (1 - k)), clamp8((1 - at(c, 2)) * (1 - k)), 255}
}

// labSpace is the CIE L*a*b* color space, converted to sRGB
// with a D65 white point.
type labSpace struct{}

func (labSpace) ncomp() int         { return 3 }
func (labSpace) initial() []float64 { return []float64{0, 0, 0} }
func (labSpace) rgba(c []float64) color.RGBA {
	l, a, b := at(c, 0), at(c, 1), at(c, 2)
	fy := (l + 16) / 116
	fx := fy + a/500
	fz := fy - b/200
	finv := func(t float64) float64 {
		if t > 6.0/29 {
			return t * t * t
		}
		return 3 * (6.0 / 29) * (6.0 / 29) * (t - 4.0/29)
	}
	x, y, z := 0.9505*finv(fx), finv(fy), 1.089*finv(fz)
	r := 3.2406*x - 1.5372*y - 0.4986*z
	g := -0.9689*x + 1.8758*y + 0.0415*z
	bl := 0.0557*x - 0.2040*y + 1.0570*z
	gamma := func(v float64) float64 {
		if v <= 0.0031308 {
			return 12.92 * v
		}
		return 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return color.RGBA{clamp8(gamma(r)), clamp8(gamma(g)), clamp8(gamma(bl)), 255}
}

// indexedSpace is an Indexed color space: a lookup table of
// colors of a base space.
type indexedSpace struct {
	base   colorSpace
	hival  int
	lookup []byte
}

func (s *indexedSpace) ncomp() int         { return 1 }
func (s *indexedSpace) initial() []float64 { return []float64{0} }
func (s *indexedSpace) rgba(c []float64) color.RGBA {
	i := int(clip(at(c, 0), 0, float64(s.hival)))
	n := s.base.ncomp()
	comps := make([]float64, n)
	for j := range n {
		k := i*n + j
		if k < len(s.lookup) {
			comps[j] = float64(s.lookup[k]) / 255
		}
	}
	return s.base.rgba(comps)
}

// tintSpace is a Separation or DeviceN color space, whose colors are
// converted to an alternate space by a tint transform function.
type tintSpace struct {
	n     int
	alt   colorSpace
	fn    function
	none  bool // the None separation: nothing is painted
	cache map[float64]color.RGBA
}

func (s *tintSpace) ncomp() int { return s.n }
func (s *tintSpace) initial() []float64 {
	c := make([]float64, s.n)
	for i := range c {
		c[i] = 1
	}
	return c
}
func (s *tintSpace) rgba(c []float64) color.RGBA {
	if s.none {
		return color.RGBA{}
	}
	if s.fn == nil {
		g := clamp8(1 - at(c, 0))
		return color.RGBA{g, g, g, 255}
	}
	if s.n == 1 {
		if v, ok := s.cache[c[0]]; ok {
			return v
		}
	}
	v := s.alt.rgba(s.fn.eval(c))
	if s.n == 1 {
		if s.cache == nil {
			s.cache = map[float64]color.RGBA{}
		}
		if len(s.cache) < 1024 {
			s.cache[c[0]] = v
		}
	}
	return v
}

// patternSpace is the Pattern color space, with the space of the
// colors of uncolored patterns, if any.
type patternSpace struct {
	under colorSpace
}

func (s *patternSpace) ncomp() int         { return 1 }
func (s *patternSpace) initial() []float64 { return nil }
func (s *patternSpace) rgba(c []float64) color.RGBA {
	if s.under != nil {
		return s.under.rgba(c)
	}
	return color.RGBA{0, 0, 0, 255}
}

func at(c []float64, i int) float64 {
	if i < len(c) {
		return c[i]
	}
	return 0
}

// colorSpace returns the color space of the given object: a name,
// a name of the ColorSpace resources, or an array.
func (r *renderer) colorSpace(o Object) colorSpace {
	f := r.doc.File
	o = f.Resolve(o)
	if n, ok := o.(Name); ok {
		switch n {
		case "DeviceGray", "G", "CalGray":
			return deviceGray{}
		case "DeviceRGB", "RGB", "CalRGB":
			return deviceRGB{}
		case "DeviceCMYK", "CMYK":
			return deviceCMYK{}
		case "Pattern":
			return &patternSpace{}
		}
		if cs := r.resource("ColorSpace", n); cs != nil {
			if key, ok := cs.(Ref); ok {
				if v, ok := r.doc.colorSpaces[key]; ok {
					return v
				}
				v := r.colorSpace(cs)
				r.doc.colorSpaces[key] = v
				return v
			}
			return r.colorSpace(cs)
		}
		return deviceGray{}
	}
	a, ok := o.(Array)
	if !ok || len(a) == 0 {
		return deviceGray{}
	}
	name, _ := f.Resolve(a[0]).(Name)
	switch name {
	case "DeviceGray", "CalGray", "G":
		return deviceGray{}
	case "DeviceRGB", "CalRGB", "RGB":
		return deviceRGB{}
	case "DeviceCMYK", "CMYK":
		return deviceCMYK{}
	case "Lab":
		return labSpace{}
	case "ICCBased":
		if len(a) > 1 {
			if st, ok := f.Resolve(a[1]).(*Stream); ok {
				if alt := st.Dict["Alternate"]; alt != nil {
					return r.colorSpace(alt)
				}
				switch n, _ := Int(f.Resolve(st.Dict["N"])); n {
				case 1:
					return deviceGray{}
				case 4:
					return deviceCMYK{}
				}
			}
		}
		return deviceRGB{}
	case "Indexed", "I":
		if len(a) < 4 {
			return deviceGray{}
		}
		s := &indexedSpace{base: r.colorSpace(a[1])}
		s.hival, _ = Int(f.Resolve(a[2]))
		switch x := f.Resolve(a[3]).(type) {
		case String:
			s.lookup = []byte(x)
		case *Stream:
			s.lookup, _ = f.Decode(x)
		}
		return s
	case "Separation", "DeviceN":
		if len(a) < 4 {
			return deviceGray{}
		}
		s := &tintSpace{n: 1, alt: r.colorSpace(a[2]), fn: f.function(a[3])}
		if name == "DeviceN" {
			if names, ok := f.Resolve(a[1]).(Array); ok {
				s.n = len(names)
			}
		} else if f.Resolve(a[1]) == Name("None") {
			s.none = true
		}
		return s
	case "Pattern":
		if len(a) > 1 {
			return &patternSpace{under: r.colorSpace(a[1])}
		}
		return &patternSpace{}
	}
	return deviceGray{}
}
