// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package cursorimg provides the cached rendering of SVG cursors to images.
package cursorimg

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"sync"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/enums"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/pimage"
	"cogentcore.org/core/svg"
)

// Cursor represents a cached rendered cursor, with the [image.Image]
// of the cursor and its hotspot.
type Cursor struct {
	// The cached image of the cursor, which is the first of its Frames
	// for an animated cursor.
	Image image.Image

	// Frames are the images of an animated cursor (see [Animations]),
	// which are shown in turn, each for [FrameDuration], or nil.
	Frames []image.Image

	// The size of the cursor.
	Size int
	// The hotspot is expressed in terms of raw cursor pixels.
	Hotspot image.Point
}

// animation is the animation of a cursor, in which a group of its SVG
// rotates around a center by a full turn over its frames.
type animation struct {
	// transform is the transform of the SVG group that rotates, which is
	// preceded by the rotation.
	transform string

	// cx, cy are the center of the rotation, in the coordinates of the group.
	cx, cy float32
}

// Animations are the cursors that are animated, which spin.
var Animations = map[enums.Enum]animation{
	cursors.Wait:     {transform: `translate(6 6)`, cx: 16.5, cy: 16.5},
	cursors.Progress: {transform: `translate(1 14)`, cx: 10, cy: 23},
}

// NumFrames is the number of frames of an animated cursor.
const NumFrames = 12

// FrameDuration is the duration of each frame of an animated cursor,
// for a full turn in a second.
const FrameDuration = time.Second / NumFrames

// Cursors contains all of the cached rendered cursors, specified first
// by cursor enum and then by size.
// It is used by different goroutines under a mutex, so it must only be
// cleared with [ClearCache].
var Cursors = map[enums.Enum]map[int]*Cursor{}

// cursorsMu protects [Cursors].
var cursorsMu sync.Mutex

// ClearCache clears [Cursors], as is needed when the colors of the color
// scheme that they use have changed.
func ClearCache() {
	cursorsMu.Lock()
	defer cursorsMu.Unlock()
	clear(Cursors)
}

// NumCached returns the number of cursor types in [Cursors], which is
// 0 after [ClearCache].
func NumCached() int {
	cursorsMu.Lock()
	defer cursorsMu.Unlock()
	return len(Cursors)
}

// Get returns the cursor object corresponding to the given cursor enum,
// with the given size. If it is not already cached in [Cursors], it renders and caches it.
//
// It automatically replaces literal colors in svg with appropriate scheme colors as follows:
//   - #fff: [colors.Palette].Neutral.ToneUniform(100)
//   - #000: [colors.Palette].Neutral.ToneUniform(0)
//   - #f00: [colors.Scheme].Error.Base
//   - #0f0: [colors.Scheme].Success.Base
//   - #ff0: [colors.Scheme].Warn.Base
func Get(cursor enums.Enum, size int) (*Cursor, error) {
	cursorsMu.Lock()
	defer cursorsMu.Unlock()
	sm := Cursors[cursor]
	if sm == nil {
		sm = map[int]*Cursor{}
		Cursors[cursor] = sm
	}
	if c, ok := sm[size]; ok {
		return c, nil
	}

	name := cursor.String()
	hot, ok := cursors.Hotspots[cursor]
	if !ok {
		hot = image.Pt(128, 128)
	}

	b, err := cursors.SVG(name)
	if err != nil {
		return nil, err
	}
	c := &Cursor{
		Size:    size,
		Hotspot: hot.Mul(size).Div(256),
	}
	an, animated := Animations[cursor]
	if !animated {
		if c.Image, err = render(b, size); err != nil {
			return nil, fmt.Errorf("error opening SVG file for cursor %q: %w", name, err)
		}
		sm[size] = c
		return c, nil
	}
	for i := range NumFrames {
		rot := fmt.Sprintf("rotate(%g %g %g) ", float32(i)*360/NumFrames, an.cx, an.cy)
		fb := bytes.Replace(b, []byte(an.transform), []byte(rot+an.transform), 1)
		img, err := render(fb, size)
		if err != nil {
			return nil, fmt.Errorf("error opening SVG file for cursor %q: %w", name, err)
		}
		c.Frames = append(c.Frames, img)
	}
	c.Image = c.Frames[0]
	sm[size] = c
	return c, nil
}

// render renders the given SVG of a cursor at the given size, with a shadow.
func render(b []byte, size int) (image.Image, error) {
	sv := svg.NewSVG(math32.Vec2(float32(size), float32(size)))
	if err := sv.ReadXML(bytes.NewReader(b)); err != nil {
		return nil, err
	}
	img := sv.RenderImage()

	blurRadius := size / 16
	bounds := img.Bounds()
	// We need to add extra space so that the shadow doesn't get clipped.
	bounds.Max = bounds.Max.Add(image.Pt(blurRadius, blurRadius))
	shadow := image.NewRGBA(bounds)
	draw.DrawMask(shadow, shadow.Bounds(), gradient.ApplyOpacity(colors.Scheme.Shadow, 0.25), image.Point{}, img, image.Point{}, draw.Src)
	shadow = pimage.GaussianBlur(shadow, float64(blurRadius))
	draw.Draw(shadow, shadow.Bounds(), img, image.Point{}, draw.Over)
	return shadow, nil
}
