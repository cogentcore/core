// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package paint

import (
	"image"
	"image/draw"
	"maps"
	"reflect"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/render"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/sides"
)

// StandardBox draws the CSS standard box model using the given styling information,
// position, size, and parent actual background. This is used for rendering
// widgets such as buttons, text fields, etc in a GUI.
func (pc *Painter) StandardBox(st *styles.Style, pos math32.Vector2, size math32.Vector2, pabg image.Image) {
	if !st.RenderBox || size == (math32.Vector2{}) {
		return
	}

	encroach, pr := pc.boundsEncroachParent(pos, size)
	tm := st.TotalMargin().Round()
	mpos := pos.Add(tm.Pos())
	msize := size.Sub(tm.Size())
	if msize == (math32.Vector2{}) && sides.AreZero(st.Border.Width.Dots().Sides) {
		return // a box of no size is still rendered with its borders (as a CSS triangle)
	}
	radius := st.Border.Radius.Dots()
	if encroach { // if we encroach, we must limit ourselves to the parent radius
		radius = radius.Max(pr)
	}

	if st.ActualBackground == nil {
		// we need to do this to prevent
		// elements from rendering over themselves
		// (see https://github.com/cogentcore/core/issues/565)
		st.ActualBackground = pabg
	}

	// a background image is fit and positioned in the box of the element
	// that has it, and the elements in it draw it at the same place
	abg := pc.placeBackground(st, pabg, mpos, msize)
	pabg = pc.placedBackground(pabg)

	// note that we always set the fill opacity to 1 because we are already applying
	// the opacity of the background color in ComputeActualBackground above
	pc.Fill.Opacity = 1

	if st.FillMargin {
		// We need to fill the whole box where the
		// box shadows / element can go to prevent growing
		// box shadows and borders. We couldn't just
		// do this when there are box shadows, as they
		// may be removed and then need to be covered up.
		// This also fixes https://github.com/cogentcore/core/issues/579.
		// This isn't an ideal solution because of performance,
		// so TODO: maybe come up with a better solution for this.
		// We need to use raw geom data because we need to clear
		// any box shadow that may have gone in margin.
		if encroach { // if we encroach, we must limit ourselves to the parent radius
			pc.Fill.Color = pabg
			pc.RoundedRectangleSides(pos.X, pos.Y, size.X, size.Y, radius)
			pc.Draw()
		} else {
			pc.BlitBox(pos, size, pabg)
		}
	}

	pc.Stroke.Opacity = st.Opacity
	// pc.Font.Opacity = st.Opacity // todo:

	// first do any shadow
	if st.HasBoxShadow() {
		// CSS effectively goes in reverse order
		for ri := len(st.BoxShadow) - 1; ri >= 0; ri-- {
			shadow := st.BoxShadow[ri]

			pc.Stroke.Color = nil
			// note: applying 0.5 here does a reasonable job of matching
			// material design shadows, at their specified alpha levels.
			if st.BoxShadowOutside { // CSS shadows have their color
				pc.Fill.Color = shadow.Color
			} else {
				pc.Fill.Color = gradient.ApplyOpacity(shadow.Color, 0.5)
			}
			spos := shadow.BasePos(mpos)
			ssz := shadow.BaseSize(msize)

			// note: we are using EdgeBlurFactors with radiusFactor = 1
			// (sigma == radius), so we divide Blur / 2 relative to the
			// CSS standard of sigma = blur / 2 (i.e., our sigma = blur,
			// so we divide Blur / 2 to achieve the same effect).
			// This works fine for low-opacity blur factors (the edges are
			// so transparent that you can't really see beyond 1 sigma,
			// if you used radiusFactor = 2).
			// If a higher-contrast shadow is used, it would look better
			// with radiusFactor = 2, and you'd have to remove this /2 factor.

			blur := func() {
				pc.RoundedShadowBlur(shadow.Blur.Dots/2, 1, spos.X, spos.Y, ssz.X, ssz.Y, radius)
			}
			if st.BoxShadowOutside && transparentImage(abg) {
				pc.drawAround(math32.Box2{Min: mpos, Max: mpos.Add(msize)}, blur)
			} else {
				blur()
			}
		}
	}

	// then draw the box over top of that.
	// we need to draw things twice here because we need to clear
	// the whole area with the background color first so the border
	// doesn't render weirdly
	if sides.AreZero(radius.Sides) {
		pc.FillBox(mpos, msize, abg)
	} else {
		pc.Fill.Color = abg
		// no border; fill on
		pc.RoundedRectangleSides(mpos.X, mpos.Y, msize.X, msize.Y, radius)
		pc.Draw()
	}

	// now that we have drawn background color
	// above, we can draw the border
	if pc.borderSides(mpos, msize, radius, &st.Border) {
		return
	}
	mpos.SetSub(st.Border.Width.Dots().Pos().MulScalar(0.5))
	msize.SetAdd(st.Border.Width.Dots().Size().MulScalar(0.5))
	mpos.SetSub(st.Border.Offset.Dots().Pos())
	msize.SetAdd(st.Border.Offset.Dots().Size())
	pc.Fill.Color = nil
	pc.Border(mpos.X, mpos.Y, msize.X, msize.Y, st.Border)
}

// transparentImage returns whether the given background is none, or a
// uniform color that is fully transparent.
func transparentImage(img image.Image) bool {
	if img == nil {
		return true
	}
	u, ok := img.(*image.Uniform)
	return ok && colors.ToUniform(u).A == 0
}

// drawAround calls the given function to draw with the bounds of each of the
// parts of the current ones above, below, and at the sides of the given box, so
// that nothing is drawn in it: the shadows of a box are not under it in CSS,
// which shows for one with no background (as the line at the left of the
// links of the contents of MDN, a shadow of them, which was all over them).
func (pc *Painter) drawAround(box math32.Box2, fun func()) {
	b := pc.Context().Bounds.Rect.ToRect()
	in := box.ToRect().Intersect(b)
	if in.Empty() {
		fun()
		return
	}
	for _, r := range []image.Rectangle{
		{b.Min, image.Pt(b.Max.X, in.Min.Y)}, {image.Pt(b.Min.X, in.Max.Y), b.Max},
		{image.Pt(b.Min.X, in.Min.Y), image.Pt(in.Min.X, in.Max.Y)}, {image.Pt(in.Max.X, in.Min.Y), image.Pt(b.Max.X, in.Max.Y)},
	} {
		if r.Empty() {
			continue
		}
		pc.PushContext(nil, render.NewBoundsRect(r, sides.Floats{}))
		fun()
		pc.PopContext()
	}
}

// boundsEncroachParent returns whether the current box encroaches on the
// parent bounds, taking into account the parent radius, which is also returned.
func (pc *Painter) boundsEncroachParent(pos, size math32.Vector2) (bool, sides.Floats) {
	if len(pc.Stack) <= 1 {
		return false, sides.Floats{}
	}

	ctx := pc.Stack[len(pc.Stack)-2]
	pr := ctx.Bounds.Radius
	if sides.AreZero(pr.Sides) {
		return false, pr
	}

	pbox := ctx.Bounds.Rect.ToRect()
	psz := ctx.Bounds.Rect.Size()
	pr = ClampBorderRadius(pr, psz.X, psz.Y)

	rect := math32.Box2{Min: pos, Max: pos.Add(size)}

	// logic is currently based on consistent radius for all corners
	radius := max(pr.Top, pr.Left, pr.Right, pr.Bottom)

	// each of these is how much the element is encroaching into each
	// side of the bounding rectangle, within the radius curve.
	// if the number is negative, then it isn't encroaching at all and can
	// be ignored.
	top := radius - (rect.Min.Y - float32(pbox.Min.Y))
	left := radius - (rect.Min.X - float32(pbox.Min.X))
	right := radius - (float32(pbox.Max.X) - rect.Max.X)
	bottom := radius - (float32(pbox.Max.Y) - rect.Max.Y)

	return top > 0 || left > 0 || right > 0 || bottom > 0, pr
}

// borderSides draws the sides of the given border around the given inner
// (padding) box, if they differ in color or width and the box has square
// corners and solid borders, and returns whether it did: as in CSS, each
// side is filled between the outer and inner edges of the border, with
// mitered corners, which makes triangles of the borders of a box of no
// size with transparent sides (as the arrows of selects in CSS).
func (pc *Painter) borderSides(pos, size math32.Vector2, radius sides.Floats, bs *styles.Border) bool {
	w := bs.Width.Dots()
	if !sides.AreZero(radius.Sides) || !sides.AreZero(bs.Offset.Dots().Sides) {
		return false
	}
	if sides.AreSame(bs.Color) && sides.AreSame(w.Sides) {
		return false
	}
	for _, st := range []styles.BorderStyles{bs.Style.Top, bs.Style.Right, bs.Style.Bottom, bs.Style.Left} {
		if st != styles.BorderSolid && st != styles.BorderNone {
			return false
		}
	}
	ix0, iy0 := pos.X, pos.Y
	ix1, iy1 := pos.X+size.X, pos.Y+size.Y
	ox0, oy0 := ix0-w.Left, iy0-w.Top
	ox1, oy1 := ix1+w.Right, iy1+w.Bottom
	side := func(width float32, st styles.BorderStyles, clr image.Image, pts ...float32) {
		if width <= 0 || st == styles.BorderNone || clr == nil {
			return
		}
		pc.MoveTo(pts[0], pts[1])
		for i := 2; i < len(pts); i += 2 {
			pc.LineTo(pts[i], pts[i+1])
		}
		pc.Close()
		pc.Stroke.Color = nil
		pc.Fill.Color = clr
		pc.Draw()
	}
	side(w.Top, bs.Style.Top, bs.Color.Top, ox0, oy0, ox1, oy0, ix1, iy0, ix0, iy0)
	side(w.Right, bs.Style.Right, bs.Color.Right, ox1, oy0, ox1, oy1, ix1, iy1, ix1, iy0)
	side(w.Bottom, bs.Style.Bottom, bs.Color.Bottom, ox1, oy1, ox0, oy1, ix0, iy1, ix1, iy1)
	side(w.Left, bs.Style.Left, bs.Color.Left, ox0, oy1, ox0, oy0, ix0, iy0, ix0, iy1)
	pc.Fill.Color = nil
	return true
}

// placedBackground is a background image placed in the box of the element
// that has it.
type placedBackground struct {
	// size is the size of the box that the image is fit in, and fit is
	// how it is, for which resized is the image.
	size    image.Point
	fit     styles.ObjectFits
	resized image.Image

	// placed is the resized image at its position in the box.
	placed image.Image

	// used is whether it was placed since [State.StartBackgrounds].
	used bool
}

// StartBackgrounds starts a rendering of all of the elements, after which
// [State.ReleaseBackgrounds] releases the background images that were not
// used in it.
func (rs *State) StartBackgrounds() {
	for _, pb := range rs.backgrounds {
		pb.used = false
	}
}

// ReleaseBackgrounds releases the background images that were not used
// since [State.StartBackgrounds], as those of elements that were deleted,
// which are as large as the elements, and would otherwise stay in memory.
func (rs *State) ReleaseBackgrounds() {
	maps.DeleteFunc(rs.backgrounds, func(_ image.Image, pb *placedBackground) bool { return !pb.used })
}

// isImageBackground returns whether the given background is an image to
// fit and place in a box: not a color or a gradient, which are placed by
// [gradient.Gradient.Update], nor one whose type is not a pointer, which
// cannot be keyed.
func isImageBackground(bg image.Image) bool {
	if bg == nil {
		return false
	}
	switch bg.(type) {
	case *image.Uniform, gradient.Gradient:
		return false
	}
	return reflect.TypeOf(bg).Kind() == reflect.Pointer
}

// placeBackground returns the actual background of the given style to
// render in the box of the given position and size. If the element has a
// background image, it is fit into the box by [styles.Style.ObjectFit],
// at [styles.Style.ObjectPosition] in it, instead of drawn at its own size
// at the origin of the scene (#1623), and that placement is recorded for
// the elements in it, which draw it as their background
// (see [Painter.placedBackground]). A gradient background is placed in
// the box in the same way (see [Painter.placeGradient]).
func (pc *Painter) placeBackground(st *styles.Style, pabg image.Image, pos, size math32.Vector2) image.Image {
	bg := st.ActualBackground
	if g, ok := bg.(gradient.Gradient); ok {
		return pc.placeGradient(st, g, pabg, pos, size)
	}
	if !isImageBackground(bg) || !isImageBackground(st.Background) {
		return pc.placedBackground(bg)
	}
	if pc.backgrounds == nil || len(pc.backgrounds) > 64 { // (as images recomputed by opacity)
		pc.backgrounds = map[image.Image]*placedBackground{}
	}
	pb := pc.backgrounds[bg]
	if pb == nil {
		pb = &placedBackground{}
		pc.backgrounds[bg] = pb
	}
	szi := size.ToPointCeil()
	if pb.resized == nil || pb.size != szi || pb.fit != st.ObjectFit {
		pb.size, pb.fit = szi, st.ObjectFit
		pb.resized = st.ResizeImageLocal(bg, size)
	}
	op := st.ObjectPosition
	op.ToDots(&st.UnitContext)
	at := pc.Cumulative().MulPoint(pos.Add(op.Dots())).ToPoint()
	pb.placed = offsetImage(pb.resized, at)
	pb.used = true
	return pb.placed
}

// placedBackground returns the given background, placed where the element
// that has it placed it, if it is a background image
// (see [Painter.placeBackground]).
func (pc *Painter) placedBackground(bg image.Image) image.Image {
	if _, ok := bg.(gradient.Gradient); !ok && !isImageBackground(bg) {
		return bg
	}
	if pb := pc.backgrounds[bg]; pb != nil && pb.placed != nil {
		return pb.placed
	}
	return bg
}

// placeGradient returns the given gradient actual background of the given
// style placed for the box of the given position and size: in that box if
// the element has a gradient background of its own, or where the
// background of its parent (given) is placed if it is that background or a
// variant of it (with a state layer or opacity applied), so that the
// element draws the part of it that is behind it, instead of the whole
// gradient in its own box (#1034). The placement is recorded for the
// elements in it (see [Painter.placedBackground]); the gradient is copied
// to be placed, so that its draws, which are rendered later, are not
// changed by later placements of it.
func (pc *Painter) placeGradient(st *styles.Style, g gradient.Gradient, pabg image.Image, pos, size math32.Vector2) image.Image {
	var placed gradient.Gradient
	if _, own := st.Background.(gradient.Gradient); own {
		cum := pc.Cumulative()
		box := math32.Box2{Min: pos, Max: pos.Add(size)}.MulMatrix2(cum) // (also if it is rotated)
		placed = gradient.Place(g, box, cum)
	} else {
		pg, ok := pc.placedBackground(pabg).(gradient.Gradient)
		if !ok || !gradient.IsPlaced(pg) {
			return g
		}
		if image.Image(g) == pabg {
			placed = pg
		} else {
			placed = gradient.PlaceLike(g, pg)
		}
	}
	if pc.backgrounds == nil || len(pc.backgrounds) > 64 {
		pc.backgrounds = map[image.Image]*placedBackground{}
	}
	pc.backgrounds[g] = &placedBackground{placed: placed, used: true}
	return placed
}

// offsetImage returns the given image with its bounds starting at the
// given point.
func offsetImage(img image.Image, at image.Point) image.Image {
	b := img.Bounds()
	if b.Min == at {
		return img
	}
	if rgba, ok := img.(*image.RGBA); ok {
		c := *rgba
		c.Rect = b.Add(at.Sub(b.Min))
		return &c
	}
	dst := image.NewRGBA(b.Add(at.Sub(b.Min)))
	draw.Draw(dst, dst.Rect, img, b.Min, draw.Src)
	return dst
}
