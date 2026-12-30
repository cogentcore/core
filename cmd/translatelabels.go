// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode"

	"cogentcore.org/core/base/generate"
	"cogentcore.org/core/base/strcase"
	coretypes "cogentcore.org/core/types"
	"golang.org/x/tools/go/packages"
)

// labelCollector collects the text that widgets make from the names and
// documentation of types and functions: the fields of the structs that are
// edited in forms and tables, the values of enums, and the functions of
// [core.FuncButton]s. It is only collected for those that the source code
// uses in this way, as the documentation of all of the code is much longer,
// and only for the types that the module declares. The documentation is that
// of the types registry and the generated enum code, which widgets use.
type labelCollector struct {
	*textCollector

	// module is the path of the module.
	module string

	// root is the current directory, and skip returns whether the text of
	// the directory or file relative to it is not collected.
	root string
	skip func(path string) bool

	// docs are the documentation of the added types (as path.Type), and their
	// fields and methods (as path.Type.Name), and of functions (as path.Func).
	docs map[string]string

	// args are the names of the arguments of
	// methods and functions, by the same names.
	args map[string][]string

	// enums are the names and documentation of the values
	// of enums, by their type (as path.Type).
	enums map[string]*enumText

	// seen are the types that have been visited.
	seen map[types.Type]bool
}

// enumText has the names and documentation of the values of an enum type.
type enumText struct {
	names, docs map[string]string // by the source of the value
}

// labelRoots are the functions and methods that have a value that is
// edited as an argument, with the index of it.
var labelRoots = map[string]int{
	"SetStruct": 0,
	"SetSlice":  0,
	"SetMap":    0,
	"SetEnum":   0,
	"SetEnums":  0,
	"Bind":      0,
	"NewValue":  0,
}

// collectLabels collects the text of names and documentation for the
// packages in the current directory, except for the directories and files
// that skip returns true for, relative to the current one.
func (tx *textCollector) collectLabels(skip func(path string) bool) error {
	pkgs, err := generate.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedImports | packages.NeedTypes | packages.NeedSyntax | packages.NeedTypesInfo | packages.NeedModule,
		Fset: tx.fset,
	}, "./...")
	if err != nil {
		return err
	}
	root, err := filepath.Abs(".")
	if err != nil {
		return err
	}
	lc := &labelCollector{textCollector: tx, root: root, skip: skip, docs: map[string]string{}, args: map[string][]string{}, enums: map[string]*enumText{}, seen: map[types.Type]bool{}}
	for _, pkg := range pkgs {
		if pkg.Module != nil {
			lc.module = pkg.Module.Path
		}
		for _, f := range pkg.Syntax {
			if ast.IsGenerated(f) {
				lc.readGenerated(pkg, f)
			}
		}
	}
	for _, pkg := range pkgs {
		for _, f := range pkg.Syntax {
			if !ast.IsGenerated(f) && !lc.skipped(f.Pos()) {
				lc.collectUses(pkg, f)
			}
		}
	}
	return nil
}

// readGenerated reads the documentation in the given generated file.
func (lc *labelCollector) readGenerated(pkg *packages.Package, f *ast.File) {
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			if len(vs.Values) != 1 {
				continue
			}
			switch v := vs.Values[0].(type) {
			case *ast.CallExpr: // types.AddType(&types.Type{...})
				if len(v.Args) == 0 {
					continue
				}
				ue, ok := v.Args[0].(*ast.UnaryExpr)
				if !ok {
					continue
				}
				if cl, ok := ue.X.(*ast.CompositeLit); ok && (lastName(v.Fun) == "AddType" || lastName(v.Fun) == "AddFunc") {
					lc.readDocs(cl, "")
				}
			case *ast.CompositeLit: // var _TypeMap = map[Type]string{...}
				mt, ok := v.Type.(*ast.MapType)
				if !ok || len(vs.Names) != 1 {
					continue
				}
				typ, name := lastName(mt.Key), vs.Names[0].Name
				full := pkg.PkgPath + "." + typ
				et := lc.enums[full]
				if et == nil {
					et = &enumText{}
				}
				switch name {
				case "_" + typ + "Map":
					et.names = stringMap(v)
				case "_" + typ + "DescMap", "_" + typ + "DocMap":
					et.docs = stringMap(v)
				default:
					continue
				}
				lc.enums[full] = et
			}
		}
	}
}

// readDocs reads the documentation of the given literal of the types
// registry: a type, function, field, or method, the last two
// of which are in the type of the given name.
func (lc *labelCollector) readDocs(cl *ast.CompositeLit, parent string) {
	fields := map[string]ast.Expr{}
	for _, e := range cl.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			fields[lastName(kv.Key)] = kv.Value
		}
	}
	str := func(field string) string {
		s := ""
		if e := fields[field]; e != nil {
			s, _ = stringValue(e)
		}
		return s
	}
	name := str("Name")
	if parent != "" {
		name = parent + "." + name
	}
	lc.docs[name] = str("Doc")
	if al, ok := fields["Args"].(*ast.CompositeLit); ok {
		for _, a := range al.Elts {
			s, _ := stringValue(a)
			lc.args[name] = append(lc.args[name], s)
		}
	}
	for _, f := range []string{"Fields", "Methods"} {
		if l, ok := fields[f].(*ast.CompositeLit); ok {
			for _, e := range l.Elts {
				if el, ok := e.(*ast.CompositeLit); ok {
					lc.readDocs(el, name)
				}
			}
		}
	}
}

// stringMap returns the string values of the given
// map literal, by the source of their keys.
func stringMap(cl *ast.CompositeLit) map[string]string {
	res := map[string]string{}
	for _, e := range cl.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			res[types.ExprString(kv.Key)], _ = stringValue(kv.Value)
		}
	}
	return res
}

// collectUses collects the text for the uses of types and functions
// in the given file of the given package.
func (lc *labelCollector) collectUses(pkg *packages.Package, f *ast.File) {
	chained := map[ast.Expr]bool{} // the calls that are in chains already done
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if isSettings(pkg.TypesInfo.TypeOf(n)) {
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok && (lastName(kv.Key) == "Name" || lastName(kv.Key) == "Tooltip") {
						lc.addExpr(kv.Value, lc.fileName(n.Pos()))
					}
				}
			}
		case *ast.TypeSpec:
			if obj := pkg.TypesInfo.Defs[n.Name]; obj != nil && isSettings(obj.Type()) {
				lc.visit(obj.Type())
			}
		case *ast.CallExpr:
			name := lastName(n.Fun)
			if name == "CallFunc" && len(n.Args) == 2 {
				lc.collectFunc(pkg, n.Args[1], nil)
				return true
			}
			if i, ok := labelRoots[name]; ok && i < len(n.Args) && (strings.HasPrefix(name, "Set") || isCoreFunc(pkg, n.Fun)) {
				lc.visit(pkg.TypesInfo.TypeOf(n.Args[i]))
			}
			if chained[n] {
				return true
			}
			// the calls after SetFunc in the same chain, which can set its text
			var after []*ast.CallExpr
			for c := n; c != nil; {
				chained[c] = true
				if lastName(c.Fun) == "SetFunc" && len(c.Args) == 1 {
					lc.collectFunc(pkg, c.Args[0], after)
					break
				}
				after = append(after, c)
				se, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					break
				}
				c, _ = se.X.(*ast.CallExpr)
			}
		}
		return true
	})
}

// collectFunc collects the text of a button for the given function, which
// has the given calls after it in the source code (in the reverse order).
func (lc *labelCollector) collectFunc(pkg *packages.Package, fun ast.Expr, after []*ast.CallExpr) {
	var id *ast.Ident
	switch e := fun.(type) {
	case *ast.Ident:
		id = e
	case *ast.SelectorExpr:
		id = e.Sel
	default:
		return
	}
	fn, ok := pkg.TypesInfo.Uses[id].(*types.Func)
	if !ok || fn.Pkg() == nil {
		return
	}
	full := fn.Pkg().Path() + "."
	sig := fn.Type().(*types.Signature)
	if r := sig.Recv(); r != nil {
		nt := namedType(r.Type())
		if nt == nil {
			return
		}
		full += nt.Obj().Name() + "."
	}
	full += fn.Name()

	// as in FuncButton
	file := lc.fileName(fun.Pos())
	label := strcase.ToSentence(fn.Name())
	doc := coretypes.FormatDoc(lc.docs[full], fn.Name(), label)
	for _, c := range slices.Backward(after) {
		if len(c.Args) != 1 {
			continue
		}
		s, ok := stringValue(c.Args[0])
		switch lastName(c.Fun) {
		case "SetText":
			if ok && s != "" {
				doc = coretypes.FormatDoc(doc, label, s)
			}
			label = s // (none if it is not a constant)
		case "SetTooltip":
			doc = ""
		}
	}
	lc.add(label, "", file)
	lc.add(doc, "", file)
	for i := range sig.Params().Len() {
		p := sig.Params().At(i)
		name := p.Name()
		if args := lc.args[full]; i < len(args) {
			name = args[i]
		}
		lc.add(strcase.ToSentence(strcase.ToCamel(name)), "", file)
		lc.visit(p.Type())
	}
}

// visit collects the text for a value of the given type being edited.
func (lc *labelCollector) visit(t types.Type) {
	switch t := types.Unalias(t).(type) {
	case *types.Pointer:
		lc.visit(t.Elem())
	case *types.Slice:
		lc.visit(t.Elem())
	case *types.Array:
		lc.visit(t.Elem())
	case *types.Map:
		lc.visit(t.Key())
		lc.visit(t.Elem())
	case *types.Struct:
		lc.addFields(t, "", "")
	case *types.Named:
		if lc.seen[t] {
			return
		}
		lc.seen[t] = true
		obj := t.Obj()
		if obj.Pkg() == nil || !lc.inModule(obj.Pkg().Path()) || hasMethod(t, "AsTree") || lc.skipped(obj.Pos()) {
			return // (the widgets and other nodes of trees are only edited in the inspector)
		}
		full := obj.Pkg().Path() + "." + obj.Name()
		if et := lc.enums[full]; et != nil {
			if !hasMethod(t, "Label") {
				lc.addEnum(et, lc.fileName(obj.Pos()))
			}
			return
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			lc.visit(t.Underlying())
			return
		}
		lc.add(strcase.ToSentence(obj.Name()), "", lc.fileName(obj.Pos())) // the button that opens it
		lc.addFields(st, full, "")
	}
}

// addEnum adds the text of the given values of an enum, as Chooser.SetEnums does.
func (lc *labelCollector) addEnum(et *enumText, file string) {
	for k, name := range et.names {
		label := strcase.ToSentence(name)
		doc := et.docs[k]
		if !strings.HasPrefix(doc, name) && doc != "" && unicode.IsUpper(rune(doc[0])) {
			name, _, _ = strings.Cut(doc, " ")
		}
		lc.add(label, "", file)
		lc.add(coretypes.FormatDoc(doc, name, label), "", file)
	}
}

// addFields adds the text of the fields of the given struct type with the
// given full name, as Form does. For those of a field that has its fields
// added to those of its struct, the label is after the given path.
func (lc *labelCollector) addFields(st *types.Struct, full, path string) {
	for i := range st.NumFields() {
		f := st.Field(i)
		tag := reflect.StructTag(st.Tag(i))
		if tag.Get("display") == "-" || !f.Exported() && !f.Embedded() {
			continue
		}
		fst, isStruct := types.Unalias(pointerElem(f.Type())).Underlying().(*types.Struct)
		ffull := ""
		if nt := namedType(f.Type()); nt != nil && nt.Obj().Pkg() != nil {
			ffull = nt.Obj().Pkg().Path() + "." + nt.Obj().Name()
		}
		if f.Embedded() && isStruct {
			if !hasMethod(f.Type(), "AsTree") {
				lc.addFields(fst, ffull, path)
			}
			continue
		}
		if tag.Get("display") == "add-fields" && isStruct && path == "" {
			lc.addFields(fst, ffull, f.Name()+" • ")
			continue
		}
		file := lc.fileName(f.Pos())
		if file == "" {
			continue
		}
		label, ok := tag.Lookup("label")
		if !ok {
			label = strcase.ToSentence(path + f.Name())
		}
		doc := lc.docs[full+"."+f.Name()]
		if doc == "" {
			doc = tag.Get("doc")
		}
		lc.add(label, "", file)
		lc.add(coretypes.FormatDoc(doc, f.Name(), label), "", file)
		if tag.Get("display") != "add-fields" {
			lc.visit(f.Type())
		}
	}
}

// inModule returns whether the package of the given path is in the module.
func (lc *labelCollector) inModule(path string) bool {
	return lc.module == "" || path == lc.module || strings.HasPrefix(path, lc.module+"/")
}

// skipped returns whether the text of the file
// of the given position is not collected.
func (lc *labelCollector) skipped(pos token.Pos) bool {
	rel, err := filepath.Rel(lc.root, lc.fset.Position(pos).Filename)
	return err != nil || lc.skip(filepath.ToSlash(rel))
}

// isCoreFunc returns whether the given function
// of a call is one of the core package.
func isCoreFunc(pkg *packages.Package, fun ast.Expr) bool {
	switch e := fun.(type) {
	case *ast.SelectorExpr:
		fun = e.Sel
	case *ast.IndexExpr:
		return isCoreFunc(pkg, e.X)
	}
	id, ok := fun.(*ast.Ident)
	if !ok {
		return false
	}
	obj := pkg.TypesInfo.Uses[id]
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Name() == "core"
}

// fileName returns the name of the file of the given position, as in
// [translate.Message.Context], or "" if it is not known.
func (lc *labelCollector) fileName(pos token.Pos) string {
	fn := lc.fset.Position(pos).Filename
	if fn == "" {
		return ""
	}
	return path.Join(filepath.Base(filepath.Dir(fn)), filepath.Base(fn))
}

// pointerElem returns the element type of
// the given type, if it is a pointer, or the type itself.
func pointerElem(t types.Type) types.Type {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		return p.Elem()
	}
	return t
}

// namedType returns the given type, or that which
// it points to, if it is a named type, or nil.
func namedType(t types.Type) *types.Named {
	nt, _ := types.Unalias(pointerElem(t)).(*types.Named)
	return nt
}

// hasMethod returns whether the given type, or a pointer to it, has a
// method of the given name.
func hasMethod(t types.Type, name string) bool {
	t = pointerElem(t)
	if _, isInterface := t.Underlying().(*types.Interface); !isInterface {
		t = types.NewPointer(t)
	}
	ms := types.NewMethodSet(t)
	for i := range ms.Len() {
		if ms.At(i).Obj().Name() == name {
			return true
		}
	}
	return false
}

// isSettings returns whether the given type is
// one of settings, with the main methods of core.Settings.
func isSettings(t types.Type) bool {
	nt := (*types.Named)(nil)
	if t != nil {
		nt = namedType(t)
	}
	return nt != nil && hasMethod(nt, "Defaults") && hasMethod(nt, "Filename") && hasMethod(nt, "MakeToolbar")
}
