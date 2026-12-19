// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package textcore

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"cogentcore.org/core/core"
	"cogentcore.org/core/text/lines"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// diffViewText returns the text of the given aligned view of a diff
// editor without its padding lines (of spaces), which is the edited text
// when it has no blank lines.
func diffViewText(ln *lines.Lines) []string {
	res := []string{}
	for i := range ln.NumLines() {
		s := string(ln.Line(i))
		if strings.TrimSpace(s) != "" {
			res = append(res, s)
		}
	}
	return res
}

// diffEditExpected returns the text that results from applying the diffs
// of the given indexes to A (btoa) or B, taking the lines of the other
// side for them and its own for the others.
func diffEditExpected(de *DiffEditor, btoa bool, applied map[int]bool) []string {
	res := []string{}
	for i, df := range de.diffs.Diffs {
		a := de.diffs.A.Orig[df.I1:df.I2]
		b := de.diffs.B.Orig[df.J1:df.J2]
		if btoa == applied[i] {
			res = append(res, b...)
		} else {
			res = append(res, a...)
		}
	}
	return res
}

// randomDiffText returns up to n random lines made from a few distinct
// ones, which are never blank, so that two of them have all kinds of
// diffs between them.
func randomDiffText(r *rand.Rand, n int) []string {
	lns := make([]string, r.Intn(n+1))
	for i := range lns {
		lns[i] = fmt.Sprintf("line %d", r.Intn(8))
	}
	return lns
}

// checkDiffApply applies a random subset of the diff regions between
// the given texts in the given diff editor, in a random order, from a
// random line in each region, in both directions, checking that the
// views stay aligned, that the edits are those expected, and shown in
// the views, and that a region is not applied twice; then it undoes
// them all, checking that the original texts are back (#1721).
func checkDiffApply(t *testing.T, r *rand.Rand, de *DiffEditor, astr, bstr []string) {
	de.DiffStrings(astr, bstr)
	nlines := de.linesA.NumLines()
	require.Equal(t, nlines, de.linesB.NumLines(), "aligned")
	origA, origB := de.linesA.String(), de.linesB.String()
	info := fmt.Sprintf("A %q B %q diffs %v", astr, bstr, de.diffs.Diffs)
	for ab := range 2 {
		btoa := ab == 0
		view, side := de.linesB, &de.diffs.B
		if btoa {
			view, side = de.linesA, &de.diffs.A
		}
		applied := map[int]bool{}
		var order []int
		for _, di := range r.Perm(len(de.alignD)) {
			df := de.alignD[di]
			if df.Tag == 'e' || r.Intn(3) == 0 { // some are not applied
				continue
			}
			line := df.I1 + r.Intn(max(df.I2, df.J2)-df.I1)
			require.True(t, de.applyDiff(ab, line), "apply %d at line %d: %s", di, line, info)
			applied[di] = true
			order = append(order, di)
			step := fmt.Sprintf("after applying %v (btoa %v): %s", order, btoa, info)
			require.Equal(t, nlines, de.linesA.NumLines(), "A aligned "+step)
			require.Equal(t, nlines, de.linesB.NumLines(), "B aligned "+step)
			want := diffEditExpected(de, btoa, applied)
			require.Equal(t, want, append([]string{}, side.Edit...), "edits "+step)
			require.Equal(t, want, diffViewText(view), "view "+step)
			require.False(t, de.applyDiff(ab, line), "applied again "+step)
			require.Equal(t, want, append([]string{}, side.Edit...), "edits applied again "+step)
		}
		for i := len(order) - 1; i >= 0; i-- { // one at a time
			require.NoError(t, de.undoDiff(ab))
			delete(applied, order[i])
			want := diffEditExpected(de, btoa, applied)
			step := fmt.Sprintf("after undoing %v of %v (btoa %v): %s", order[i:], order, btoa, info)
			require.Equal(t, want, append([]string{}, side.Edit...), "edits "+step)
			require.Equal(t, want, diffViewText(view), "view "+step)
		}
		require.Error(t, de.undoDiff(ab), "nothing more to undo")
		assert.Equal(t, origA, de.linesA.String(), "A undone: "+info)
		assert.Equal(t, origB, de.linesB.String(), "B undone: "+info)
		orig := bstr
		if btoa {
			orig = astr
		}
		require.Equal(t, fmt.Sprint(orig), fmt.Sprint(side.Edit), "edits undone: "+info)
	}
}

// TestDiffEditorApplyRandom applies random subsets of the diff regions
// of random texts in a diff editor, in random orders (#1721).
func TestDiffEditorApplyRandom(t *testing.T) {
	b := core.NewBody()
	de := NewDiffEditor(b)
	core.RenderImage(b, core.Locked(b, func() {
		r := rand.New(rand.NewSource(1))
		for range 1000 {
			checkDiffApply(t, r, de, randomDiffText(r, 10), randomDiffText(r, 10))
			if t.Failed() {
				return
			}
		}
	}))
}
