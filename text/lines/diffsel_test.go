// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// diffSelExpected returns the text that results from applying the diffs
// of the given indexes to the edited side, which is A for BtoA, else B.
func diffSelExpected(ds *DiffSelected, btoa bool, apply map[int]bool) []string {
	res := []string{}
	for i, df := range ds.Diffs {
		a := ds.A.Orig[df.I1:df.I2]
		b := ds.B.Orig[df.J1:df.J2]
		if btoa == apply[i] {
			res = append(res, b...)
		} else {
			res = append(res, a...)
		}
	}
	return res
}

// randomDiffLines returns random lines of text made from a few distinct
// lines, so that the two texts share many lines and have all kinds of
// diffs between them.
func randomDiffLines(r *rand.Rand, n int) []string {
	lns := make([]string, r.Intn(n+1))
	for i := range lns {
		lns[i] = fmt.Sprintf("line %d", r.Intn(8))
	}
	return lns
}

// checkDiffSelected applies a random subset of the diffs between the
// given texts, in a random order, in both directions, checking the
// result after each one, then undoes them all, checking that the
// original texts are back, and that a diff cannot be applied twice.
func checkDiffSelected(t *testing.T, r *rand.Rand, astr, bstr []string) {
	ds := NewDiffSelected(astr, bstr)
	for _, btoa := range []bool{true, false} {
		side := &ds.B
		apply := ds.AtoB
		if btoa {
			side = &ds.A
			apply = ds.BtoA
		}
		applied := map[int]bool{}
		order := r.Perm(len(ds.Diffs))
		for _, di := range order {
			if ds.Diffs[di].Tag == 'e' || r.Intn(3) == 0 { // some are not applied
				continue
			}
			require.True(t, apply(di), "applied %d", di)
			applied[di] = true
			require.Equal(t, diffSelExpected(ds, btoa, applied), append([]string{}, side.Edit...), "after applying %v of %v (btoa %v), A %q B %q", applied, ds.Diffs, btoa, astr, bstr)
			assert.False(t, apply(di), "applying %d again", di)
			require.Equal(t, diffSelExpected(ds, btoa, applied), append([]string{}, side.Edit...), "after applying %d again", di)
		}
		for range applied {
			require.True(t, side.Undo())
		}
		assert.False(t, side.Undo(), "nothing more to undo")
		orig := bstr
		if btoa {
			orig = astr
		}
		require.Equal(t, fmt.Sprint(orig), fmt.Sprint(side.Edit), "after undoing all")
		for di := range applied { // can be applied again after undo
			require.True(t, apply(di))
			require.True(t, side.Undo())
		}
	}
}

func TestDiffSelectedRandom(t *testing.T) {
	astr := []string{"a one", "a two", "a three", "a four"}
	bstr := []string{"a two", "b three", "a four", "b five"}
	ds := NewDiffSelected(astr, bstr)
	for i := range ds.Diffs {
		ds.AtoB(i)
	}
	assert.Equal(t, astr, ds.B.Edit, "all A to B")
	for i := range ds.Diffs {
		ds.BtoA(len(ds.Diffs) - 1 - i)
	}
	assert.Equal(t, bstr, ds.A.Edit, "all B to A, in the opposite order")

	r := rand.New(rand.NewSource(1))
	for range 2000 {
		checkDiffSelected(t, r, randomDiffLines(r, 12), randomDiffLines(r, 12))
		if t.Failed() {
			return
		}
	}
}

// FuzzDiffSelected applies random subsets of the diffs between random
// texts, in random orders (#1721).
func FuzzDiffSelected(f *testing.F) {
	f.Add(int64(1), 6, 6)
	f.Add(int64(2), 0, 4)
	f.Add(int64(3), 12, 3)
	f.Fuzz(func(t *testing.T, seed int64, na, nb int) {
		r := rand.New(rand.NewSource(seed))
		na, nb = min(max(na, 0), 40), min(max(nb, 0), 40)
		checkDiffSelected(t, r, randomDiffLines(r, na), randomDiffLines(r, nb))
	})
}
