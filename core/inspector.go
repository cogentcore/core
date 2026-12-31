// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"reflect"

	"cogentcore.org/core/base/iox/jsonx"
	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
)

// Inspector represents a [tree.Node] with a [Tree] and a [Form].
type Inspector struct {
	Frame

	// Root is the root of the tree being edited.
	Root tree.Node

	// currentNode is the currently selected node in the tree.
	currentNode tree.Node

	// filename is the current filename for saving / loading
	filename Filename

	treeWidget *Tree
}

func (is *Inspector) Init() {
	is.Frame.Init()
	is.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
		s.Direction = styles.Column
	})

	var titleWidget *Text
	tree.AddChildAt(is, "title", func(w *Text) {
		titleWidget = w
		is.currentNode = is.Root
		w.SetType(TextHeadlineSmall)
		w.Styler(func(s *styles.Style) {
			s.Grow.Set(1, 0)
			s.Align.Self = styles.Center
		})
		w.Updater(func() {
			w.SetText(translate.Sprintf("Inspector of %s (%s)", is.currentNode.AsTree().Name, labels.FriendlyTypeName(reflect.TypeOf(is.currentNode))))
		})
	})
	renderRebuild := func() {
		sc, ok := is.Root.(*Scene)
		if !ok {
			return
		}
		sc.runInWindow(is.AsWidget(), func() {
			sc.renderContext().rebuild = true // trigger full rebuild
		})
	}
	tree.AddChildAt(is, "splits", func(w *Splits) {
		w.SetSplits(.3, .7)
		var form *Form
		tree.AddChildAt(w, "tree-frame", func(w *Frame) {
			w.Styler(func(s *styles.Style) {
				s.Background = colors.Scheme.SurfaceContainerLow
				s.Direction = styles.Column
				s.Overflow.Set(styles.OverflowAuto)
				s.Gap.Zero()
			})
			tree.AddChildAt(w, "tree", func(w *Tree) {
				// (its nodes are as wide as the frame, which scrolls
				// them when they are wider, as of long names)
				is.treeWidget = w
				w.OnSelect(func(e events.Event) {
					if len(w.SelectedNodes) == 0 {
						return
					}
					sn := w.SelectedNodes[0].AsCoreTree().SyncNode
					is.currentNode = sn
					// Note: doing Update on the entire inspector reverts all tree expansion,
					// so we only want to update the title and form
					titleWidget.Update()
					form.SetStruct(sn).Update()

					sc, ok := is.Root.(*Scene)
					if !ok {
						return
					}
					if wb := AsWidget(sn); wb != nil {
						// The inspected scene is typically in another window.
						sc.runInWindow(is.AsWidget(), func() {
							pselw := sc.selectedWidget
							sc.selectedWidget = sn.(Widget)
							wb.NeedsRender()
							if pselw != nil {
								pselw.AsWidget().NeedsRender()
							}
						})
					}
				})
				w.OnChange(func(e events.Event) {
					renderRebuild()
				})
				w.SyncTree(is.Root)
			})
		})
		tree.AddChildAt(w, "struct", func(w *Form) {
			form = w
			w.OnChange(func(e events.Event) {
				renderRebuild()
			})
			w.OnClose(func(e events.Event) {
				sc, ok := is.Root.(*Scene)
				if !ok {
					return
				}
				sc.runInWindow(is.AsWidget(), func() {
					if sc.renderBBoxes {
						is.toggleSelectionModeOf(sc)
					}
					pselw := sc.selectedWidget
					sc.selectedWidget = nil
					if pselw != nil {
						pselw.AsWidget().NeedsRender()
					}
				})
			})
			w.Updater(func() {
				w.SetStruct(is.currentNode)
			})
		})
	})
}

// save saves the tree to current filename, in a standard JSON-formatted file.
func (is *Inspector) save() error { //types:add
	if is.Root == nil {
		return nil
	}
	if is.filename == "" {
		return nil
	}

	err := jsonx.Save(is.Root, string(is.filename))
	if err != nil {
		return err
	}
	return nil
}

// saveAs saves tree to given filename, in a standard JSON-formatted file
func (is *Inspector) saveAs(filename Filename) error { //types:add
	if is.Root == nil {
		return nil
	}
	err := jsonx.Save(is.Root, string(filename))
	if err != nil {
		return err
	}
	is.filename = filename
	is.NeedsRender() // notify our editor
	return nil
}

// open opens tree from given filename, in a standard JSON-formatted file
func (is *Inspector) open(filename Filename) error { //types:add
	if is.Root == nil {
		return nil
	}
	err := jsonx.Open(is.Root, string(filename))
	if err != nil {
		return err
	}
	is.filename = filename
	is.NeedsRender() // notify our editor
	return nil
}

// toggleSelectionMode toggles the editor between selection mode or not.
// In selection mode, bounding boxes are rendered around each Widget,
// and clicking on a Widget pulls it up in the inspector.
func (is *Inspector) toggleSelectionMode() { //types:add
	sc, ok := is.Root.(*Scene)
	if !ok {
		return
	}
	sc.runInWindow(is.AsWidget(), func() {
		is.toggleSelectionModeOf(sc)
	})
}

// toggleSelectionModeOf does [Inspector.toggleSelectionMode] for the given
// inspected scene, in its window.
func (is *Inspector) toggleSelectionModeOf(sc *Scene) {
	sc.renderBBoxes = !sc.renderBBoxes
	if sc.renderBBoxes {
		ch := make(chan Widget)
		sc.selectedWidgetChan = ch
		sc.Stage.raise() // (here, in the window of the scene, with its lock)
		go is.selectionMonitor(sc, ch)
	} else {
		if sc.selectedWidgetChan != nil {
			close(sc.selectedWidgetChan)
		}
		sc.selectedWidgetChan = nil
	}
	sc.NeedsLayout()
}

// selectionMonitor monitors for the widget of the given inspected scene
// that is selected, sent on the given channel, in its own goroutine.
func (is *Inspector) selectionMonitor(sc *Scene, ch chan Widget) {
	sw, ok := <-ch
	if !ok || sw == nil {
		return
	}
	tv := is.treeNodeOf(sw)
	if tv == nil {
		MessageSnackbar(is, translate.Sprintf("Inspector: tree node missing: %v", sw))
		return
	}
	is.AsyncLock() // coming from other tree
	tv.OpenParents()
	tv.SelectEvent(events.SelectOne)
	tv.ScrollToThis()
	is.Scene.Stage.raise()
	is.AsyncUnlock()

	sc.AsyncLock()
	sc.renderBBoxes = false
	if sc.selectedWidgetChan != nil {
		close(sc.selectedWidgetChan)
	}
	sc.selectedWidgetChan = nil
	sc.NeedsRender()
	sc.AsyncUnlock()
}

// treeNodeOf returns the node of the tree of the inspector for the given
// widget, or for its nearest ancestor that is in the tree, as for a part
// of a widget, which is not in the tree; or nil.
func (is *Inspector) treeNodeOf(w Widget) *Tree {
	if tv := is.treeWidget.FindSyncNode(w); tv != nil {
		return tv
	}
	for k := range w.AsTree().Ancestors() {
		if tv := is.treeWidget.FindSyncNode(k); tv != nil {
			return tv
		}
	}
	return nil
}

// inspectApp displays [TheApp].
func (is *Inspector) inspectApp() { //types:add
	d := NewBody("Inspect app")
	NewForm(d).SetStruct(TheApp).SetReadOnly(true)
	d.RunFullDialog(is)
}

func (is *Inspector) MakeToolbar(p *tree.Plan) {
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(is.toggleSelectionMode).SetText("Select element").SetIcon(icons.ArrowSelectorTool)
		w.Updater(func() {
			_, ok := is.Root.(*Scene)
			w.SetEnabled(ok)
		})
	})
	tree.Add(p, func(w *Separator) {})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(is.open).SetIcon(icons.Open).SetKey(keymap.Open)
		w.Args[0].SetValue(is.filename).SetTag(`extension:".json"`)
	})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(is.save).SetIcon(icons.Save).SetKey(keymap.Save)
		w.Updater(func() {
			w.SetEnabled(is.filename != "")
		})
	})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(is.saveAs).SetIcon(icons.SaveAs).SetKey(keymap.SaveAs)
		w.Args[0].SetValue(is.filename).SetTag(`extension:".json"`)
	})
	tree.Add(p, func(w *Separator) {})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(is.inspectApp).SetIcon(icons.Devices)
	})
}

// InspectorWindow opens an interactive editor of the given tree
// in a new window.
func InspectorWindow(n tree.Node) {
	if RecycleMainWindow(n) {
		return
	}
	d := NewBody("Inspector")
	makeInspector(d, n)
	st := d.NewWindow() // (it shows its title above the tree)
	if w := AsWidget(n); w != nil && w.Scene != nil {
		st.shareLockOf = w.Scene
	}
	st.Run()
}

// makeInspector configures the given body to have an interactive inspector
// of the given tree.
func makeInspector(b *Body, n tree.Node) {
	b.SetTitle("Inspector").SetData(n)
	if n != nil {
		b.Name += "-" + n.AsTree().Name
		b.Title += ": " + n.AsTree().Name
	}
	is := NewInspector(b)
	is.SetRoot(n)
	b.AddTopBar(func(bar *Frame) {
		NewToolbar(bar).Maker(is.MakeToolbar)
	})
}
