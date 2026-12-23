// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package mvmcore provides functions connecting the mvm Go interpreter
// (https://github.com/cogentcore/mvm, a fork of github.com/mvm-sh/mvm) to
// Cogent Core, such that content code blocks can be edited and run.
package mvmcore

import (
	"bytes"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/content"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/mvmcore/basesymbols"
	"cogentcore.org/core/mvmcore/coresymbols"
	"cogentcore.org/core/text/textcore"
	"github.com/cogentcore/mvm/interp"
	"github.com/cogentcore/mvm/lang/golang"
	"github.com/cogentcore/mvm/stdlib"
	_ "github.com/cogentcore/mvm/stdlib/core" // the core standard library
)

// Interpreters is a map from language names (such as "Go") to functions that
// make a new [Interpreter] for that language, writing its output to out. The
// base implementation is an mvm interpreter for Go (see [NewGo]), but other
// packages can add other languages, as cogentcore.org/lab/mvmlab does Goal.
var Interpreters = map[string]func(out io.Writer) (Interpreter, error){
	"Go": func(out io.Writer) (Interpreter, error) { return NewGo(out) },
}

// Interpreter is an interpreter of a language, which runs code.
type Interpreter interface {

	// Eval runs the given code.
	Eval(src string) (reflect.Value, error)
}

// CallbackInterpreter is an [Interpreter] that handles the panics of the
// functions of the code that run after Eval returned, such as the event
// handlers, updaters, and stylers of the widgets that it made, which would
// otherwise crash the app.
type CallbackInterpreter interface {
	Interpreter

	// OnCallbackError sets the function that is called with the error of a
	// function of the code of the following calls of Eval that panics after
	// Eval returned. The function returns zero values to its caller. The error
	// has its position in that code, as the errors of Eval do. fun can be
	// called on any goroutine, and while widgets are being updated or styled
	// (see [ErrorFunc]).
	OnCallbackError(fun func(err error))
}

// DotPackage is the import path of the package of the names that code can
// use without a package: b, the parent widget of the code, and the names of
// [content.CodeSymbols]. Its symbols are [DotValues].
const DotPackage = "cogentcore.org/core/mvmcore/dot"

var (
	autoPlanNameCounter atomic.Uint64

	// interpreterParent is the parent widget of the code, b, which is
	// updated before the code runs.
	interpreterParent = new(*core.Frame)

	// interpOutput is the output of the code. It is global because the
	// Goal interpreter of a page is used for all of its code blocks.
	interpOutput bytes.Buffer

	// currentGoal is the Goal interpreter of the current page, which runs
	// all of its Goal code blocks, so that they share their variables.
	currentGoal Interpreter

	// BeforeEval, if set, is called before the code of a text editor bound
	// by [BindTextEditor] runs, with its parent widget, so that an app can
	// set up the context of the code, as a notebook does for its output.
	// It returns a function that is called after the code runs, or nil.
	BeforeEval func(parent *core.Frame) (after func())
)

func init() {
	content.BindTextEditor = BindTextEditor
	content.NewPageInitFunc = ResetGoalInterpreter
}

// Load adds the symbols of [basesymbols] and [coresymbols] to their Values,
// once, with tree.AutoPlanName replaced by one that works for interpreted
// code (see [autoPlanName]). It must be called before importing them.
func Load() {
	basesymbols.Load()
	coresymbols.Load()
	coresymbols.Values["cogentcore.org/core/tree"]["AutoPlanName"] = reflect.ValueOf(autoPlanName)
}

// Go is an mvm interpreter of Go code.
type Go struct {
	*interp.Interp

	// callbackError is the function of the next Eval (see [Go.OnCallbackError]).
	callbackError func(err error)

	// evals are the calls of Eval, for the errors of their functions, which
	// can run on any goroutine.
	evals   []goEval
	evalsMu sync.Mutex
}

// goEval is a call of [Go.Eval].
type goEval struct {

	// source is the index of its first source in those of the interpreter.
	source int

	// lines is the number of lines added before the code.
	lines int

	// callbackError is the function for the errors of its functions.
	callbackError func(err error)
}

// NewGo returns a new interpreter of Go code, writing its output to out,
// with the symbols of [basesymbols.Values], [coresymbols.Values], the mvm
// core standard library and [DotPackage] imported, and with all of these
// packages usable without an import.
func NewGo(out io.Writer) (*Go, error) {
	Load()
	in := interp.NewInterpreter(golang.GoSpec)
	in.SetIO(strings.NewReader(""), out, out)
	basesymbols.Import(in, stdlib.Values, basesymbols.Values, coresymbols.Values, map[string]map[string]reflect.Value{DotPackage: DotValues()})
	g := &Go{Interp: in}
	in.SetPanicFunc(g.panicFunc)
	return g, nil
}

// DotValues returns the values of the names of [DotPackage].
func DotValues() map[string]reflect.Value {
	values := map[string]reflect.Value{
		"b": reflect.ValueOf(interpreterParent),
	}
	// Each is bound as a variable holding the value, a pointer to it, as mvm
	// binds package variables: a pointer value bound as itself would be
	// taken for a variable of its element type.
	for name, v := range content.CodeSymbols {
		rv := reflect.New(reflect.TypeOf(v))
		rv.Elem().Set(reflect.ValueOf(v))
		values[name] = rv
	}
	return values
}

// Eval runs the given Go code. Code without a main function is run in one,
// so that it can be a list of statements, which then also handles type
// declarations correctly; code with a main function, with declarations
// outside of it, runs it. The names of [DotPackage] are imported in the
// same source, as each Eval makes a new main function.
func (g *Go) Eval(src string) (reflect.Value, error) {
	lines := 1 // added before the code
	if !strings.Contains(src, "func main()") {
		src = "func main() {\n" + src + "\n}"
		lines++
	}
	g.evalsMu.Lock()
	g.evals = append(g.evals, goEval{source: len(g.Sources), lines: lines, callbackError: g.callbackError})
	g.evalsMu.Unlock()
	v, err := g.Interp.Eval("code", fmt.Sprintf("import . %q\n", DotPackage)+src)
	if err == nil {
		return v, nil
	}
	if d, ok := g.Diagnose(err); ok && d.Source == "code" && d.Line > lines {
		return v, &Error{Line: d.Line - lines, Col: d.Col, Msg: d.Msg, Err: err}
	}
	return v, err
}

// OnCallbackError implements [CallbackInterpreter].
func (g *Go) OnCallbackError(fun func(err error)) { g.callbackError = fun }

// panicFunc handles the error of a function of the code that ran after
// Eval returned (see [interp.Interp.SetPanicFunc]), if there is a
// function for it: that of the Eval of the outermost function of the calls
// that panicked, with the innermost position in its code.
func (g *Go) panicFunc(err error) bool {
	g.evalsMu.Lock()
	evals := g.evals // only appended to
	g.evalsMu.Unlock()
	if len(evals) == 0 {
		return false
	}
	evalOf := func(p interp.Position) int {
		if p.Source != "code" {
			return -1
		}
		for i := len(evals) - 1; i >= 0; i-- {
			if evals[i].source <= p.Index {
				return i
			}
		}
		return -1
	}
	ei := -1
	var at interp.Position
	for _, p := range slices.Backward(g.PanicPositions(err)) {
		i := evalOf(p)
		if i >= 0 && ei < 0 {
			ei = i
		}
		if i >= 0 && i == ei && p.Line > evals[i].lines {
			at = p
		}
	}
	if ei < 0 {
		ei = len(evals) - 1
	}
	ev := &evals[ei]
	if ev.callbackError == nil {
		return false
	}
	if at.Line > 0 {
		d, _ := g.Diagnose(err)
		err = &Error{Line: at.Line - ev.lines, Col: at.Col, Msg: d.Msg, Err: err}
	}
	ev.callbackError(err)
	return true
}

// ErrorFunc returns a function for [CallbackInterpreter.OnCallbackError]
// that adds the errors to those of the code that is now in the given text
// editor, in the given parent widget of the code (see [content.AddCodeErrors]).
// The error is added later, with the lock of the parent, as the function that
// has it can run while the widgets are being updated, or on any goroutine.
func ErrorFunc(ed *textcore.Editor, parent *core.Frame) func(err error) {
	src := ed.Lines.String()
	return func(err error) {
		go func() {
			parent.AsyncLock()
			defer parent.AsyncUnlock()
			if ed.This == nil || ed.Lines == nil || ed.Lines.String() != src {
				// The code was edited, so the position is not in it.
				content.AddCodeErrors(nil, parent, fmt.Errorf("%v (in the code before it was edited)", err))
				return
			}
			content.AddCodeErrors(ed, parent, err)
		}()
	}
}

// Error is an error of Go code at a position in it, which
// content.ShowCodeErrors shows there.
type Error struct {

	// Line and Col are the 1-based line and column (in bytes) of the error.
	Line, Col int

	// Msg is the message of the error, without its position.
	Msg string

	// Err is the error of the interpreter.
	Err error
}

func (e *Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Col, e.Msg) }

func (e *Error) Unwrap() error { return e.Err }

// CodePos returns the 1-based line and column of the error in the code.
func (e *Error) CodePos() (line, col int) { return e.Line, e.Col }

// CodeMessage returns the message of the error, without its position.
func (e *Error) CodeMessage() string { return e.Msg }

// ResetGoalInterpreter makes the next Goal code block use a new Goal
// interpreter. It is the value of [content.NewPageInitFunc], so that each
// page has its own.
func ResetGoalInterpreter() {
	currentGoal = nil
}

// getInterpreter returns the interpreter for the given language: a new one,
// except for Goal, whose interpreter of the current page is used for all of
// its code blocks. new is whether it is a new one.
func getInterpreter(language string) (in Interpreter, new bool, err error) {
	if language == "Goal" && currentGoal != nil {
		return currentGoal, false, nil
	}
	f := Interpreters[language]
	if f == nil {
		return nil, false, fmt.Errorf("no entry in mvmcore.Interpreters for language %q", language)
	}
	in, err = f(&interpOutput)
	if err != nil {
		return nil, false, fmt.Errorf("making the %s interpreter: %w", language, err)
	}
	if language == "Goal" {
		currentGoal = in
	}
	return in, true, nil
}

// replayGoal runs in the new Goal interpreter in the Goal code blocks of the
// page that ran compiled before ([content.GoalReplay]), so that it has the
// variables that they made.
func replayGoal(in Interpreter) {
	replay := content.GoalReplay
	content.GoalReplay = nil
	for _, src := range replay {
		interpOutput.Reset()
		if _, err := in.Eval(src); err != nil {
			errors.Log(fmt.Errorf("mvmcore: running the compiled Goal code of the page again: %w", err))
		}
	}
	interpOutput.Reset()
}

// BindTextEditor binds the given text editor to an mvm interpreter such that
// the contents of the text editor are interpreted as code of the given
// language, which is run in the context of the given parent widget. It is
// the value of [content.BindTextEditor] when this package is imported.
func BindTextEditor(ed *textcore.Editor, parent *core.Frame, language string) {
	oc := func() {
		in, new, err := getInterpreter(language)
		if err != nil {
			core.ErrorSnackbar(ed, err)
			return
		}
		SetParent(parent)
		// a program that runs a window adds it to parent, but only while it runs
		defer func() { core.ExternalParent = nil }()
		if BeforeEval != nil {
			if after := BeforeEval(parent); after != nil {
				defer after()
			}
		}
		if new && language == "Goal" {
			replayGoal(in)
		}
		parent.DeleteChildren()

		if ci, ok := in.(CallbackInterpreter); ok {
			ci.OnCallbackError(ErrorFunc(ed, parent))
		}
		interpOutput.Reset()
		err = evalRecover(in, ed.Lines.String())
		if ostr := interpOutput.String(); len(ostr) > 0 {
			out := textcore.NewEditor(parent)
			out.SetReadOnly(true)
			out.Lines.Settings.LineNumbers = false
			out.Lines.SetString(ostr)
		}
		content.ShowCodeErrors(ed, parent, err)
		parent.Update()
	}
	ed.OnChange(func(e events.Event) { oc() })
	oc()
}

// evalRecover runs the given code with the given interpreter, returning a
// panic of the interpreter as an error, as of its parser on code that is
// being typed (as `icons.`), instead of crashing the app (#1454).
func evalRecover(in Interpreter, src string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	_, err = in.Eval(src)
	return err
}

// SetParent sets the parent widget of the code that runs next, b, in which
// the widgets that it makes are added (see [core.ExternalParent]).
func SetParent(parent *core.Frame) {
	core.ExternalParent = parent
	*interpreterParent = parent
}

// autoPlanName returns a unique name for each tree.AddChild call of the
// code, replacing tree.AutoPlanName, whose name from the call stack would
// not tell apart the calls of interpreted code.
func autoPlanName(int) string {
	return fmt.Sprintf("mvm-%v", autoPlanNameCounter.Add(1))
}
