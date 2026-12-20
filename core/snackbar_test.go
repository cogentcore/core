// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"testing"
	"time"

	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newBodyForSnackbar() *Body {
	b := NewBody()
	b.Styler(func(s *styles.Style) {
		s.Min.Set(units.Dp(300))
	})
	return b
}

func TestSnackbarCustom(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "text"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "button"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarButton("Refresh").RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "icon"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarIcon(icons.Close).RunSnackbar(b)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "button-icon"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		NewBody().AddSnackbarText("Files updated").AddSnackbarButton("Refresh").AddSnackbarIcon(icons.Close).RunSnackbar(b)
	})
}

func TestSnackbarMessage(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "message"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		MessageSnackbar(b, "New messages loaded")
	})
}

func TestSnackbarError(t *testing.T) {
	b := newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "no-error"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, nil)
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "error"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, errors.New("file not found"))
	})

	b = newBodyForSnackbar()
	AssertRender(t, b, filepath.Join("snackbar", "error-label"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		ErrorSnackbar(b, errors.New("file not found"), "Error loading page")
	})
}

// TestSnackbarTime tests that a snackbar is shown until its timeout, after
// which it is removed, and that a new snackbar replaces the one shown.
// A snackbar that is shown has no timeout, and the removal is waited for,
// so that the result does not depend on how fast the test runs.
func TestSnackbarTime(t *testing.T) {
	ptimeout := TimingSettings.SnackbarTimeout
	defer func() {
		TimingSettings.SnackbarTimeout = ptimeout
	}()
	for _, expired := range []bool{false, true} {
		name := "shown"
		TimingSettings.SnackbarTimeout = 0
		if expired {
			name = "expired"
			TimingSettings.SnackbarTimeout = time.Millisecond
		}
		b := newBodyForSnackbar()
		NewText(b).SetText(name)
		AssertRender(t, b, filepath.Join("snackbar", name), func() {
			b.AsyncLock()
			st := NewBody().AddSnackbarText("Test").RunSnackbar(b)
			b.AsyncUnlock()
			if expired {
				waitStageDeleted(b, st)
			}
		})
	}

	TimingSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("two")
	AssertRender(t, b, filepath.Join("snackbar", "two"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		MessageSnackbar(b, "Test One")
		MessageSnackbar(b, "Test Two")
	})
}

// waitStageDeleted waits until the given popup stage in the window of the
// given body has been deleted, as when its timeout has passed.
func waitStageDeleted(b *Body, st *Stage) {
	for {
		b.AsyncLock()
		deleted := st.Main == nil
		b.AsyncUnlock()
		if deleted {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// TestSnackbarClosedMenu tests that a snackbar whose context is in a menu
// that has been closed is shown in the window, instead of panicking.
func TestSnackbarClosedMenu(t *testing.T) {
	b := newBodyForSnackbar()
	NewText(b).SetText("closed menu")
	AssertRender(t, b, filepath.Join("snackbar", "closed-menu"), func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		menu := NewMenu(func(m *Scene, pos image.Point) {
			NewButton(m).SetText("Item")
		}, b, image.Point{})
		menu.Run()
		m := menu.Scene
		if !menu.ClosePopup() {
			t.Fatal("menu not closed")
		}
		ErrorSnackbar(m, errors.New("file not found"))
		top := b.Scene.Stage.popups.top()
		if top == nil || top.Type != SnackbarStage {
			t.Fatal("snackbar not shown in the window")
		}
	})
}

// snackbarStages returns the snackbar stages of the window of the given
// body, oldest first. Call with the async lock.
func snackbarStages(b *Body) []*Stage {
	var snacks []*Stage
	for _, st := range b.Scene.Stage.Main.popups.stack.Values {
		if st.Type == SnackbarStage {
			snacks = append(snacks, st)
		}
	}
	return snacks
}

// sourcedSnackbar runs a message snackbar whose source is its text, as
// if each one were made at a different place in the code.
func sourcedSnackbar(b *Body, text string) {
	NewBody().AddSnackbarText(text).newSnackbar(b, text).Run()
}

// TestSnackbarUpdate tests that a snackbar made at the same place in the
// code as one that is shown replaces it, as an update of it, as when
// zooming repeatedly, while one made at another place is stacked.
func TestSnackbarUpdate(t *testing.T) {
	ptimeout := TimingSettings.SnackbarTimeout
	defer func() { TimingSettings.SnackbarTimeout = ptimeout }()
	TimingSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("update")
	text := func(st *Stage) string { return st.Scene.Body.Child(0).(*Text).Text }
	RenderImage(b, func() {}, Locked(b, func() {
		MessageSnackbar(b, "Other")
		for i := range 5 {
			MessageSnackbar(b, fmt.Sprintf("Zoom %d", i))
		}
	}), Locked(b, func() {
		snacks := snackbarStages(b)
		require.Len(t, snacks, 2)
		assert.Equal(t, "Other", text(snacks[0]))
		assert.Equal(t, "Zoom 4", text(snacks[1]))
		for i := range 3 {
			NewBody().AddSnackbarText(fmt.Sprintf("Run %d", i)).RunSnackbar(b)
		}
		snacks = snackbarStages(b)
		require.Len(t, snacks, 3)
		assert.Equal(t, "Run 2", text(snacks[2]))
	}))
}

// TestSnackbarStack tests that snackbars are shown at the same time,
// stacked with the newest at the bottom, that they move down when one
// goes away, and that the oldest ones go away when they do not fit (#1508).
func TestSnackbarStack(t *testing.T) {
	ptimeout := TimingSettings.SnackbarTimeout
	defer func() { TimingSettings.SnackbarTimeout = ptimeout }()
	TimingSettings.SnackbarTimeout = 0
	b := newBodyForSnackbar()
	NewText(b).SetText("stack")
	RenderImage(b, func() {}, Locked(b, func() {
		for i := range 3 {
			sourcedSnackbar(b, fmt.Sprintf("Message %d", i))
		}
	}), Locked(b, func() {
		snacks := snackbarStages(b)
		require.Len(t, snacks, 3)
		bottom := b.Scene.SceneGeom.Bounds().Max.Y
		for i, st := range snacks {
			g := st.Scene.SceneGeom
			assert.LessOrEqual(t, g.Pos.Y+g.Size.Y, bottom, "in the scene")
			if i > 0 {
				prev := snacks[i-1].Scene.SceneGeom
				assert.LessOrEqual(t, prev.Pos.Y+prev.Size.Y, g.Pos.Y, "older above, not overlapping")
			}
		}
		newest := snacks[2].Scene.SceneGeom.Pos.Y
		middle := snacks[1].Scene.SceneGeom.Pos.Y
		snacks[2].ClosePopup()
		snacks = snackbarStages(b)
		require.Len(t, snacks, 2)
		assert.Equal(t, newest, snacks[1].Scene.SceneGeom.Pos.Y, "moved down")
		assert.Greater(t, snacks[0].Scene.SceneGeom.Pos.Y, middle-1-snacks[0].Scene.SceneGeom.Size.Y, "moved down")

		for i := range 40 {
			sourcedSnackbar(b, fmt.Sprintf("More %d", i))
		}
		snacks = snackbarStages(b)
		assert.Less(t, len(snacks), 40, "the oldest are gone")
		assert.Greater(t, len(snacks), 1)
		top := b.Scene.SceneGeom.Bounds().Min.Y
		for _, st := range snacks {
			assert.GreaterOrEqual(t, st.Scene.SceneGeom.Pos.Y, top, "in the scene")
		}
		assert.Equal(t, "More 39", snacks[len(snacks)-1].Scene.Body.Child(0).(*Text).Text, "the newest is kept")
	}))
}
