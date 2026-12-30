// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/cmd/config"
)

// Translate updates the files with the translations of the text of an app or
// module, one for each language, for the text that the source code in the
// current directory has now. It adds the text that is new, and marks the
// translations of text that is no longer used. It does not translate the
// text: the files have a place for the translation of each one, for people
// or other tools to fill in. The file of English (en.json) only lists the text.
func Translate(c *config.Config) error { //types:add
	tc := &c.Translate
	tx := &textCollector{fset: token.NewFileSet(), messages: map[string]*translate.Message{}}
	if err := tx.collect(".", tc.Exclude); err != nil {
		return err
	}
	if err := tx.collectLabels(func(path string) bool { return skipText(path, tc.Exclude) }); err != nil {
		return err
	}
	if tc.Built {
		for _, b := range tx.built {
			fmt.Println(b)
		}
	}
	messages := tx.sorted()
	if err := makeTranslations(tc.Dir); err != nil {
		return err
	}
	languages := append([]string{translate.SourceLanguage}, tc.Languages...)
	files, err := filepath.Glob(filepath.Join(tc.Dir, "*.json"))
	if err != nil {
		return err
	}
	for _, f := range files {
		languages = append(languages, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	slices.Sort(languages)
	for _, l := range slices.Compact(languages) {
		if err := updateCatalog(filepath.Join(tc.Dir, l+".json"), l, messages); err != nil {
			return err
		}
	}
	if n := len(tx.built); n > 0 && !tc.Built {
		logx.PrintfWarn("%d uses of text that is built from parts cannot be translated (list them with -built)\n", n)
	}
	return nil
}

// translationsSource is the source of the package of the translations.
const translationsSource = `// Package translations has the translations of the text of the user interface,
// which core translate updates the files of.
package translations

import (
	"embed"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/translate"
)

//go:embed *.json
var files embed.FS

func init() {
	errors.Log(translate.Add(files))
}
`

// makeTranslations makes the package of the translations
// in the given directory, if there is none.
func makeTranslations(dir string) error {
	file := filepath.Join(dir, "translations.go")
	if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	return os.WriteFile(file, []byte(translationsSource), 0666)
}

// updateCatalog updates the given file, of the given language,
// for the given messages of the source code.
func updateCatalog(file, language string, messages []*translate.Message) error {
	old := &translate.Catalog{}
	b, err := os.ReadFile(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(b, old); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	res := mergeMessages(old.Messages, messages)

	buf := &bytes.Buffer{}
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false) // for people to read
	enc.SetIndent("", "\t")
	if err := enc.Encode(&translate.Catalog{Messages: res}); err != nil {
		return err
	}
	if !bytes.Equal(b, buf.Bytes()) {
		if err := os.WriteFile(file, buf.Bytes(), 0666); err != nil {
			return err
		}
	}
	if language == translate.SourceLanguage {
		fmt.Printf("%s: %d texts\n", language, len(res))
		return nil
	}
	var missing, reviewed, unused int
	for _, m := range res {
		switch {
		case m.Status == translate.Unused:
			unused++
		case !m.Translated():
			missing++
		case m.Status == translate.Reviewed:
			reviewed++
		}
	}
	fmt.Printf("%s: %d to translate, %d to review, %d reviewed, %d unused\n", language, missing, len(res)-missing-reviewed-unused, reviewed, unused)
	return nil
}

// mergeMessages returns the messages of a catalog
// updated for those of the source code.
func mergeMessages(old, source []*translate.Message) []*translate.Message {
	bySource := map[string][]*translate.Message{}
	for _, m := range old {
		k := messageKey(m)
		bySource[k] = append(bySource[k], m)
	}
	var res []*translate.Message
	for _, s := range source {
		k := messageKey(s)
		general := false // has one for all of the uses
		for _, m := range bySource[k] {
			general = general || m.Context == ""
			m.Files = s.Files
			if m.Status == translate.Unused { // used again
				m.Status = translate.Draft
			}
			res = append(res, m)
		}
		if !general {
			n := *s
			res = append(res, &n)
		}
		delete(bySource, k)
	}
	for _, m := range old {
		if _, unused := bySource[messageKey(m)]; !unused || m.Text == "" && len(m.Forms) == 0 {
			continue
		}
		m.Status = translate.Unused
		m.Files = nil
		res = append(res, m)
	}
	slices.SortStableFunc(res, func(a, b *translate.Message) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Plural, b.Plural), cmp.Compare(a.Context, b.Context))
	})
	return res
}

// messageKey returns the key of the source text of the given message.
func messageKey(m *translate.Message) string {
	return m.Source + "\x00" + m.Plural
}

// textCollector collects the text to translate of source code.
type textCollector struct {
	fset *token.FileSet

	// messages are the messages for the text, by their [messageKey].
	messages map[string]*translate.Message

	// built are the places where text is built from parts.
	built []string
}

// textFuncs are the functions and methods that have text to translate as
// arguments, with the index of the first one, and that after the last one
// (0 for all of the rest). The text made from the names and documentation
// of types and functions is in [labelCollector].
var textFuncs = map[string][2]int{
	"SetText":         {0, 1},
	"SetTooltip":      {0, 1},
	"SetPlaceholder":  {0, 1},
	"SetTitle":        {0, 1},
	"NewBody":         {0, 1},
	"NewTab":          {0, 1},
	"NewLazyTab":      {0, 1},
	"AddTitle":        {0, 1},
	"MessageSnackbar": {1, 2},
	"ErrorSnackbar":   {2, 0},
	"MessageDialog":   {1, 0},
	"ErrorDialog":     {2, 0},
}

// textFields are the fields of the types of composite
// literals that have text to translate.
var textFields = map[string][]string{
	"ChooserItem": {"Text", "Tooltip"},
	"SwitchItem":  {"Text", "Tooltip"},
}

// collect collects the text of the source files in the given directory and
// those in it, except for the given ones.
func (tx *textCollector) collect(root string, exclude []string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			if rel, err := filepath.Rel(root, p); err == nil && skipText(filepath.ToSlash(rel), exclude) {
				return fs.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				return fs.SkipDir // another module
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		if rel, err := filepath.Rel(root, p); err == nil && skipText(filepath.ToSlash(rel), exclude) {
			return nil
		}
		f, err := parser.ParseFile(tx.fset, p, nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		if ast.IsGenerated(f) {
			return nil
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return err
		}
		// as in the Context of a Message
		tx.collectFile(f, path.Join(filepath.Base(filepath.Dir(abs)), filepath.Base(p)))
		return nil
	})
}

// skipText returns whether the text of the given directory or file, relative
// to the root, is not collected, as it, or a directory that it is in, is one of
// the given ones to exclude, or has tests or examples.
func skipText(p string, exclude []string) bool {
	for d := p; d != "." && d != "/"; d = path.Dir(d) {
		name := path.Base(d)
		if slices.Contains(exclude, d) || name == "testdata" || name == "examples" || name == "example" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			return true
		}
	}
	return false
}

// collectFile collects the text of the given file with the given name.
func (tx *textCollector) collectFile(f *ast.File, name string) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			tx.collectCall(n, name)
		case *ast.CompositeLit:
			fields := textFields[lastName(n.Type)]
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok && slices.Contains(fields, lastName(kv.Key)) {
					tx.addExpr(kv.Value, name)
				}
			}
			if at, ok := n.Type.(*ast.ArrayType); ok { // the type of its elements is left out
				fields := textFields[lastName(at.Elt)]
				for _, e := range n.Elts {
					cl, ok := e.(*ast.CompositeLit)
					if !ok || cl.Type != nil {
						continue
					}
					for _, e := range cl.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok && slices.Contains(fields, lastName(kv.Key)) {
							tx.addExpr(kv.Value, name)
						}
					}
				}
			}
		}
		return true
	})
}

// collectCall collects the text of the given call.
func (tx *textCollector) collectCall(call *ast.CallExpr, name string) {
	args := call.Args
	fun := lastName(call.Fun)
	if se, ok := call.Fun.(*ast.SelectorExpr); ok {
		if id, ok := se.X.(*ast.Ident); ok && id.Name == "translate" {
			switch {
			case fun == "Plural" && len(args) >= 3:
				one, ok1 := stringValue(args[1])
				other, ok2 := stringValue(args[2])
				if ok1 && ok2 {
					tx.add(one, other, name)
				}
			case (fun == "Text" || fun == "Sprintf" || fun == "TextIn" || fun == "Mark") && len(args) > 0:
				if s, ok := stringValue(args[0]); ok {
					tx.add(s, "", name)
				}
			}
			return
		}
	}
	rng, ok := textFuncs[fun]
	if !ok {
		return
	}
	end := rng[1]
	if end == 0 || end > len(args) {
		end = len(args)
	}
	for i := rng[0]; i < end; i++ {
		tx.addExpr(args[i], name)
	}
}

// addExpr adds the text of the given expression, if it has any.
func (tx *textCollector) addExpr(e ast.Expr, name string) {
	if s, ok := stringValue(e); ok {
		tx.add(s, "", name)
		return
	}
	if isBuilt(e) {
		tx.built = append(tx.built, tx.fset.Position(e.Pos()).String())
	}
}

// add adds a message for the given text (and plural) in the file of the given name.
func (tx *textCollector) add(text, plural, name string) {
	if !strings.ContainsFunc(text, unicode.IsLetter) {
		return
	}
	n := &translate.Message{Source: text, Plural: plural}
	k := messageKey(n)
	if m := tx.messages[k]; m != nil {
		n = m
	} else {
		tx.messages[k] = n
	}
	if !slices.Contains(n.Files, name) {
		n.Files = append(n.Files, name)
	}
}

// sorted returns the messages in the order of their text.
func (tx *textCollector) sorted() []*translate.Message {
	var res []*translate.Message
	for _, m := range tx.messages {
		slices.Sort(m.Files)
		res = append(res, m)
	}
	slices.SortFunc(res, func(a, b *translate.Message) int { return cmp.Compare(messageKey(a), messageKey(b)) })
	return res
}

// lastName returns the name in the given expression, without its package or
// receiver, and its type arguments, or "" if there is none.
func lastName(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.StarExpr:
		return lastName(e.X)
	case *ast.IndexExpr:
		return lastName(e.X)
	}
	return ""
}

// stringValue returns the value of the given expression, if it only has
// string literals.
func stringValue(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.ParenExpr:
		return stringValue(e.X)
	case *ast.BinaryExpr:
		x, xok := stringValue(e.X)
		y, yok := stringValue(e.Y)
		return x + y, xok && yok && e.Op == token.ADD
	}
	return "", false
}

// isBuilt returns whether the given expression, which is not a constant,
// builds text with words of its own.
func isBuilt(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BinaryExpr:
		return e.Op == token.ADD && (hasWords(e.X) || hasWords(e.Y))
	case *ast.CallExpr:
		return strings.HasPrefix(lastName(e.Fun), "Sprint") && !isTranslateCall(e) && slices.ContainsFunc(e.Args, hasWords)
	}
	return false
}

// isTranslateCall returns whether the given call is of the translate package.
func isTranslateCall(e *ast.CallExpr) bool {
	se, ok := e.Fun.(*ast.SelectorExpr)
	return ok && lastName(se.X) == "translate"
}

// hasWords returns whether the given expression has text with letters,
// other than the verbs of formats.
func hasWords(e ast.Expr) bool {
	s, ok := stringValue(e)
	if !ok {
		return isBuilt(e)
	}
	for _, v := range []string{"%s", "%v", "%d", "%q", "%g", "%w", "%T"} {
		s = strings.ReplaceAll(s, v, "")
	}
	return strings.ContainsFunc(s, unicode.IsLetter)
}
