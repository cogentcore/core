// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// svg parsing is adapted from github.com/srwiley/oksvg:
// Copyright 2017 The oksvg Authors. All rights reserved.
// created: 2/12/2017 by S.R.Wiley

package svg

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/base/iox/xmlx"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/stack"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/styleprops"
	"cogentcore.org/core/tree"
)

// this file contains all the IO-related parsing etc routines

// see https://cogentcore.org/core/ki/wiki/Naming for IO naming conventions
// using standard XML marshal / unmarshal

var errParamMismatch = errors.New("SVG Parse: Param mismatch")

// OpenXML Opens XML-formatted SVG input from given file
func (sv *SVG) OpenXML(fname string) error {
	filename := fname
	fi, err := os.Stat(filename)
	if err != nil {
		log.Println(err)
		return err
	}
	if fi.IsDir() {
		err := fmt.Errorf("svg.OpenXML: file is a directory: %v", filename)
		log.Println(err)
		return err
	}
	fp, err := os.Open(filename)
	if err != nil {
		log.Println(err)
		return err
	}
	defer fp.Close()
	return sv.ReadXML(bufio.NewReader(fp))
}

// OpenFS Opens XML-formatted SVG input from given file, filesystem FS
func (sv *SVG) OpenFS(fsys fs.FS, fname string) error {
	fp, err := fsys.Open(fname)
	if err != nil {
		return err
	}
	defer fp.Close()
	return sv.ReadXML(bufio.NewReader(fp))
}

// ReadXML reads XML-formatted SVG input from io.Reader, and uses
// xml.Decoder to create the SVG scenegraph for corresponding SVG drawing.
// Removes any existing content in SVG first. To process a byte slice, pass:
// bytes.NewReader([]byte(str)) -- all errors are logged and also returned.
func (sv *SVG) ReadXML(reader io.Reader) error {
	decoder := xml.NewDecoder(reader)
	decoder.Strict = false
	decoder.AutoClose = xml.HTMLAutoClose
	decoder.Entity = xml.HTMLEntity
	decoder.CharsetReader = xmlx.CharsetReader
	var err error
outer:
	for {
		var t xml.Token
		t, err = decoder.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			log.Printf("SVG parsing error: %v\n", err)
			break
		}
		switch se := t.(type) {
		case xml.StartElement:
			err = sv.UnmarshalXML(decoder, se)
			break outer
			// todo: ignore rest?
		}
	}
	if err == io.EOF {
		return nil
	}
	return err
}

// UnmarshalXML unmarshals the svg using xml.Decoder
func (sv *SVG) UnmarshalXML(decoder *xml.Decoder, se xml.StartElement) error {
	start := &se

	sv.DeleteAll()

	curPar := sv.Root.This.(Node) // current parent node into which elements are created
	curSvg := sv.Root
	inTitle := false
	inDesc := false
	inDef := false
	inCSS := false
	var curCSS *StyleSheet
	inTxt := false
	var curTxt *Text
	inTspn := false
	var curTspn *Text
	// spans are the open tspan elements, innermost last; the text of an
	// outer one after an inner one ends is a span of its own (contFrom),
	// following the inner one, as a parent text has only a list of spans
	var spans []*Text
	var contFrom *Text
	var defPrevPar Node // previous parent before a def encountered
	var groupStack stack.Stack[string]
	var uses []pendingUse
	defer func() { sv.resolveUses(uses) }()
	var grads []*Gradient // gradients whose stops are in one defined after them
	defer func() { sv.resolveGradientStops(grads) }()
	sawRoot := false  // whether the root svg element has started
	var nested []Node // the inner groups of nested svg elements

	for {
		var t xml.Token
		var err error
		if start != nil {
			t = *start
			start = nil
		} else {
			t, err = decoder.Token()
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			log.Printf("SVG parsing error: %v\n", err)
			return err
		}
		switch se := t.(type) {
		case xml.StartElement:
			nm := se.Name.Local
			if nm == "g" {
				name := ""
				if sv.GroupFilter != "" {
					for _, attr := range se.Attr {
						if attr.Name.Local != "id" {
							continue
						}
						name = attr.Value
						if name != sv.GroupFilter {
							sv.groupFilterSkip = true
							sv.groupFilterSkipName = name
							// fmt.Println("skipping:", attr.Value, sv.GroupFilter)
							break
							// } else {
							// 	fmt.Println("including:", attr.Value, sv.GroupFilter)
						}
					}
				}
				if name == "" {
					name = fmt.Sprintf("tmp%d", len(groupStack)+1)
				}
				groupStack.Push(name)
				if sv.groupFilterSkip {
					break
				}
				curPar = NewGroup(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(curPar.AsNodeBase(), attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					default:
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
				break
			}
			if sv.groupFilterSkip {
				break
			}

			switch {
			case nm == "svg" && sawRoot:
				curPar = sv.nestedSVG(curPar, curSvg, se.Attr, len(nested))
				nested = append(nested, curPar)
			case nm == "svg":
				sawRoot = true
				// if curPar != sv.This {
				// 	curPar = curPar.NewChild(TypeSVG, "svg").(Node)
				// }
				for _, attr := range se.Attr {
					// if SetStdXMLAttr(curSvg, attr.Name.Local, attr.Value) {
					// 	continue
					// }
					switch attr.Name.Local {
					case "viewBox":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) != 4 {
							return errParamMismatch
						}
						curSvg.ViewBox.Min.X = pts[0]
						curSvg.ViewBox.Min.Y = pts[1]
						curSvg.ViewBox.Size.X = pts[2]
						curSvg.ViewBox.Size.Y = pts[3]
					case "width":
						sv.PhysicalWidth.SetString(attr.Value)
						sv.PhysicalWidth.ToDots(&curSvg.Paint.UnitContext)
					case "height":
						sv.PhysicalHeight.SetString(attr.Value)
						sv.PhysicalHeight.ToDots(&curSvg.Paint.UnitContext)
					case "preserveAspectRatio":
						curSvg.ViewBox.PreserveAspectRatio.SetString(attr.Value)
					case "style": // over the attributes, below
					default:
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
				for _, attr := range se.Attr {
					if attr.Name.Local == "style" {
						SetStandardXMLAttr(curPar, "style", attr.Value)
					}
				}
				// without a view box, a user unit is a px of its width and height
				// (not the view box of a drawing read before)
				if !slices.ContainsFunc(se.Attr, func(a xml.Attr) bool { return a.Name.Local == "viewBox" }) {
					curSvg.ViewBox.Min = math32.Vector2{}
					curSvg.ViewBox.Size.Set(sv.PhysicalWidth.Dots, sv.PhysicalHeight.Dots)
				}
			case nm == "desc":
				inDesc = true
			case nm == "title":
				inTitle = true
			case nm == "defs":
				inDef = true
				defPrevPar = curPar
				curPar = sv.Defs
			case nm == "rect":
				rect := NewRect(curPar)
				var x, y, w, h, rx, ry float32
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(rect, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "x":
						x, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "y":
						y, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "width":
						w, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "height":
						h, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "rx":
						rx, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "ry":
						ry, err = sv.parseLength(curSvg, attr.Value, 'y')
					default:
						rect.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				rect.Pos.Set(x, y)
				rect.Size.Set(w, h)
				rect.Radius.Set(rx, ry)
			case nm == "circle":
				circle := NewCircle(curPar)
				var cx, cy, r float32
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(circle, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "cx":
						cx, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "cy":
						cy, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "r":
						r, err = sv.parseLength(curSvg, attr.Value, 'r')
					default:
						circle.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				circle.Pos.Set(cx, cy)
				circle.Radius = r
			case nm == "ellipse":
				ellipse := NewEllipse(curPar)
				var cx, cy, rx, ry float32
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(ellipse, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "cx":
						cx, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "cy":
						cy, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "rx":
						rx, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "ry":
						ry, err = sv.parseLength(curSvg, attr.Value, 'y')
					default:
						ellipse.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				ellipse.Pos.Set(cx, cy)
				ellipse.Radii.Set(rx, ry)
			case nm == "line":
				line := NewLine(curPar)
				var x1, x2, y1, y2 float32
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(line, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "x1":
						x1, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "y1":
						y1, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "x2":
						x2, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "y2":
						y2, err = sv.parseLength(curSvg, attr.Value, 'y')
					default:
						line.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				line.Start.Set(x1, y1)
				line.End.Set(x2, y2)
			case nm == "polygon":
				polygon := NewPolygon(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(polygon, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "points":
						pts := math32.ReadPoints(attr.Value)
						if pts != nil {
							sz := len(pts)
							if sz%2 != 0 {
								err = fmt.Errorf("SVG polygon has an odd number of points: %v str: %v", sz, attr.Value)
								log.Println(err)
								return err
							}
							pvec := make([]math32.Vector2, sz/2)
							for ci := 0; ci < sz/2; ci++ {
								pvec[ci].Set(pts[ci*2], pts[ci*2+1])
							}
							polygon.Points = pvec
						}
					default:
						polygon.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "polyline":
				polyline := NewPolyline(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(polyline, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "points":
						pts := math32.ReadPoints(attr.Value)
						if pts != nil {
							sz := len(pts)
							if sz%2 != 0 {
								err = fmt.Errorf("SVG polyline has an odd number of points: %v str: %v", sz, attr.Value)
								log.Println(err)
								return err
							}
							pvec := make([]math32.Vector2, sz/2)
							for ci := 0; ci < sz/2; ci++ {
								pvec[ci].Set(pts[ci*2], pts[ci*2+1])
							}
							polyline.Points = pvec
						}
					default:
						polyline.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "path":
				path := NewPath(curPar)
				for _, attr := range se.Attr {
					if attr.Name.Local == "original-d" {
						continue
					}
					if SetStandardXMLAttr(path, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "d":
						if sv.GroupFilter != "" && inDef { // font optimization
							path.DataStr = attr.Value
						} else {
							path.SetData(attr.Value)
						}
					case "path-effect": // a live path effect, whose original-d is not kept
					default:
						if pfx := inkscapePrefix(attr.Name.Space); pfx != "" {
							path.SetProperty(pfx+":"+attr.Name.Local, attr.Value)
							break
						}
						path.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "image":
				img := NewImage(curPar)
				var x, y, w, h float32
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(img, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "x":
						x, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "y":
						y, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "width":
						w, err = sv.parseLength(curSvg, attr.Value, 'x')
					case "height":
						h, err = sv.parseLength(curSvg, attr.Value, 'y')
					case "preserveAspectRatio":
						img.ViewBox.PreserveAspectRatio.SetString(attr.Value)
					case "href":
						if len(attr.Value) > 11 && attr.Value[:11] == "data:image/" {
							es := attr.Value[11:]
							fmti := strings.Index(es, ";")
							// fm := es[:fmti]
							bs64 := es[fmti+1 : fmti+8]
							if bs64 != "base64," {
								log.Printf("image base64 encoding string not properly formatted: %s\n", bs64)
							}
							eb := []byte(es[fmti+8:])
							im, _, err := imagex.FromBase64(eb)
							if err != nil {
								log.Println(err)
							} else {
								img.SetImage(im, 0, 0)
							}
						} else { // a url, which is kept to be written
							img.Filename = attr.Value
						}
					default:
						img.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				img.Pos.Set(x, y)
				img.Size.Set(w, h)
			case nm == "tspan":
				fallthrough
			case nm == "text":
				var txt *Text
				if se.Name.Local == "text" {
					txt = NewText(curPar)
					inTxt = true
					curTxt = txt
				} else {
					if (inTxt && curTxt != nil) || curPar == nil {
						// the text of the text element before it is a span
						// of its own, as are all of its runs of text
						if curTxt.Text != "" {
							anon := NewText(curTxt)
							tree.SetUniqueName(anon)
							anon.Text, curTxt.Text = curTxt.Text, ""
						}
						txt = NewText(curTxt)
						tree.SetUniqueName(txt)
						if len(spans) > 0 { // nested: the style of the outer span
							txt.Properties = spanStyle(spans[len(spans)-1])
						}
					} else if curTxt != nil {
						txt = NewText(curPar)
						tree.SetUniqueName(txt)
					}
					inTspn = true
					curTspn = txt
					spans = append(spans, txt)
					contFrom = nil
				}
				if txt == nil {
					break
				}
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(txt, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "x":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) > 1 {
							txt.CharPosX = pts
						}
						if len(pts) > 0 {
							txt.Pos.X, txt.absPos.X, txt.hasX = pts[0], pts[0], true
						}
					case "y":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) > 1 {
							txt.CharPosY = pts
						}
						if len(pts) > 0 {
							txt.Pos.Y, txt.absPos.Y, txt.hasY = pts[0], pts[0], true
						}
					case "dx":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) > 0 {
							txt.CharPosDX = pts
						}
					case "dy":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) > 0 {
							txt.CharPosDY = pts
						}
					case "rotate":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) > 0 {
							txt.CharRots = pts
						}
					case "textLength":
						if tl, err := math32.ParseFloat32(attr.Value); err == nil {
							txt.TextLength = tl
						}
					case "lengthAdjust":
						if attr.Value == "spacingAndGlyphs" {
							txt.AdjustGlyphs = true
						} else {
							txt.AdjustGlyphs = false
						}
					case "space": // xml:space: its spaces are collapsed as it is read, and written as they are
					default:
						txt.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "linearGradient":
				grad := NewGradient(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(grad, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "href":
						nm := strings.TrimPrefix(attr.Value, "#")
						grad.StopsName = nm
						hr := curPar.AsTree().ChildByName(nm, 0)
						if hrg, ok := hr.(*Gradient); ok {
							grad.Grad = gradient.CopyOf(hrg.Grad)
							if _, ok := grad.Grad.(*gradient.Linear); !ok {
								cp := grad.Grad
								grad.Grad = gradient.NewLinear()
								*grad.Grad.AsBase() = *cp.AsBase()
							}
						} else { // defined after it, as Inkscape can write it
							grads = append(grads, grad)
						}
					}
				}
				err = gradient.UnmarshalXML(&grad.Grad, decoder, se)
				if err != nil {
					return err
				}
			case nm == "radialGradient":
				grad := NewGradient(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(grad, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "href":
						nm := strings.TrimPrefix(attr.Value, "#")
						grad.StopsName = nm
						hr := curPar.AsTree().ChildByName(nm, 0)
						if hrg, ok := hr.(*Gradient); ok {
							grad.Grad = gradient.CopyOf(hrg.Grad)
							if _, ok := grad.Grad.(*gradient.Radial); !ok {
								cp := grad.Grad
								grad.Grad = gradient.NewRadial()
								*grad.Grad.AsBase() = *cp.AsBase()
							}
						} else { // defined after it, as Inkscape can write it
							grads = append(grads, grad)
						}
					}
				}
				err = gradient.UnmarshalXML(&grad.Grad, decoder, se)
				if err != nil {
					return err
				}
			case nm == "style":
				sty := NewStyleSheet(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(sty, attr.Name.Local, attr.Value) {
						continue
					}
				}
				inCSS = true
				curCSS = sty
				// style code shows up in CharData below
			case nm == "clipPath":
				curPar = NewClipPath(curPar)
				cp := curPar.(*ClipPath)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(cp, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					default:
						cp.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "mask":
				curPar = NewMask(curPar)
				mk := curPar.(*Mask)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(mk, attr.Name.Local, attr.Value) {
						continue
					}
					mk.SetProperty(attr.Name.Local, attr.Value)
				}
			case nm == "a" || nm == "switch":
				curPar = NewGroup(curPar)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(curPar.AsNodeBase(), attr.Name.Local, attr.Value) {
						continue
					}
					if attr.Name.Local != "href" {
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "marker":
				curPar = NewMarker(curPar)
				mrk := curPar.(*Marker)
				var rx, ry float32
				szx := float32(3)
				szy := float32(3)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(mrk, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "refX":
						rx, err = math32.ParseFloat32(attr.Value)
					case "refY":
						ry, err = math32.ParseFloat32(attr.Value)
					case "markerWidth":
						szx, err = math32.ParseFloat32(attr.Value)
					case "markerHeight":
						szy, err = math32.ParseFloat32(attr.Value)
					case "markerUnits", "matrixUnits": // (the latter was read before)
						if attr.Value == "strokeWidth" {
							mrk.Units = StrokeWidth
						} else {
							mrk.Units = UserSpaceOnUse
						}
					case "viewBox":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) != 4 {
							return errParamMismatch
						}
						mrk.ViewBox.Min.X = pts[0]
						mrk.ViewBox.Min.Y = pts[1]
						mrk.ViewBox.Size.X = pts[2]
						mrk.ViewBox.Size.Y = pts[3]
					case "orient":
						mrk.Orient = attr.Value
					default:
						mrk.SetProperty(attr.Name.Local, attr.Value)
					}
					if err != nil {
						return err
					}
				}
				mrk.RefPos.Set(rx, ry)
				mrk.Size.Set(szx, szy)
			case nm == "use":
				// a group with the transform and properties of the use,
				// with a copy of the element that it refers to, which is
				// resolved after the parsing (it can be after the use)
				ug := NewGroup(curPar)
				pu := pendingUse{group: ug}
				var tr string
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(ug, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "href":
						pu.link = strings.TrimPrefix(strings.TrimSpace(attr.Value), "#")
					case "x":
						pu.x, _ = sv.parseLength(curSvg, attr.Value, 'x')
					case "y":
						pu.y, _ = sv.parseLength(curSvg, attr.Value, 'y')
					case "width":
						pu.width, _ = sv.parseLength(curSvg, attr.Value, 'x')
					case "height":
						pu.height, _ = sv.parseLength(curSvg, attr.Value, 'y')
					case "transform":
						tr = attr.Value
					default:
						ug.SetProperty(attr.Name.Local, attr.Value)
					}
				}
				if pu.x != 0 || pu.y != 0 {
					tr += fmt.Sprintf(" translate(%g %g)", pu.x, pu.y)
				}
				if tr = strings.TrimSpace(tr); tr != "" {
					ug.SetProperty("transform", tr)
				}
				uses = append(uses, pu)
			case nm == "pattern":
				curPar = NewPattern(curPar)
				pat := curPar.(*Pattern)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(pat, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "viewBox":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) == 4 {
							pat.ViewBox.Min.Set(pts[0], pts[1])
							pat.ViewBox.Size.Set(pts[2], pts[3])
						}
					case "preserveAspectRatio":
						pat.ViewBox.PreserveAspectRatio.SetString(attr.Value)
					default:
						pat.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "symbol":
				curPar = NewSymbol(curPar)
				sym := curPar.(*Symbol)
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(sym, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					case "viewBox":
						pts := math32.ReadPoints(attr.Value)
						if len(pts) == 4 {
							sym.ViewBox.Min.Set(pts[0], pts[1])
							sym.ViewBox.Size.Set(pts[2], pts[3])
						}
					case "preserveAspectRatio":
						sym.ViewBox.PreserveAspectRatio.SetString(attr.Value)
					default:
						sym.SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case nm == "Work":
				fallthrough
			case nm == "RDF":
				fallthrough
			case nm == "format":
				fallthrough
			case nm == "type":
				fallthrough
			case nm == "namedview":
				fallthrough
			case nm == "perspective":
				fallthrough
			case nm == "grid":
				fallthrough
			case nm == "guide":
				fallthrough
			case nm == "metadata":
				curPar = NewMetaData(curPar)
				md := curPar.(*MetaData)
				md.Class = nm
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(md, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					default:
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case strings.HasPrefix(nm, "flow"):
				curPar = NewFlow(curPar)
				md := curPar.(*Flow)
				md.Class = nm
				md.FlowType = nm
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(md, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					default:
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
			case strings.HasPrefix(nm, "fe"):
				fallthrough
			case strings.HasPrefix(nm, "path-effect"):
				fallthrough
			case strings.HasPrefix(nm, "filter"):
				curPar = NewFilter(curPar)
				md := curPar.(*Filter)
				md.Class = nm
				md.FilterType = nm
				for _, attr := range se.Attr {
					if SetStandardXMLAttr(md, attr.Name.Local, attr.Value) {
						continue
					}
					switch attr.Name.Local {
					default:
						curPar.AsTree().SetProperty(attr.Name.Local, attr.Value)
					}
				}
			default:
				// an element that is not supported, which is not rendered
				// (nor are its children), and keeps the nesting of the
				// elements after it (its end pops it)
				slog.Debug("svg: element not supported", "element", se.Name.Local)
				curPar = NewMetaData(curPar)
				curPar.AsNodeBase().Class = nm
			}
		case xml.EndElement:
			nm := se.Name.Local
			if nm == "g" {
				cg := groupStack.Pop()
				if sv.groupFilterSkip {
					if sv.groupFilterSkipName == cg {
						// fmt.Println("unskip:", cg)
						sv.groupFilterSkip = false
					}
					break
				}
				if curPar == sv.Root.This {
					break
				}
				if curPar.AsTree().Parent == nil {
					break
				}
				curPar = curPar.AsTree().Parent.(Node)
				if curPar == sv.Root.This {
					break
				}
				r := tree.ParentByType[*Root](curPar)
				if r != nil {
					curSvg = r
				}
				break
			}
			if sv.groupFilterSkip {
				break
			}
			if nm == "svg" && len(nested) > 0 && curPar == nested[len(nested)-1] {
				// the end of a nested svg: its inner and outer groups
				nested = nested[:len(nested)-1]
				curPar = curPar.AsTree().Parent.AsTree().Parent.(Node)
				break
			}
			switch nm {
			case "title":
				inTitle = false
			case "desc":
				inDesc = false
			case "style":
				inCSS = false
				curCSS = nil
			case "text":
				if curTxt != nil {
					curTxt.trimSpans()
				}
				inTxt = false
				curTxt = nil
				spans, contFrom = nil, nil
			case "tspan":
				if len(spans) > 0 {
					spans = spans[:len(spans)-1]
				}
				curTspn = nil
				if len(spans) > 0 { // the rest of the outer span
					contFrom = spans[len(spans)-1]
				} else {
					inTspn = false
					contFrom = nil
				}
			case "defs":
				if inDef {
					inDef = false
					curPar = defPrevPar
				}
			case "rect":
			case "circle":
			case "ellipse":
			case "line":
			case "polygon":
			case "polyline":
			case "path":
			case "use":
			case "linearGradient":
			case "radialGradient":
			default:
				if curPar == sv.Root.This {
					break
				}
				if curPar.AsTree().Parent == nil {
					break
				}
				curPar = curPar.AsTree().Parent.(Node)
				if curPar == sv.Root.This {
					break
				}
				r := tree.ParentByType[*Root](curPar)
				if r != nil {
					curSvg = r
				}
			}
		case xml.CharData:
			// (ok, md := curPar.(*MetaData); ok)
			trspc := strings.TrimSpace(string(se))
			switch {
			// case :
			// 	md.MetaData = string(se)
			case inTitle:
				sv.Title += trspc
			case inDesc:
				sv.Desc += trspc
			case inTspn && curTspn == nil && contFrom != nil && curTxt != nil:
				// the text of an outer span after an inner one, in its style
				if t := collapseSpace(string(se)); strings.TrimSpace(t) != "" || t == " " {
					curTspn = NewText(curTxt)
					tree.SetUniqueName(curTspn)
					curTspn.Properties = spanStyle(contFrom)
					curTspn.Text = t
				}
			case inTspn && curTspn != nil:
				curTspn.Text += collapseSpace(string(se))
			case inTxt && curTxt != nil:
				if t := collapseSpace(string(se)); curTxt.NumChildren() > 0 {
					if strings.TrimSpace(t) != "" || t == " " { // the text after a span is a span of its own
						anon := NewText(curTxt)
						tree.SetUniqueName(anon)
						anon.Text = t
					}
				} else {
					curTxt.Text += t
				}
			case inCSS && curCSS != nil:
				curCSS.ParseString(trspc)
				cp := curCSS.CSSProperties()
				if cp != nil {
					if inDef && defPrevPar != nil {
						defPrevPar.AsNodeBase().CSS = cp
					} else {
						curPar.AsNodeBase().CSS = cp
					}
				}
			}
		}
	}
	return nil
}

////////   Writing

// XMLString returns the svg to a XML-encoded file, using WriteXML
func (sv *SVG) XMLString() string {
	var b bytes.Buffer
	sv.WriteXML(&b, NoIndentXML)
	return b.String()
}

// SaveXML saves the svg to a XML-encoded file, using WriteXML
func (sv *SVG) SaveXML(fname string) error {
	filename := string(fname)
	fp, err := os.Create(filename)
	if err != nil {
		log.Println(err)
		return err
	}
	defer fp.Close()
	bw := bufio.NewWriter(fp)
	err = sv.WriteXML(bw, IndentXML)
	if err != nil {
		log.Println(err)
		return err
	}
	err = bw.Flush()
	if err != nil {
		log.Println(err)
	}
	return err
}

// XMLIndent specifies whether the written XML is indented: [IndentXML] or
// [NoIndentXML].
type XMLIndent bool

const (
	// IndentXML indents the XML.
	IndentXML XMLIndent = true

	// NoIndentXML does not indent the XML.
	NoIndentXML XMLIndent = false
)

// WriteXML writes XML-formatted SVG output to io.Writer, and uses
// XMLEncoder
func (sv *SVG) WriteXML(wr io.Writer, indent XMLIndent) error {
	enc := NewXMLEncoder(wr)
	if indent {
		enc.Indent("", "  ")
	}
	sv.MarshalXMLx(enc, xml.StartElement{})
	enc.Flush()
	return nil
}

func XMLAddAttr(attr *[]xml.Attr, name, val string) {
	at := xml.Attr{}
	at.Name.Local = name
	at.Value = val
	*attr = append(*attr, at)
}

// groupAttributes are the properties of a group (a layer), or of a span
// (its role as a line), that are written as their own (Inkscape)
// attributes, not in its style.
var groupAttributes = map[string]bool{"groupmode": true, "label": true, "insensitive": true, "role": true}

// styleProperties returns the properties that are written in the style
// attribute: those that are not attributes of their own.
func styleProperties(properties map[string]any) map[string]any {
	if !slices.ContainsFunc(slices.Collect(maps.Keys(properties)), isAttributeProperty) {
		return properties
	}
	sp := maps.Clone(properties)
	maps.DeleteFunc(sp, func(k string, v any) bool { return isAttributeProperty(k) })
	return sp
}

// isAttributeProperty returns whether the property of the given key is
// written as an attribute of its own, not in the style: those of
// [groupAttributes], and those of the Inkscape namespaces, whose keys
// have their prefix (see [inkscapePrefix]).
func isAttributeProperty(k string) bool {
	return groupAttributes[k] || prefixedProperty(k)
}

// prefixedProperty returns whether the property of the given key is an
// attribute of an Inkscape namespace, with its prefix (sodipodi: or
// inkscape:), as those of a path are read.
func prefixedProperty(k string) bool {
	return strings.HasPrefix(k, "sodipodi:") || strings.HasPrefix(k, "inkscape:")
}

// inkscapePrefix returns the prefix of the Inkscape namespace of the given
// name space of an attribute (its URL, or the prefix itself if it is not
// declared), sodipodi or inkscape, or "" if it is neither.
func inkscapePrefix(space string) string {
	switch {
	case space == "sodipodi" || strings.HasPrefix(space, "http://sodipodi.sourceforge.net/"):
		return "sodipodi"
	case space == "inkscape" || strings.HasPrefix(space, "http://www.inkscape.org/namespaces/inkscape"):
		return "inkscape"
	}
	return ""
}

// InkscapeProperties are property keys that should be prefixed with "inkscape:"
var InkscapeProperties = map[string]bool{
	"isstock": true,
	"stockid": true,
}

// MarshalXML encodes just the given node under SVG to XML.
// It returns the name of node, for end tag; if empty, then children will not be
// output.
func MarshalXML(n tree.Node, enc *XMLEncoder, setName string) string {
	if n == nil || n.AsTree().This == nil {
		return ""
	}
	se := xml.StartElement{}
	properties := n.AsTree().Properties
	if n.AsTree().Name != "" {
		XMLAddAttr(&se.Attr, "id", n.AsTree().Name)
	}
	if sn, ok := n.(Node); ok && sn.AsNodeBase().Class != "" {
		XMLAddAttr(&se.Attr, "class", sn.AsNodeBase().Class)
	}
	text := "" // if non-empty, contains text to render
	_, issvg := n.(Node)
	// _, isgp := n.(*Group)
	_, ismark := n.(*Marker)
	if issvg && !ismark {
		sp := styleprops.ToXMLString(styleProperties(properties))
		if sp != "" {
			XMLAddAttr(&se.Attr, "style", sp)
		}
		if txp, has := properties["transform"]; has {
			XMLAddAttr(&se.Attr, "transform", reflectx.ToString(txp))
		}
		_, isPath := n.(*Path)
		for _, k := range slices.Sorted(maps.Keys(properties)) {
			if prefixedProperty(k) && !(isPath && inkscapeArcProperties[k]) {
				XMLAddAttr(&se.Attr, k, reflectx.ToString(properties[k]))
			}
		}
	} else {
		for _, k := range slices.Sorted(maps.Keys(properties)) {
			sv := reflectx.ToString(properties[k])
			if _, has := InkscapeProperties[k]; has {
				k = "inkscape:" + k
			} else if k == "overflow" {
				k = "style"
				sv = "overflow:" + sv
			}
			XMLAddAttr(&se.Attr, k, sv)
		}
	}
	var sb strings.Builder
	nm := ""
	switch nd := n.(type) {
	case *Path:
		nm = "path"
		nd.DataStr = nd.Data.ToSVG()
		XMLAddAttr(&se.Attr, "d", nd.DataStr)
		writeInkscapeArc(&se, nd)
	case *Group:
		nm = "g"
		// if strings.HasPrefix(strings.ToLower(n.AsTree().Name), "layer") {
		// }
		for _, k := range slices.Sorted(maps.Keys(properties)) {
			sv := reflectx.ToString(properties[k])
			switch k {
			case "opacity":
				XMLAddAttr(&se.Attr, k, sv)
			case "transform":
				if slices.IndexFunc(se.Attr, func(a xml.Attr) bool { return a.Name.Local == k }) < 0 {
					XMLAddAttr(&se.Attr, k, sv)
				}
			case "groupmode", "label":
				XMLAddAttr(&se.Attr, "inkscape:"+k, sv)
				if k == "groupmode" && !slices.ContainsFunc(se.Attr, func(a xml.Attr) bool { return a.Name.Local == "style" }) {
					XMLAddAttr(&se.Attr, "style", "display:inline") // a visible layer
				}
			case "insensitive":
				if sv == "true" {
					XMLAddAttr(&se.Attr, "sodipodi:"+k, sv)
				}
			}
		}
	case *Rect:
		nm = "rect"
		XMLAddAttr(&se.Attr, "x", fmt.Sprintf("%g", nd.Pos.X))
		XMLAddAttr(&se.Attr, "y", fmt.Sprintf("%g", nd.Pos.Y))
		XMLAddAttr(&se.Attr, "width", fmt.Sprintf("%g", nd.Size.X))
		XMLAddAttr(&se.Attr, "height", fmt.Sprintf("%g", nd.Size.Y))
		XMLAddAttr(&se.Attr, "rx", fmt.Sprintf("%g", nd.Radius.X))
		XMLAddAttr(&se.Attr, "ry", fmt.Sprintf("%g", nd.Radius.Y))
	case *Circle:
		nm = "circle"
		XMLAddAttr(&se.Attr, "cx", fmt.Sprintf("%g", nd.Pos.X))
		XMLAddAttr(&se.Attr, "cy", fmt.Sprintf("%g", nd.Pos.Y))
		XMLAddAttr(&se.Attr, "r", fmt.Sprintf("%g", nd.Radius))
	case *Ellipse:
		nm = "ellipse"
		XMLAddAttr(&se.Attr, "cx", fmt.Sprintf("%g", nd.Pos.X))
		XMLAddAttr(&se.Attr, "cy", fmt.Sprintf("%g", nd.Pos.Y))
		XMLAddAttr(&se.Attr, "rx", fmt.Sprintf("%g", nd.Radii.X))
		XMLAddAttr(&se.Attr, "ry", fmt.Sprintf("%g", nd.Radii.Y))
	case *Line:
		nm = "line"
		XMLAddAttr(&se.Attr, "x1", fmt.Sprintf("%g", nd.Start.X))
		XMLAddAttr(&se.Attr, "y1", fmt.Sprintf("%g", nd.Start.Y))
		XMLAddAttr(&se.Attr, "x2", fmt.Sprintf("%g", nd.End.X))
		XMLAddAttr(&se.Attr, "y2", fmt.Sprintf("%g", nd.End.Y))
	case *Polygon:
		nm = "polygon"
		for _, p := range nd.Points {
			fmt.Fprintf(&sb, "%g,%g ", p.X, p.Y)
		}
		XMLAddAttr(&se.Attr, "points", sb.String())
	case *Polyline:
		nm = "polyline"
		for _, p := range nd.Points {
			fmt.Fprintf(&sb, "%g,%g ", p.X, p.Y)
		}
		XMLAddAttr(&se.Attr, "points", sb.String())
	case *Text:
		_, parIsTxt := nd.Parent.(*Text)
		if nd.HasChildren() || !parIsTxt {
			nm = "text"
		} else {
			nm = "tspan"
		}
		if nm == "text" {
			// its spaces as they are: they are collapsed when it is read
			XMLAddAttr(&se.Attr, "xml:space", "preserve")
		}
		if role, ok := properties["role"]; ok && nm == "tspan" {
			XMLAddAttr(&se.Attr, "sodipodi:role", reflectx.ToString(role))
		}
		if nm == "tspan" && nd.laidOut {
			// a span laid out by its text has the position that it was
			// given, if any, from which those after it follow
			addXMLPoints(&se.Attr, "x", nd.CharPosX, nd.absPos.X, nd.hasX)
			addXMLPoints(&se.Attr, "y", nd.CharPosY, nd.absPos.Y, nd.hasY)
			addXMLPoints(&se.Attr, "dx", nd.CharPosDX, 0, false)
			addXMLPoints(&se.Attr, "dy", nd.CharPosDY, 0, false)
		} else {
			XMLAddAttr(&se.Attr, "x", fmt.Sprintf("%g", nd.Pos.X))
			XMLAddAttr(&se.Attr, "y", fmt.Sprintf("%g", nd.Pos.Y))
		}
		text = nd.Text
	case *Image:
		hasPixels := nd.Pixels != nil && nd.Pixels.Image != nil
		if !hasPixels && nd.Filename == "" {
			return ""
		}
		nm = "image"
		XMLAddAttr(&se.Attr, "x", fmt.Sprintf("%g", nd.Pos.X))
		XMLAddAttr(&se.Attr, "y", fmt.Sprintf("%g", nd.Pos.Y))
		XMLAddAttr(&se.Attr, "width", fmt.Sprintf("%g", nd.Size.X))
		XMLAddAttr(&se.Attr, "height", fmt.Sprintf("%g", nd.Size.Y))
		XMLAddAttr(&se.Attr, "preserveAspectRatio", nd.ViewBox.PreserveAspectRatio.String())
		if !hasPixels { // a link to an image that is not loaded
			XMLAddAttr(&se.Attr, "href", nd.Filename)
			break
		}
		ib, fmt := imagex.ToBase64(nd.Pixels.Image, imagex.PNG)
		XMLAddAttr(&se.Attr, "href", "data:"+fmt+";base64,"+string(imagex.Base64SplitLines(ib)))
	case *MetaData:
		if strings.HasPrefix(nd.Name, "namedview") {
			nm = "sodipodi:namedview"
		} else if strings.HasPrefix(nd.Name, "grid") {
			nm = "inkscape:grid"
		}
	case *Gradient:
		MarshalXMLGradient(nd, nd.Name, enc)
		return "" // exclude -- already written
	case *Marker:
		nm = "marker"
		XMLAddAttr(&se.Attr, "refX", fmt.Sprintf("%g", nd.RefPos.X))
		XMLAddAttr(&se.Attr, "refY", fmt.Sprintf("%g", nd.RefPos.Y))
		XMLAddAttr(&se.Attr, "orient", nd.Orient)
		XMLAddAttr(&se.Attr, "markerWidth", fmt.Sprintf("%g", nd.Size.X))
		XMLAddAttr(&se.Attr, "markerHeight", fmt.Sprintf("%g", nd.Size.Y))
		if nd.Units == UserSpaceOnUse { // (strokeWidth is the default)
			XMLAddAttr(&se.Attr, "markerUnits", "userSpaceOnUse")
		}
		addXMLViewBox(&se.Attr, &nd.ViewBox)
	case *Symbol:
		nm = "symbol"
		addXMLViewBox(&se.Attr, &nd.ViewBox)
	case *Filter:
		return "" // not yet supported
	case *StyleSheet:
		nm = "style"
		if nd.Sheet != nil {
			text = nd.Sheet.String()
		}
	default:
		// the element name of an svg node, which is not its Go type name
		if sn, ok := n.(Node); ok {
			nm = sn.SVGName()
		} else {
			nm = n.AsTree().NodeType().Name
		}
	}
	se.Name.Local = nm
	if setName != "" {
		se.Name.Local = setName
	}
	enc.EncodeToken(se)
	if text != "" {
		cd := xml.CharData([]byte(text))
		enc.EncodeToken(cd)
	}
	return se.Name.Local
}

// addXMLPoints adds the attribute of the given name with the given list of
// values, if there are more than one, or else with the given value, if has.
func addXMLPoints(attr *[]xml.Attr, name string, pts []float32, v float32, has bool) {
	if len(pts) > 1 || (len(pts) == 1 && !has) {
		strs := make([]string, len(pts))
		for i, p := range pts {
			strs[i] = fmt.Sprintf("%g", p)
		}
		XMLAddAttr(attr, name, strings.Join(strs, " "))
		return
	}
	if has {
		XMLAddAttr(attr, name, fmt.Sprintf("%g", v))
	}
}

// spanStyle returns the style properties of the given span (tspan) that
// the spans nested in it inherit: all but its role (a line, in Inkscape).
func spanStyle(sp *Text) map[string]any {
	if len(sp.Properties) == 0 {
		return nil
	}
	props := maps.Clone(sp.Properties)
	delete(props, "role")
	return props
}

// addXMLViewBox adds the viewBox attribute of the given view box,
// if it has a size.
func addXMLViewBox(attr *[]xml.Attr, vb *ViewBox) {
	if vb.Size == (math32.Vector2{}) {
		return
	}
	XMLAddAttr(attr, "viewBox", fmt.Sprintf("%g %g %g %g", vb.Min.X, vb.Min.Y, vb.Size.X, vb.Size.Y))
}

// MarshalXMLGradient adds the XML for the given gradient to the given encoder.
// This is not in [cogentcore.org/core/colors/gradient] because it uses a lot of SVG
// and XML infrastructure defined here.
func MarshalXMLGradient(n *Gradient, name string, enc *XMLEncoder) {
	gr := n.Grad
	if gr == nil {
		return
	}
	if _, ok := gr.(*gradient.Conic); ok { // not in SVG
		return
	}
	gb := gr.AsBase()
	me := xml.StartElement{}
	XMLAddAttr(&me.Attr, "id", name)

	linear := true
	if _, ok := gr.(*gradient.Radial); ok {
		linear = false
		me.Name.Local = "radialGradient"
	} else {
		me.Name.Local = "linearGradient"
	}

	if linear {
		l := gr.(*gradient.Linear)
		XMLAddAttr(&me.Attr, "x1", fmt.Sprintf("%g", l.Start.X))
		XMLAddAttr(&me.Attr, "y1", fmt.Sprintf("%g", l.Start.Y))
		XMLAddAttr(&me.Attr, "x2", fmt.Sprintf("%g", l.End.X))
		XMLAddAttr(&me.Attr, "y2", fmt.Sprintf("%g", l.End.Y))
	} else {
		r := gr.(*gradient.Radial)
		// must be non-zero to add
		if r.Center != (math32.Vector2{}) {
			XMLAddAttr(&me.Attr, "cx", fmt.Sprintf("%g", r.Center.X))
			XMLAddAttr(&me.Attr, "cy", fmt.Sprintf("%g", r.Center.Y))
		}
		if r.Focal != (math32.Vector2{}) {
			XMLAddAttr(&me.Attr, "fx", fmt.Sprintf("%g", r.Focal.X))
			XMLAddAttr(&me.Attr, "fy", fmt.Sprintf("%g", r.Focal.Y))
		}
		if r.Radius != (math32.Vector2{}) {
			XMLAddAttr(&me.Attr, "r", fmt.Sprintf("%g", r.Radius.X))
		}
	}
	XMLAddAttr(&me.Attr, "gradientUnits", gb.Units.String())
	// pad is default
	if gb.Spread != gradient.Pad {
		XMLAddAttr(&me.Attr, "spreadMethod", gb.Spread.String())
	}

	xf := gb.Transform
	if r, ok := gr.(*gradient.Radial); ok && r.Radius.X != r.Radius.Y && r.Radius.X != 0 {
		// SVG has only circles of radius r: an ellipse is that of the
		// horizontal radius, scaled vertically about the center
		c := r.Center
		xf = xf.Mul(math32.Translate2D(c.X, c.Y).Scale(1, r.Radius.Y/r.Radius.X).Translate(-c.X, -c.Y))
	}
	if xf != math32.Identity2() {
		XMLAddAttr(&me.Attr, "gradientTransform", fmt.Sprintf("matrix(%g,%g,%g,%g,%g,%g)", xf.XX, xf.YX, xf.XY, xf.YY, xf.X0, xf.Y0))
	}

	if n.StopsName != "" {
		XMLAddAttr(&me.Attr, "xlink:href", "#"+n.StopsName)
	}

	enc.EncodeToken(me)
	if n.StopsName == "" {
		for _, gs := range gb.Stops {
			se := xml.StartElement{}
			se.Name.Local = "stop"
			clr := gs.Color
			hs := colors.AsHex(clr)[:7]                            // get rid of transparency
			op := gs.Opacity * float32(colors.AsRGBA(clr).A) / 255 // with any alpha of the color
			XMLAddAttr(&se.Attr, "style", fmt.Sprintf("stop-color:%s;stop-opacity:%g;", hs, op))
			XMLAddAttr(&se.Attr, "offset", fmt.Sprintf("%g", gs.Pos))
			enc.EncodeToken(se)
			enc.WriteEnd(se.Name.Local)
		}
	}
	enc.WriteEnd(me.Name.Local)
}

// MarshalXMLTree encodes the given node and any children to XML.
// It returns any error, and name of element that enc.WriteEnd() should be
// called with; allows for extra elements to be added at end of list.
func MarshalXMLTree(n Node, enc *XMLEncoder, setName string) (string, error) {
	name := MarshalXML(n, enc, setName)
	if name == "" {
		return "", nil
	}
	for _, k := range n.AsTree().Children {
		kn := k.(Node)
		if setName == "defs" {
			if _, ok := kn.(*Path); ok { // skip paths in defs b/c just for use and copied
				continue
			}
		}
		knm, err := MarshalXMLTree(kn, enc, "")
		if knm != "" {
			enc.WriteEnd(knm)
		}
		if err != nil {
			return name, err
		}
	}
	return name, nil
}

// MarshalXMLx marshals the svg using XMLEncoder
func (sv *SVG) MarshalXMLx(enc *XMLEncoder, se xml.StartElement) error {
	me := xml.StartElement{}
	me.Name.Local = "svg"

	// PhysicalWidth and PhysicalHeight define the viewport in SVG terminology:
	// https://www.w3.org/TR/SVG/coords.html
	// these are defined in "abstract" units.
	if sv.PhysicalWidth.Dots > 0 {
		XMLAddAttr(&me.Attr, "width", fmt.Sprintf("%g", sv.PhysicalWidth.Dots))
	}
	if sv.PhysicalHeight.Dots > 0 {
		XMLAddAttr(&me.Attr, "height", fmt.Sprintf("%g", sv.PhysicalHeight.Dots))
	}
	XMLAddAttr(&me.Attr, "viewBox", fmt.Sprintf("%g %g %g %g", sv.Root.ViewBox.Min.X, sv.Root.ViewBox.Min.Y, sv.Root.ViewBox.Size.X, sv.Root.ViewBox.Size.Y))
	// always declared: layers and markers have inkscape: and sodipodi: attributes
	XMLAddAttr(&me.Attr, "xmlns:inkscape", "http://www.inkscape.org/namespaces/inkscape")
	XMLAddAttr(&me.Attr, "xmlns:sodipodi", "http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd")
	XMLAddAttr(&me.Attr, "xmlns:xlink", "http://www.w3.org/1999/xlink")
	XMLAddAttr(&me.Attr, "xmlns", "http://www.w3.org/2000/svg")
	enc.EncodeToken(me)

	var errs []error

	if sv.Defs.HasChildren() {
		dnm, err := MarshalXMLTree(sv.Defs, enc, "defs")
		if err != nil {
			errs = append(errs, err)
		} else {
			enc.WriteEnd(dnm)
		}
	}

	for _, k := range sv.Root.Children {
		knm, err := MarshalXMLTree(k.(Node), enc, "")
		if err != nil {
			errs = append(errs, err)
			break
		}
		if knm != "" {
			enc.WriteEnd(knm)
		}
	}

	ed := xml.EndElement{}
	ed.Name = me.Name
	enc.EncodeToken(ed)
	return errors.Join(errs...)
}

// SetStandardXMLAttr sets standard attributes of node given XML-style name /
// attribute values (e.g., from parsing XML / SVG files); returns true if handled.
func SetStandardXMLAttr(ni Node, name, val string) bool {
	nb := ni.AsNodeBase()
	switch name {
	case "id":
		nb.Name = val
		return true
	case "class":
		nb.Class = val
		return true
	case "style":
		if nb.Properties == nil {
			nb.Properties = make(map[string]any)
		}
		styleprops.FromXMLString(val, nb.Properties)
		return true
	}
	return false
}

// resolveGradientStops copies the stops of the gradients that the given
// gradients refer to (by href, in their StopsName), which were defined
// after them, so were not found when they were read; one that refers to
// another of them gets its stops when that one has them.
func (sv *SVG) resolveGradientStops(grads []*Gradient) {
	done := map[*Gradient]bool{}
	var resolve func(gr *Gradient, depth int)
	resolve = func(gr *Gradient, depth int) {
		if done[gr] || depth > len(grads) {
			return
		}
		done[gr] = true
		sg, ok := sv.findByName(gr.StopsName).(*Gradient)
		if !ok || sg == gr {
			slog.Debug("svg: gradient refers to a gradient that does not exist", "href", gr.StopsName)
			return
		}
		if slices.Contains(grads, sg) {
			resolve(sg, depth+1)
		}
		if gr.Grad == nil || sg.Grad == nil || len(gr.Grad.AsBase().Stops) > 0 {
			return // its own stops are its stops
		}
		gr.Grad.AsBase().CopyStopsFrom(sg.Grad.AsBase())
	}
	for _, gr := range grads {
		resolve(gr, 0)
	}
}
