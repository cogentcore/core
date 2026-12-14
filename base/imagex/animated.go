// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	"io"
	"time"
)

// Animated is an animated image, as an animated GIF, which is an image of
// its first frame, so that it is shown as that wherever an image is, and
// whose frames are those of an [AnimationPlayer] (see [Animated.NewPlayer]).
type Animated struct {
	// RGBA is the first frame.
	*image.RGBA

	// GIF is the animated GIF.
	GIF *gif.GIF
}

// DecodeAnimated returns the animated image of the given image data if it
// is an animated GIF, with more than one frame, and nil otherwise (as for
// another format, or a GIF that cannot be decoded). Other data is not
// decoded: only a GIF is scanned for a second frame (see [IsAnimatedGIF]).
func DecodeAnimated(data []byte) *Animated {
	if !IsAnimatedGIF(data) {
		return nil
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) < 2 {
		return nil
	}
	a := &Animated{GIF: g}
	p := a.NewPlayer()
	if p.canvas.Bounds().Empty() {
		return nil
	}
	a.RGBA = p.Frame
	return a
}

// ReadAnimated reads an image from the given reader, as [Read] does, except
// that an animated GIF is an [Animated] image, whose frames can be played
// (as by [cogentcore.org/core/core.Image]).
func ReadAnimated(r io.Reader) (image.Image, Formats, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, None, err
	}
	if a := DecodeAnimated(data); a != nil {
		return a, GIF, nil
	}
	return Read(bytes.NewReader(data))
}

// IsAnimatedGIF returns whether the given data is a GIF with more than one
// frame, by scanning its blocks up to its second frame, without decoding
// them, which takes little time next to decoding it.
func IsAnimatedGIF(data []byte) bool {
	if len(data) < 13 || !bytes.HasPrefix(data, []byte("GIF8")) {
		return false
	}
	// after the header and the logical screen descriptor
	i := 13
	if flags := data[10]; flags&0x80 != 0 { // the global color table
		i += 3 << (flags&7 + 1)
	}
	// subBlocks skips the data sub-blocks at i, up to their terminator.
	subBlocks := func() bool {
		for i < len(data) {
			n := int(data[i])
			i++
			if n == 0 {
				return true
			}
			i += n
		}
		return false
	}
	frames := 0
	for i < len(data) {
		switch data[i] {
		case 0x21: // an extension: its label and its sub-blocks
			i += 2
			if !subBlocks() {
				return false
			}
		case 0x2C: // an image descriptor
			frames++
			if frames > 1 {
				return true
			}
			if i+10 > len(data) {
				return false
			}
			flags := data[i+9]
			i += 10
			if flags&0x80 != 0 { // the local color table
				i += 3 << (flags&7 + 1)
			}
			i++ // the LZW minimum code size
			if !subBlocks() {
				return false
			}
		default: // the trailer (0x3B), or not a block
			return false
		}
	}
	return false
}

// NumFrames returns the number of frames of the animation.
func (a *Animated) NumFrames() int {
	return len(a.GIF.Image)
}

// AnimationPlayer has the frames of an [Animated] image, one after the
// other, as they are shown: each frame of a GIF is drawn on those before
// it, as its disposal of them says.
type AnimationPlayer struct {
	// Frame is the image of the current frame, a new image for each
	// frame.
	Frame *image.RGBA

	// Index is the index of the current frame.
	Index int

	// Count is the number of frames shown before the current one, since
	// the player started (as to tell its frames apart).
	Count int

	// Ended is whether the animation ended, at its last frame, after
	// it played as many times as it is to.
	Ended bool

	anim   *Animated
	canvas *image.RGBA
	saved  *image.RGBA // the canvas before a frame that restores it
	plays  int         // the times the animation played to its end
}

// NewPlayer returns a new player of the frames of the animation, at its
// first frame.
func (a *Animated) NewPlayer() *AnimationPlayer {
	g := a.GIF
	b := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	if b.Empty() { // the frames are their own bounds
		for _, f := range g.Image {
			b = b.Union(f.Bounds())
		}
	}
	p := &AnimationPlayer{anim: a, canvas: image.NewRGBA(b)}
	p.draw(0)
	return p
}

// Animated returns the animation of the player.
func (p *AnimationPlayer) Animated() *Animated {
	return p.anim
}

// Delay returns how long the current frame is shown. As in browsers,
// a delay of 10ms or less is 100ms, as many GIFs have 0, which they
// do not mean to be as fast as possible.
func (p *AnimationPlayer) Delay() time.Duration {
	d := 0
	if p.Index < len(p.anim.GIF.Delay) {
		d = p.anim.GIF.Delay[p.Index]
	}
	if d <= 1 {
		d = 10
	}
	return time.Duration(d) * 10 * time.Millisecond
}

// Next goes to the next frame, after the last one to the first one if the
// animation plays again (as many times as its GIF says: 0 is forever), and
// returns false if it ended instead (see [AnimationPlayer.Ended]).
func (p *AnimationPlayer) Next() bool {
	if p.Ended {
		return false
	}
	g := p.anim.GIF
	i := p.Index + 1
	if i >= len(g.Image) {
		p.plays++
		// LoopCount: 0 is forever, -1 is once, n is n+1 times
		if g.LoopCount < 0 || g.LoopCount > 0 && p.plays > g.LoopCount {
			p.Ended = true
			return false
		}
		i = 0
	}
	p.draw(i)
	p.Count++
	return true
}

// disposal returns the disposal of the frame of the given index.
func (p *AnimationPlayer) disposal(i int) byte {
	if i < len(p.anim.GIF.Disposal) {
		return p.anim.GIF.Disposal[i]
	}
	return gif.DisposalNone
}

// draw draws the frame of the given index on the canvas, which has the
// frame before it, and sets [AnimationPlayer.Frame] to a copy of it.
func (p *AnimationPlayer) draw(i int) {
	g := p.anim.GIF
	if i == 0 { // (again)
		clear(p.canvas.Pix)
		p.saved = nil
	} else {
		prev := g.Image[i-1].Bounds()
		switch p.disposal(i - 1) {
		case gif.DisposalBackground: // (transparent, as in browsers)
			draw.Draw(p.canvas, prev, image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			if p.saved != nil {
				draw.Draw(p.canvas, prev, p.saved, prev.Min, draw.Src)
			}
		}
	}
	if p.disposal(i) == gif.DisposalPrevious {
		p.saved = cloneRGBA(p.canvas)
	}
	f := g.Image[i]
	draw.Draw(p.canvas, f.Bounds(), f, f.Bounds().Min, draw.Over)
	p.Index = i
	p.Frame = cloneRGBA(p.canvas)
}

// cloneRGBA returns a copy of the given image.
func cloneRGBA(m *image.RGBA) *image.RGBA {
	c := *m
	c.Pix = bytes.Clone(m.Pix)
	return &c
}
