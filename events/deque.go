// Copyright 2018 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import (
	"fmt"
	"sync"
)

// TraceEventCompression can be set to true to see when events
// are being compressed to eliminate laggy behavior.
var TraceEventCompression = false

// Deque is an infinitely buffered double-ended queue of events.
// If an event is not marked as Unique, and the last
// event in the queue is of the same type, then the new one
// replaces the last one.  This automatically implements
// event compression to manage the common situation where
// event processing is slower than event generation,
// such as with Mouse movement and Paint events.
// The zero value is usable, but a Deque value must not be copied.
type Deque struct {
	Back  []Event // FIFO.
	Front []Event // FIFO, before Back.

	Mu   sync.Mutex
	Cond sync.Cond // Cond.L is lazily initialized to &Deque.Mu.
}

func (q *Deque) LockAndInit() {
	q.Mu.Lock()
	if q.Cond.L == nil {
		q.Cond.L = &q.Mu
	}
}

// NextEvent returns the next event in the deque.
// It blocks until such an event has been sent.
func (q *Deque) NextEvent() Event {
	q.LockAndInit()
	defer q.Mu.Unlock()

	for {
		if e, ok := q.pop(); ok {
			return e
		}
		q.Cond.Wait()
	}
}

// pop removes and returns the first event of [Deque.Front], or else of
// [Deque.Back], if any. Call under the lock.
func (q *Deque) pop() (Event, bool) {
	for _, evs := range []*[]Event{&q.Front, &q.Back} {
		if len(*evs) > 0 {
			e := (*evs)[0]
			(*evs)[0] = nil
			*evs = (*evs)[1:]
			return e, true
		}
	}
	return nil, false
}

// Len returns the number of events in the deque.
func (q *Deque) Len() int {
	q.LockAndInit()
	defer q.Mu.Unlock()
	return len(q.Front) + len(q.Back)
}

// PollEvent returns the next event in the deque if available,
// and returns true.
// If none are available, it returns false immediately.
func (q *Deque) PollEvent() (Event, bool) {
	q.LockAndInit()
	defer q.Mu.Unlock()

	return q.pop()
}

// Send adds an event to the end of the deque,
// merged with a pending event of the same kind (see [Deque.compress]).
// They are returned by NextEvent in FIFO order.
func (q *Deque) Send(ev Event) {
	q.LockAndInit()
	defer q.Mu.Unlock()
	q.Back = q.compress(q.Back, ev, "back")
	q.Cond.Signal()
}

// SendFirst adds an event to the start of the deque, after the other
// events sent with SendFirst, merged with a pending event of the same
// kind (see [Deque.compress]). They are returned by NextEvent in FIFO
// order, as they were sent (a window losing the focus and getting it
// again), and have priority over events sent via Send.
// This is typically reserved for window events.
func (q *Deque) SendFirst(ev Event) {
	q.LockAndInit()
	defer q.Mu.Unlock()
	q.Front = q.compress(q.Front, ev, "front")
	q.Cond.Signal()
}

// compress adds the given event to the end of the given events, and
// returns them. Unless the event is unique, it is merged with the last
// pending event that is the same (see [Event.IsSame]), which is removed:
// the event gets the state of that older one that it accumulates through
// [Event.Compress], as the sum of scroll deltas or the product of magnify
// scale factors. The pending event can be before other events that are
// not unique, as the mouse drags of a pinch between its magnify events,
// but not before a unique one, such as a mouse button or key event, which
// the events of the same kind must stay on the same side of. This makes
// a stream of events go in steps as big as the handling of them allows.
// Call under the lock.
func (q *Deque) compress(evs []Event, ev Event, which string) []Event {
	if ev.IsUnique() {
		return append(evs, ev)
	}
	for i := len(evs) - 1; i >= 0; i-- {
		lev := evs[i]
		if lev.IsUnique() {
			break
		}
		if !ev.IsSame(lev) {
			continue
		}
		ev.Compress(lev)
		evs = append(evs[:i], evs[i+1:]...)
		if TraceEventCompression {
			fmt.Println("compressed "+which+":", ev)
		}
		break
	}
	return append(evs, ev)
}
