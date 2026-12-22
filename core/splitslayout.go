// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/sharedfile"
	"cogentcore.org/core/system"
)

// SplitsLayout is a layout of a [Splits]: its [SplitsTiles] and the
// proportions of its splits, which can be named, as in [Splits.Layouts],
// and is saved for each screen with [Splits.SaveName].
type SplitsLayout struct {

	// Name is the name of the layout, for the named layouts
	// that the user can choose.
	Name string

	// Tiles are the [Splits.Tiles] of the layout; if there are none,
	// the tiles are not changed.
	Tiles []SplitsTiles `json:",omitempty"`

	// TileSplits are the [Splits.TileSplits] of the layout.
	TileSplits []float32 `json:",omitempty"`

	// SubSplits are the [Splits.SubSplits] of the layout.
	SubSplits [][]float32 `json:",omitempty"`

	// Splits, if there are no TileSplits, are the split proportions
	// for each child, as for [Splits.SetSplits], which is simpler
	// to specify for named layouts.
	Splits []float32 `json:",omitempty"`

	// Collapsed are the sizes of the collapsed splits before they
	// were collapsed, to expand them to.
	Collapsed []CollapsedSplit `json:",omitempty"`
}

// CollapsedSplit is the size of a collapsed split before it was
// collapsed, in a [SplitsLayout].
type CollapsedSplit struct {

	// Tile is the index of the tile whose SubSplits it is in,
	// or -1 for the TileSplits.
	Tile int

	// Index is the index of the split in the TileSplits or SubSplits.
	Index int

	// Size is the size of the split before it was collapsed.
	Size float32
}

// Layout returns the current layout of the splits, with the name of the
// current named layout, if any.
func (sl *Splits) Layout() SplitsLayout {
	sl.updateSplits()
	l := SplitsLayout{Name: sl.layoutName}
	l.Tiles = slices.Clone(sl.Tiles)
	l.TileSplits = slices.Clone(sl.TileSplits)
	for _, ss := range sl.SubSplits {
		l.SubSplits = append(l.SubSplits, slices.Clone(ss))
	}
	for slot, v := range sl.collapsed {
		l.Collapsed = append(l.Collapsed, CollapsedSplit{slot.tile, slot.index, v})
	}
	slices.SortFunc(l.Collapsed, func(a, b CollapsedSplit) int {
		if a.Tile != b.Tile {
			return a.Tile - b.Tile
		}
		return a.Index - b.Index
	})
	return l
}

// SetLayout sets the layout of the splits to the given one. Call
// [WidgetBase.Update] after it if it changes the tiles, as the handles
// are made for them then.
func (sl *Splits) SetLayout(l SplitsLayout) *Splits {
	sl.layoutName = l.Name
	if len(l.Tiles) > 0 {
		sl.Tiles = slices.Clone(l.Tiles)
	}
	sl.updateSplits()
	switch {
	case len(l.TileSplits) == len(sl.TileSplits):
		copy(sl.TileSplits, l.TileSplits)
		for i, ss := range sl.SubSplits {
			if i < len(l.SubSplits) && len(l.SubSplits[i]) == len(ss) {
				copy(ss, l.SubSplits[i])
			}
		}
	case len(l.Splits) > 0:
		sl.SetSplits(l.Splits...)
	}
	sl.collapsed = nil
	for _, c := range l.Collapsed {
		if c.Tile >= len(sl.Tiles) || (c.Tile < 0 && c.Index >= len(sl.TileSplits)) || (c.Tile >= 0 && c.Index >= len(sl.SubSplits[c.Tile])) {
			continue
		}
		if sl.collapsed == nil {
			sl.collapsed = map[splitSlot]float32{}
		}
		sl.collapsed[splitSlot{c.Tile, c.Index}] = c.Size
	}
	sl.updateSplits()
	sl.NeedsLayout()
	return sl
}

// LayoutName returns the name of the current named layout, if any:
// the one last chosen with [Splits.ApplyLayout].
func (sl *Splits) LayoutName() string {
	return sl.layoutName
}

// AllLayouts returns the named layouts that the user can choose: the
// [Splits.Layouts] and those that the user saved with
// [Splits.SaveLayoutAs], which replace any of the Layouts with the same
// name.
func (sl *Splits) AllLayouts() []SplitsLayout {
	all := slices.Clone(sl.Layouts)
	for _, l := range sl.savedSplits().Layouts {
		if i := slices.IndexFunc(all, func(a SplitsLayout) bool { return a.Name == l.Name }); i >= 0 {
			all[i] = l
		} else {
			all = append(all, l)
		}
	}
	return all
}

// ApplyLayout sets the layout of the splits to the named layout with the
// given name (see [Splits.AllLayouts]), updates them, and saves the
// layout for the screen if there is a [Splits.SaveName], returning
// whether there is such a layout.
func (sl *Splits) ApplyLayout(name string) bool {
	all := sl.AllLayouts()
	i := slices.IndexFunc(all, func(l SplitsLayout) bool { return l.Name == name })
	if i < 0 {
		return false
	}
	sl.SetLayout(all[i])
	sl.Update()
	sl.saveLayout()
	sl.SendChange()
	return true
}

// SaveLayoutAs saves the current layout of the splits as a named layout
// with the given name, which the user can then choose, for all of the
// windows of the app that have splits with the same [Splits.SaveName].
func (sl *Splits) SaveLayoutAs(name string) { //types:add
	if sl.SaveName == "" || name == "" {
		return
	}
	l := sl.Layout()
	l.Name = name
	l.Collapsed = nil
	sl.layoutName = name
	sl.updateSaved(func(s *savedSplits) {
		s.Layouts = slices.DeleteFunc(s.Layouts, func(a SplitsLayout) bool { return a.Name == name })
		s.Layouts = append(s.Layouts, l)
	})
	sl.saveLayout()
}

// DeleteLayout deletes the named layout with the given name that the
// user saved with [Splits.SaveLayoutAs], so that any of the
// [Splits.Layouts] with the name is used again. If it is the current
// layout and there is none of the Layouts with the name, the current
// layout no longer has a name.
func (sl *Splits) DeleteLayout(name string) {
	if sl.SaveName == "" {
		return
	}
	if sl.layoutName == name && !slices.ContainsFunc(sl.Layouts, func(l SplitsLayout) bool { return l.Name == name }) {
		sl.layoutName = ""
	}
	sl.updateSaved(func(s *savedSplits) {
		s.Layouts = slices.DeleteFunc(s.Layouts, func(a SplitsLayout) bool { return a.Name == name })
	})
}

//////// Saving

// savedSplits is the saved data of the splits with a [Splits.SaveName].
type savedSplits struct {

	// Screens are the layouts for each screen, by name.
	Screens map[string]SplitsLayout

	// Last is the screen whose layout was last saved, which is used
	// for a screen that has none.
	Last string

	// Layouts are the named layouts that the user saved.
	Layouts []SplitsLayout `json:",omitempty"`
}

var (
	// splitsFile is the file of the saved splits of the app, by
	// [Splits.SaveName], in the data directory of the app, which
	// is shared by its processes.
	splitsFile sharedfile.File[map[string]*savedSplits]

	// splitsFileMu protects splitsFile.
	splitsFileMu sync.Mutex

	// splitsFilePath returns the path of the splitsFile (set by tests).
	splitsFilePath = func() string {
		return filepath.Join(TheApp.AppDataDir(), "splits.json")
	}
)

// openSplitsFile sets the path of the splitsFile and reloads it if it
// has changed, with splitsFileMu locked.
func openSplitsFile() {
	splitsFile.Path = splitsFilePath()
	if _, err := os.Stat(splitsFile.Path); errors.Is(err, fs.ErrNotExist) {
		splitsFile.Data = nil // (deleted)
		return
	}
	errors.Log(splitsFile.Reload())
}

// savedSplits returns the saved data of the splits (which is empty
// if there is no [Splits.SaveName]).
func (sl *Splits) savedSplits() savedSplits {
	if sl.SaveName == "" {
		return savedSplits{}
	}
	splitsFileMu.Lock()
	defer splitsFileMu.Unlock()
	openSplitsFile()
	if s := splitsFile.Data[sl.SaveName]; s != nil {
		return *s
	}
	return savedSplits{}
}

// updateSaved changes the saved data of the splits with the given
// function, and saves it.
func (sl *Splits) updateSaved(change func(s *savedSplits)) {
	splitsFileMu.Lock()
	defer splitsFileMu.Unlock()
	splitsFile.Path = splitsFilePath()
	errors.Log(splitsFile.Update(func(d *map[string]*savedSplits) {
		if *d == nil {
			*d = map[string]*savedSplits{}
		}
		s := (*d)[sl.SaveName]
		if s == nil {
			s = &savedSplits{}
			(*d)[sl.SaveName] = s
		}
		change(s)
	}))
}

// screenName returns the name of the screen of the window of the
// splits, and whether it is in a window (on a screen), as the name
// can be empty, as on some platforms.
func (sl *Splits) screenName() (string, bool) {
	if sl.Scene == nil {
		return "", false
	}
	rw := sl.Scene.RenderWindow()
	if rw == nil || rw.SystemWindow == nil {
		return "", false
	}
	if sc := rw.SystemWindow.Screen(); sc != nil {
		return sc.Name, true
	}
	return "", false
}

// saveLayout saves the current layout for the screen of the window,
// if there is a [Splits.SaveName].
func (sl *Splits) saveLayout() {
	if sl.SaveName == "" {
		return
	}
	scr, ok := sl.screenName()
	if !ok {
		return
	}
	sl.layoutScreen = &scr
	l := sl.Layout()
	system.ScreenLogf("core: splits %q: saved layout %q for screen %q", sl.SaveName, l.Name, scr)
	sl.updateSaved(func(s *savedSplits) {
		if s.Screens == nil {
			s.Screens = map[string]SplitsLayout{}
		}
		s.Screens[scr] = l
		s.Last = scr
	})
}

// restoreScreenName returns the [Splits.screenName], or that of the
// screen that the window will be on, before there is one: the scene of a
// new window is first updated before its window is made, and is not
// necessarily updated again after that.
func (sl *Splits) restoreScreenName() (string, bool) {
	if scr, ok := sl.screenName(); ok {
		return scr, true
	}
	if sl.Scene == nil || sl.Scene.Stage == nil {
		return "", false
	}
	if sc := sl.Scene.Stage.targetScreen(); sc != nil {
		return sc.Name, true
	}
	return "", false
}

// layoutScreenChanged returns whether the layout of the splits is not
// that of the screen of the window.
func (sl *Splits) layoutScreenChanged() bool {
	scr, ok := sl.restoreScreenName()
	return sl.SaveName != "" && ok && (sl.layoutScreen == nil || scr != *sl.layoutScreen)
}

// restoreLayout restores the layout saved for the screen of the window,
// if there is a [Splits.SaveName] and the screen has changed since the
// layout was last restored or saved, and sends a change event for it once
// it is shown. The first time, the layout that was last saved is used if
// there is none for the screen.
func (sl *Splits) restoreLayout() {
	if !sl.layoutScreenChanged() {
		return
	}
	scr, _ := sl.restoreScreenName()
	first := sl.layoutScreen == nil
	sl.layoutScreen = &scr
	s := sl.savedSplits()
	l, ok := s.Screens[scr]
	if !ok && first && s.Screens != nil {
		l, ok = s.Screens[s.Last]
	}
	system.ScreenLogf("core: splits %q: restore for screen %q, saved for: %q (last %q), restored: %v", sl.SaveName, scr, slices.Sorted(maps.Keys(s.Screens)), s.Last, ok)
	if ok {
		sl.SetLayout(l)
		sl.Defer(func() { sl.SendChange() })
	}
}
