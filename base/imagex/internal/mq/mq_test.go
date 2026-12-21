// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mq

import (
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRoundTrip encodes random bits with skewed probabilities in
// several contexts, and decodes them.
func TestRoundTrip(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	n := 20000
	bits := make([]int, n)
	cxs := make([]int, n)
	for i := range n {
		cxs[i] = rnd.Intn(4)
		p := []float64{0.02, 0.5, 0.9, 0.3}[cxs[i]]
		if rnd.Float64() < p {
			bits[i] = 1
		}
	}
	enc := NewEncoder()
	ectx := make([]byte, 4)
	for i := range n {
		enc.Encode(ectx, cxs[i], bits[i])
	}
	data := enc.Flush()
	assert.Less(t, len(data), n/8, "compressed")
	dec := NewDecoder(data)
	dctx := make([]byte, 4)
	for i := range n {
		if got := dec.Decode(dctx, cxs[i]); got != bits[i] {
			t.Fatalf("bit %d: got %d, want %d", i, got, bits[i])
		}
	}
}
