// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package events

import "slices"

// Listeners registers lists of event listener functions
// to receive different event types.
// Listeners are closure methods with all context captured.
// Functions are called in *reverse* order of when they are added:
// First In, Last Called, so that "base" functions are typically
// added first, and then can be overridden by later-added ones.
// Call SetHandled() on the event to stop further propagation.
type Listeners []listener

// listener is an event listener function for a type of event.
type listener struct {
	typ Types
	fun func(ev Event)
}

// Grow ensures that there is space to add the given number of listeners
// without allocating, as for a widget, which has many.
func (ls *Listeners) Grow(n int) {
	*ls = slices.Grow(*ls, n)
}

// Add adds a listener for the given type to the end of the current stack
// such that it will be called before everything else already on the stack.
func (ls *Listeners) Add(typ Types, fun func(e Event)) {
	*ls = append(*ls, listener{typ, fun})
}

// HandlesEventType returns true if this listener handles the given event type.
func (ls *Listeners) HandlesEventType(typ Types) bool {
	return ls.num(typ) > 0
}

// num returns the number of listeners for the given type.
func (ls *Listeners) num(typ Types) int {
	n := 0
	for i := range *ls {
		if (*ls)[i].typ == typ {
			n++
		}
	}
	return n
}

// Call calls all functions for given event.
// It goes in reverse order so the last functions added are the first called
// and it stops when the event is marked as Handled.  This allows for a natural
// and optional override behavior, as compared to requiring more complex
// priority-based mechanisms. Also, it takes an optional function that
// it calls before each event handler is run, returning if it returns
// false.
func (ls *Listeners) Call(ev Event, shouldContinue ...func() bool) {
	if ev.IsHandled() {
		return
	}
	typ := ev.Type()
	lst := *ls // (without those that the functions add)
	for i := len(lst) - 1; i >= 0; i-- {
		if lst[i].typ != typ {
			continue
		}
		if len(shouldContinue) > 0 && !shouldContinue[0]() {
			break
		}
		lst[i].fun(ev)
		if ev.IsHandled() {
			break
		}
	}
}

// CopyFromExtra copies additional listeners from given source
// beyond those present in the receiver, for each type of event.
func (ls *Listeners) CopyFromExtra(fr Listeners) {
	has := *ls
	for i, l := range fr {
		// it is extra if there are at least as many before it in the source
		// as there are for its type in the receiver
		before := fr[:i]
		if before.num(l.typ) >= has.num(l.typ) {
			*ls = append(*ls, l)
		}
	}
}
