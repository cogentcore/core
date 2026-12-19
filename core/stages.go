// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"fmt"
	"slices"
	"sync"

	"cogentcore.org/core/base/keylist"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/system"
)

// stages manages a stack of [Stage]s.
type stages struct {

	// stack is the stack of stages managed by this stage manager.
	stack keylist.List[string, *Stage]

	// modified is set to true whenever the stack has been modified.
	// This is cleared by the RenderWindow each render cycle.
	modified bool

	// rendering context provides key rendering information and locking
	// for the RenderWindow in which the stages are running.
	renderContext *renderContext

	// render window to which we are rendering.
	// rely on the RenderContext wherever possible.
	renderWindow *renderWindow

	// main is the main stage that owns this [Stages].
	// This is only set for popup stages.
	main *Stage

	// mutex protecting reading / updating of the Stack.
	// Destructive stack updating gets a Write lock, else Read.
	sync.Mutex
}

// top returns the top-most Stage in the Stack, under Read Lock
func (sm *stages) top() *Stage {
	sm.Lock()
	defer sm.Unlock()

	sz := sm.stack.Len()
	if sz == 0 {
		return nil
	}
	return sm.stack.Values[sz-1]
}

// list returns a copy of the stages in the stack, from bottom to top,
// under the lock, for reading the stages of another window.
func (sm *stages) list() []*Stage {
	sm.Lock()
	defer sm.Unlock()

	sts := make([]*Stage, 0, sm.stack.Len())
	for _, st := range sm.stack.Values { // (not append(sts, Values...), which goscript mistypes)
		sts = append(sts, st)
	}
	return sts
}

// uniqueName returns a name for the given item that is not that of
// another stage: with a number that is not in use, as the length of the
// stack can be that of another stage after stages are deleted, whose
// stage would be replaced (as of other snackbars, which are shown at the
// same time).
func (sm *stages) uniqueName(nm string) string {
	if _, ok := sm.stack.IndexByKeyTry(nm); !ok {
		return nm
	}
	for i := sm.stack.Len(); ; i++ {
		unm := fmt.Sprintf("%s-%d", nm, i)
		if _, ok := sm.stack.IndexByKeyTry(unm); !ok {
			return unm
		}
	}
}

// push pushes a new Stage to top, under Write lock
func (sm *stages) push(st *Stage) {
	sm.Lock()
	defer sm.Unlock()

	sm.setModified()
	sm.stack.Set(sm.uniqueName(st.Name), st)
}

// deleteStage deletes given stage (removing from stack, calling Delete
// on Stage), returning true if found.
// It runs under Write lock.
func (sm *stages) deleteStage(st *Stage) bool {
	sm.Lock()
	defer sm.Unlock()

	l := sm.stack.Len()
	fullWindow := st.FullWindow
	got := false
	for i := l - 1; i >= 0; i-- {
		s := sm.stack.Values[i]
		if st == s {
			sm.setModified()
			sm.stack.DeleteByIndex(i, i+1)
			st.delete()
			got = true
			break
		}
	}
	if !got {
		return false
	}
	if st.Type == SnackbarStage {
		sm.stackSnackbars()
	}
	// After closing a full window stage on web, the top stage behind
	// needs to be rerendered, or else nothing will show up.
	if fullWindow && TheApp.Platform() == system.Web {
		sz := sm.renderWindow.mains.stack.Len()
		if sz > 0 {
			ts := sm.renderWindow.mains.stack.Values[sz-1]
			if ts.Scene != nil {
				ts.Scene.NeedsRender()
			}
		}
	}
	return true
}

// deleteStageAndBelow deletes given stage (removing from stack,
// calling Delete on Stage), returning true if found.
// And also deletes all stages of the same type immediately below it.
// It runs under Write lock.
func (sm *stages) deleteStageAndBelow(st *Stage) bool {
	sm.Lock()
	defer sm.Unlock()

	styp := st.Type

	l := sm.stack.Len()
	got := false
	for i := l - 1; i >= 0; i-- {
		s := sm.stack.Values[i]
		if !got {
			if st == s {
				sm.setModified()
				sm.stack.DeleteByIndex(i, i+1)
				st.delete()
				got = true
			}
		} else {
			if s.Type == styp {
				sm.stack.DeleteByIndex(i, i+1)
				s.delete()
			}
		}
	}
	return got
}

// moveToTop moves the given stage to the top of the stack,
// returning true if found. It runs under Write lock.
func (sm *stages) moveToTop(st *Stage) bool {
	sm.Lock()
	defer sm.Unlock()

	l := sm.stack.Len()
	for i := l - 1; i >= 0; i-- {
		s := sm.stack.Values[i]
		if st == s {
			k := sm.stack.Keys[i]
			sm.setModified()
			sm.stack.DeleteByIndex(i, i+1)
			sm.stack.Insert(sm.stack.Len(), k, s)
			return true
		}
	}
	return false
}

// popType pops the top-most Stage of the given type of the stack,
// returning it or nil if none. It runs under Write lock.
func (sm *stages) popType(typ StageTypes) *Stage {
	sm.Lock()
	defer sm.Unlock()

	l := sm.stack.Len()
	for i := l - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		if st.Type == typ {
			sm.setModified()
			sm.stack.DeleteByIndex(i, i+1)
			return st
		}
	}
	return nil
}

// popDeleteType pops the top-most Stage of the given type off the stack
// and calls Delete on it.
func (sm *stages) popDeleteType(typ StageTypes) {
	st := sm.popType(typ)
	if st != nil {
		st.delete()
	}
}

// deleteAll deletes all of the stages.
// For when Stage with Popups is Deleted, or when a RenderWindow is closed.
// requires outer RenderContext mutex!
func (sm *stages) deleteAll() {
	sm.Lock()
	defer sm.Unlock()

	sz := sm.stack.Len()
	if sz == 0 {
		return
	}
	sm.setModified()
	for i := sz - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		st.delete()
		sm.stack.DeleteByIndex(i, i+1)
	}
}

// resize calls resize on all stages within based on the given window render geom.
// if nothing actually needed to be resized, it returns false.
func (sm *stages) resize(rg math32.Geom2DInt) bool {
	resized := false
	for _, st := range sm.stack.Values {
		if st.FullWindow {
			did := st.Scene.Resize(rg)
			if did {
				st.Sprites.reset()
				resized = true
			}
		} else {
			did := st.Scene.fitInWindow(rg)
			if did {
				resized = true
			}
		}
	}
	return resized
}

// updateAll is the primary updating function to update all scenes
// and determine if any updates were actually made.
// This [stages] is the mains of the [renderWindow] or the popups
// of a list of popups within a main stage.
// It iterates through all Stages and calls doUpdate on them.
// returns stageMods = true if any Stages have been modified (Main or Popup),
// and sceneMods = true if any Scenes have been modified.
// Stage calls doUpdate on its [Scene], ensuring everything is updated at the
// Widget level. If nothing is needed, nothing is done.
// This is called only during [renderWindow.renderWindow],
// under the global RenderContext.Mu lock so nothing else can happen.
func (sm *stages) updateAll() (stageMods, sceneMods bool) {
	sm.Lock()
	defer sm.Unlock()

	stageMods = sm.modified
	sm.modified = false

	sz := sm.stack.Len()
	if sz == 0 {
		return
	}
	for _, st := range sm.stack.Values {
		stMod, scMod := st.doUpdate()
		stageMods = stageMods || stMod
		sceneMods = sceneMods || scMod
	}
	return
}

// windowStage returns the highest level WindowStage (i.e., full window)
func (sm *stages) windowStage() *Stage {
	n := sm.stack.Len()
	for i := n - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		if st.Type == WindowStage {
			return st
		}
	}
	return nil
}

func (sm *stages) runDeferred() {
	for _, st := range sm.stack.Values {
		if st.Scene == nil {
			continue
		}
		sc := st.Scene
		if sc.hasFlag(sceneContentSizing) {
			continue
		}
		if sc.hasFlag(sceneHasDeferred) {
			sc.setFlag(false, sceneHasDeferred)
			sc.runDeferred()
		}

		if sc.showIter == sceneShowIters+1 {
			sc.showIter++
			if !sc.hasShown.Load() {
				sc.hasShown.Store(true)
				close(sc.shown)
				sc.Shown()
			}
		}

		// If we own popups, we also need to runDeferred on them.
		if st.Main == st && st.popups.stack.Len() > 0 {
			st.popups.runDeferred()
		}
	}
}

// deleteSnackbars deletes the snackbars made at the given source
// location, which a new snackbar from there replaces.
func (sm *stages) deleteSnackbars(source string) {
	sm.Lock()
	defer sm.Unlock()
	for i := sm.stack.Len() - 1; i >= 0; i-- {
		st := sm.stack.Values[i]
		if st.Type == SnackbarStage && st.source == source {
			sm.stack.DeleteByIndex(i, i+1)
			st.delete()
			sm.setModified()
		}
	}
}

// snackbarGap is the space between snackbars, and below the bottom one,
// in dots.
const snackbarGap = 10

// stackSnackbars positions the snackbars of the stages, which are shown
// at the same time: the newest one is at the bottom of its main scene,
// with the older ones above it, and the oldest ones that do not fit in
// the scene are deleted. Call under the lock of the stages.
func (sm *stages) stackSnackbars() {
	var snacks []*Stage
	for _, st := range sm.stack.Values {
		if st.Type == SnackbarStage && st.Scene != nil && st.Main != nil && st.Main.Scene != nil {
			snacks = append(snacks, st)
		}
	}
	if len(snacks) == 0 {
		return
	}
	b := snacks[0].Main.Scene.SceneGeom.Bounds()
	y := b.Max.Y
	for i := len(snacks) - 1; i >= 0; i-- {
		st := snacks[i]
		geom := &st.Scene.SceneGeom
		y -= geom.Size.Y + snackbarGap
		if y < b.Min.Y && i < len(snacks)-1 { // the oldest ones do not fit
			for _, old := range snacks[:i+1] {
				if j := slices.Index(sm.stack.Values, old); j >= 0 {
					sm.stack.DeleteByIndex(j, j+1)
				}
				old.delete()
			}
			break
		}
		geom.Pos.Y = y
	}
	sm.setModified()
}
