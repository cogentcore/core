// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package shapedgt

import (
	"fmt"
	"slices"
	"strings"

	"cogentcore.org/core/math32"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype"
	"github.com/cogentcore/typesetting/fontscan"
	"github.com/cogentcore/typesetting/language"
)

// maxFaceSets is the number of queries and scripts that a [fontMap] keeps
// the faces of runes for before it starts over.
const maxFaceSets = 64

// fontMap is a [fontscan.FontMap] that keeps the faces of runes per query
// and script, and does not set the query or script that it already has,
// which the shaper sets for every span and the segmenter for every script
// run. The FontMap keeps the candidate fonts of its recent queries and
// scripts itself, which used to be built again on every face cache miss
// after a new query, as text alternates between families.
type fontMap struct {
	*fontscan.FontMap

	// query and script are the last ones set, when hasQuery and hasScript.
	query     fontscan.Query
	script    language.Script
	hasQuery  bool
	hasScript bool

	// faces are the faces of runes resolved for the query and script, when
	// they are set; faceSets has those of each query and script. The FontMap
	// itself caches faces by a hash of the query families and the rune, which
	// costs more than shaping the rune when the query changes span by span.
	faces    map[rune]*font.Face
	faceSets map[string]map[rune]*font.Face

	// variants are the faces of variable fonts with the weight and width
	// (stretch) of a query (as the variable web fonts of pages, or custom
	// fonts, of which the FontMap gives the default instance), which are
	// faces of their own, as the runs that are shaped with them keep them
	// for rendering.
	variants map[faceVariant]*font.Face
}

// faceVariant is the key of a variant of a face of a variable font.
type faceVariant struct {
	face    *font.Face
	weight  float32
	stretch float32
	italic  bool
}

// The tags of the weight, width, italic and slant axes of variable fonts.
var (
	wghtTag = opentype.MustNewTag("wght")
	wdthTag = opentype.MustNewTag("wdth")
	italTag = opentype.MustNewTag("ital")
	slntTag = opentype.MustNewTag("slnt")
)

// italicSlant is the slant of the italic (and oblique) styles of variable
// fonts that only have a slant axis, in degrees counter-clockwise (as
// browsers use for font-style: italic), within the range of the axis.
const italicSlant = -14

// variant returns the face with the weight, width (stretch) and italic
// style of the query, for a variable font with those axes, or the face
// itself. The italic style uses the italic axis of the font, or else its
// slant axis, when the face is not italic itself (as the faces of italic
// font files are).
func (fm *fontMap) variant(face *font.Face) *font.Face {
	if face == nil || !fm.hasQuery {
		return face
	}
	as := fm.query.Aspect
	stretched := as.Stretch != 0 && as.Stretch != font.StretchNormal
	italic := as.Style != 0 && as.Style != font.StyleNormal
	if as.Weight == 0 && !stretched && !italic {
		return face
	}
	key := faceVariant{face, float32(as.Weight), float32(as.Stretch), italic}
	if v, ok := fm.variants[key]; ok {
		return v
	}
	var vars []font.Variation
	if as.Weight != 0 {
		vars = append(vars, font.Variation{Tag: wghtTag, Value: key.weight})
	}
	if stretched { // in percent of the normal width
		vars = append(vars, font.Variation{Tag: wdthTag, Value: 100 * key.stretch})
	}
	if italic {
		vars = append(vars, italicVariations(face)...)
	}
	v := face
	if len(vars) > 0 {
		v = font.NewFace(face.Font)
		v.SetVariations(vars)
		if len(v.Coords()) == 0 { // not a variable font
			v = face
		}
	}
	if fm.variants == nil || len(fm.variants) >= 256 {
		fm.variants = map[faceVariant]*font.Face{}
	}
	fm.variants[key] = v
	return v
}

// italicVariations returns the variation of the italic or else the slant
// axis of a variable font for the italic style, if the face is not italic
// itself.
func italicVariations(face *font.Face) []font.Variation {
	axes := face.Font.VariationAxes()
	if len(axes) == 0 || face.Describe().Aspect.Style != font.StyleNormal {
		return nil
	}
	for _, a := range axes {
		if a.Tag == italTag {
			return []font.Variation{{Tag: italTag, Value: a.Maximum}}
		}
	}
	for _, a := range axes {
		if a.Tag == slntTag {
			return []font.Variation{{Tag: slntTag, Value: max(a.Minimum, min(a.Maximum, italicSlant))}}
		}
	}
	return nil
}

// ResolveFace returns the face of the rune for the query and script.
func (fm *fontMap) ResolveFace(r rune) *font.Face {
	// Without both set, the FontMap resolves it as it is.
	if fm.faces == nil {
		if !fm.hasQuery || !fm.hasScript {
			return fm.FontMap.ResolveFace(r)
		}
		fm.useFaceSet()
	}

	// The face of a rune is resolved once.
	if face, ok := fm.faces[r]; ok {
		return face
	}
	face := fm.variant(fm.resolveFamily(r))
	fm.faces[r] = face
	return face
}

// resolveFamily returns the face of the rune for the query and script, from the
// same family for text of any weight, if it has a face of about that weight.
// The FontMap looks for the weight first in all of the fonts for a script that
// those of the query do not have, so that text of medium weight, as that of
// buttons, was in a very different font than other text (as in Arabic).
func (fm *fontMap) resolveFamily(r rune) *font.Face {
	face := fm.FontMap.ResolveFace(r)
	weight := fm.query.Aspect.Weight
	if face == nil || weight == 0 || weight == font.WeightNormal {
		return face
	}
	defer fm.FontMap.SetQuery(fm.query)

	// the family of regular text
	q := fm.query
	q.Aspect.Weight = font.WeightNormal
	fm.FontMap.SetQuery(q)
	regular := fm.FontMap.ResolveFace(r)
	if regular == nil {
		return face
	}
	family, _ := fm.FontMetadata(regular.Font)
	if have, _ := fm.FontMetadata(face.Font); have == family {
		return face
	}

	// its face that is nearest to the weight
	q = fm.query
	q.Families = []string{family}
	fm.FontMap.SetQuery(q)
	same := fm.FontMap.ResolveFace(r)
	if same == nil {
		return face
	}
	have, as := fm.FontMetadata(same.Font)
	if have == family && (len(same.Font.VariationAxes()) > 0 || math32.Abs(float32(as.Weight-weight)) <= 100) {
		return same
	}
	return face
}

// useFaceSet sets faces to the set for the current query and script.
func (fm *fontMap) useFaceSet() {
	key := fmt.Sprintf("%s\x00%v\x00%v", strings.Join(fm.query.Families, "\x00"), fm.query.Aspect, fm.script)
	if fm.faceSets == nil || len(fm.faceSets) >= maxFaceSets {
		fm.faceSets = make(map[string]map[rune]*font.Face)
	}
	fm.faces = fm.faceSets[key]
	if fm.faces == nil {
		fm.faces = make(map[rune]*font.Face)
		fm.faceSets[key] = fm.faces
	}
}

// SetQuery sets the query of the font map unless it already has it.
func (fm *fontMap) SetQuery(query fontscan.Query) {
	if fm.hasQuery && query.Aspect == fm.query.Aspect && slices.Equal(query.Families, fm.query.Families) {
		return
	}
	fm.query = query
	fm.hasQuery = true
	fm.faces = nil
	fm.FontMap.SetQuery(query)
}

// SetScript sets the script of the font map unless it already has it.
func (fm *fontMap) SetScript(script language.Script) {
	if fm.hasScript && script == fm.script {
		return
	}
	fm.script = script
	fm.hasScript = true
	fm.faces = nil
	fm.FontMap.SetScript(script)
}

// forget forgets the last query and script, so that the next ones are always
// set, and the faces of runes, as when other code may have set the query or
// script of the FontMap, or added fonts to it.
func (fm *fontMap) forget() {
	fm.hasQuery = false
	fm.hasScript = false
	fm.faces = nil
	fm.faceSets = nil
}
