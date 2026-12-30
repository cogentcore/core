// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"reflect"
	"slices"
	"strings"

	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/fonts"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/tree"
	"cogentcore.org/core/types"
	"golang.org/x/exp/maps"
)

// ListButton represents a slice or array value with a button that opens a [List].
type ListButton struct {
	Button
	Slice any

	// DragMoves is whether dragging the rows of the list moves them by
	// default (see [ListBase.DragMoves]), as set by the drag-moves:"+"
	// struct tag.
	DragMoves bool
}

func (lb *ListButton) WidgetValue() any { return &lb.Slice }

func (lb *ListButton) Init() {
	lb.Button.Init()
	lb.SetType(ButtonTonal).SetIcon(icons.Edit)
	lb.Updater(func() {
		lb.SetText(labels.FriendlySliceLabel(reflect.ValueOf(lb.Slice)))
	})
	InitValueButton(lb, true, func(d *Body) {
		up := reflectx.Underlying(reflect.ValueOf(lb.Slice))
		if up.Type().Kind() != reflect.Array && reflectx.NonPointerType(reflectx.SliceElementType(lb.Slice)).Kind() == reflect.Struct {
			tb := NewTable(d).SetSlice(lb.Slice)
			tb.SetValueTitle(lb.ValueTitle).SetReadOnly(lb.IsReadOnly())
			tb.DragMoves = lb.DragMoves
			d.AddTopBar(func(bar *Frame) {
				NewToolbar(bar).Maker(tb.MakeToolbar)
			})
		} else {
			sv := NewList(d).SetSlice(lb.Slice)
			sv.SetValueTitle(lb.ValueTitle).SetReadOnly(lb.IsReadOnly())
			sv.DragMoves = lb.DragMoves
			d.AddTopBar(func(bar *Frame) {
				NewToolbar(bar).Maker(sv.MakeToolbar)
			})
		}
	})
}

// FormButton represents a struct value with a button that opens a [Form].
type FormButton struct {
	Button
	Struct any
}

func (fb *FormButton) WidgetValue() any { return &fb.Struct }

func (fb *FormButton) Init() {
	fb.Button.Init()
	fb.SetType(ButtonTonal).SetIcon(icons.Edit)
	fb.Updater(func() {
		fb.SetText(labels.FriendlyStructLabel(reflect.ValueOf(fb.Struct)))
	})
	InitValueButton(fb, true, func(d *Body) {
		fm := NewForm(d).SetStruct(fb.Struct)
		fm.OnChange(func(e events.Event) {
			if up, ok := fb.Struct.(Updater); ok {
				up.Update()
				fm.Update()
			}
		})
		fm.SetValueTitle(fb.ValueTitle).SetReadOnly(fb.IsReadOnly())
		if tb, ok := fb.Struct.(ToolbarMaker); ok {
			d.AddTopBar(func(bar *Frame) {
				NewToolbar(bar).Maker(tb.MakeToolbar)
			})
		}
	})
}

// Updater is an interface for the Update method,
// called by FormButton on changes.
type Updater interface {
	Update()
}

// KeyedListButton represents a map value with a button that opens a [KeyedList].
type KeyedListButton struct {
	Button
	Map any
}

func (kb *KeyedListButton) WidgetValue() any { return &kb.Map }

func (kb *KeyedListButton) Init() {
	kb.Button.Init()
	kb.SetType(ButtonTonal).SetIcon(icons.Edit)
	kb.Updater(func() {
		kb.SetText(labels.FriendlyMapLabel(reflect.ValueOf(kb.Map)))
	})
	InitValueButton(kb, true, func(d *Body) {
		kl := NewKeyedList(d).SetMap(kb.Map)
		kl.SetValueTitle(kb.ValueTitle).SetReadOnly(kb.IsReadOnly())
		d.AddTopBar(func(bar *Frame) {
			NewToolbar(bar).Maker(kl.MakeToolbar)
		})
	})
}

// TreeButton represents a [tree.Node] value with a button.
type TreeButton struct {
	Button
	Tree tree.Node
}

func (tb *TreeButton) WidgetValue() any { return &tb.Tree }

func (tb *TreeButton) Init() {
	tb.Button.Init()
	tb.SetType(ButtonTonal).SetIcon(icons.Edit)
	tb.Updater(func() {
		path := "None"
		if !reflectx.UnderlyingPointer(reflect.ValueOf(tb.Tree)).IsNil() {
			path = tb.Tree.AsTree().String()
		}
		tb.SetText(path)
	})
	InitValueButton(tb, true, func(d *Body) {
		if !reflectx.UnderlyingPointer(reflect.ValueOf(tb.Tree)).IsNil() {
			makeInspector(d, tb.Tree)
		}
	})
}

func (tb *TreeButton) WidgetTooltip(pos image.Point) (string, image.Point) {
	if reflectx.UnderlyingPointer(reflect.ValueOf(tb.Tree)).IsNil() {
		return tb.Tooltip, tb.DefaultTooltipPos()
	}
	tpa := "(" + tb.Tree.AsTree().Path() + ")"
	if tb.Tooltip == "" {
		return tpa, tb.DefaultTooltipPos()
	}
	return tpa + " " + tb.Tooltip, tb.DefaultTooltipPos()
}

// TypeChooser represents a [types.Type] value with a chooser.
type TypeChooser struct {
	Chooser
}

func (tc *TypeChooser) Init() {
	tc.Chooser.Init()
	tc.SetTypes(maps.Values(types.Types)...)
}

// IconButton represents an [icons.Icon] with a [Button] that opens
// a dialog for selecting the icon.
type IconButton struct {
	Button
}

func (ib *IconButton) WidgetValue() any { return &ib.Icon }

func (ib *IconButton) Init() {
	ib.Button.Init()
	ib.Updater(func() {
		if !ib.Icon.IsSet() {
			ib.SetText("Select an icon")
		} else {
			ib.SetText("")
		}
		if ib.IsReadOnly() {
			ib.SetType(ButtonText)
			if !ib.Icon.IsSet() {
				ib.SetText("").SetIcon(icons.Blank)
			}
		} else {
			ib.SetType(ButtonTonal)
		}
	})
	InitValueButton(ib, false, func(d *Body) {
		d.SetTitle("Select an icon")
		ib.makeIconChooser(d)
	})
}

// iconChoice is an icon in the dialog of an [IconButton].
type iconChoice struct {
	// Icon is the icon.
	Icon icons.Icon

	// Name is the name of the icon, once all of the icons are gotten.
	Name string
}

// makeIconChooser makes the dialog of an [IconButton], which offers the
// icons that the app has used, and then all of the standard icons (see
// [icons.All]), which it gets in a goroutine, with a field to search for
// them by name.
func (ib *IconButton) makeIconChooser(d *Body) {
	used := icons.Used()
	loaded := icons.Loaded()
	choices := iconChoices(loaded, used)
	var shown []iconChoice
	search := NewTextField(d).SetPlaceholder("Search").SetLeadingIcon(icons.Search)
	search.Styler(func(s *styles.Style) {
		s.Min.X.Em(20)
	})
	filter := func() {
		shown = filterIconChoices(choices, search.Text())
	}
	filter()

	si := 0
	tb := NewTable(d)
	tb.SetSlice(&shown).SetSelectedField("Icon").SetSelectedValue(ib.Icon).BindSelect(&si)
	tb.OnChange(func(e events.Event) {
		if si >= 0 && si < len(shown) {
			ib.Icon = shown[si].Icon
		}
	})
	update := func() {
		filter()
		tb.SetSelectedField("Icon").SetSelectedValue(ib.Icon)
		tb.Update()
	}
	search.OnInput(func(e events.Event) {
		update()
	})

	if loaded != nil {
		return
	}
	go func() {
		all, err := icons.All()
		if err != nil {
			return // (the used icons)
		}
		sc := tb.Scene
		if sc == nil {
			return
		}
		<-sc.shown
		if !tb.AsyncLockIfShown() {
			return
		}
		defer tb.AsyncUnlock()
		choices = iconChoices(all, used)
		update()
	}()
}

// iconChoices returns the choices of the given icons, by name, and the
// given used icons that are not among them, as icons of the app itself,
// in the order of their names (with those without names last).
func iconChoices(all map[string]icons.Icon, used []icons.Icon) []iconChoice {
	choices := make([]iconChoice, 0, len(all)+len(used))
	for name, ic := range all {
		choices = append(choices, iconChoice{Icon: ic, Name: name})
	}
	for _, ic := range used {
		if name := icons.Name(ic); name == "" || all == nil {
			choices = append(choices, iconChoice{Icon: ic, Name: name})
		}
	}
	slices.SortStableFunc(choices, func(a, b iconChoice) int {
		switch {
		case a.Name == b.Name:
			return 0
		case a.Name == "":
			return 1
		case b.Name == "":
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return choices
}

// filterIconChoices returns the choices whose names contain the given
// text, ignoring case, or all of them if it is empty.
func filterIconChoices(choices []iconChoice, text string) []iconChoice {
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return slices.Clone(choices)
	}
	var shown []iconChoice
	for _, c := range choices {
		if strings.Contains(strings.ToLower(c.Name), text) {
			shown = append(shown, c)
		}
	}
	return shown
}

// FontName is used to specify a font family name.
// It results in a [FontButton] [Value].
type FontName = rich.FontName

// FontButton represents a [FontName] with a [Button] that opens
// a dialog for selecting the font family.
type FontButton struct {
	Button
}

func (fb *FontButton) WidgetValue() any { return &fb.Text }

func (fb *FontButton) Init() {
	fb.Button.Init()
	fb.SetType(ButtonTonal)
	fb.Updater(func() {
		if fb.Text == "" {
			fb.SetText("(default)")
		}
	})
	InitValueButton(fb, false, func(d *Body) {
		d.SetTitle("Select a font family")
		si := 0
		fi := fonts.Families(fb.Scene.TextShaper().FontList())
		tb := NewTable(d)
		tb.SetSlice(&fi).SetSelectedField("Family").SetSelectedValue(fb.Text).BindSelect(&si)
		tb.SetTableStyler(func(w Widget, s *styles.Style, row, col int) {
			if col != 1 {
				return
			}
			s.Font.CustomFont = rich.FontName(fi[row].Family)
			s.Font.Family = rich.Custom
			s.Font.Size.Dp(24)
		})
		tb.OnChange(func(e events.Event) {
			fb.Text = fi[si].Family
		})
	})
}

// HighlightingName is a highlighting style name.
type HighlightingName = highlighting.HighlightingName

// HighlightingButton represents a [HighlightingName] with a button.
type HighlightingButton struct {
	Button
	HighlightingName string
}

func (hb *HighlightingButton) WidgetValue() any { return &hb.HighlightingName }

func (hb *HighlightingButton) Init() {
	hb.Button.Init()
	hb.SetType(ButtonTonal).SetIcon(icons.Brush)
	hb.Updater(func() {
		hb.SetText(hb.HighlightingName)
	})
	InitValueButton(hb, false, func(d *Body) {
		d.SetTitle("Select a syntax highlighting style")
		si := 0
		ls := NewList(d).SetSlice(&highlighting.StyleNames).SetSelectedValue(hb.HighlightingName).BindSelect(&si)
		ls.OnChange(func(e events.Event) {
			hb.HighlightingName = highlighting.StyleNames[si]
		})
	})
}

// HighlightingEditor opens an editor of highlighting styles.
func HighlightingEditor(st *highlighting.Styles) {
	if RecycleMainWindow(st) {
		return
	}

	d := NewBody("Highlighting styles").SetData(st)
	NewText(d).SetType(TextSupporting).SetText("View standard to see the builtin styles, from which you can add and customize by saving ones from the standard and then loading them into a custom file to modify.")
	kl := NewKeyedList(d).SetMap(st)
	highlighting.StylesChanged = false
	kl.OnChange(func(e events.Event) {
		highlighting.StylesChanged = true
	})
	d.AddTopBar(func(bar *Frame) {
		NewToolbar(bar).Maker(func(p *tree.Plan) {
			tree.Add(p, func(w *FuncButton) {
				w.SetFunc(st.OpenJSON).SetText("Open from file").SetIcon(icons.Open)
				w.Args[0].SetTag(`extension:".highlighting"`)
			})
			tree.Add(p, func(w *FuncButton) {
				w.SetFunc(st.SaveJSON).SetText("Save to file").SetIcon(icons.Save)
				w.Args[0].SetTag(`extension:".highlighting"`)
			})
			tree.Add(p, func(w *Button) {
				w.SetText("View standard").SetIcon(icons.Visibility).OnClick(func(e events.Event) {
					HighlightingEditor(&highlighting.StandardStyles)
				})
			})
			tree.Add(p, func(w *Separator) {})
			kl.MakeToolbar(p)
		})
	})
	d.RunWindow() // note: no context here so not dialog
}

// ImageButton represents an image.Image value with a button that opens a [Image].
type ImageButton struct {
	Button
	Image image.Image
}

func (fb *ImageButton) WidgetValue() any { return &fb.Image }

func (fb *ImageButton) Init() {
	fb.Button.Init()
	fb.SetType(ButtonTonal).SetIcon(icons.Edit)
	fb.Updater(func() {
		if fb.Image == nil {
			fb.SetText("nil image")
		} else {
			sz := fb.Image.Bounds().Size()
			fb.SetText(translate.Sprintf("image (%d x %d)", sz.X, sz.Y))
		}
	})
	InitValueButton(fb, true, func(d *Body) {
		fm := NewImage(d).SetImage(fb.Image)
		fm.SetValueTitle(fb.ValueTitle).SetReadOnly(fb.IsReadOnly())
	})
}

// NilValue is the [Value] of a nil pointer or interface. It shows "nil",
// and for a pointer to a type that can be made, a button that sets the
// pointer to a new zero value, after which the value is shown with the
// [Value] for its type. It is bound to a pointer to the nil pointer or
// interface, such as the address of the field that has it.
type NilValue struct {
	Frame

	// value is the pointer to the nil pointer or interface.
	value any
}

func (nv *NilValue) WidgetValue() any { return nv.value }

func (nv *NilValue) SetWidgetValue(value any) error {
	nv.value = value
	return nil
}

func (nv *NilValue) Init() {
	nv.Frame.Init()
	nv.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
		s.Gap.X.Em(0.5)
	})
	nv.Maker(func(p *tree.Plan) {
		tree.AddAt(p, "text", func(w *Text) {
			w.SetText("nil")
			w.Styler(func(s *styles.Style) {
				s.Color = colors.Scheme.OnSurfaceVariant
			})
		})
		typ := nv.newType()
		if typ == nil || nv.IsReadOnly() {
			return
		}
		tree.AddAt(p, "new", func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.Add)
			w.Updater(func() {
				if typ := nv.newType(); typ != nil {
					w.SetTooltip(translate.Sprintf("New %s", translate.Text(labels.FriendlyTypeName(typ))))
				}
			})
			w.OnClick(func(e events.Event) {
				nv.New()
			})
		})
	})
}

// nilPointer returns the nil pointer or interface that the value points
// to, through any pointers and interfaces that are not nil, or an invalid
// value if there is none.
func (nv *NilValue) nilPointer() reflect.Value {
	v := reflect.ValueOf(nv.value)
	for v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) {
		if v.IsNil() {
			return v
		}
		v = v.Elem()
	}
	return reflect.Value{}
}

// newType returns the type of the value that [NilValue.New] makes, or
// nil if it cannot make one: the value is not a settable nil pointer, or
// it is an interface, or a pointer to an interface, function, channel or
// tree node (which has to be made by its parent).
func (nv *NilValue) newType() reflect.Type {
	v := nv.nilPointer()
	if !v.IsValid() || v.Kind() != reflect.Pointer || !v.CanSet() {
		return nil
	}
	typ := v.Type().Elem()
	if !newableType(typ) || tree.IsNode(v.Type()) {
		return nil
	}
	return typ
}

// New sets the nil pointer to a new zero value, if it can (see
// [NilValue.newType]), and sends a change event, after which the value
// is shown with the [Value] for its type.
func (nv *NilValue) New() {
	typ := nv.newType()
	if typ == nil {
		return
	}
	nv.nilPointer().Set(reflectx.NonNilNew(typ))
	nv.SendChange()
}

// newableType returns whether a useful new value of the given type can be
// made as a zero value: not an interface, function or channel, whose zero
// values are nil.
func newableType(typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Interface, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return false
	}
	return true
}

// isNilValue returns whether the given value is a nil pointer or
// interface, as [reflectx.Underlying] returns for a value that has one.
func isNilValue(v reflect.Value) bool {
	return v.IsValid() && (v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface) && v.IsNil()
}
