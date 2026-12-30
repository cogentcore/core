// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"
	"unicode"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/core"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/htmlcore"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/svg"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/tree"
)

// allIcons is the handler of the all-icons element: a button that gets all
// of the standard icons ([icons.All]) when it is clicked, and is then
// replaced by a grid of them with a field to search for them by name.
func allIcons(ctx *htmlcore.Context) bool {
	fr := core.NewFrame(ctx.BlockParent())
	fr.Styler(styleIconGrid)
	bt := core.NewButton(fr).SetText("Show all icons").SetIcon(icons.GridView)
	bt.OnClick(func(e events.Event) {
		bt.SetText("Getting the icons...").SetEnabled(false)
		bt.Update()
		go func() {
			all, err := icons.All()
			if !fr.AsyncLockIfShown() {
				return
			}
			defer fr.AsyncUnlock()
			if err != nil {
				bt.SetText("Show all icons").SetEnabled(true)
				bt.Update()
				core.ErrorSnackbar(fr, err, "Error getting the icons")
				return
			}
			fr.DeleteChildren()
			makeIconGrid(fr, all)
			fr.Update()
		}()
	})
	return true
}

// styleIconGrid styles the frame of the grid of icons.
func styleIconGrid(s *styles.Style) {
	s.Direction = styles.Column
	s.Grow.Set(1, 0)
}

// makeIconGrid makes the grid of the given icons in the given frame, with
// the search field and the switch for the filled versions above it.
func makeIconGrid(fr *core.Frame, all map[string]icons.Icon) *iconGrid {
	bar := core.NewFrame(fr)
	bar.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
	})
	search := core.NewTextField(bar).SetPlaceholder("Search").SetLeadingIcon(icons.Search)
	search.AddClearButton()
	filled := core.NewSwitch(bar).SetText("Filled")
	count := core.NewText(bar)

	scroll := core.NewFrame(fr)
	scroll.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 0)
		s.Overflow.Set(styles.OverflowHidden, styles.OverflowAuto)
		s.Max.Y.Em(36)
	})
	grid := tree.New[iconGrid](scroll)
	grid.all = all
	filter := func() {
		grid.names = iconNames(all, search.Text(), filled.IsChecked())
		grid.hover = -1
		count.SetText(fmt.Sprintf("%d icons", len(grid.names)))
	}
	filter()
	update := func(e events.Event) {
		filter()
		scroll.ScrollDimToContentStart(math32.Y)
		fr.Update()
	}
	search.OnInput(update)
	filled.OnChange(update)
	return grid
}

// iconNames returns the sorted names of the given icons that contain the
// given text, ignoring case and spaces: the filled versions of the icons
// (and those that only have one version), or else the outlined ones.
func iconNames(all map[string]icons.Icon, find string, filled bool) []string {
	find = strings.ToLower(strings.Join(strings.Fields(find), ""))
	var names []string
	for name := range all {
		outlined, isFill := strings.CutSuffix(name, "Fill")
		if isFill { // but not FormatColorFill, which is not one
			_, isFill = all[outlined]
		}
		_, hasFill := all[name+"Fill"]
		if isFill != filled && (isFill || hasFill) {
			continue
		}
		if strings.Contains(strings.ToLower(name), find) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// iconLabel returns the given icon name for showing it below its icon:
// on two lines if it is long, broken at the start of a word, each of up to
// the given number of characters.
func iconLabel(name string, maxLen int) string {
	if len(name) <= maxLen {
		return name
	}
	split := 0
	for i, r := range name {
		if i > 0 && i <= maxLen && unicode.IsUpper(r) {
			split = i
		}
	}
	if split == 0 {
		split = maxLen
	}
	second := name[split:]
	if len(second) > maxLen {
		second = second[:maxLen-1] + "…"
	}
	return name[:split] + "\n" + second
}

// iconGrid shows icons with their names in as many columns as fit in its
// width. It is one widget, which only renders the icons that are in view,
// as there are thousands of them. Clicking on an icon copies its name.
type iconGrid struct {
	core.WidgetBase

	// all are the icons, by name.
	all map[string]icons.Icon

	// names are the names of the icons that are shown.
	names []string

	// columns is the number of columns that fit in the width.
	columns int

	// cell is the size of a cell, in dots.
	cell image.Point

	// hover is the index of the icon under the mouse, or -1.
	hover int

	// pixels are the rendered images of the icons, by name, of
	// the given size and color.
	pixels      map[string]image.Image
	pixelsSize  int
	pixelsColor image.Image
}

func (ig *iconGrid) Init() {
	ig.WidgetBase.Init()
	ig.hover = -1
	ig.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Hoverable, abilities.LongHoverable, abilities.Activatable)
		s.Grow.Set(1, 0)
		s.Min.X.Dp(96)
		s.Font.Size.Dp(11)
		s.Text.LineHeight = 1.2
		if ig.hover >= 0 {
			s.Cursor = cursors.Pointer
		}
	})
	ig.FinalStyler(func(s *styles.Style) {
		s.StateLayer = 0 // only the icon under the mouse is highlighted
	})
	setHover := func(i int) {
		if i != ig.hover {
			ig.hover = i
			ig.Restyle()
		}
	}
	ig.On(events.MouseMove, func(e events.Event) { setHover(ig.indexAt(e.Pos())) })
	ig.On(events.MouseLeave, func(e events.Event) { setHover(-1) })
	ig.OnClick(func(e events.Event) {
		i := ig.indexAt(e.Pos())
		if i < 0 {
			return
		}
		name := "icons." + ig.names[i]
		ig.Clipboard().Write(mimedata.NewText(name))
		core.MessageSnackbar(ig, "Copied "+name)
	})
}

// updateColumns sets the size of the cells and the number of columns for
// the given width, and returns the height of all of the rows.
func (ig *iconGrid) updateColumns(width float32) float32 {
	uc := &ig.Styles.UnitContext
	ig.columns = max(int(width/uc.Dp(100)), 1)
	ig.cell = image.Pt(int(width)/ig.columns, int(uc.Dp(84)))
	rows := (len(ig.names) + ig.columns - 1) / ig.columns
	return float32(rows * ig.cell.Y)
}

func (ig *iconGrid) SizeDown(iter int) bool {
	sz := &ig.Geom.Size
	height := ig.updateColumns(sz.Alloc.Content.X)
	if sz.Actual.Content.Y == height {
		return false
	}
	sz.Actual.Content.Y = height
	sz.SetTotalFromContent(&sz.Actual)
	return true
}

// cellBox returns the box of the cell with the given index, in the scene.
func (ig *iconGrid) cellBox(i int) image.Rectangle {
	p := image.Pt(i%ig.columns*ig.cell.X, i/ig.columns*ig.cell.Y)
	p = p.Add(ig.Geom.Pos.Content.ToPointFloor())
	return image.Rectangle{Min: p, Max: p.Add(ig.cell)}
}

// indexAt returns the index of the icon at the given position in the
// scene, or -1 if there is none.
func (ig *iconGrid) indexAt(pos image.Point) int {
	if ig.columns == 0 || !pos.In(ig.Geom.ContentBBox) {
		return -1
	}
	p := pos.Sub(ig.Geom.Pos.Content.ToPointFloor())
	col := p.X / ig.cell.X
	i := p.Y/ig.cell.Y*ig.columns + col
	if col >= ig.columns || i >= len(ig.names) {
		return -1
	}
	return i
}

func (ig *iconGrid) WidgetTooltip(pos image.Point) (string, image.Point) {
	if pos == image.Pt(-1, -1) { // whether there are tooltips
		return "icons", pos
	}
	if ig.hover < 0 || ig.hover >= len(ig.names) {
		return "", pos
	}
	box := ig.cellBox(ig.hover).Add(ig.Scene.SceneGeom.Pos)
	return "icons." + ig.names[ig.hover], box.Min
}

// icon returns the rendered image of the icon with the given name, of
// the given size, or nil if it has an error.
func (ig *iconGrid) icon(name string, size int) image.Image {
	if ig.pixels == nil || ig.pixelsSize != size || ig.pixelsColor != ig.Styles.Color {
		ig.pixels = map[string]image.Image{}
		ig.pixelsSize, ig.pixelsColor = size, ig.Styles.Color
	}
	if img, ok := ig.pixels[name]; ok {
		return img
	}
	sv := svg.NewSVG(math32.Vec2(float32(size), float32(size)))
	var img image.Image
	if errors.Log(sv.ReadXML(strings.NewReader(string(ig.all[name])))) == nil {
		sv.TextShaper = ig.Scene.TextShaper()
		sv.DefaultFill = ig.Styles.Color
		img = sv.RenderImage()
	}
	ig.pixels[name] = img
	return img
}

func (ig *iconGrid) Render() {
	ig.WidgetBase.Render()
	bbox := ig.Geom.ContentBBox
	if ig.columns == 0 || bbox.Empty() {
		return
	}
	pc := &ig.Scene.Painter
	uc := &ig.Styles.UnitContext
	size := int(uc.Dp(32))
	pad := int(uc.Dp(8))
	sty, tsty := ig.Styles.NewRichText()
	tsty.Align, tsty.AlignV = text.Center, text.Start

	top := bbox.Min.Y - ig.Geom.Pos.Content.ToPointFloor().Y
	first := top / ig.cell.Y * ig.columns
	for i := first; i < len(ig.names); i++ {
		box := ig.cellBox(i)
		if box.Min.Y >= bbox.Max.Y {
			break
		}
		if i == ig.hover {
			pc.Stroke.Color = nil
			pc.Fill.Color = colors.Scheme.SurfaceContainerHighest
			pc.RoundedRectangle(float32(box.Min.X), float32(box.Min.Y), float32(box.Dx()), float32(box.Dy()), uc.Dp(8))
			pc.Draw()
		}
		name := ig.names[i]
		if img := ig.icon(name, size); img != nil {
			at := box.Min.Add(image.Pt((box.Dx()-size)/2, pad))
			r := image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}.Intersect(bbox)
			if !r.Empty() {
				pc.DrawImage(img, nil, r, r.Min.Sub(at), draw.Over)
			}
		}
		label := rich.NewText(sty, []rune(iconLabel(name, 15)))
		lines := ig.Scene.TextShaper().WrapLines(label, sty, tsty, math32.FromPoint(ig.cell))
		at := box.Min.Add(image.Pt((box.Dx()-int(lines.Bounds.Size().X))/2, pad+size+pad/2))
		pc.DrawText(lines, math32.FromPoint(at))
	}
}
