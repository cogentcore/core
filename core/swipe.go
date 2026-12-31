// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
)

// Swipe is a gesture of a [Frame] (see [Frame.SetSwipe]): a swipe of its
// content along one dimension, as a horizontal swipe to go back or forward
// in a history, or to the next or previous tab ([Tabs.SwipeTabs]), or a
// pull down at the top of the frame to refresh it ([Frame.OnRefresh]).
// It is done by a slide of a touch on mobile, and by scroll events that
// nothing in the frame takes, as those of a swipe of two fingers on a
// trackpad. The content of the frame stays in place at first, so that it
// does not seem to scroll with small movements, and then moves with the
// gesture, and when the gesture ends, the swipe is done if it went far or fast enough, and the
// content goes back into place.
type Swipe struct {

	// Dim is the dimension of the swipe: [math32.X] for a horizontal
	// swipe and [math32.Y] for a vertical one.
	Dim math32.Dims

	// Pull is whether the swipe is a pull, as to refresh: the content
	// moves less and less as it is pulled further, with an indicator in
	// the space that it leaves, and goes back to its place after the
	// swipe. Otherwise, the content moves with the gesture, and after the
	// swipe, it moves out of the frame and the new content of the frame
	// moves in from the other side.
	Pull bool

	// Can returns whether a swipe in the given direction can be done:
	// 1 for a swipe toward the end, whose content moves toward the start
	// (as a swipe to the left, to go forward or to the next tab), and
	// -1 for a swipe toward the start (as a swipe to the right, to go
	// back, or a pull down).
	Can func(dir int) bool

	// Swiped is called when a swipe in the given direction is done.
	Swiped func(dir int)

	// frame is the frame of the swipe.
	frame *Frame

	// active is whether the gesture of a swipe is in progress.
	active bool

	// scrolling is whether the gesture is done by scroll events.
	scrolling bool

	// dir is the direction of the swipe in progress.
	dir int

	// pos is how far the gesture has gone, in dots.
	pos float32

	// vel is the speed of the gesture, in dots per millisecond.
	vel float32

	// lastMove is the time of the last movement of the gesture.
	lastMove time.Time

	// lastScroll is the time of the last scroll event that the swipe got.
	lastScroll time.Time

	// scrolled is the sum of the scroll events since the start of a
	// series of them, from which a swipe is started.
	scrolled math32.Vector2

	// deciding is whether the series of scroll events in progress can
	// still start a swipe.
	deciding bool

	// ignoring is whether the series of scroll events in progress, as
	// those of the momentum of a trackpad, ended a swipe, and goes to
	// nothing else.
	ignoring bool

	// done is the function that the animation in progress calls at its
	// end, if any.
	done func()

	// anim is the number of the animation in progress, which stops when
	// it is not the current one.
	anim int
}

const (
	// swipeScrollGap is the time without scroll events after which they
	// are a new series, which can start a swipe, and after which a swipe
	// done by them ends.
	swipeScrollGap = 200 * time.Millisecond
)

// touchScrolls returns whether a slide of a frame (as of a touch) scrolls
// it, which it does on mobile platforms. It is a variable for tests.
var touchScrolls = func() bool {
	return TheApp.SystemPlatform().IsMobile()
}

// SetSwipe sets the swipe gesture of the frame along [Swipe.Dim],
// replacing any swipe that it had along that dimension; a swipe without
// [Swipe.Can] removes it. See [Swipe].
func (fr *Frame) SetSwipe(sw *Swipe) *Frame {
	if old := fr.swipes[sw.Dim]; old != nil {
		old.finish()
		if fr.slideSwipe == old {
			fr.slideSwipe = nil
		}
	}
	if sw.Can == nil {
		fr.swipes[sw.Dim] = nil
		return fr
	}
	sw.frame = fr
	fr.swipes[sw.Dim] = sw
	return fr
}

// OnRefresh sets the frame to be refreshed by the given function when it
// is pulled down at its top (with a [Swipe] that is a pull): by a slide of
// a touch on mobile, or by scrolling up past its top on a trackpad, as is
// common on mobile. The content of the frame moves down with the pull,
// with an indicator above it, and moves back up after it.
func (fr *Frame) OnRefresh(refresh func()) *Frame {
	return fr.SetSwipe(&Swipe{
		Dim:  math32.Y,
		Pull: true,
		Can: func(dir int) bool {
			return dir < 0 && fr.atScrollStart(math32.Y)
		},
		Swiped: func(dir int) { refresh() },
	})
}

// atScrollStart returns whether the frame is scrolled to its start in the
// given dimension (within a dot), which it is if it does not scroll. It is
// that of its scrollbar, as the scroll offset of a [ListGrid] is only that
// within its first row shown.
func (fr *Frame) atScrollStart(d math32.Dims) bool {
	return !fr.HasScroll[d] || fr.Scrolls[d] == nil || fr.Scrolls[d].Value < 1
}

// hasSwipes returns whether the frame has any swipe gesture.
func (fr *Frame) hasSwipes() bool {
	return fr.swipes[math32.X] != nil || fr.swipes[math32.Y] != nil
}

// slideDim returns the dimension in which the given movement mostly is.
func slideDim(del math32.Vector2) math32.Dims {
	if math32.Abs(del.Y) > math32.Abs(del.X) {
		return math32.Y
	}
	return math32.X
}

// sign returns the sign of the given value, as -1, 0, or 1.
func sign(v float32) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// takesSlide returns whether the frame takes a slide that starts with the
// given movement of the content: if it scrolls along it, or it has a swipe
// that can start with it.
func (fr *Frame) takesSlide(del math32.Vector2) bool {
	d := slideDim(del)
	if fr.HasScroll[d] {
		return true
	}
	sw := fr.swipes[d]
	return sw != nil && sw.Can != nil && sw.Can(sw.toward(-sign(del.Dim(d))))
}

// slideTarget returns the widget that a slide that starts with the given
// event goes to: the deepest slideable widget that was pressed, unless it
// is a frame that does not scroll in the direction of the slide, and a
// frame around it does, or swipes in that direction, as the frames of
// [Tabs] with [Tabs.SwipeTabs], whose tabs scroll vertically.
func (em *Events) slideTarget(e events.Event) Widget {
	sp := em.slidePress
	ly, ok := sp.(Layouter)
	if !ok {
		return sp // as a slider, which takes any slide
	}
	del := math32.FromPoint(e.StartDelta())
	if ly.AsFrame().takesSlide(del) {
		return sp
	}
	for p := ly.AsWidget().parentWidget(); p != nil; p = p.parentWidget() {
		if pl, ok := p.This.(Layouter); ok && pl.AsFrame().takesSlide(del) {
			return p.This.(Widget)
		}
	}
	return sp
}

// toward returns the given direction of the gesture as the direction in the
// content, for [Swipe.Can] and [Swipe.Swiped]: the end is on the left in a
// frame that is right to left.
func (sw *Swipe) toward(dir int) int {
	if sw.Dim == math32.X && sw.frame.rightToLeft() {
		return -dir
	}
	return dir
}

// resistance returns how far the gesture goes before the content starts to
// move with it, in dots (see [DynamicsSettingsData.SwipeStartDistance]).
// A swipe of scroll events only starts then.
func (sw *Swipe) resistance() float32 {
	return sw.frame.Styles.UnitContext.Dp(DynamicsSettings.SwipeStartDistance)
}

// size returns the size of the content of the frame along the swipe.
func (sw *Swipe) size() float32 {
	return max(1, sw.frame.Geom.Size.Actual.Content.Dim(sw.Dim))
}

// pullMax returns how far the content can be pulled, in dots.
func (sw *Swipe) pullMax() float32 {
	return sw.frame.Styles.UnitContext.Dp(128)
}

// pulled returns how far the content moves for a pull of the given distance
// after the initial resistance: less and less, up to [Swipe.pullMax].
func (sw *Swipe) pulled(p float32) float32 {
	mx := sw.pullMax()
	return mx * p / (p + mx)
}

// pullDone returns how far the content is pulled when the pull is far
// enough to be done: when the gesture went [Swipe.pullMax], including the
// initial resistance, or a bit after a resistance that is about that or more.
func (sw *Swipe) pullDone() float32 {
	return sw.pulled(max(sw.pullMax()-sw.resistance(), sw.frame.Styles.UnitContext.Dp(32)))
}

// offset returns the offset of the content for the movement of the gesture,
// which is from where it overcame the initial resistance.
func (sw *Swipe) offset() float32 {
	p := sw.pos*float32(-sw.dir) - sw.resistance() // along the swipe
	if p <= 0 {
		return 0
	}
	if sw.Pull {
		p = sw.pulled(p)
	} else {
		p = min(p, sw.size())
	}
	return p * float32(-sw.dir)
}

// setOffset sets the offset of the content of the frame.
func (sw *Swipe) setOffset(off float32) {
	fr := sw.frame
	if fr.Geom.Swipe.Dim(sw.Dim) == off {
		return
	}
	fr.Geom.Swipe.SetDim(sw.Dim, off)
	fr.This.(Layouter).ApplyScenePos()
	fr.NeedsRender()
}

// finish ends the animation of the swipe in progress, if any, at once.
func (sw *Swipe) finish() {
	sw.anim++
	if done := sw.done; done != nil {
		sw.done = nil
		done()
	}
	sw.setOffset(0)
}

// start starts a swipe with the given first movement of the content,
// if it can, returning whether it did.
func (sw *Swipe) start(delta float32) bool {
	dir := -sign(delta)
	if dir == 0 || sw.Can == nil || !sw.Can(sw.toward(dir)) {
		return false
	}
	sw.finish()
	sw.active = true
	sw.scrolling = false
	sw.dir = dir
	sw.pos = 0
	sw.vel = 0
	sw.lastMove = time.Now()
	return true
}

// move moves the content by the given movement of the gesture.
func (sw *Swipe) move(delta float32) {
	now := time.Now()
	if dt := float32(now.Sub(sw.lastMove).Milliseconds()); dt > 0 {
		sw.vel = 0.5*sw.vel + 0.5*delta/dt
	}
	sw.lastMove = now
	sw.pos += delta
	sw.setOffset(sw.offset())
}

// end ends the gesture of the swipe, doing the swipe if it went far or
// fast enough, and moving the content back into place.
func (sw *Swipe) end() {
	sw.active = false
	off := math32.Abs(sw.offset())
	if time.Since(sw.lastMove) > 100*time.Millisecond {
		sw.vel = 0 // it stopped before it ended
	}
	if sw.Pull {
		if off < sw.pullDone() {
			sw.animateTo(0, nil)
			return
		}
		sw.Swiped(sw.toward(sw.dir))
		sw.animateTo(0, nil)
		return
	}
	fast := sw.vel*float32(-sw.dir) > 0.5 && off > sw.frame.Styles.UnitContext.Dp(16)
	if off < 0.3*sw.size() && !fast {
		sw.animateTo(0, nil)
		return
	}
	// out of the frame, then the new content in from the other side
	dir := sw.dir
	sw.animateTo(float32(-dir)*sw.size(), func() {
		sw.Swiped(sw.toward(dir))
		sw.setOffset(float32(dir) * sw.size())
		sw.animateTo(0, nil)
	})
}

// animateTo moves the content to the given offset in an animation, then
// calls the given function, if any.
func (sw *Swipe) animateTo(to float32, done func()) {
	fr := sw.frame
	from := fr.Geom.Swipe.Dim(sw.Dim)
	sw.done = done
	sw.anim++
	anim := sw.anim
	t := float32(0)
	fr.Animate(func(a *Animation) {
		if sw.anim != anim {
			a.Done = true
			return
		}
		t += a.Dt
		p := float32(1)
		if at := float32(DynamicsSettings.SwipeAnimationTime.Milliseconds()); t < at {
			p = t / at
		}
		p = 1 - (1-p)*(1-p)*(1-p) // ease out
		sw.setOffset(from + (to-from)*p)
		if p < 1 {
			return
		}
		a.Done = true
		if done := sw.done; done != nil {
			sw.done = nil
			done()
		}
	})
}

// swipeScroll handles the given scroll event for the swipes of the frame,
// before the frame scrolls with it, returning whether it took it: a swipe
// done by scroll events takes all of them.
func (fr *Frame) swipeScroll(e *events.MouseScroll) bool {
	for _, sw := range fr.swipes {
		if sw == nil {
			continue
		}
		gap := time.Since(sw.lastScroll) > swipeScrollGap
		sw.lastScroll = time.Now()
		if sw.ignoring && gap {
			sw.ignoring = false
		}
		if gap {
			sw.scrolled = math32.Vector2{}
			sw.deciding = !sw.active
		}
		switch {
		case sw.active && sw.scrolling:
			sw.move(-e.Delta.Dim(sw.Dim))
		case sw.ignoring:
		default:
			continue
		}
		e.SetHandled()
		return true
	}
	return false
}

// swipeScrollStart handles the given scroll event that the frame did not
// scroll with, which can start a swipe at the start of a series of them,
// if they are along it and not with a modifier key (as Shift, which
// scrolls sideways).
func (fr *Frame) swipeScrollStart(e *events.MouseScroll) {
	for _, sw := range fr.swipes {
		if sw == nil || !sw.deciding {
			continue
		}
		if e.HasAnyModifier(key.Shift, key.Alt, key.Control, key.Meta) {
			sw.deciding = false
			continue
		}
		sw.scrolled.SetAdd(e.Delta)
		if sw.scrolled.Length() < max(sw.resistance(), fr.Styles.UnitContext.Dp(4)) {
			continue
		}
		sw.deciding = false
		along := sw.scrolled.Dim(sw.Dim)
		if math32.Abs(along) < 2*math32.Abs(sw.scrolled.Dim(sw.Dim.Other())) || !sw.start(-along) {
			continue
		}
		sw.scrolling = true
		sw.move(-along)
		e.SetHandled()
		// the gesture ends when its scroll events stop
		fr.Animate(func(a *Animation) {
			if !sw.active || !sw.scrolling {
				a.Done = true
				return
			}
			if time.Since(sw.lastScroll) > swipeScrollGap {
				a.Done = true
				sw.ignoring = true // (the rest of its momentum, if any)
				sw.end()
			}
		})
		return
	}
}

// handleSwipeScroll handles the scroll events of the frame: for its swipes,
// as well as scrolling it.
func (fr *Frame) handleSwipeScroll(e events.Event) {
	if !fr.AbilityIs(abilities.ScrollableUnattended) && !fr.StateIs(states.Focused) && !fr.StateIs(states.Attended) {
		return
	}
	se := e.(*events.MouseScroll)
	if fr.hasSwipes() && fr.swipeScroll(se) {
		return
	}
	fr.scrollDelta(e)
	if !fr.hasSwipes() {
		return
	}
	if !e.IsHandled() {
		fr.swipeScrollStart(se)
		return
	}
	// scrolling up to the top does not go on to pull it down
	if sw := fr.swipes[slideDim(se.Delta)]; sw != nil && sw.Pull {
		sw.deciding = false
	}
}

// slideSwipeStart starts a swipe of the frame for the given start of a
// slide, if it has one along it that can start, returning whether it did.
// A swipe along a dimension in which the frame scrolls only starts if it
// is a pull, which can only start at the start of the scrolling.
func (fr *Frame) slideSwipeStart(e events.Event) bool {
	fr.slideSwipe = nil
	for _, sw := range fr.swipes {
		if sw != nil {
			sw.finish() // (before the animations of the frame stop)
		}
	}
	del := math32.FromPoint(e.StartDelta())
	d := slideDim(del)
	sw := fr.swipes[d]
	if sw == nil || (fr.HasScroll[d] && !sw.Pull) || !sw.start(del.Dim(d)) {
		return false
	}
	fr.slideSwipe = sw
	return true
}

// renderSwipe renders the indicator of a pull of the frame, as to refresh,
// in the space that its content left: a circle with an arc that grows with
// the pull, and is full when the pull is far enough to refresh.
func (fr *Frame) renderSwipe() {
	sw := fr.swipes[math32.Y]
	if sw == nil || !sw.Pull {
		return
	}
	off := fr.Geom.Swipe.Y
	if off <= 0 {
		return
	}
	uc := &fr.Styles.UnitContext
	r := uc.Dp(12)
	c := fr.Geom.Pos.Content.Add(math32.Vec2(0.5*fr.Geom.Size.Actual.Content.X, 0.5*off))
	c.Y = max(c.Y, fr.Geom.Pos.Content.Y+off-r-uc.Dp(4)) // (up to the content)
	prop := min(off/sw.pullDone(), 1)
	pc := &fr.Scene.Painter
	pc.Stroke.Color = nil
	pc.Fill.Color = colors.Scheme.SurfaceContainerHighest
	pc.Circle(c.X, c.Y, r+uc.Dp(6))
	pc.Draw()
	pc.Fill.Color = nil
	pc.Stroke.Color = colors.Scheme.Primary.Base
	pc.Stroke.Width.Dp(2.5)
	pc.Stroke.Width.ToDots(uc)
	start := float32(-math32.Pi / 2)
	pc.EllipticalArc(c.X, c.Y, r, r, 0, start, start+prop*1.8*math32.Pi)
	pc.Draw()
}
