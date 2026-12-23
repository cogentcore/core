// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mvmcore

import (
	"errors"
	"io"
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/text/textcore"
	"cogentcore.org/core/text/textpos"
)

// TestCallbackError tests that the panic of an event handler of the code,
// which runs after Eval, goes to the function of [Go.OnCallbackError] for the
// code, with its position in it, for code with and without a main function.
func TestCallbackError(t *testing.T) {
	for _, src := range []string{
		"core.NewButton(b).OnClick(func(e events.Event) {\n\tpanic(\"oops\")\n})",
		"func main() { core.NewButton(b).OnClick(func(e events.Event) {\n\tpanic(\"oops\")\n}) }",
	} {
		in, err := NewGo(io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		var got []error
		in.OnCallbackError(func(err error) { got = append(got, err) })
		fr := core.NewFrame(core.NewBody())
		*interpreterParent = fr
		if _, err := in.Eval(src); err != nil {
			t.Fatal(err)
		}
		in.OnCallbackError(nil) // for other code
		fr.Child(0).(*core.Button).Send(events.Click)
		if len(got) != 1 {
			t.Fatalf("got %d errors, want 1", len(got))
		}
		var e *Error
		if !errors.As(got[0], &e) || e.Line != 2 || e.Msg != "panic: oops" {
			t.Errorf("got %v", got[0])
		}
	}
}

// TestCallbackErrorEdited tests that the panic of an event handler of the
// code of a text editor is shown below its widgets, and that its position is
// not marked in the editor if the code was edited since it ran.
func TestCallbackErrorEdited(t *testing.T) {
	b := core.NewBody()
	ed := textcore.NewEditor(b)
	parent := core.NewFrame(b)
	ed.Lines.SetString("bt := core.NewButton(b)\nbt.OnClick(func(e events.Event) {\n\tpanic(\"oops\")\n})")
	BindTextEditor(ed, parent, "Go")
	wait := func() { // the error is added later, from another goroutine
		for range 200 {
			b.AsyncLock()
			n := parent.NumChildren()
			b.AsyncUnlock()
			if n > 1 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	core.RenderImage(b, core.Locked(b, func() {
		ed.Lines.InsertText(textpos.Pos{}, []rune("// another line\n")) // not run yet
		parent.Child(0).(*core.Button).Send(events.Click)
	}), wait, core.Locked(b, func() {
		if parent.NumChildren() != 2 {
			t.Fatalf("got %d children, want 2", parent.NumChildren())
		}
		tx := parent.Child(1).AsTree().Child(0).(*core.Text)
		if want := "3:7: panic: oops (in the code before it was edited)"; tx.Text != want {
			t.Errorf("got %q, want %q", tx.Text, want)
		}
		if errs := ed.CodeErrors(); len(errs) != 0 {
			t.Errorf("marked %v", errs)
		}
	}))
}
