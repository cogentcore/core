// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package profile times code: a [Time] accumulates the durations of
// something (as the time of an epoch of a model), and the named times of
// the profiler time sections of code across a program, which are reported
// at the end ([Report]), or logged as they happen ([Log]), as to see what
// takes the time of something that happens at a rate (as the frames of a
// video), only while [Profiling].
//
// Timing a section of code:
//
//	pr := profile.Start() // (named by its function)
//	... code
//	pr.End()
//
// or recording a duration measured otherwise:
//
//	profile.Add("decode", d)
//
// and reporting the totals of all of them:
//
//	profile.Profiling = true // (as from a flag)
//	...
//	profile.Report(time.Millisecond)
//
// Setting the environment variable COGENT_PROFILE (to anything) turns on
// profiling, with the times logged every second.
package profile

import (
	"cmp"
	"fmt"
	"log"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// Time accumulates durations: those between [Time.Start] and [Time.Stop],
// or given to [Time.Add].
type Time struct {
	// Name is the name of the time, for the times of the profiler.
	Name string

	// St is the most recent starting time.
	St time.Time

	// Total is the total accumulated time.
	Total time.Duration

	// N is the number of durations accumulated.
	N int

	// Max is the longest duration accumulated.
	Max time.Duration

	// timing is whether it is being timed by the profiler (see [Start]).
	timing bool
}

// Reset resets the accumulated time.
func (t *Time) Reset() {
	t.St = time.Time{}
	t.Total, t.N, t.Max = 0, 0, 0
}

// Start starts timing.
func (t *Time) Start() {
	t.St = time.Now()
}

// ResetStart resets the accumulated time and starts timing.
func (t *Time) ResetStart() {
	t.Reset()
	t.Start()
}

// Stop adds the time since [Time.Start] and returns it, or resets the
// time if it was not started.
func (t *Time) Stop() time.Duration {
	if t.St.IsZero() {
		t.Reset()
		return 0
	}
	d := time.Since(t.St)
	t.Add(d)
	return d
}

// Add adds the given duration.
func (t *Time) Add(d time.Duration) {
	t.Total += d
	t.N++
	t.Max = max(t.Max, d)
}

// Avg returns the average of the durations.
func (t *Time) Avg() time.Duration {
	if t.N == 0 {
		return 0
	}
	return t.Total / time.Duration(t.N)
}

// End ends the timing of a time of the profiler returned by [Start], if it
// is not nil.
func (t *Time) End() {
	if t == nil || !Profiling {
		return
	}
	TheProfiler.end(t)
}

// Profiling is whether the times of the profiler are recorded, which is
// set by the environment variable COGENT_PROFILE (see [Log]).
var Profiling = os.Getenv("COGENT_PROFILE") != ""

func init() {
	if Profiling {
		Log(time.Second)
	}
}

// TheProfiler is the profiler of [Start], [Add], [Report] and [Log].
var TheProfiler = Profiler{}

// Start starts timing the code until [Time.End] is called on the time that
// it returns, while [Profiling], named by the package-qualified name of the
// calling function, with the given information added to it (separated by
// dashes). It returns nil if the same name is already being timed (as for
// a function in itself), or if not profiling. See [StartName].
func Start(info ...string) *Time {
	if !Profiling {
		return nil
	}
	name := "?"
	if pc, _, _, ok := runtime.Caller(1); ok {
		name = runtime.FuncForPC(pc).Name()
		if li := strings.LastIndex(name, "/"); li >= 0 {
			name = name[li+1:] // (the package and the function)
		}
	}
	return TheProfiler.start(name, info)
}

// StartName is [Start] with the given name.
func StartName(name string, info ...string) *Time {
	if !Profiling {
		return nil
	}
	return TheProfiler.start(name, info)
}

// Add adds the given duration to the time of the given name, while
// [Profiling], as a duration measured otherwise than with [Start].
func Add(name string, d time.Duration) {
	if Profiling {
		TheProfiler.add(name, d)
	}
}

// Report prints the totals of the times, the longest first, in the given
// units.
func Report(units time.Duration) {
	TheProfiler.Report(units)
}

// Reset resets the times.
func Reset() {
	TheProfiler.Reset()
}

// Log logs the times of each interval of the given duration, while
// [Profiling]: the number, average and maximum of each name, and the
// longest time between two of them (as the frames of a video that are
// late). It is called with a second for COGENT_PROFILE.
func Log(interval time.Duration) {
	TheProfiler.mu.Lock()
	defer TheProfiler.mu.Unlock()
	if TheProfiler.logging {
		return
	}
	TheProfiler.logging = true
	go TheProfiler.log(interval)
}

// Profiler has the named times of profiling.
type Profiler struct {
	// Times are the times, by name.
	Times map[string]*Time

	// interval are the times since they were last logged, by name.
	interval map[string]*intervalTime

	logging bool
	mu      sync.Mutex
}

// intervalTime is a time of an interval that is logged, with the longest
// time between two of its durations.
type intervalTime struct {
	Time
	last   time.Time
	maxGap time.Duration
}

func (p *Profiler) time(name string) *Time {
	if p.Times == nil {
		p.Times = map[string]*Time{}
	}
	t := p.Times[name]
	if t == nil {
		t = &Time{Name: name}
		p.Times[name] = t
	}
	return t
}

func (p *Profiler) start(name string, info []string) *Time {
	if len(info) > 0 {
		name += "-" + strings.Join(info, "-")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	t := p.time(name)
	if t.timing {
		return nil
	}
	t.timing = true
	t.Start()
	return t
}

func (p *Profiler) end(t *Time) {
	d := time.Since(t.St)
	p.mu.Lock()
	defer p.mu.Unlock()
	t.timing = false
	t.Add(d)
	p.addInterval(t.Name, d)
}

func (p *Profiler) add(name string, d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.time(name).Add(d)
	p.addInterval(name, d)
}

// addInterval adds the given duration to the times of the interval, if
// they are logged.
func (p *Profiler) addInterval(name string, d time.Duration) {
	if !p.logging {
		return
	}
	if p.interval == nil {
		p.interval = map[string]*intervalTime{}
	}
	it := p.interval[name]
	if it == nil {
		it = &intervalTime{Time: Time{Name: name}}
		p.interval[name] = it
	}
	now := time.Now()
	if !it.last.IsZero() {
		it.maxGap = max(it.maxGap, now.Sub(it.last))
	}
	it.last = now
	it.Add(d)
}

// Report prints the totals of the times, the longest first, in the given
// units.
func (p *Profiler) Report(units time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := make([]*Time, 0, len(p.Times))
	var tot time.Duration
	for _, t := range p.Times {
		tot += t.Total
		list = append(list, t)
	}
	slices.SortFunc(list, func(a, b *Time) int { return cmp.Compare(b.Total, a.Total) })
	us := strings.TrimPrefix(units.String(), "1")
	for _, t := range list {
		fmt.Printf("%-60sTotal:%8.2f %s\tAvg:%6.2f\tMax:%6.2f\tN:%6d\tPct:%6.2f\n",
			t.Name, float64(t.Total)/float64(units), us, float64(t.Avg())/float64(units),
			float64(t.Max)/float64(units), t.N, 100*float64(t.Total)/float64(max(tot, 1)))
	}
}

// Reset resets the times.
func (p *Profiler) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Times = map[string]*Time{}
	p.interval = nil
}

// log logs the times of each interval (see [Log]).
func (p *Profiler) log(interval time.Duration) {
	ms := func(d time.Duration) time.Duration { return d.Round(100 * time.Microsecond) }
	for range time.Tick(interval) {
		p.mu.Lock()
		names := make([]string, 0, len(p.interval))
		for name, it := range p.interval {
			if it.N > 0 {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		var b strings.Builder
		for _, name := range names {
			it := p.interval[name]
			fmt.Fprintf(&b, "\n  %-34s n=%-4d avg=%-9v max=%-9v", name, it.N, ms(it.Avg()), ms(it.Max))
			if it.maxGap > 0 {
				fmt.Fprintf(&b, " maxgap=%v", ms(it.maxGap))
			}
			it.Reset()
			it.maxGap = 0
		}
		p.mu.Unlock()
		if b.Len() > 0 {
			log.Printf("profile:%s", b.String())
		}
	}
}
