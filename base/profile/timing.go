// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package profile

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Timings is whether timings are recorded (see [Timing] and [Value]), which
// are logged once a second, as a summary of each name (the number of
// times, the average, and the maximum). It is set by the environment
// variable COGENT_TIMINGS, as to see what takes the time of something that
// happens at a rate, as the frames of a video, in an app as it runs.
var Timings = os.Getenv("COGENT_TIMINGS") != ""

// timings has the values recorded since they were last logged, by name.
var timings = struct {
	sync.Mutex
	values  map[string]*timingValue
	started bool
}{values: map[string]*timingValue{}}

// timingValue is the summary of the values of a name.
type timingValue struct {
	n             int
	sum, max      float64
	isDuration    bool
	lastRecorded  time.Time
	sinceLast     float64 // the max time between two records, in seconds
	sinceLastSeen bool
}

// Timing records the given duration under the given name, if [Timings].
// The summary of a name also has the largest time between two of its
// records (as the frames of a video that are late).
func Timing(name string, d time.Duration) {
	if Timings {
		record(name, d.Seconds(), true)
	}
}

// Value records the given value under the given name, if [Timings] (as
// the number of frames buffered).
func Value(name string, v float64) {
	if Timings {
		record(name, v, false)
	}
}

func record(name string, v float64, isDuration bool) {
	t := &timings
	t.Lock()
	defer t.Unlock()
	if !t.started {
		t.started = true
		go logTimings()
	}
	tv := t.values[name]
	if tv == nil {
		tv = &timingValue{isDuration: isDuration}
		t.values[name] = tv
	}
	now := time.Now()
	if !tv.lastRecorded.IsZero() {
		tv.sinceLast = max(tv.sinceLast, now.Sub(tv.lastRecorded).Seconds())
		tv.sinceLastSeen = true
	}
	tv.lastRecorded = now
	tv.n++
	tv.sum += v
	tv.max = max(tv.max, v)
}

// logTimings logs the summaries of the timings once a second.
func logTimings() {
	for range time.Tick(time.Second) {
		t := &timings
		t.Lock()
		names := make([]string, 0, len(t.values))
		for name, tv := range t.values {
			if tv.n > 0 {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		var b strings.Builder
		for _, name := range names {
			tv := t.values[name]
			avg := tv.sum / float64(tv.n)
			if tv.isDuration {
				fmt.Fprintf(&b, "\n  %-34s n=%-4d avg=%-9v max=%-9v", name, tv.n, ms(avg), ms(tv.max))
			} else {
				fmt.Fprintf(&b, "\n  %-34s n=%-4d avg=%-9.1f max=%-9.1f", name, tv.n, avg, tv.max)
			}
			if tv.sinceLastSeen {
				fmt.Fprintf(&b, " maxgap=%v", ms(tv.sinceLast))
			}
			last := tv.lastRecorded
			*tv = timingValue{isDuration: tv.isDuration, lastRecorded: last}
		}
		t.Unlock()
		if b.Len() > 0 {
			log.Printf("timings:%s", b.String())
		}
	}
}

// ms returns the given seconds as a duration rounded to 0.1ms.
func ms(s float64) time.Duration {
	return time.Duration(s * float64(time.Second)).Round(100 * time.Microsecond)
}
