// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"bytes"
	"encoding/binary"
	"strconv"
	"strings"

	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint/ppath"
	tlfonts "github.com/benoitkugler/textlayout/fonts"
	"github.com/benoitkugler/textlayout/fonts/glyphsnames"
	"github.com/benoitkugler/textlayout/fonts/simpleencodings"
	"github.com/benoitkugler/textlayout/fonts/type1"
	tsfont "github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/cff"
	ot "github.com/cogentcore/typesetting/font/opentype"
	"github.com/cogentcore/typesetting/font/opentype/tables"
)

// glyphProgram is the program of the glyphs of a font: an embedded
// font file, or a fallback font.
type glyphProgram interface {
	// outline returns the outline of a glyph, in glyph space (y up),
	// scaled by the given font matrix scale.
	outline(gid int) ppath.Path

	// byName returns the glyph of the given name.
	byName(name string) (int, bool)

	// byRune returns the glyph of the given character.
	byRune(r rune) (int, bool)

	// byCode returns the glyph of the given code in the built-in
	// encoding (or symbolic cmap) of the font.
	byCode(c int) (int, bool)

	// advance returns the advance width of a glyph, in text space
	// units (1 = the font size).
	advance(gid int) float64
}

// font is a loaded font.
type font struct {
	subtype  Name
	baseFont string

	// simple fonts: widths in text space units, by code
	firstChar    int
	widths       []float64
	missingWidth float64
	hasWidths    bool

	// names are the glyph names by code, from the Encoding.
	names [256]string

	// symbolic is whether the font is symbolic, for TrueType
	// glyph lookup.
	symbolic bool

	// composite fonts
	composite bool
	cmap      *cmap
	cidWidths map[int]float64
	dw        float64
	cidToGID  []byte // nil: identity

	toUnicode *cmap

	prog glyphProgram

	// fallback is whether prog is a fallback font (glyphs by Unicode).
	fallback bool

	// stdWidths are the widths of a standard 14 font, by glyph name,
	// for a font without widths.
	stdWidths map[string]int

	// cff is the information of a bare CFF program.
	cffInfo *cffInfo

	// type3 fonts
	charProcs  Dict
	fontMatrix math32.Matrix2
	resources  Dict

	glyphs map[int]ppath.Path
}

// glyph is a glyph of a string to show.
type glyph struct {
	code  code
	gid   int
	w     float64 // advance, in text space units
	space bool    // the single byte code 32, for word spacing
	name  string  // Type3 glyph name
}

// loadFont loads the font of the given font dictionary object.
func (r *renderer) loadFont(o Object) *font {
	key := any(o)
	if ref, ok := o.(Ref); ok {
		key = ref
	} else {
		key = nil
	}
	if key != nil {
		if f, ok := r.doc.fonts[key]; ok {
			return f
		}
	}
	f := r.doc.newFont(r.doc.File.Resolve(o))
	if key != nil {
		r.doc.fonts[key] = f
	}
	return f
}

// newFont returns the font of the given font dictionary.
func (d *Document) newFont(o Object) *font {
	file := d.File
	fd, _ := o.(Dict)
	f := &font{glyphs: map[int]ppath.Path{}, dw: 1, missingWidth: 0}
	if fd == nil {
		f.prog = fallbackFont("Helvetica", 0)
		f.fallback = true
		f.names = simpleencodings.AdobeStandard
		return f
	}
	f.subtype, _ = file.Resolve(fd["Subtype"]).(Name)
	bf, _ := file.Resolve(fd["BaseFont"]).(Name)
	f.baseFont = string(bf)
	if tu, ok := file.Resolve(fd["ToUnicode"]).(*Stream); ok {
		if data, err := file.Decode(tu); err == nil {
			f.toUnicode = parseCMap(data)
		}
	}
	if f.subtype == "Type0" {
		d.loadComposite(f, fd)
		return f
	}
	if f.subtype == "Type3" {
		f.charProcs, _ = file.Resolve(fd["CharProcs"]).(Dict)
		f.resources, _ = file.Resolve(fd["Resources"]).(Dict)
		f.fontMatrix = math32.Scale2D(0.001, 0.001)
		if m := file.floats(fd["FontMatrix"]); len(m) == 6 {
			f.fontMatrix = matrixArgs(m)
		}
	}
	desc, _ := file.Resolve(fd["FontDescriptor"]).(Dict)
	flags := 0
	if desc != nil {
		flags, _ = Int(file.Resolve(desc["Flags"]))
		mw, _ := Float(file.Resolve(desc["MissingWidth"]))
		f.missingWidth = mw / 1000
	}
	f.symbolic = flags&4 != 0
	// widths
	f.firstChar, _ = Int(file.Resolve(fd["FirstChar"]))
	if ws := file.floats(fd["Widths"]); len(ws) > 0 {
		f.hasWidths = true
		f.widths = make([]float64, len(ws))
		for i, w := range ws {
			if f.subtype == "Type3" {
				f.widths[i] = float64(f.fontMatrix.MulVector(math32.Vec2(float32(w), 0)).X)
			} else {
				f.widths[i] = w / 1000
			}
		}
	}
	// the program
	if desc != nil {
		f.prog, f.cffInfo = d.embeddedFont(desc, false)
	}
	if f.prog == nil && f.subtype != "Type3" {
		f.prog = fallbackFont(f.baseFont, flags)
		f.fallback = true
	}
	if !f.hasWidths {
		f.stdWidths = stdWidths[standardFont(f.baseFont)]
	}
	// the encoding
	builtin := true
	base := simpleencodings.AdobeStandard
	setBase := func(n Name) {
		switch n {
		case "WinAnsiEncoding":
			base, builtin = simpleencodings.WinAnsi, false
		case "MacRomanEncoding":
			base, builtin = simpleencodings.MacRoman, false
		case "MacExpertEncoding":
			base, builtin = simpleencodings.MacExpert, false
		case "StandardEncoding":
			base, builtin = simpleencodings.AdobeStandard, false
		}
	}
	name := strings.ToLower(stripSubset(f.baseFont))
	if f.fallback {
		switch {
		case strings.HasPrefix(name, "symbol"):
			base = simpleencodings.Symbol
		case strings.HasPrefix(name, "zapfdingbats"):
			base = simpleencodings.ZapfDingbats
		}
	}
	var diffs Array
	switch e := file.Resolve(fd["Encoding"]).(type) {
	case Name:
		setBase(e)
	case Dict:
		if n, ok := file.Resolve(e["BaseEncoding"]).(Name); ok {
			setBase(n)
		}
		diffs, _ = file.Resolve(e["Differences"]).(Array)
	}
	if builtin {
		switch p := f.prog.(type) {
		case *t1Prog:
			if p.f.Encoding != nil {
				base = *p.f.Encoding
			}
		case *cffProg, *ttProg:
			if !f.fallback {
				base = simpleencodings.Encoding{} // by code
				if f.subtype == "TrueType" && !f.symbolic {
					base = simpleencodings.AdobeStandard
				}
			}
		}
	}
	f.names = base
	code := 0
	for _, v := range diffs {
		switch x := file.Resolve(v).(type) {
		case Name:
			if code >= 0 && code < 256 {
				f.names[code] = string(x)
			}
			code++
		default:
			if n, ok := Int(x); ok {
				code = n
			}
		}
	}
	return f
}

// loadComposite loads a Type0 font.
func (d *Document) loadComposite(f *font, fd Dict) {
	file := d.File
	f.composite = true
	switch e := file.Resolve(fd["Encoding"]).(type) {
	case Name:
		f.cmap = &cmap{identity: true, vertical: strings.HasSuffix(string(e), "-V")}
		if e != "Identity-H" && e != "Identity-V" {
			// a predefined CMap, which is not supported: show by Unicode
			f.cmap.identity = false
			f.cmap.space = []codeRange{{0, 0xffff, 2}}
			if strings.HasPrefix(string(e), "Uni") && strings.Contains(string(e), "UCS2") {
				f.cmap.space = []codeRange{{0, 0xffff, 2}}
			}
		}
	case *Stream:
		if data, err := file.Decode(e); err == nil {
			f.cmap = parseCMap(data)
		}
	}
	if f.cmap == nil {
		f.cmap = &cmap{identity: true}
	}
	descs, _ := file.Resolve(fd["DescendantFonts"]).(Array)
	var cid Dict
	if len(descs) > 0 {
		cid, _ = file.Resolve(descs[0]).(Dict)
	}
	f.cidWidths = map[int]float64{}
	if cid == nil {
		f.prog = fallbackFont(f.baseFont, 0)
		f.fallback = true
		return
	}
	if dw, ok := Float(file.Resolve(cid["DW"])); ok {
		f.dw = dw / 1000
	}
	w, _ := file.Resolve(cid["W"]).(Array)
	for i := 0; i < len(w); {
		c0, ok := Int(file.Resolve(w[i]))
		if !ok || i+1 >= len(w) {
			break
		}
		if arr, ok := file.Resolve(w[i+1]).(Array); ok {
			for k, v := range arr {
				x, _ := Float(file.Resolve(v))
				f.cidWidths[c0+k] = x / 1000
			}
			i += 2
			continue
		}
		if i+2 >= len(w) {
			break
		}
		c1, _ := Int(file.Resolve(w[i+1]))
		x, _ := Float(file.Resolve(w[i+2]))
		for c := c0; c <= c1 && c-c0 < 65536; c++ {
			f.cidWidths[c] = x / 1000
		}
		i += 3
	}
	if m, ok := file.Resolve(cid["CIDToGIDMap"]).(*Stream); ok {
		f.cidToGID, _ = file.Decode(m)
	}
	desc, _ := file.Resolve(cid["FontDescriptor"]).(Dict)
	flags := 0
	if desc != nil {
		flags, _ = Int(file.Resolve(desc["Flags"]))
		f.prog, f.cffInfo = d.embeddedFont(desc, true)
	}
	if f.prog == nil {
		f.prog = fallbackFont(f.baseFont, flags)
		f.fallback = true
	}
}

// stripSubset strips the subset prefix (ABCDEF+) of a font name.
func stripSubset(name string) string {
	if i := strings.IndexByte(name, '+'); i == 6 {
		return name[7:]
	}
	return name
}

// embeddedFont loads the embedded font program of a font descriptor.
func (d *Document) embeddedFont(desc Dict, cid bool) (glyphProgram, *cffInfo) {
	file := d.File
	if st, ok := file.Resolve(desc["FontFile2"]).(*Stream); ok {
		data, err := file.Decode(st)
		if err == nil {
			if p := newTTProg(data); p != nil {
				return p, nil
			}
		}
	}
	if st, ok := file.Resolve(desc["FontFile3"]).(*Stream); ok {
		data, err := file.Decode(st)
		if err == nil {
			if st.Dict["Subtype"] == Name("OpenType") || bytes.HasPrefix(data, []byte("OTTO")) || bytes.HasPrefix(data, []byte{0, 1, 0, 0}) {
				if p := newTTProg(data); p != nil {
					return p, nil
				}
			}
			if c, err := cff.Parse(data); err == nil {
				info := parseCFFInfo(data)
				return newCFFProg(c, info), info
			}
			if info := parseCFFInfo(data); info.isCID { // typesetting needs a charset
				return nil, nil
			}
		}
	}
	if st, ok := file.Resolve(desc["FontFile"]).(*Stream); ok {
		data, err := file.Decode(st)
		if err == nil {
			l1, _ := Int(file.Resolve(st.Dict["Length1"]))
			l2, _ := Int(file.Resolve(st.Dict["Length2"]))
			if p := newT1Prog(data, l1, l2); p != nil {
				return p, nil
			}
		}
	}
	return nil, nil
}

// segmentsPath converts outline segments, in font units, to a path
// scaled by the given scale.
func segmentsPath(segs []ot.Segment, sx, sy float32) ppath.Path {
	var p ppath.Path
	for _, s := range segs {
		a := s.Args
		switch s.Op {
		case ot.SegmentOpMoveTo:
			if !p.Empty() {
				p.Close()
			}
			p.MoveTo(a[0].X*sx, a[0].Y*sy)
		case ot.SegmentOpLineTo:
			p.LineTo(a[0].X*sx, a[0].Y*sy)
		case ot.SegmentOpQuadTo:
			p.QuadTo(a[0].X*sx, a[0].Y*sy, a[1].X*sx, a[1].Y*sy)
		case ot.SegmentOpCubeTo:
			p.CubeTo(a[0].X*sx, a[0].Y*sy, a[1].X*sx, a[1].Y*sy, a[2].X*sx, a[2].Y*sy)
		}
	}
	if !p.Empty() {
		p.Close()
	}
	return p
}

//////// TrueType / OpenType

// ttProg is a TrueType or OpenType font program.
type ttProg struct {
	face  *tsfont.Face
	scale float32
	names map[string]int
}

func newTTProg(data []byte) *ttProg {
	face, err := tsfont.ParseTTF(bytes.NewReader(data))
	if err != nil {
		// subset fonts often have no cmap, which is required: add one
		face, err = tsfont.ParseTTF(bytes.NewReader(addEmptyCmap(data)))
		if err != nil {
			return nil
		}
	}
	upem := float32(face.Upem())
	if upem == 0 {
		upem = 1000
	}
	return &ttProg{face: face, scale: 1 / upem}
}

func (p *ttProg) outline(gid int) ppath.Path {
	o, ok := p.face.GlyphDataOutline(tsfont.GID(gid))
	if !ok {
		return nil
	}
	return segmentsPath(o.Segments, p.scale, p.scale)
}

func (p *ttProg) byName(name string) (int, bool) {
	if p.names == nil {
		p.names = map[string]int{}
		empty := 0
		for gid := 0; gid < 65536 && empty < 512; gid++ {
			n := p.face.GlyphName(tsfont.GID(gid))
			if n == "" {
				empty++
				continue
			}
			empty = 0
			if _, has := p.names[n]; !has {
				p.names[n] = gid
			}
		}
	}
	g, ok := p.names[name]
	return g, ok
}

func (p *ttProg) byRune(r rune) (int, bool) {
	g, ok := p.face.NominalGlyph(r)
	return int(g), ok && g != 0
}

func (p *ttProg) byCode(c int) (int, bool) {
	for _, r := range []rune{rune(c), 0xf000 + rune(c), 0xf100 + rune(c), 0xf200 + rune(c)} {
		if g, ok := p.face.NominalGlyph(r); ok && g != 0 {
			return int(g), true
		}
	}
	return 0, false
}

func (p *ttProg) advance(gid int) float64 {
	return float64(p.face.HorizontalAdvance(tsfont.GID(gid)) * p.scale)
}

// addEmptyCmap returns the given TrueType font with an empty cmap
// table added (replacing an existing one).
func addEmptyCmap(data []byte) []byte {
	if len(data) < 12 {
		return data
	}
	n := int(binary.BigEndian.Uint16(data[4:]))
	if 12+16*n > len(data) {
		return data
	}
	// a format 4 subtable with the end segment only
	cm := []byte{0, 0, 0, 1, 0, 3, 0, 1, 0, 0, 0, 12,
		0, 4, 0, 24, 0, 0, 0, 2, 0, 2, 0, 0, 0, 0,
		0xff, 0xff, 0, 0, 0xff, 0xff, 0, 1, 0, 0}
	type rec struct {
		tag  string
		data []byte
	}
	var recs []rec
	for i := range n {
		e := data[12+16*i:]
		tag := string(e[:4])
		off := int(binary.BigEndian.Uint32(e[8:]))
		l := int(binary.BigEndian.Uint32(e[12:]))
		if tag == "cmap" || off < 0 || off+l > len(data) || l < 0 {
			continue
		}
		recs = append(recs, rec{tag, data[off : off+l]})
	}
	recs = append(recs, rec{"cmap", cm})
	// sort by tag
	for i := 1; i < len(recs); i++ {
		for j := i; j > 0 && recs[j].tag < recs[j-1].tag; j-- {
			recs[j], recs[j-1] = recs[j-1], recs[j]
		}
	}
	out := make([]byte, 12+16*len(recs))
	copy(out, data[:4])
	binary.BigEndian.PutUint16(out[4:], uint16(len(recs)))
	off := len(out)
	for i, r := range recs {
		e := out[12+16*i:]
		copy(e, r.tag)
		binary.BigEndian.PutUint32(e[8:], uint32(off))
		binary.BigEndian.PutUint32(e[12:], uint32(len(r.data)))
		off += (len(r.data) + 3) &^ 3
	}
	for _, r := range recs {
		out = append(out, r.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}

//////// CFF

// cffProg is a bare CFF font program.
type cffProg struct {
	c      *cff.CFF
	info   *cffInfo
	sx, sy float32
	names  map[string]int
}

func newCFFProg(c *cff.CFF, info *cffInfo) *cffProg {
	return &cffProg{c: c, info: info, sx: float32(info.matrix[0]), sy: float32(info.matrix[3])}
}

func (p *cffProg) outline(gid int) ppath.Path {
	if gid < 0 || gid >= len(p.c.Charstrings) {
		return nil
	}
	segs, _, err := p.c.LoadGlyph(tables.GlyphID(gid))
	if err != nil {
		return nil
	}
	return segmentsPath(segs, p.sx, p.sy)
}

func (p *cffProg) byName(name string) (int, bool) {
	if p.names == nil {
		p.names = map[string]int{}
		for gid := range p.c.Charstrings {
			if n := p.c.GlyphName(ot.GID(gid)); n != "" {
				p.names[n] = gid
			}
		}
	}
	g, ok := p.names[name]
	return g, ok
}

func (p *cffProg) byRune(r rune) (int, bool) {
	return 0, false
}

func (p *cffProg) byCode(c int) (int, bool) {
	if p.info.encoding != nil {
		g, ok := p.info.encoding[c]
		return g, ok
	}
	if n := simpleencodings.AdobeStandard[c&255]; n != "" {
		return p.byName(n)
	}
	return 0, false
}

func (p *cffProg) advance(gid int) float64 {
	return 0.5
}

//////// Type1

// t1Prog is a Type1 font program.
type t1Prog struct {
	f      *type1.Font
	sx, sy float32
	names  map[string]int
}

// newT1Prog parses a Type1 font program, with the given lengths of
// its clear text and encrypted parts.
func newT1Prog(data []byte, l1, l2 int) *t1Prog {
	if l1 <= 0 || l1 > len(data) {
		i := bytes.Index(data, []byte("eexec"))
		if i < 0 {
			return nil
		}
		l1 = i + 5
		for l1 < len(data) && (data[l1] == '\r' || data[l1] == '\n' || data[l1] == ' ' || data[l1] == '\t') {
			l1++
		}
	}
	if l2 <= 0 || l1+l2 > len(data) {
		l2 = len(data) - l1
	}
	// as a PFB file
	var pfb []byte
	seg := func(kind byte, b []byte) {
		pfb = append(pfb, 0x80, kind, 0, 0, 0, 0)
		binary.LittleEndian.PutUint32(pfb[len(pfb)-4:], uint32(len(b)))
		pfb = append(pfb, b...)
	}
	seg(1, data[:l1])
	seg(2, data[l1:l1+l2])
	pfb = append(pfb, 0x80, 3)
	f, err := type1.Parse(bytes.NewReader(pfb))
	if err != nil {
		return nil
	}
	p := &t1Prog{f: f, sx: 0.001, sy: 0.001}
	if len(f.FontMatrix) >= 4 {
		p.sx, p.sy = float32(f.FontMatrix[0]), float32(f.FontMatrix[3])
	}
	return p
}

func (p *t1Prog) outline(gid int) ppath.Path {
	o, ok := p.f.GlyphData(tlfonts.GID(gid), 0, 0).(tlfonts.GlyphOutline)
	if !ok {
		return nil
	}
	segs := make([]ot.Segment, len(o.Segments))
	for i, s := range o.Segments {
		segs[i].Op = ot.SegmentOp(s.Op)
		for k := range 3 {
			segs[i].Args[k] = ot.SegmentPoint{X: s.Args[k].X, Y: s.Args[k].Y}
		}
	}
	return segmentsPath(segs, p.sx, p.sy)
}

func (p *t1Prog) byName(name string) (int, bool) {
	if p.names == nil {
		p.names = map[string]int{}
		for gid := 0; ; gid++ {
			n := p.f.GlyphName(tlfonts.GID(gid))
			if n == "" {
				break
			}
			p.names[n] = gid
		}
	}
	g, ok := p.names[name]
	return g, ok
}

func (p *t1Prog) byRune(r rune) (int, bool) {
	g, ok := p.f.NominalGlyph(r)
	return int(g), ok
}

func (p *t1Prog) byCode(c int) (int, bool) {
	if p.f.Encoding != nil {
		if n := p.f.Encoding[c&255]; n != "" {
			return p.byName(n)
		}
	}
	return 0, false
}

func (p *t1Prog) advance(gid int) float64 {
	return float64(p.f.HorizontalAdvance(tlfonts.GID(gid)) * p.sx)
}

//////// glyph lookup

// glyphRune returns the character of a glyph name.
func glyphRune(name string) (rune, bool) {
	if r, ok := glyphsnames.GlyphToRune(name); ok {
		return r, true
	}
	// uniXXXX, uXXXX[XX], and gNN / cidNN are handled by name only
	if strings.HasPrefix(name, "uni") && len(name) >= 7 {
		if v, err := strconv.ParseUint(name[3:7], 16, 32); err == nil {
			return rune(v), true
		}
	}
	if strings.HasPrefix(name, "u") && len(name) >= 5 {
		if v, err := strconv.ParseUint(name[1:], 16, 32); err == nil {
			return rune(v), true
		}
	}
	if i := strings.IndexByte(name, '.'); i > 0 { // a.sc, one.oldstyle
		return glyphRune(name[:i])
	}
	return 0, false
}

// decode returns the glyphs of a string shown with the font.
func (f *font) decode(s []byte) []glyph {
	if f.composite {
		codes := f.cmap.codes(s, 2)
		out := make([]glyph, len(codes))
		for i, c := range codes {
			out[i] = f.compositeGlyph(c)
		}
		return out
	}
	out := make([]glyph, len(s))
	for i, b := range s {
		c := int(b)
		g := glyph{code: code{uint32(b), 1}, space: b == 32}
		if f.charProcs != nil {
			g.name = f.names[c]
		} else {
			g.gid = f.simpleGID(c)
		}
		g.w = f.simpleWidth(c, g.gid)
		out[i] = g
	}
	return out
}

// simpleWidth returns the width of a code of a simple font.
func (f *font) simpleWidth(c, gid int) float64 {
	if i := c - f.firstChar; f.hasWidths && i >= 0 && i < len(f.widths) {
		return f.widths[i]
	}
	if f.hasWidths && f.missingWidth > 0 {
		return f.missingWidth
	}
	if f.stdWidths != nil {
		if w, ok := f.stdWidths[f.names[c&255]]; ok {
			return float64(w) / 1000
		}
	}
	if f.prog != nil {
		if gid <= 0 && f.fallback {
			return 0.5
		}
		return f.prog.advance(gid)
	}
	return f.missingWidth
}

// simpleGID returns the glyph ID of a code of a simple font.
func (f *font) simpleGID(c int) int {
	p := f.prog
	if p == nil {
		return 0
	}
	name := f.names[c&255]
	if f.fallback {
		if f.toUnicode != nil {
			if s, ok := f.toUnicode.unicode(code{uint32(c), 1}); ok && s != "" {
				if g, ok := p.byRune([]rune(s)[0]); ok {
					return g
				}
			}
		}
		if r, ok := glyphRune(name); ok {
			if g, ok := p.byRune(r); ok {
				return g
			}
		}
		if g, ok := p.byRune(rune(c)); ok {
			return g
		}
		return 0
	}
	switch p.(type) {
	case *ttProg:
		if f.symbolic || name == "" {
			if g, ok := p.byCode(c); ok {
				return g
			}
		}
		if name != "" {
			if r, ok := glyphRune(name); ok {
				if g, ok := p.byRune(r); ok {
					return g
				}
			}
			if g, ok := p.byName(name); ok {
				return g
			}
		}
		if g, ok := p.byCode(c); ok {
			return g
		}
	default:
		if name != "" {
			if g, ok := p.byName(name); ok {
				return g
			}
		}
		if g, ok := p.byCode(c); ok {
			return g
		}
	}
	return 0
}

// compositeGlyph returns the glyph of a code of a composite font.
func (f *font) compositeGlyph(c code) glyph {
	cid := f.cmap.cid(c)
	g := glyph{code: c, space: c.n == 1 && c.v == 32}
	g.w = f.dw
	if w, ok := f.cidWidths[cid]; ok {
		g.w = w
	}
	switch {
	case f.fallback || (!f.cmap.identity && len(f.cmap.cidChars) == 0 && len(f.cmap.cidRanges) == 0):
		// a predefined CMap or no embedded font: by Unicode
		if f.toUnicode != nil {
			if s, ok := f.toUnicode.unicode(c); ok && s != "" {
				if gid, ok := f.prog.byRune([]rune(s)[0]); ok {
					g.gid = gid
				}
			}
		} else if gid, ok := f.prog.byRune(rune(c.v)); ok {
			g.gid = gid
		}
		if f.fallback {
			if _, ok := f.cidWidths[cid]; !ok && g.gid > 0 && len(f.cidWidths) == 0 {
				g.w = f.prog.advance(g.gid)
			}
		}
	case f.cidToGID != nil:
		if 2*cid+1 < len(f.cidToGID) {
			g.gid = int(f.cidToGID[2*cid])<<8 | int(f.cidToGID[2*cid+1])
		}
	case f.cffInfo != nil && f.cffInfo.cidToGID != nil:
		g.gid = f.cffInfo.cidToGID[cid]
	default:
		g.gid = cid
	}
	return g
}

// glyphPath returns the outline of a glyph in text space (1 = the
// font size).
func (f *font) glyphPath(gid int) ppath.Path {
	if p, ok := f.glyphs[gid]; ok {
		return p
	}
	var p ppath.Path
	if f.prog != nil {
		p = f.prog.outline(gid)
	}
	f.glyphs[gid] = p
	return p
}

// standardFont returns the name of the standard 14 font of the given
// font name, including the common aliases (Arial for Helvetica...),
// or "".
func standardFont(name string) string {
	n := strings.ToLower(strings.NewReplacer(" ", "", "-", "", ",", "", "_", "").Replace(stripSubset(name)))
	bold := strings.Contains(n, "bold")
	italic := strings.Contains(n, "italic") || strings.Contains(n, "oblique")
	var fam string
	switch {
	case strings.HasPrefix(n, "helvetica") || strings.HasPrefix(n, "arial"):
		fam = "Helvetica"
	case strings.HasPrefix(n, "times"):
		fam = "Times"
	case strings.HasPrefix(n, "courier"):
		fam = "Courier"
	case strings.HasPrefix(n, "symbol"):
		return "Symbol"
	case strings.HasPrefix(n, "zapfdingbats"):
		return "ZapfDingbats"
	default:
		return ""
	}
	switch {
	case bold && italic:
		if fam == "Times" {
			return "Times-BoldItalic"
		}
		return fam + "-BoldOblique"
	case bold:
		return fam + "-Bold"
	case italic:
		if fam == "Times" {
			return "Times-Italic"
		}
		return fam + "-Oblique"
	}
	if fam == "Times" {
		return "Times-Roman"
	}
	return fam
}
