// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package pdf reads PDF documents and renders their pages through
// the Cogent Core rendering system ([paint.Painter]), so that a PDF
// page can be rendered to an image, an SVG, a PDF, or a widget,
// like any other painting.
package pdf

import (
	"errors"
	"io"
	"io/fs"
	"os"

	"cogentcore.org/core/math32"
)

// Document is a PDF document. It must not be used concurrently
// (rendering caches decoded objects).
type Document struct {
	// File is the parsed file.
	File *File

	// Pages are the pages of the document.
	Pages []*Page

	// fonts are the loaded fonts, by their object.
	fonts map[any]*font

	// colorSpaces are the loaded color spaces, by their reference.
	colorSpaces map[Ref]colorSpace
}

// Page is a page of a [Document].
type Page struct {
	// Dict is the page dictionary.
	Dict Dict

	// MediaBox is the box of the page medium, in points (1/72 inch),
	// in the default user space, where y goes up.
	MediaBox math32.Box2

	// CropBox is the visible region of the page, which defaults
	// to the MediaBox.
	CropBox math32.Box2

	// Rotate is the clockwise rotation of the page when it is
	// displayed, in degrees: a multiple of 90.
	Rotate int

	// Resources are the resources of the page (inherited).
	Resources Dict

	doc *Document
}

// Open opens the PDF file of the given name.
func Open(filename string) (*Document, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	return NewDocument(data)
}

// OpenFS opens the PDF file of the given name in the given filesystem.
func OpenFS(fsys fs.FS, filename string) (*Document, error) {
	data, err := fs.ReadFile(fsys, filename)
	if err != nil {
		return nil, err
	}
	return NewDocument(data)
}

// Read reads a PDF document from the given reader.
func Read(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return NewDocument(data)
}

// NewDocument returns the document of the given PDF data.
func NewDocument(data []byte) (*Document, error) {
	f, err := parseFile(data)
	if err != nil {
		return nil, err
	}
	d := &Document{File: f, fonts: map[any]*font{}, colorSpaces: map[Ref]colorSpace{}}
	root, _ := f.Resolve(f.trailer["Root"]).(Dict)
	if root == nil {
		return nil, errors.New("pdf: no document catalog")
	}
	d.addPages(f.Resolve(root["Pages"]), pageAttrs{}, map[any]bool{})
	if len(d.Pages) == 0 {
		return nil, errors.New("pdf: no pages")
	}
	return d, nil
}

// NumPages returns the number of pages.
func (d *Document) NumPages() int { return len(d.Pages) }

// pageAttrs are the inheritable attributes of the page tree.
type pageAttrs struct {
	resources Object
	mediaBox  Object
	cropBox   Object
	rotate    Object
}

// addPages adds the pages of the given page tree node.
func (d *Document) addPages(o Object, attrs pageAttrs, seen map[any]bool) {
	node, ok := o.(Dict)
	if !ok {
		return
	}
	if r := node["Resources"]; r != nil {
		attrs.resources = r
	}
	if r := node["MediaBox"]; r != nil {
		attrs.mediaBox = r
	}
	if r := node["CropBox"]; r != nil {
		attrs.cropBox = r
	}
	if r := node["Rotate"]; r != nil {
		attrs.rotate = r
	}
	kids, isTree := d.File.Resolve(node["Kids"]).(Array)
	if node["Type"] == Name("Page") || !isTree {
		d.Pages = append(d.Pages, d.newPage(node, attrs))
		return
	}
	for _, k := range kids {
		if r, ok := k.(Ref); ok {
			if seen[r] {
				continue
			}
			seen[r] = true
		}
		d.addPages(d.File.Resolve(k), attrs, seen)
	}
}

// newPage returns the page of the given dictionary.
func (d *Document) newPage(node Dict, attrs pageAttrs) *Page {
	f := d.File
	p := &Page{Dict: node, doc: d}
	p.Resources, _ = f.Resolve(attrs.resources).(Dict)
	p.MediaBox = d.rect(attrs.mediaBox)
	if emptyBox(p.MediaBox) {
		p.MediaBox = math32.B2(0, 0, 612, 792) // US letter
	}
	p.CropBox = d.rect(attrs.cropBox)
	if emptyBox(p.CropBox) {
		p.CropBox = p.MediaBox
	} else {
		p.CropBox = p.CropBox.Intersect(p.MediaBox)
		if emptyBox(p.CropBox) {
			p.CropBox = p.MediaBox
		}
	}
	r, _ := Int(f.Resolve(attrs.rotate))
	p.Rotate = ((r % 360) + 360) % 360 / 90 * 90
	return p
}

// rect returns the rectangle of the given array object.
func (d *Document) rect(o Object) math32.Box2 {
	a, ok := d.File.Resolve(o).(Array)
	if !ok || len(a) < 4 {
		return math32.Box2{}
	}
	var v [4]float32
	for i := range 4 {
		f, _ := Float(d.File.Resolve(a[i]))
		v[i] = float32(f)
	}
	return math32.B2(min(v[0], v[2]), min(v[1], v[3]), max(v[0], v[2]), max(v[1], v[3]))
}

// Size returns the displayed size of the page in points (1/72 inch):
// that of its CropBox, rotated.
func (p *Page) Size() math32.Vector2 {
	sz := p.CropBox.Size()
	if p.Rotate == 90 || p.Rotate == 270 {
		return math32.Vec2(sz.Y, sz.X)
	}
	return sz
}

// emptyBox returns whether the box has no area.
func emptyBox(b math32.Box2) bool {
	sz := b.Size()
	return sz.X <= 0 || sz.Y <= 0
}
