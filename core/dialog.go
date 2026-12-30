// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"log/slog"
	"reflect"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// RunDialog returns and runs a new [DialogStage] that does not take up
// the full window it is created in, in the context of the given widget.
// See [Body.NewDialog] to make a new dialog without running it.
func (bd *Body) RunDialog(ctx Widget) *Stage {
	return bd.NewDialog(ctx).Run()
}

// NewDialog returns a new [DialogStage] that does not take up the
// full window it is created in, in the context of the given widget.
// You must call [Stage.Run] to run the dialog; see [Body.RunDialog]
// for a version that automatically runs it.
func (bd *Body) NewDialog(ctx Widget) *Stage {
	ctx = nonNilContext(ctx)
	bd.dialogStyles()
	bd.Scene.Stage = newMainStage(DialogStage, bd.Scene)
	bd.Scene.Stage.SetModal(true)
	bd.Scene.Stage.SetContext(ctx)
	bd.Scene.Stage.Pos = ctx.ContextMenuPos(nil)
	return bd.Scene.Stage
}

// RunFullDialog returns and runs a new [DialogStage] that takes up the full
// window it is created in, in the context of the given widget.
// See [Body.NewFullDialog] to make a full dialog without running it.
func (bd *Body) RunFullDialog(ctx Widget) *Stage {
	return bd.NewFullDialog(ctx).Run()
}

// NewFullDialog returns a new [DialogStage] that takes up the full
// window it is created in, in the context of the given widget.
// You must call [Stage.Run] to run the dialog; see [Body.RunFullDialog]
// for a version that automatically runs it.
func (bd *Body) NewFullDialog(ctx Widget) *Stage {
	bd.dialogStyles()
	bd.Scene.Stage = newMainStage(DialogStage, bd.Scene)
	bd.Scene.Stage.SetModal(true)
	bd.Scene.Stage.SetContext(ctx)
	bd.Scene.Stage.SetFullWindow(true)
	return bd.Scene.Stage
}

// RunWindowDialog returns and runs a new [DialogStage] that is placed in
// a new system window on multi-window platforms, in the context of the given widget.
// See [Body.NewWindowDialog] to make a dialog window without running it.
func (bd *Body) RunWindowDialog(ctx Widget) *Stage {
	return bd.NewWindowDialog(ctx).Run()
}

// NewWindowDialog returns a new [DialogStage] that is placed in
// a new system window on multi-window platforms, in the context of the given widget.
// You must call [Stage.Run] to run the dialog; see [Body.RunWindowDialog]
// for a version that automatically runs it. As with [Body.NewWindow], its
// window is [Stage.Borderless] by default if the body has a top bar (see
// [Body.AddTopBar]) at this point.
func (bd *Body) NewWindowDialog(ctx Widget) *Stage {
	bd.NewFullDialog(ctx)
	bd.Scene.Stage.SetNewWindow(true)
	bd.Scene.Stage.SetBorderless(!bd.Scene.Bars.Top.isEmpty())
	return bd.Scene.Stage
}

// RecycleDialog looks for a dialog with the given data. If it
// finds it, it shows it and returns true. Otherwise, it returns false.
// See [RecycleMainWindow] for a non-dialog window version.
func RecycleDialog(data any) bool {
	rw, got := dialogRenderWindows.findData(data)
	if !got {
		return false
	}
	rw.Raise()
	return true
}

// MessageDialog opens a new Dialog displaying the given message
// in the context of the given widget. An optional title can be provided.
func MessageDialog(ctx Widget, message string, title ...string) {
	ttl := ""
	if len(title) > 0 {
		ttl = title[0]
	}
	d := NewBody(ttl)
	NewText(d).SetType(TextSupporting).SetText(message)
	d.AddOKOnly().RunDialog(ctx)
}

// ErrorDialog opens a new dialog displaying the given error
// in the context of the given widget. An optional title can
// be provided; if it is not, the title will default to
// "There was an error". If the given error is nil, no dialog
// is created.
func ErrorDialog(ctx Widget, err error, title ...string) {
	if err == nil {
		return
	}
	ttl := "There was an error"
	if len(title) > 0 {
		ttl = title[0]
	}
	// we need to get [errors.CallerInfo] at this level
	slog.Error(ttl + ": " + err.Error() + " | " + errors.CallerInfo())
	d := NewBody(ttl)
	NewText(d).SetType(TextSupporting).SetText(err.Error())
	d.AddOKOnly().RunDialog(ctx)
}

// AddOK adds an OK button to the given parent widget (typically in
// [Body.AddBottomBar]), connecting to [keymap.Accept]. Clicking on
// the OK button automatically results in the dialog being closed;
// you can add your own [WidgetBase.OnClick] listener to do things
// beyond that. Also see [Body.AddOKOnly].
func (bd *Body) AddOK(parent Widget) *Button {
	bt := NewButton(parent).SetText("OK")
	bt.OnFinal(events.Click, func(e events.Event) { // then close
		e.SetHandled() // otherwise propagates to dead elements
		bd.Close()
	})
	bd.Scene.OnFirst(events.KeyChord, func(e events.Event) {
		kf := keymap.Of(e.KeyChord())
		if kf == keymap.Accept {
			e.SetHandled()
			bt.Send(events.Click, e)
		}
	})
	return bt
}

// AddOKOnly adds an OK button to the bottom bar of the [Body] through
// [Body.AddBottomBar], connecting to [keymap.Accept]. Clicking on the
// OK button automatically results in the dialog being closed. Also see
// [Body.AddOK].
func (bd *Body) AddOKOnly() *Body {
	bd.AddBottomBar(func(bar *Frame) { bd.AddOK(bar) })
	return bd
}

// AddCancel adds a cancel button to the given parent widget
// (typically in [Body.AddBottomBar]), connecting to [keymap.Abort].
// Clicking on the cancel button automatically results in the dialog
// being closed; you can add your own [WidgetBase.OnClick] listener
// to do things beyond that.
func (bd *Body) AddCancel(parent Widget) *Button {
	bt := NewButton(parent).SetType(ButtonOutlined).SetText("Cancel")
	bt.OnClick(func(e events.Event) {
		e.SetHandled() // otherwise propagates to dead elements
		bd.Close()
	})
	abort := func(e events.Event) {
		kf := keymap.Of(e.KeyChord())
		if kf == keymap.Abort {
			e.SetHandled()
			bt.Send(events.Click, e)
			bd.Close()
		}
	}
	bd.OnFirst(events.KeyChord, abort)
	bt.OnFirst(events.KeyChord, abort)
	return bt
}

// Close closes the [Stage] associated with this [Body] (typically for dialogs).
func (bd *Body) Close() {
	bd.Scene.Close()
}

// dialogStyles sets default stylers for dialog bodies.
// It is automatically called in [Body.NewDialog].
func (bd *Body) dialogStyles() {
	bd.Scene.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Color = colors.Scheme.OnSurface
		if !bd.Scene.Stage.NewWindow && !bd.Scene.Stage.FullWindow {
			s.Padding.Set(units.Dp(24))
			s.Border.Radius = styles.BorderRadiusLarge
			s.BoxShadow = styles.BoxShadow3()
			s.Background = colors.Scheme.SurfaceContainerLow
		}
	})
}

// nonNilContext returns a non-nil context widget, falling back on the top
// scene of the current window.
func nonNilContext(ctx Widget) Widget {
	if !reflectx.IsNil(reflect.ValueOf(ctx)) {
		return ctx
	}
	return getCurrentRenderWindow().mains.top().Scene
}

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
		SetTimeout(DynamicsSettings.SnackbarTimeout)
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
