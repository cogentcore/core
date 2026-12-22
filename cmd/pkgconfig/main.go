// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command pkgconfig is a minimal pkg-config, with what the go command uses
// of it to find C libraries. The core setup -video command builds and
// installs it as pkg-config on Windows, where compilers may not come with
// one (such as llvm-mingw), from this file alone, so it only uses the
// standard library.
//
// It looks for the .pc files in the directories of PKG_CONFIG_PATH, and
// then in ../lib/pkgconfig relative to its executable. It does not check
// the versions that packages require of each other.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func main() {
	var dirs []string
	for _, d := range filepath.SplitList(os.Getenv("PKG_CONFIG_PATH")) {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Join(filepath.Dir(exe), "..", "lib", "pkgconfig"))
	}
	out, err := run(dirs, os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "pkg-config:", err)
		os.Exit(1)
	}
	if out != "" {
		fmt.Println(out)
	}
}

// run runs pkg-config with the given arguments, finding packages in the
// given directories, and returns its output.
func run(dirs, args []string) (string, error) {
	var names []string
	var cflags, libs, static, modversion bool
	flags := true // until --
	for _, a := range args {
		if !flags || !strings.HasPrefix(a, "-") {
			// (names can be separated by commas and spaces, as in Requires)
			ns, constraint := packageNames(a)
			if constraint {
				return "", fmt.Errorf("versions are not supported: %s", a)
			}
			names = append(names, ns...)
			continue
		}
		switch a {
		case "--":
			flags = false
		case "--cflags":
			cflags = true
		case "--libs":
			libs = true
		case "--static":
			static = true
		case "--modversion":
			modversion = true
		case "--version":
			return "0.29.2", nil // of the pkg-config that this is like
		case "--exists", "--print-errors", "--short-errors", "--silence-errors":
		default:
			return "", fmt.Errorf("unknown option %s", a)
		}
	}
	if len(names) == 0 {
		return "", errors.New("no package names given")
	}
	ld := &loader{dirs: dirs, packages: map[string]*pkg{}}
	if modversion {
		var vs []string
		for _, n := range names {
			p, err := ld.load(n)
			if err != nil {
				return "", err
			}
			vs = append(vs, p.fields["Version"])
		}
		return strings.Join(vs, "\n"), nil
	}

	// the flags of private requirements are also needed to compile, but
	// their libraries only to link statically
	all, err := ld.closure(names, true)
	if err != nil {
		return "", err
	}
	var words []string
	if cflags {
		for _, p := range all {
			ws, err := splitWords(p.fields["Cflags"])
			if err != nil {
				return "", fmt.Errorf("%s: %w", p.name, err)
			}
			words = append(words, ws...)
		}
	}
	if libs {
		linked, err := ld.closure(names, static)
		if err != nil {
			return "", err
		}
		for _, p := range linked {
			s := p.fields["Libs"]
			if static {
				s += " " + p.fields["Libs.private"]
			}
			ws, err := splitWords(s)
			if err != nil {
				return "", fmt.Errorf("%s: %w", p.name, err)
			}
			words = append(words, ws...)
		}
	}
	words = unique(words)
	for i, w := range words {
		words[i] = escape(w)
	}
	return strings.Join(words, " "), nil
}

// pkg is a package, as read from its .pc file.
type pkg struct {
	name string

	// fields are the fields, such as Cflags, with variables expanded.
	fields map[string]string
}

// loader loads packages from the .pc files in directories.
type loader struct {
	dirs     []string
	packages map[string]*pkg
}

// load returns the package of the given name.
func (ld *loader) load(name string) (*pkg, error) {
	if p := ld.packages[name]; p != nil {
		return p, nil
	}
	for _, dir := range ld.dirs {
		b, err := os.ReadFile(filepath.Join(dir, name+".pc"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		p := &pkg{name: name, fields: parse(string(b), dir)}
		ld.packages[name] = p
		return p, nil
	}
	return nil, fmt.Errorf("package %s was not found in %s", name, strings.Join(ld.dirs, string(filepath.ListSeparator)))
}

// closure returns the packages of the given names and those that they
// require, with the private ones if private, each before those it requires,
// as the linker needs its libraries.
func (ld *loader) closure(names []string, private bool) ([]*pkg, error) {
	var post []*pkg
	seen := map[string]bool{}
	var visit func(name string) error
	visit = func(name string) error {
		if seen[name] {
			return nil
		}
		seen[name] = true
		p, err := ld.load(name)
		if err != nil {
			return err
		}
		reqs, _ := packageNames(p.fields["Requires"])
		if private {
			priv, _ := packageNames(p.fields["Requires.private"])
			reqs = append(reqs, priv...)
		}
		for _, r := range slices.Backward(reqs) {
			if err := visit(r); err != nil {
				return fmt.Errorf("%w (required by %s)", err, name)
			}
		}
		post = append(post, p)
		return nil
	}
	for _, n := range slices.Backward(names) {
		if err := visit(n); err != nil {
			return nil, err
		}
	}
	slices.Reverse(post)
	return post, nil
}

// parse returns the fields of the given contents of a .pc file in the given
// directory, with variables expanded.
func parse(text, dir string) map[string]string {
	fields := map[string]string{}
	vars := map[string]string{"pcfiledir": strings.ReplaceAll(filepath.ToSlash(dir), " ", `\ `)}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\\\n", " ")
	for line := range strings.SplitSeq(text, "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		i := strings.IndexAny(line, "=:")
		if i < 0 {
			continue
		}
		key, val := strings.TrimSpace(line[:i]), expand(strings.TrimSpace(line[i+1:]), vars)
		if line[i] == '=' {
			vars[key] = val
		} else {
			fields[key] = val
		}
	}
	if fields["Cflags"] == "" { // (both are used)
		fields["Cflags"] = fields["CFlags"]
	}
	return fields
}

// expand returns the given value with its ${variables} expanded.
func expand(s string, vars map[string]string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "${")
		if i < 0 {
			break
		}
		n := strings.Index(s[i:], "}")
		if n < 0 {
			break
		}
		b.WriteString(s[:i])
		b.WriteString(vars[s[i+2:i+n]])
		s = s[i+n+1:]
	}
	b.WriteString(s)
	return b.String()
}

// packageNames returns the names in the given list of packages, as in
// Requires, without the versions that it requires, and whether it has any.
func packageNames(s string) (names []string, constraint bool) {
	fs := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	for i := 0; i < len(fs); i++ {
		if strings.Trim(fs[i], "<>=!") == "" {
			constraint = true
			i++ // the version
			continue
		}
		names = append(names, fs[i])
	}
	return names, constraint
}

// splitWords splits the given flags into words, as a shell does, with
// quotes and backslashes.
func splitWords(s string) ([]string, error) {
	var words []string
	var b strings.Builder
	in, quote := false, rune(0)
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\\' && quote != '\'' && i+1 < len(rs):
			i++
			b.WriteRune(rs[i])
			in = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, in = r, true
		case r == ' ' || r == '\t':
			if in {
				words = append(words, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in %s", s)
	}
	if in {
		words = append(words, b.String())
	}
	return words, nil
}

// unique returns the given flags without repeated ones: the first of each
// is kept, other than the last of each library (-l), which must be after
// those that use it.
func unique(words []string) []string {
	var res []string
	for i, w := range words {
		switch {
		case strings.HasPrefix(w, "-l"):
			if slices.Contains(words[i+1:], w) {
				continue
			}
		case strings.HasPrefix(w, "-I"), strings.HasPrefix(w, "-L"), strings.HasPrefix(w, "-D"):
			if len(w) > 2 && slices.Contains(res, w) {
				continue
			}
		}
		res = append(res, w)
	}
	return res
}

// escape returns the given word with a backslash before each of its
// characters that is special in a shell, which the go command removes.
func escape(w string) string {
	var b strings.Builder
	for _, r := range w {
		if strings.ContainsRune(" \t\\\"'$`&|;<>()*?#", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
