// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package pdf

import (
	"strings"
	"sync"

	"cogentcore.org/core/text/fonts/noto"
	"cogentcore.org/core/text/fonts/robotomono"
	"github.com/go-fonts/latin-modern/lmroman10bold"
	"github.com/go-fonts/latin-modern/lmroman10bolditalic"
	"github.com/go-fonts/latin-modern/lmroman10italic"
	"github.com/go-fonts/latin-modern/lmroman10regular"
)

// fallbackFamilies are the families of the fallback fonts.
type fallbackFamily int

const (
	sansFamily fallbackFamily = iota
	serifFamily
	monoFamily
)

var (
	fallbackMu    sync.Mutex
	fallbackFaces = map[[3]int]*ttProg{}
)

// fallbackFont returns the fallback font for a font that is not
// embedded (or whose program can not be read), by its name and its
// font descriptor flags: Noto Sans for sans serif fonts (Helvetica,
// Arial...), Latin Modern Roman for serif fonts (Times...), and
// Roboto Mono for fixed pitch fonts (Courier...).
func fallbackFont(name string, flags int) *ttProg {
	n := strings.ToLower(stripSubset(name))
	fam := sansFamily
	switch {
	case flags&1 != 0 || strings.Contains(n, "courier") || strings.Contains(n, "mono") ||
		strings.Contains(n, "consol") || strings.HasPrefix(n, "cmtt") || strings.Contains(n, "typewriter"):
		fam = monoFamily
	case strings.Contains(n, "times") || strings.Contains(n, "serif") && !strings.Contains(n, "sans") ||
		strings.Contains(n, "roman") || strings.Contains(n, "georgia") || strings.Contains(n, "garamond") ||
		strings.Contains(n, "cambria") || strings.Contains(n, "palatino") || strings.Contains(n, "minion") ||
		strings.Contains(n, "book") || strings.HasPrefix(n, "cm") || strings.HasPrefix(n, "lm") ||
		strings.Contains(n, "charter") || strings.Contains(n, "baskerville"):
		fam = serifFamily
	case flags&2 != 0 && !strings.Contains(n, "sans") && !strings.Contains(n, "arial") && !strings.Contains(n, "helvet"):
		fam = serifFamily
	}
	bold := strings.Contains(n, "bold") || strings.Contains(n, "black") || strings.Contains(n, "heavy") ||
		strings.Contains(n, "semibold") || strings.Contains(n, "demi") || flags&(1<<18) != 0 ||
		strings.HasPrefix(n, "cmb")
	italic := strings.Contains(n, "italic") || strings.Contains(n, "oblique") || flags&64 != 0 ||
		strings.HasPrefix(n, "cmti") || strings.HasPrefix(n, "cmsl")
	key := [3]int{int(fam), b2i(bold), b2i(italic)}
	fallbackMu.Lock()
	defer fallbackMu.Unlock()
	if p, ok := fallbackFaces[key]; ok {
		return p
	}
	var data []byte
	switch fam {
	case serifFamily:
		switch {
		case bold && italic:
			data = lmroman10bolditalic.TTF
		case bold:
			data = lmroman10bold.TTF
		case italic:
			data = lmroman10italic.TTF
		default:
			data = lmroman10regular.TTF
		}
	case monoFamily:
		data = readEmbedded(robotomono.Embedded, "RobotoMono", bold, italic)
	default:
		data = readEmbedded(noto.Embedded, "NotoSans", bold, italic)
	}
	p := newTTProg(data)
	if p == nil && fam != sansFamily {
		p = newTTProg(readEmbedded(noto.Embedded, "NotoSans", false, false))
	}
	fallbackFaces[key] = p
	return p
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// readEmbedded reads the font of the given style from embedded fonts.
func readEmbedded(fsys interface{ ReadFile(string) ([]byte, error) }, family string, bold, italic bool) []byte {
	style := "Regular"
	switch {
	case bold && italic:
		style = "BoldItalic"
	case bold:
		style = "Bold"
	case italic:
		style = "Italic"
	}
	data, err := fsys.ReadFile(family + "-" + style + ".ttf")
	if err != nil {
		data, _ = fsys.ReadFile(family + "-Regular.ttf")
	}
	return data
}
