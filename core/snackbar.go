// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"log/slog"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// RunSnackbar returns and runs a new [SnackbarStage] in the context
// of the given widget. See [Body.NewSnackbar] to make a snackbar without running it.
// A snackbar replaces any snackbar shown from the same place in the code
// (see [Body.NewSnackbar]).
//
//goscript:callsite
func (bd *Body) RunSnackbar(ctx Widget) *Stage {
	return bd.newSnackbar(ctx, tree.AutoPlanName(2)).Run()
}

// NewSnackbar returns a new [SnackbarStage] in the context
// of the given widget. You must call [Stage.Run] to run the
// snackbar; see [Body.RunSnackbar] for a version that
// automatically runs it.
//
// The snackbar is an update of any snackbar still shown that was made
// at the same place in the code (file and line of the call), which it
// replaces, as a zoom level snackbar does when zooming repeatedly.
// Snackbars made at different places are stacked, with the newest at
// the bottom.
//
//goscript:callsite
func (bd *Body) NewSnackbar(ctx Widget) *Stage {
	return bd.newSnackbar(ctx, tree.AutoPlanName(2))
}

// newSnackbar returns a new [SnackbarStage] made at the given source
// location, as [tree.AutoPlanName] gives it.
func (bd *Body) newSnackbar(ctx Widget, source string) *Stage {
	ctx = nonNilContext(ctx)
	bd.snackbarStyles()
	bd.Scene.Stage = NewPopupStage(SnackbarStage, bd.Scene, ctx).
		SetTimeout(TimingSettings.SnackbarTimeout)
	bd.Scene.Stage.source = source
	return bd.Scene.Stage
}

// MessageSnackbar opens a [SnackbarStage] displaying the given message
// in the context of the given widget. It replaces any snackbar shown
// from the same place in the code (see [Body.NewSnackbar]).
//
//goscript:callsite
func MessageSnackbar(ctx Widget, message string) {
	messageSnackbar(ctx, message, tree.AutoPlanName(2))
}

// messageSnackbar runs a message snackbar made at the given source location.
func messageSnackbar(ctx Widget, message, source string) {
	NewBody().AddSnackbarText(message).newSnackbar(ctx, source).Run()
}

// ErrorSnackbar opens a [SnackbarStage] displaying the given error
// in the context of the given widget. Optional label text can be
// provided; if it is not, the label text will default to "Error".
// If the given error is nil, no snackbar is created.
// It replaces any snackbar shown from the same place in the code
// (see [Body.NewSnackbar]).
//
//goscript:callsite
func ErrorSnackbar(ctx Widget, err error, label ...string) {
	if err == nil {
		return
	}
	lbl := "Error"
	if len(label) > 0 {
		lbl = label[0]
	}
	text := lbl + ": " + err.Error()
	// we need to get [errors.CallerInfo] at this level
	slog.Error(text + " | " + errors.CallerInfo())
	messageSnackbar(ctx, text, tree.AutoPlanName(2))
}

// snackbarStyles sets default stylers for snackbar bodies.
// It is automatically called in [Body.NewSnackbar].
func (bd *Body) snackbarStyles() {
	bd.Styler(func(s *styles.Style) {
		s.Direction = styles.Row
		s.Overflow.Set(styles.OverflowVisible) // key for avoiding sizing errors when re-rendering with small pref size
		s.Border.Radius = styles.BorderRadiusExtraSmall
		s.Padding.SetHorizontal(units.Dp(16))
		s.Background = colors.Scheme.InverseSurface
		s.Color = colors.Scheme.InverseOnSurface
		// we go on top of things so we want no margin background
		s.FillMargin = false
		s.Align.Content = styles.Center
		s.Align.Items = styles.Center
		s.Gap.X.Dp(12)
		s.Grow.Set(1, 0)
		s.Min.Y.Dp(48)
		s.Min.X.SetCustom(func(uc *units.Context) float32 {
			return min(uc.Em(20), uc.Vw(70))
		})
	})
	bd.Scene.Styler(func(s *styles.Style) {
		s.Background = nil
		s.Border.Radius = styles.BorderRadiusExtraSmall
		s.BoxShadow = styles.BoxShadow3()
	})
}

// AddSnackbarText adds a snackbar [Text] with the given text.
func (bd *Body) AddSnackbarText(text string) *Body {
	tx := NewText(bd).SetText(text).SetType(TextBodyMedium)
	tx.Styler(func(s *styles.Style) {
		s.SetTextWrap(false)
		if s.Is(states.Selected) {
			s.Color = colors.Scheme.Select.OnContainer
		}
	})
	return bd
}

// AddSnackbarButton adds a snackbar button with the given text and optional OnClick
// event handler. Only the first of the given event handlers is used, and the
// snackbar is automatically closed when the button is clicked regardless of
// whether there is an event handler passed.
func (bd *Body) AddSnackbarButton(text string, onClick ...func(e events.Event)) *Body {
	NewStretch(bd)
	bt := NewButton(bd).SetType(ButtonText).SetText(text)
	bt.Styler(func(s *styles.Style) {
		s.Color = colors.Scheme.InversePrimary
	})
	bt.OnClick(func(e events.Event) {
		if len(onClick) > 0 {
			onClick[0](e)
		}
		bd.Scene.Stage.ClosePopup()
	})
	return bd
}

// AddSnackbarIcon adds a snackbar icon button with the given icon and optional
// OnClick event handler. Only the first of the given event handlers is used, and the
// snackbar is automatically closed when the button is clicked regardless of whether
// there is an event handler passed.
func (bd *Body) AddSnackbarIcon(icon icons.Icon, onClick ...func(e events.Event)) *Body {
	ic := NewButton(bd).SetType(ButtonAction).SetIcon(icon)
	ic.Styler(func(s *styles.Style) {
		s.Color = colors.Scheme.InverseOnSurface
	})
	ic.OnClick(func(e events.Event) {
		if len(onClick) > 0 {
			onClick[0](e)
		}
		bd.Scene.Stage.ClosePopup()
	})
	return bd
}
