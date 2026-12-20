// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tree

import (
	"sync"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
)

// TestAddLifetimeChild tests that addLifetimeChild counts every addition
// from concurrent goroutines, for a counter that is 64-bit aligned and one
// that is not, as on 32-bit platforms (#1276).
func TestAddLifetimeChild(t *testing.T) {
	var buf [3]uint64
	aligned := &buf[0]
	unaligned := (*uint64)(unsafe.Add(unsafe.Pointer(&buf[1]), 4))
	for _, c := range []*uint64{aligned, unaligned} {
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 1000 {
					addLifetimeChild(c)
				}
			}()
		}
		wg.Wait()
		assert.Equal(t, uint64(8000), *c)
		assert.Equal(t, uint64(8001), addLifetimeChild(c))
	}
}
