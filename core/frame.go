// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"log/slog"
	"time"
	"unicode"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core/layout"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/parse/complete"
	"cogentcore.org/core/tree"
)

// Frame is the primary node type responsible for organizing the sizes
// and positions of child widgets. It also renders the standard box model.
// All collections of widgets should generally be contained within a [Frame];
// otherwise, the parent widget must take over responsibility for positioning.
// Frames automatically can add scrollbars depending on the [styles.Style.Overflow].
//
// For a [styles.Grid] frame, the [styles.Style.Columns] property should
// generally be set to the desired number of columns, from which the number of rows
// is computed; otherwise, it uses the square root of number of
// elements.
type Frame struct {
	WidgetBase

	// StackTop, for a [styles.Stacked] frame, is the index of the node to use
	// as the top of the stack. Only the node at this index is rendered; if it is
	// not a valid index, nothing is rendered.
	StackTop int

	// LayoutStackTopOnly is whether to only layout the top widget
	// (specified by [Frame.StackTop]) for a [styles.Stacked] frame.
	// The other children are also not updated or styled by updates
	// of the tree (such as [WidgetBase.Update]) until they are on top.
	// This is appropriate for widgets such as [Tabs], which do a full
	// update on stack changes, but not for widgets such as [Switch]es
	// which don't.
	LayoutStackTopOnly bool

	// FrColumns is whether the columns of a [styles.Grid] frame whose
	// columns all grow are sized as the fr tracks of CSS: each is its share
	// of the width by its grow, or the min-content width of its cells if
	// that is more, and the preferred widths of the cells do not count.
	// Otherwise, the columns start at the preferred widths of their cells.
	FrColumns bool `set:"-" display:"-"`

	// FrLastRow is whether the last row of a [styles.Grid] frame is
	// flexible and the others are sized by their content, as for a
	// grid-template-rows of auto rows and a last one of 1fr in CSS: the
	// extra height of a cell that spans rows (beyond that of the rows) is
	// in the last row that it spans, not in all of them (as the image of
	// a story of npr.org beside its title, whose rows stay together).
	FrLastRow bool `set:"-" display:"-"`

	// TableSpans is whether the cells of a [styles.Grid] frame span its
	// columns and rows as those of an HTML table do: a cell is placed in
	// the first free column of its row, and the columns that it spans can
	// overlap cells that span rows from above, over which it is painted;
	// and the extra height of a cell that spans rows (beyond that of the
	// rows) goes to them in proportion to their heights, or to the last
	// of them if they are all empty.
	TableSpans bool `set:"-" display:"-"`

	// SizesAbsolute is whether the frame is the root of a document, as the
	// frame that htmlcore reads HTML into: the containing block of its
	// absolute widgets that are not in a positioned widget, as the viewport
	// of a page in a browser, and, in each dimension in which it does not
	// scroll, sized to contain them, as an iframe sized to its page (see
	// [WidgetBase.addOutOfFlowExtent]). Elsewhere, as in CSS, absolute
	// widgets take no space, and only extend the area that a frame that
	// they are in scrolls. This is for HTML whose parts can all be
	// absolute, as an email laid out as a printed page, so that it is as
	// tall as its page, before what is after it.
	SizesAbsolute bool `set:"-" display:"-"`

	// layout contains implementation state info for doing layout
	layout layout.Container

	// HasScroll is whether scrollbars exist for each dimension.
	HasScroll [2]bool `edit:"-" copier:"-" json:"-" xml:"-" set:"-"`

	// Scrolls are the scroll bars, which are fully managed as needed.
	Scrolls [2]*Slider `copier:"-" json:"-" xml:"-" set:"-"`

	// pendingScroll is the scroll position set by [Frame.RestoreScroll]
	// before the frame had its scrollbars, applied once it is laid out.
	pendingScroll *math32.Vector2

	// swipes are the swipe gestures of the frame along each dimension,
	// if any (see [Frame.SetSwipe]).
	swipes [2]*Swipe

	// slideSwipe is the swipe done by the slide in progress, if any.
	slideSwipe *Swipe

	// handleKeyNav indicates whether this frame should handle keyboard
	// navigation events using the default handlers. Set to false to allow
	// custom event handling.
	handleKeyNav bool

	// accumulated name to search for when keys are typed
	focusName string

	// time of last focus name event; for timeout
	focusNameTime time.Time

	// last element focused on; used as a starting point if name is the same
	focusNameLast tree.Node
}

func (fr *Frame) Init() {
	fr.WidgetBase.Init()
	fr.handleKeyNav = true
	fr.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.ScrollableUnattended)
	})
	fr.FinalStyler(func(s *styles.Style) {
		// we only enable, not disable, since some other widget like Slider may want to enable
		if s.Overflow.X == styles.OverflowAuto || s.Overflow.Y == styles.OverflowAuto {
			s.SetAbilities(true, abilities.Scrollable)
			if touchScrolls() {
				s.SetAbilities(true, abilities.Slideable)
			}
		}
		if fr.hasSwipes() && touchScrolls() {
			s.SetAbilities(true, abilities.Slideable)
		}
	})
	fr.OnFinal(events.KeyChord, func(e events.Event) {
		if !fr.handleKeyNav {
			return
		}
		kf := keymap.Of(e.KeyChord())
		if DebugSettings.KeyEventTrace {
			slog.Info("Layout KeyInput", "widget", fr, "keyFunction", kf)
		}
		if kf == keymap.Abort {
			if fr.Scene.Stage.closePopupAndBelow() {
				e.SetHandled()
			}
			return
		}
		em := fr.Events()
		if em == nil {
			return
		}
		// the frame itself, also with a quiet focus; not with Shift, which
		// selects, or goes to the next or previous tab (see [keymap.OfFallback])
		if em.focus == fr.This && !e.HasAnyModifier(key.Shift) && fr.scrollKey(kf) {
			e.SetHandled()
			return
		}
		grid := fr.Styles.Display == styles.Grid
		if fr.Styles.Direction == styles.Row || grid {
			switch kf {
			case keymap.MoveRight:
				if fr.focusNextChild(false) {
					e.SetHandled()
				}
				return
			case keymap.MoveLeft:
				if fr.focusPreviousChild(false) {
					e.SetHandled()
				}
				return
			}
		}
		if fr.Styles.Direction == styles.Column || grid {
			switch kf {
			case keymap.MoveDown:
				if fr.focusNextChild(true) {
					e.SetHandled()
				}
				return
			case keymap.MoveUp:
				if fr.focusPreviousChild(true) {
					e.SetHandled()
				}
				return
			case keymap.PageDown:
				if tree.IsNil(em.focus) { // scrolls instead (see [Events.scrollUnfocused])
					return
				}
				proc := false
				for st := 0; st < TimingSettings.LayoutPageSteps; st++ {
					if !fr.focusNextChild(true) {
						break
					}
					proc = true
				}
				if proc {
					e.SetHandled()
				}
				return
			case keymap.PageUp:
				if tree.IsNil(em.focus) { // scrolls instead (see [Events.scrollUnfocused])
					return
				}
				proc := false
				for st := 0; st < TimingSettings.LayoutPageSteps; st++ {
					if !fr.focusPreviousChild(true) {
						break
					}
					proc = true
				}
				if proc {
					e.SetHandled()
				}
				return
			}
		}
		fr.focusOnName(e)
	})
	fr.On(events.Scroll, fr.handleSwipeScroll)
	// We treat slide events on frames as scroll events on mobile.
	prevVels := []math32.Vector2{}
	fr.On(events.SlideStart, func(e events.Event) {
		if !touchScrolls() {
			return
		}
		if fr.slideSwipeStart(e) {
			return
		}

		// Stop any existing scroll animations for this frame.
		for _, anim := range fr.Scene.Animations {
			if anim.Widget.This == fr.This {
				anim.Done = true
			}
		}
	})
	fr.On(events.SlideMove, func(e events.Event) {
		if !touchScrolls() {
			return
		}
		if sw := fr.slideSwipe; sw != nil {
			sw.move(math32.FromPoint(e.PrevDelta()).Dim(sw.Dim))
			return
		}

		// We must negate the delta for "natural" scrolling behavior.
		del := math32.FromPoint(e.PrevDelta()).Negate()
		fr.scrollDelta(events.NewScroll(e.WindowPos(), del, e.Modifiers()))

		time := float32(e.SincePrev().Seconds()) * 1000
		vel := del.DivScalar(time)
		if len(prevVels) >= 3 {
			prevVels = append(prevVels[1:], vel)
		} else {
			prevVels = append(prevVels, vel)
		}
	})
	fr.On(events.SlideStop, func(e events.Event) {
		if !touchScrolls() {
			return
		}
		if sw := fr.slideSwipe; sw != nil {
			fr.slideSwipe = nil
			sw.end()
			return
		}

		// If we have enough velocity over the last few slide events,
		// we continue scrolling in an animation while slowly decelerating
		// for a smoother experience.
		if len(prevVels) == 0 {
			return
		}
		vel := math32.Vector2{}
		for _, vi := range prevVels {
			vel.SetAdd(vi)
		}
		vel.SetDivScalar(float32(len(prevVels)))
		prevVels = prevVels[:0] // reset for next scroll

		if vel.Length() < 1 {
			return
		}
		i := 0
		t := float32(0)
		fr.Animate(func(a *Animation) {
			t += a.Dt
			// See https://medium.com/@esskeetit/scrolling-mechanics-of-uiscrollview-142adee1142c
			vel.SetMulScalar(math32.Pow(0.998, a.Dt)) // TODO: avoid computing Pow each time?
			dx := vel.MulScalar(a.Dt)
			fr.scrollDelta(events.NewScroll(e.WindowPos(), dx, e.Modifiers()))
			i++
			if t > 2000 {
				a.Done = true
			}
		})
	})
}

func (fr *Frame) Style() {
	fr.WidgetBase.Style()
	for d := math32.X; d <= math32.Y; d++ {
		if fr.HasScroll[d] && fr.Scrolls[d] != nil {
			fr.Scrolls[d].Style()
		}
	}
}

func (fr *Frame) Destroy() {
	for d := math32.X; d <= math32.Y; d++ {
		fr.deleteScroll(d)
	}
	fr.WidgetBase.Destroy()
}

// deleteScroll deletes scrollbar along given dimesion.
func (fr *Frame) deleteScroll(d math32.Dims) {
	if fr.Scrolls[d] == nil {
		return
	}
	sb := fr.Scrolls[d]
	sb.This.Destroy()
	fr.Scrolls[d] = nil
}

func (fr *Frame) RenderChildren() {
	if fr.Styles.Display == styles.Stacked {
		wb := fr.StackTopWidget()
		if wb != nil {
			wb.This.(Widget).RenderWidget()
		}
		return
	}
	fr.renderChildren() // in the order of their positions and z-index
}

func (fr *Frame) RenderWidget() {
	if fr.StartRender() {
		fr.This.(Widget).Render()
		fr.RenderChildren()
		fr.renderParts()
		fr.renderSwipe()
		fr.RenderScrolls()
		fr.EndRender()
		fr.renderOutOfFlowChildren()
	}
}

// childWithFocus returns a direct child of this layout that either is the
// current window focus item, or contains that focus item (along with its
// index) -- nil, -1 if none.
func (fr *Frame) childWithFocus() (Widget, int) {
	em := fr.Events()
	if em == nil {
		return nil, -1
	}
	var foc Widget
	focIndex := -1
	fr.ForWidgetChildren(func(i int, cw Widget, cwb *WidgetBase) bool {
		if cwb.ContainsFocus() {
			foc = cw
			focIndex = i
			return tree.Break
		}
		return tree.Continue
	})
	return foc, focIndex
}

// focusNextChild attempts to move the focus into the next layout child
// (with wraparound to start); returns true if successful.
// if updn is true, then for Grid layouts, it moves down to next row
// instead of just the sequentially next item.
func (fr *Frame) focusNextChild(updn bool) bool {
	sz := len(fr.Children)
	if sz <= 1 {
		return false
	}
	foc, idx := fr.childWithFocus()
	if foc == nil {
		// fmt.Println("no child foc")
		return false
	}
	em := fr.Events()
	if em == nil {
		return false
	}
	cur := em.focus
	nxti := idx + 1
	if fr.Styles.Display == styles.Grid && updn {
		nxti = idx + fr.Styles.Columns
	}
	did := false
	if nxti < sz {
		nx := fr.Child(nxti).(Widget)
		did = em.focusOnOrNext(nx)
	} else {
		nx := fr.Child(0).(Widget)
		did = em.focusOnOrNext(nx)
	}
	if !did || em.focus == cur {
		return false
	}
	return true
}

// focusPreviousChild attempts to move the focus into the previous layout child
// (with wraparound to end); returns true if successful.
// If updn is true, then for Grid layouts, it moves up to next row
// instead of just the sequentially next item.
func (fr *Frame) focusPreviousChild(updn bool) bool {
	sz := len(fr.Children)
	if sz <= 1 {
		return false
	}
	foc, idx := fr.childWithFocus()
	if foc == nil {
		return false
	}
	em := fr.Events()
	if em == nil {
		return false
	}
	cur := em.focus
	nxti := idx - 1
	if fr.Styles.Display == styles.Grid && updn {
		nxti = idx - fr.Styles.Columns
	}
	did := false
	if nxti >= 0 {
		did = em.focusOnOrPrev(fr.Child(nxti).(Widget))
	} else {
		did = em.focusOnOrPrev(fr.Child(sz - 1).(Widget))
	}
	if !did || em.focus == cur {
		return false
	}
	return true
}

// focusOnName processes key events to look for an element starting with given name
func (fr *Frame) focusOnName(e events.Event) bool {
	kf := keymap.Of(e.KeyChord())
	if DebugSettings.KeyEventTrace {
		slog.Info("Layout FocusOnName", "widget", fr, "keyFunction", kf)
	}
	delay := e.Time().Sub(fr.focusNameTime)
	fr.focusNameTime = e.Time()
	if kf == keymap.FocusNext { // tab means go to next match -- don't worry about time
		if fr.focusName == "" || delay > TimingSettings.LayoutFocusNameTabTime {
			fr.focusName = ""
			fr.focusNameLast = nil
			return false
		}
	} else {
		if delay > TimingSettings.LayoutFocusNameTimeout {
			fr.focusName = ""
		}
		if !unicode.IsPrint(e.KeyRune()) || e.Modifiers() != 0 {
			return false
		}
		sr := string(e.KeyRune())
		if fr.focusName == sr {
			// re-search same letter
		} else {
			fr.focusName += sr
			fr.focusNameLast = nil // only use last if tabbing
		}
	}
	// e.SetHandled()
	// fmt.Printf("searching for: %v  last: %v\n", ly.FocusName, ly.FocusNameLast)
	focel := childByLabelCanFocus(fr, fr.focusName, fr.focusNameLast)
	if focel != nil {
		em := fr.Events()
		if em != nil {
			em.setFocus(focel.(Widget)) // this will also scroll by default!
		}
		fr.focusNameLast = focel
		return true
	}
	if fr.focusNameLast == nil {
		fr.focusName = "" // nothing being found
	}
	fr.focusNameLast = nil // start over
	return false
}

// childByLabelCanFocus uses breadth-first search to find
// the first focusable element within the layout whose Label (using
// [ToLabel]) matches the given name using [complete.IsSeedMatching].
// If after is non-nil, it only finds after that element.
func childByLabelCanFocus(fr *Frame, name string, after tree.Node) tree.Node {
	gotAfter := false
	completions := []complete.Completion{}
	fr.WalkDownBreadth(func(n tree.Node) bool {
		if n == fr.This { // skip us
			return tree.Continue
		}
		wb := AsWidget(n)
		if wb == nil || !wb.CanFocus() { // don't go any further
			return tree.Continue
		}
		if after != nil && !gotAfter {
			if n == after {
				gotAfter = true
			}
			return tree.Continue // skip to next
		}
		completions = append(completions, complete.Completion{
			Text: labels.ToLabel(n),
			Doc:  n.AsTree().PathFrom(fr),
		})
		return tree.Continue
	})
	matches := complete.MatchSeedCompletion(completions, name)
	if len(matches) > 0 {
		return fr.FindPath(matches[0].Doc)
	}
	return nil
}

// Stretch and Space: spacing elements

// Stretch adds a stretchy element that grows to fill all
// available space. You can set [styles.Style.Grow] to change
// how much it grows relative to other growing elements.
// It does not render anything.
type Stretch struct {
	WidgetBase
}

func (st *Stretch) Init() {
	st.WidgetBase.Init()
	st.Styler(func(s *styles.Style) {
		s.RenderBox = false
		s.Min.X.Ch(1)
		s.Min.Y.Em(1)
		s.Grow.Set(1, 1)
	})
}

// Space is a fixed size blank space, with
// a default width of 1ch and a height of 1em.
// You can set [styles.Style.Min] to change its size.
// It does not render anything.
type Space struct {
	WidgetBase
}

func (sp *Space) Init() {
	sp.WidgetBase.Init()
	sp.Styler(func(s *styles.Style) {
		s.RenderBox = false
		s.Min.X.Ch(1)
		s.Min.Y.Em(1)
		s.ZeroSpace()
	})
}

// Separator draws a separator line. It goes in the direction
// specified by [styles.Style.Direction].
type Separator struct {
	WidgetBase
}

func (sp *Separator) Init() {
	sp.WidgetBase.Init()
	sp.Styler(func(s *styles.Style) {
		s.Align.Self = styles.Center
		s.Justify.Self = styles.Center
		s.Background = colors.Scheme.OutlineVariant
	})
	sp.FinalStyler(func(s *styles.Style) {
		if s.Direction == styles.Row {
			s.Grow.Set(1, 0)
			s.Min.Y.Dp(1)
			s.Margin.SetHorizontal(units.Dp(6))
		} else {
			s.Grow.Set(0, 1)
			s.Min.X.Dp(1)
			s.Margin.SetVertical(units.Dp(6))
		}
	})
}

// Collapser is a widget that can be collapsed or expanded by a user.
// The [Collapser.Summary] is always visible, and the [Collapser.Details]
// are only visible when the [Collapser] is expanded with [Collapser.Open]
// equal to true.
//
// You can directly add any widgets to the [Collapser.Summary] and [Collapser.Details]
// by specifying one of them as the parent in calls to New{WidgetName}.
// Collapser is similar to HTML's <details> and <summary> tags.
type Collapser struct {
	Frame

	// Open is whether the collapser is currently expanded. It defaults to false.
	Open bool

	// Summary is the part of the collapser that is always visible.
	Summary *Frame `set:"-"`

	// Details is the part of the collapser that is only visible when
	// the collapser is expanded.
	Details *Frame `set:"-"`
}

func (cl *Collapser) Init() {
	cl.Frame.Init()

	cl.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 0)
	})
}

func (cl *Collapser) OnAdd() {
	cl.Frame.OnAdd()

	cl.Summary = NewFrame(cl)
	cl.Summary.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Align.Content = styles.Center
		s.Align.Items = styles.Center
		s.Gap.X.Em(0.1)
	})

	toggle := NewSwitch(cl.Summary).SetType(SwitchCheckbox).SetIconOn(icons.KeyboardArrowDown).SetIconOff(icons.KeyboardArrowRight)
	toggle.SetName("toggle")
	Bind(&cl.Open, toggle)
	toggle.Styler(func(s *styles.Style) {
		s.Color = colors.Scheme.Primary.Base
		s.Padding.Zero()
	})
	toggle.OnChange(func(e events.Event) {
		cl.Update()
	})

	cl.Details = NewFrame(cl)
	cl.Details.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Direction = styles.Column
	})
	cl.Details.Updater(func() {
		cl.Details.SetState(cl.Open, states.Displayable)
	})
}
