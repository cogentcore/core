// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tree

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddLifetimeChild tests that addLifetimeChild counts every addition
// from concurrent goroutines, without a 64-bit atomic add, which panics
// on counters that are not 64-bit aligned, as on 32-bit platforms (#1276).
func TestAddLifetimeChild(t *testing.T) {
	var c uint64
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				addLifetimeChild(&c)
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, uint64(8000), c)
	assert.Equal(t, uint64(8001), addLifetimeChild(&c))
}
