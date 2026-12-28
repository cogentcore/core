// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package css

import (
	"regexp"
	"strings"
	"sync"

	douceur "github.com/aymerick/douceur/css"
	"github.com/aymerick/douceur/parser"
	"github.com/gorilla/css/scanner"
)

// ImportURL returns the URL and the media query list of the given
// prelude of an @import rule (url("x") media, or "x" media).
func ImportURL(prelude string) (url, media string) {
	p := strings.TrimSpace(prelude)
	if rest, ok := strings.CutPrefix(p, "url("); ok {
		before, after, ok := strings.Cut(rest, ")")
		if !ok {
			return "", ""
		}
		url, media = before, after
	} else if len(p) > 0 && (p[0] == '"' || p[0] == '\'') {
		end := strings.IndexByte(p[1:], p[0])
		if end < 0 {
			return "", ""
		}
		url, media = p[:end+2], p[end+2:]
	} else {
		return "", ""
	}
	url = strings.Trim(strings.TrimSpace(url), `"'`)
	media = strings.TrimSpace(media)
	// layer() and supports() conditions are not supported, and are ignored
	if strings.HasPrefix(media, "layer") || strings.HasPrefix(media, "supports(") {
		media = ""
	}
	return url, media
}

// URLPattern matches the url() of CSS values, with its URL quoted or not.
var URLPattern = regexp.MustCompile(`url\(\s*(?:"([^"]*)"|'([^']*)'|([^)'"\s]*))\s*\)`)

// ContainerCond is the condition of an @container rule: the name of the
// container that it queries ("" for the nearest one), and its query (as
// (width <= 799px)), and that of an @container rule that it is in.
type ContainerCond struct {
	Name, Query string
	Outer       *ContainerCond
}

// ParseContainerCond returns the condition of an @container rule of the
// given prelude (as "spotlight (width <= 799px)"), in the given one.
func ParseContainerCond(prelude string, outer *ContainerCond) *ContainerCond {
	prelude = strings.TrimSpace(prelude)
	cc := &ContainerCond{Query: prelude, Outer: outer}
	if i := strings.IndexAny(prelude, "( "); i > 0 && !strings.HasPrefix(strings.ToLower(prelude), "not") {
		name := strings.TrimSpace(prelude[:i])
		if name != "" && !strings.ContainsAny(name, "()") {
			cc.Name = name
			cc.Query = strings.TrimSpace(prelude[i:])
		}
	}
	return cc
}

// Parse parses the given style sheet. If it does not parse as a whole,
// as with constructs that the parser does not support, each of its top-level
// rules is parsed on its own, so that only the rules that do not parse are
// left out.
func Parse(style string) *douceur.Stylesheet {
	// The style sheets of a page are parsed again each time that it is read
	// (as for each change that its scripts make), so they are cached (as
	// they are not changed after they are parsed).
	parsedCSSMu.Lock()
	ss, ok := parsedCSS[style]
	parsedCSSMu.Unlock()
	if ok {
		return ss
	}
	ss = parseCSSText(style)
	if len(style) >= minCachedCSS {
		parsedCSSMu.Lock()
		if parsedCSSSize+len(style) > maxParsedCSS {
			parsedCSS, parsedCSSSize = map[string]*douceur.Stylesheet{}, 0
		}
		parsedCSS[style] = ss
		parsedCSSSize += len(style)
		parsedCSSMu.Unlock()
	}
	return ss
}

// parsedCSS has the style sheets that have been parsed, by their text,
// up to maxParsedCSS bytes of text (after which it is cleared). Only style
// sheets of at least minCachedCSS bytes are cached (as small ones, as of
// style attributes, are parsed quickly).
var (
	parsedCSSMu   sync.Mutex
	parsedCSS     = map[string]*douceur.Stylesheet{}
	parsedCSSSize int
)

const (
	maxParsedCSS = 16 << 20
	minCachedCSS = 1024
)

// parseCSSText parses the given style sheet (see [parseCSS]).
func parseCSSText(style string) *douceur.Stylesheet {
	// (the condition of an @container rule is kept, after containerMark)
	style = containerRule.ReplaceAllString(style, "@supports "+ContainerMark+"$1{")
	style = unknownGroupingRule.ReplaceAllString(style, "@supports$1{")
	style = RemoveStray(style) // last: the parser must get what it leaves
	if ss, err := parser.Parse(style); err == nil {
		return ss
	}
	ss := douceur.NewStylesheet()
	for _, block := range topLevelBlocks(style) {
		bs, err := parser.Parse(block)
		if err != nil {
			continue
		}
		ss.Rules = append(ss.Rules, bs.Rules...)
	}
	return ss
}

// unknownGroupingRule matches the start of the block of a grouping
// at-rule that the parser does not know has rules in it (and parses as
// declarations, failing at the end of the first rule in it, as for
// @container rules in an @layer), which
// are parsed as @supports rules, whose rules apply (see addRuleList).
var unknownGroupingRule = regexp.MustCompile(`@(?:layer|container|scope|starting-style)\b([^;{}]*)\{`)

// containerRule matches the start of the block of an @container rule, which
// is parsed as an @supports rule with its condition after containerMark.
var containerRule = regexp.MustCompile(`@container\b([^;{}]*)\{`)

// ContainerMark marks the prelude of an @supports rule that is an
// @container rule (see [containerRule]).
const ContainerMark = "--container:"

// groupingRules are the at-rules whose blocks have rules (not declarations).
var groupingRules = []string{"@media", "@supports", "@layer", "@container", "@document", "@-moz-document", "@scope", "@starting-style"}

// blockLevel is a level of the nested blocks of a style sheet,
// for [RemoveStray].
type blockLevel struct {
	rules   bool   // whether rules are expected (not declarations)
	stmtOut int    // the start of the current statement in the output
	stmt    []byte // the current statement, without comments
}

// RemoveStray returns the given style sheet without what cannot be a
// rule where rules are expected (at the top level and in the blocks of
// grouping at-rules such as @media): statements that end with a semicolon
// but are not at-rules (as "a;b{...}"), and blocks without a selector
// (as "{a:b}", which CSS-in-JS libraries can make). It also removes blocks
// in declarations (nested rules, as made by an @media rule cut short by a
// semicolon in its condition), and what is not a declaration among them, as
// an empty one (of two semicolons in a row), for which the parser fails on
// all of the declarations. The parser does not support any of these,
// and loops forever on a semicolon where a rule is expected. The style
// sheet is read in the tokens of the parser's own scanner, so that what
// is in a string, a comment, a url or an escape is never taken for the
// structure of the style sheet. It ends where the scanner fails, where
// the parser stops.
func RemoveStray(style string) string {
	if !strings.ContainsAny(style, ";{") {
		return style
	}
	out := make([]byte, 0, len(style))
	levels := []blockLevel{{rules: true}}
	skip := 0 // the depth in a block being removed
	sc := scanner.New(style)
	for {
		tok := sc.Next()
		if tok.Type == scanner.TokenEOF || tok.Type == scanner.TokenError {
			break
		}
		lv := &levels[len(levels)-1]
		brace := ""
		if tok.Type == scanner.TokenChar {
			brace = tok.Value
		}
		if skip > 0 {
			switch brace {
			case "{":
				skip++
			case "}":
				skip--
			}
			continue
		}
		switch brace {
		case "{":
			prelude := strings.TrimSpace(string(lv.stmt))
			if !lv.rules || prelude == "" { // a nested rule, or no selector
				skip = 1
				out = out[:lv.stmtOut]
				lv.stmt = lv.stmt[:0]
				continue
			}
			rules := false
			for _, g := range groupingRules {
				if strings.HasPrefix(strings.ToLower(prelude), g) {
					rules = true
				}
			}
			out = append(out, tok.Value...)
			levels = append(levels, blockLevel{rules: rules, stmtOut: len(out)})
		case "}":
			if lv.rules && strings.TrimSpace(string(lv.stmt)) != "" {
				out = out[:lv.stmtOut] // a rule without a block
			}
			if !lv.rules && strings.TrimSpace(string(lv.stmt)) != "" && !isDeclaration(string(lv.stmt)) {
				out = out[:lv.stmtOut]
			}
			if len(levels) == 1 { // a stray brace
				lv.stmtOut, lv.stmt = len(out), lv.stmt[:0]
				continue
			}
			levels = levels[:len(levels)-1]
			out = append(out, tok.Value...)
			lv = &levels[len(levels)-1]
			lv.stmtOut, lv.stmt = len(out), lv.stmt[:0]
		case ";":
			if lv.rules && !isAtRule(string(lv.stmt)) {
				out = out[:lv.stmtOut] // a stray statement
			} else if !lv.rules && !isDeclaration(string(lv.stmt)) {
				out = out[:lv.stmtOut] // only it is ignored, as in CSS
			} else {
				out = append(out, tok.Value...)
			}
			lv.stmtOut, lv.stmt = len(out), lv.stmt[:0]
		default:
			out = append(out, tok.Value...)
			if tok.Type != scanner.TokenComment {
				lv.stmt = append(lv.stmt, tok.Value...)
			}
		}
	}
	return string(out)
}

// isAtRule returns whether the given CSS statement is an at-rule: an @
// followed by a name, as the parser's scanner reads it.
func isAtRule(stmt string) bool {
	return scanner.New(strings.TrimSpace(stmt)).Next().Type == scanner.TokenAtKeyword
}

// isDeclaration returns whether the given CSS statement is a declaration:
// a property, a colon, and a value.
func isDeclaration(stmt string) bool {
	prop, _, ok := strings.Cut(stmt, ":")
	return ok && strings.TrimSpace(prop) != ""
}

// ParseDeclarations parses the given declarations, as of a style attribute,
// whose last one needs no semicolon. What is not a declaration among them is
// ignored, as in CSS (see [RemoveStray]).
func ParseDeclarations(style string) ([]*douceur.Declaration, error) {
	if !strings.HasSuffix(strings.TrimSpace(style), ";") {
		style += ";"
	}
	decls, err := parser.ParseDeclarations(style)
	if err == nil {
		return decls, nil
	}
	clean := RemoveStray("a{" + style + "}")
	clean = strings.TrimSuffix(strings.TrimPrefix(clean, "a{"), "}")
	return parser.ParseDeclarations(clean)
}

// topLevelBlocks splits the given style sheet into its top-level rules,
// at the closing braces (or semicolons of at-rules without blocks) that
// are not nested, read in the tokens of the parser's scanner (see
// [RemoveStray]).
func topLevelBlocks(style string) []string {
	var blocks []string
	var block []byte
	depth := 0
	sc := scanner.New(style)
	for {
		tok := sc.Next()
		if tok.Type == scanner.TokenEOF || tok.Type == scanner.TokenError {
			break
		}
		block = append(block, tok.Value...)
		if tok.Type != scanner.TokenChar {
			continue
		}
		switch {
		case tok.Value == "{":
			depth++
		case tok.Value == "}":
			depth--
			if depth <= 0 {
				blocks = append(blocks, string(block))
				block, depth = block[:0], 0
			}
		case tok.Value == ";" && depth == 0:
			blocks = append(blocks, string(block))
			block = block[:0]
		}
	}
	return blocks
}
