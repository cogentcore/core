// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package profile

import (
	"testing"
	"time"

	"cogentcore.org/core/base/tolassert"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTime tests accumulating durations.
func TestTime(t *testing.T) {
	tm := Time{}
	assert.Zero(t, tm.Stop(), "not started")
	tm.Start()
	time.Sleep(20 * time.Millisecond)
	d := tm.Stop()
	assert.Equal(t, 1, tm.N)
	assert.Equal(t, d, tm.Total)
	tm.Add(50 * time.Millisecond)
	assert.Equal(t, 2, tm.N)
	assert.Equal(t, 50*time.Millisecond, tm.Max)
	tolassert.EqualTol(t, float64(d+50*time.Millisecond)/2, float64(tm.Avg()), 1)
	tm.ResetStart()
	assert.Zero(t, tm.N)
	assert.False(t, tm.St.IsZero())
}

// TestProfile tests timing named sections of code, which only happens while
// profiling, and reporting their times.
func TestProfile(t *testing.T) {
	assert.Nil(t, Start(), "not profiling")
	Add("x", time.Second)
	Report(time.Millisecond)
	Profiling = true
	defer func() { Profiling = false; Reset() }()
	Reset()

	for range 2 {
		pr := Start("a")
		require.NotNil(t, pr)
		assert.Nil(t, Start("a"), "already timing")
		time.Sleep(time.Millisecond)
		pr.End()
	}
	StartName("named", "x").End()
	var np *Time
	np.End()
	Add("added", 3*time.Millisecond)
	Add("added", 5*time.Millisecond)

	p := TheProfiler.Times["profile.TestProfile-a"]
	require.NotNil(t, p)
	assert.Equal(t, 2, p.N)
	assert.GreaterOrEqual(t, p.Total, 2*time.Millisecond)
	assert.Equal(t, 1, TheProfiler.Times["named-x"].N)
	a := TheProfiler.Times["added"]
	assert.Equal(t, 2, a.N)
	assert.Equal(t, 4*time.Millisecond, a.Avg())
	assert.Equal(t, 5*time.Millisecond, a.Max)
	assert.Nil(t, TheProfiler.Times["x"], "not added while not profiling")
	Report(time.Millisecond)
	Reset()
	assert.Empty(t, TheProfiler.Times)
}

// TestLog tests the times of the intervals that are logged.
func TestLog(t *testing.T) {
	Profiling = true
	defer func() { Profiling = false; Reset() }()
	Reset()
	Log(time.Hour) // (not logged in the test)
	Add("frame", 2*time.Millisecond)
	time.Sleep(5 * time.Millisecond)
	Add("frame", 4*time.Millisecond)
	TheProfiler.mu.Lock()
	defer TheProfiler.mu.Unlock()
	it := TheProfiler.interval["frame"]
	require.NotNil(t, it)
	assert.Equal(t, 2, it.N)
	assert.Equal(t, 4*time.Millisecond, it.Max)
	assert.GreaterOrEqual(t, it.maxGap, 5*time.Millisecond)
}
