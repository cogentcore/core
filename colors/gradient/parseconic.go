// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gradient

import (
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
)

// SetString sets the conic gradient from the given CSS conic gradient string
// (only the part inside of "conic-gradient(...)") (see
// https://developer.mozilla.org/en-US/docs/Web/CSS/gradient/conic-gradient).
// Lengths in its center position, color hints, and color spaces are not supported.
func (c *Conic) SetString(str string) error {
	return c.setString(str, false, colors.Transparent)
}

// setString implements [Conic.SetString], for a repeating-conic-gradient if
// repeat is set, whose stops are repeated in the stops of the gradient,
// with the given base color for the colors that are relative to one.
func (c *Conic) setString(str string, repeat bool, base color.Color) error {
	c.Stops = nil
	var set []bool // whether the position of each stop is given
	for i, par := range splitOutside(str, ',') {
		words := splitOutside(par, ' ')
		if len(words) == 0 {
			return errors.New("empty parameter in conic gradient")
		}
		if i == 0 && (words[0] == "from" || words[0] == "at") {
			if err := c.setPlace(words); err != nil {
				return err
			}
			continue
		}
		clr, err := colors.FromString(words[0], base)
		if err != nil {
			return fmt.Errorf("got invalid color string %q: %w", words[0], err)
		}
		if len(words) > 3 {
			return fmt.Errorf("too many positions in conic gradient stop %q", par)
		}
		if len(words) == 1 {
			c.AddStop(clr, 0)
			set = append(set, false)
		}
		for _, w := range words[1:] { // two positions are two stops of the color
			pos, err := parseTurn(w, true)
			if err != nil {
				return err
			}
			c.AddStop(clr, pos)
			set = append(set, true)
		}
	}
	if len(c.Stops) == 0 {
		return errors.New("no colors in conic gradient")
	}
	placeStops(c.Stops, set)
	if repeat {
		c.repeatStops()
	}
	c.clipStops()
	return nil
}

// setPlace sets the start angle and center from the words of the first
// parameter of a CSS conic gradient: [from <angle>] [at <position>].
func (c *Conic) setPlace(words []string) error {
	if words[0] == "from" {
		if len(words) < 2 {
			return errors.New("no angle after from in conic gradient")
		}
		turn, err := parseTurn(words[1], false)
		if err != nil {
			return err
		}
		c.Angle = turn * 2 * math32.Pi
		words = words[2:]
	}
	if len(words) == 0 {
		return nil
	}
	if words[0] != "at" || len(words) < 2 || len(words) > 3 {
		return fmt.Errorf("invalid conic gradient position %q", strings.Join(words, " "))
	}
	words = words[1:]
	ct := math32.Vector2Scalar(0.5)
	// the horizontal position is first, unless keywords say otherwise
	if words[0] == "top" || words[0] == "bottom" || (len(words) == 2 && (words[1] == "left" || words[1] == "right")) {
		if len(words) == 1 {
			words = []string{"center", words[0]}
		} else {
			words = []string{words[1], words[0]}
		}
	}
	for i, w := range words {
		dim := math32.Dims(i)
		start, end := "left", "right"
		if dim == math32.Y {
			start, end = "top", "bottom"
		}
		switch {
		case w == start:
			ct.SetDim(dim, 0)
		case w == end:
			ct.SetDim(dim, 1)
		case w == "center":
		case w == "0" || strings.HasSuffix(w, "%"):
			f, err := readFraction(w)
			if err != nil {
				return err
			}
			ct.SetDim(dim, f)
		default:
			return fmt.Errorf("invalid conic gradient position %q", w)
		}
	}
	c.Center = ct
	return nil
}

// repeatStops repeats the stops, from the position of the first to that of
// the last, all around the gradient.
func (c *Conic) repeatStops() {
	const minPeriod = 1.0 / 1024 // less is the last color, as there is too much to draw
	stops := c.Stops
	first, last := stops[0].Pos, stops[len(stops)-1].Pos
	period := last - first
	if period < minPeriod {
		c.Stops = stops[len(stops)-1:]
		return
	}
	c.Stops = nil
	for k := math32.Floor(-first / period); first+k*period < 1; k++ {
		for _, st := range stops {
			st.Pos += k * period
			c.Stops = append(c.Stops, st)
		}
	}
}

// clipStops cuts the stops to positions from 0 to 1, with the
// colors of the gradient at the ends.
func (c *Conic) clipStops() {
	n := len(c.Stops)
	if c.Stops[0].Pos >= 0 && c.Stops[n-1].Pos <= 1 {
		return
	}
	at := func(pos float32) Stop {
		return Stop{Color: colors.AsRGBA(c.ColorAt(pos)), Pos: pos, Opacity: 1}
	}
	var stops []Stop
	if c.Stops[0].Pos < 0 {
		stops = append(stops, at(0))
	}
	for _, st := range c.Stops {
		if st.Pos >= 0 && st.Pos <= 1 {
			stops = append(stops, st)
		}
	}
	if c.Stops[n-1].Pos > 1 {
		stops = append(stops, at(1))
	}
	c.Stops = stops
}

// placeStops sets the positions of the stops for which they are not set,
// as in CSS: the first is at 0, the last at 1, and others evenly between
// those that are set. A stop is never before the ones before it.
func placeStops(stops []Stop, set []bool) {
	n := len(stops)
	if !set[0] {
		stops[0].Pos, set[0] = 0, true
	}
	if !set[n-1] {
		stops[n-1].Pos, set[n-1] = 1, true
	}
	prev := 0 // the last stop with its position set
	for i := 1; i < n; i++ {
		if !set[i] {
			continue
		}
		stops[i].Pos = max(stops[i].Pos, stops[prev].Pos)
		step := (stops[i].Pos - stops[prev].Pos) / float32(i-prev)
		for j := prev + 1; j < i; j++ {
			stops[j].Pos = stops[prev].Pos + float32(j-prev)*step
		}
		prev = i
	}
}

// parseTurn parses the given CSS angle, or percentage if that is allowed,
// as a proportion of a full turn.
func parseTurn(s string, percent bool) (float32, error) {
	for _, u := range []struct {
		name string
		turn float64
	}{{"deg", 360}, {"grad", 400}, {"rad", 2 * math32.Pi}, {"turn", 1}, {"%", 100}} {
		num, ok := strings.CutSuffix(s, u.name)
		if !ok || (u.name == "%" && !percent) {
			continue
		}
		f, err := strconv.ParseFloat(num, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid angle %q: %w", s, err)
		}
		return float32(f / u.turn), nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f == 0 {
		return 0, nil
	}
	return 0, fmt.Errorf("invalid angle %q", s)
}

// splitOutside splits the given string at each sep that is not within
// parentheses, trimming the space around the parts. A split at spaces
// has no empty parts.
func splitOutside(s string, sep rune) []string {
	var parts []string
	depth, start := 0, 0
	add := func(end int) {
		if p := strings.TrimSpace(s[start:end]); p != "" || sep != ' ' {
			parts = append(parts, p)
		}
	}
	for i, r := range s {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case depth == 0 && (r == sep || (sep == ' ' && (r == '\n' || r == '\t'))):
			add(i)
			start = i + 1
		}
	}
	add(len(s))
	return parts
}
