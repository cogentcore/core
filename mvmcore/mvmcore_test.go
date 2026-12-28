// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mvmcore

import (
	"bytes"
	"testing"

	"cogentcore.org/core/content"
	"cogentcore.org/core/core"
)

// run runs src with b a new frame, and returns the frame and the output.
func run(t *testing.T, src string) (*core.Frame, string) {
	t.Helper()
	var out bytes.Buffer
	in, err := NewGo(&out)
	if err != nil {
		t.Fatal(err)
	}
	b := core.NewBody()
	fr := core.NewFrame(b)
	*interpreterParent = fr
	if _, err := in.Eval(src); err != nil {
		t.Fatal(err)
	}
	return fr, out.String()
}

func TestButton(t *testing.T) {
	fr, _ := run(t, `core.NewButton(b).SetText("Hello")`)
	if fr.NumChildren() != 1 {
		t.Fatalf("got %d children", fr.NumChildren())
	}
	if bt, ok := fr.Child(0).(*core.Button); !ok || bt.Text != "Hello" {
		t.Errorf("got %T %v", fr.Child(0), fr.Child(0))
	}
}

func TestPrint(t *testing.T) {
	_, out := run(t, `fmt.Println("hi", 1+2)`)
	if out != "hi 3\n" {
		t.Errorf("got %q", out)
	}
}

func TestEvents(t *testing.T) {
	fr, _ := run(t, `
count := 0
bt := core.NewButton(b).SetText("Click")
bt.OnClick(func(e events.Event) {
	count++
	bt.SetText(strconv.Itoa(count))
})`)
	if fr.NumChildren() != 1 {
		t.Fatalf("got %d children", fr.NumChildren())
	}
}

func TestMakerAndBind(t *testing.T) {
	fr, _ := run(t, `
name := "Gopher"
fr := core.NewFrame(b)
fr.Maker(func(p *tree.Plan) {
	tree.Add(p, func(w *core.Text) { w.SetText("x") })
	tree.AddAt(p, "b", func(w *core.Button) { w.SetText("y") })
})
fr.Update()
core.Bind(&name, core.NewTextField(b))`)
	if fr.NumChildren() != 2 {
		t.Fatalf("got %d children", fr.NumChildren())
	}
	inner := fr.Child(0).(*core.Frame)
	if inner.NumChildren() != 2 {
		t.Errorf("inner frame has %d children", inner.NumChildren())
	}
	if tf := fr.Child(1).(*core.TextField); tf.Text() != "Gopher" {
		t.Errorf("text field has %q", tf.Text())
	}
}

func TestTypes(t *testing.T) {
	_, out := run(t, `
type person struct {
	Name string
	Age  int
}
p := &person{Name: "Go", Age: 16}
core.NewForm(b).SetStruct(p)
fmt.Println(p.Name)`)
	if out != "Go\n" {
		t.Errorf("got %q", out)
	}
}

// TestCodeSymbols checks that the values of content.CodeSymbols, pointers
// and others, can be used by code as they are.
func TestCodeSymbols(t *testing.T) {
	b := core.NewBody()
	root := core.NewFrame(b)
	content.CodeSymbols["root"] = root
	content.CodeSymbols["label"] = "text"
	defer delete(content.CodeSymbols, "root")
	defer delete(content.CodeSymbols, "label")
	var out bytes.Buffer
	in, err := NewGo(&out)
	if err != nil {
		t.Fatal(err)
	}
	*interpreterParent = core.NewFrame(b)
	if _, err := in.Eval(`fr := core.NewFrame(root); fmt.Println(fr.Parent == root, label)`); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "true text\n" {
		t.Errorf("got %q", got)
	}
}

// TestEvalIncomplete tests that code being typed, which can panic in the
// parser of the interpreter (as a package name and a dot with no name
// after it), gives an error instead of crashing the app (#1454).
func TestEvalIncomplete(t *testing.T) {
	var out bytes.Buffer
	in, err := NewGo(&out)
	if err != nil {
		t.Fatal(err)
	}
	*interpreterParent = core.NewFrame(core.NewBody())
	for _, src := range []string{
		`core.NewButton(b).SetText("Click me!").SetIcon(icons.)`,
		`core.NewButton(b).SetText("Click me!").SetIcon(icons)`,
	} {
		if err := evalRecover(in, src); err == nil {
			t.Errorf("no error for %s", src)
		}
	}
}

// TestKeymapChanges tests the generic functions of keymap, which use a map
// of a type parameter and import the maps and events/key packages.
func TestKeymapChanges(t *testing.T) {
	_, out := run(t, `
defaults := map[key.Chord]int{"A": 1, "B": 2}
changed, removed := keymap.KeyChanges(map[key.Chord]int{"A": 3}, defaults)
fmt.Println(changed, removed, keymap.ApplyKeyChanges(defaults, changed, removed))`)
	if want := "map[A:3] [B] map[A:3]\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
