// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package commands

//go:generate core generate

import (
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"cogentcore.org/core/base/fileinfo"
)

// Script is a script written by the user, for things that are more than
// a command line: its code starts with a #! line of the program that runs
// it, such as #!/bin/bash, #!/usr/bin/env python3, or #!/usr/bin/env goal
// (the shell, /bin/sh, if there is none). Its arguments are prompted for
// when it runs, and passed to it as $1, $2, and so on. The scripts of a
// command, such as git, are in its menu after its macros (see
// [Cmd.Scripts]), and others are entries of the commands (see
// [Entry.Script]).
type Script struct {

	// Name is the name of the script, which is shown for it.
	Name string

	// Doc is the documentation of the script, which is its tooltip.
	Doc string `json:",omitempty"`

	// Confirm is whether the script is confirmed before it runs, if it has
	// no arguments to prompt for, as for scripts that cannot be undone.
	Confirm bool `json:",omitempty"`

	// Code is the code of the script, starting with its #! line.
	Code string `display:"-"`

	// Args are the arguments of the script, which are prompted for when it
	// runs, in their order: $1, $2, and so on.
	Args []ScriptArg `json:",omitempty" display:"-"`
}

// ScriptArg is an argument of a [Script], which is prompted for when it runs.
type ScriptArg struct {

	// Name is the name of the argument, the label of its prompt.
	Name string

	// Kind is the kind of value of the argument.
	Kind ArgKinds

	// Doc is the documentation of the argument, the tooltip of its prompt.
	Doc string `json:",omitempty" width:"40"`

	// Default is the value of the argument when it is first prompted for
	// (after that, the last value used): for a switch, "true" if it is on.
	Default string `json:",omitempty"`

	// On is the value passed for a switch that is on, such as --force, or
	// "true" if it is empty; an empty string is passed if it is off.
	On string `json:",omitempty"`

	// Chooser is the chooser of the values of a text argument, such as a
	// git branch, if any (see [Chooser]).
	Chooser ChooserName `json:",omitempty"`
}

// ArgKinds are the kinds of values of the arguments of a [Script].
type ArgKinds int32 //enums:enum -trim-prefix Arg

const (
	// ArgString is text, such as a name or a message.
	ArgString ArgKinds = iota

	// ArgSwitch is a switch that is on or off (see [ScriptArg.On]).
	ArgSwitch

	// ArgFile is the path of a file or directory, which can be chosen.
	ArgFile
)

// clone returns a copy of the script, with its own arguments.
func (s *Script) clone() *Script {
	c := *s
	c.Args = slices.Clone(s.Args)
	return &c
}

// trimNewScript returns the given code of a script without the #! line of
// [NewScriptCode], if it is followed by another one, as when a script with
// its own #! line was pasted after it.
func trimNewScript(code string) string {
	rest, ok := strings.CutPrefix(code, strings.TrimSpace(NewScriptCode)+"\n")
	if rest = strings.TrimLeft(rest, "\r\n"); ok && strings.HasPrefix(rest, "#!") {
		return rest
	}
	return code
}

// interpreter returns the program of the #! line of the code of the
// script, with its arguments, such as ["/usr/bin/env", "python3"], or nil
// if there is none.
func (s *Script) interpreter() []string {
	line, _, _ := strings.Cut(trimNewScript(s.Code), "\n")
	if !strings.HasPrefix(line, "#!") {
		return nil
	}
	return strings.Fields(line[2:])
}

// Language returns the language of the script, from its #! line.
func (s *Script) Language() fileinfo.Known {
	in := s.interpreter()
	if len(in) == 0 {
		return fileinfo.Bash
	}
	prog := filepath.Base(in[0])
	if prog == "env" && len(in) > 1 {
		prog = in[len(in)-1]
	}
	prog = strings.TrimRightFunc(prog, func(r rune) bool { return unicode.IsDigit(r) || r == '.' })
	switch prog {
	case "sh", "bash", "zsh", "dash", "ksh":
		return fileinfo.Bash
	case "goal":
		return fileinfo.Goal
	case "python":
		return fileinfo.Python
	case "perl":
		return fileinfo.Perl
	case "ruby":
		return fileinfo.Ruby
	}
	return fileinfo.Unknown
}

// argValues returns the values passed to the script for the given values
// of its arguments, by name (see [Commands.ScriptValues]): the value of a
// switch that is on is its [ScriptArg.On] value, and empty if it is off.
func (s *Script) argValues(values map[string]string) []string {
	var vals []string
	for _, a := range s.Args {
		v := values[a.Name]
		if a.Kind == ArgSwitch {
			v = ""
			if values[a.Name] == "true" {
				v = cmpOr(a.On, "true")
			}
		}
		vals = append(vals, v)
	}
	return vals
}

// cmpOr returns a if it is not empty, and otherwise b.
func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// CommandLine returns the command line that the script stands for with
// the given values of its arguments, by name, as shown to the user: its
// name and the values of its arguments, quoted.
func (s *Script) CommandLine(values map[string]string) string {
	words := []string{shellQuote(s.Name)}
	for _, v := range s.argValues(values) {
		words = append(words, shellQuote(v))
	}
	return strings.Join(words, " ")
}

// fileName returns the given name as the name of a file: its letters,
// digits, dots, and dashes, with dashes in place of the others.
func fileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, strings.TrimSpace(name))
	return cmpOr(strings.Trim(name, ".-"), "script")
}

// scriptsDir returns the directory of the files of the scripts, next to
// the file of the commands.
func (cs *Commands) scriptsDir() string {
	dir := os.TempDir()
	if cs.file.Path != "" {
		dir = filepath.Dir(cs.file.Path)
	}
	return filepath.Join(dir, "scripts")
}

// ScriptCommandLine writes the file of the given script of the given
// command ("" for one of an entry), and returns the command line that runs
// it with the given values of its arguments, by name. The arguments are in
// a launcher, a shell script that runs the script with them, so that the
// command line is the same in any shell, such as Goal, which cannot pass
// empty arguments: /bin/sh and the path of the launcher. On Windows, it is
// the path of the launcher, a .cmd file (see [Commands.windowsLauncher]).
func (cs *Commands) ScriptCommandLine(root string, s *Script, values map[string]string) (string, error) {
	dir := filepath.Join(cs.scriptsDir(), fileName(cmpOr(root, "commands")))
	name := fileName(s.Name)
	file := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	code := trimNewScript(s.Code)
	if !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	if err := os.WriteFile(file, []byte(code), 0o755); err != nil {
		return "", err
	}
	if err := os.Chmod(file, 0o755); err != nil { // (if it existed)
		return "", err
	}
	in := s.interpreter()
	args := s.argValues(values)
	if runtime.GOOS == "windows" {
		return cs.windowsLauncher(root, name, append(append(windowsProgram(in), file), args...))
	}
	words := []string{"exec", shellQuote(file)}
	if len(in) == 0 {
		words = []string{"exec", "/bin/sh", shellQuote(file)}
	}
	for _, a := range args {
		words = append(words, shellQuote(a))
	}
	rdir := filepath.Join(cs.scriptsDir(), "run", fileName(cmpOr(root, "commands")))
	if err := os.MkdirAll(rdir, 0o755); err != nil {
		return "", err
	}
	launcher := filepath.Join(rdir, name)
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"+strings.Join(words, " ")+"\n"), 0o755); err != nil {
		return "", err
	}
	return "/bin/sh " + shellQuote(launcher), nil
}

// windowsLauncher writes the launcher of the script of the given name of
// the given command on Windows, which runs the given program with its
// arguments, and returns the command line that runs it: its path, which has
// no spaces, as the shells that it is run with (PowerShell in a terminal,
// and cmd) do not have a way of quoting it in common.
func (cs *Commands) windowsLauncher(root, name string, args []string) (string, error) {
	dir := filepath.Join(cs.scriptsDir(), "run")
	if strings.Contains(dir, " ") { // (as in "Cogent Core")
		if cache, err := os.UserCacheDir(); err == nil {
			dir = filepath.Join(cache, "CogentCore", "run")
		}
	}
	dir = filepath.Join(dir, fileName(cmpOr(root, "commands")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	launcher := filepath.Join(dir, name+".cmd")
	if err := os.WriteFile(launcher, []byte(batchFile(args)), 0o755); err != nil {
		return "", err
	}
	if strings.Contains(launcher, " ") { // (as in the name of the user)
		launcher = shortPath(launcher)
	}
	return launcher, nil
}

// windowsProgram returns the program that runs a script with the given
// #! line (see [Script.interpreter]) on Windows, with its arguments, where
// there are no /bin and /usr/bin: the program is found in the PATH, other
// than sh and bash, which are those of Git for Windows, if it is
// installed, as it does not add them to the PATH.
func windowsProgram(in []string) []string {
	if len(in) == 0 {
		in = []string{"sh"}
	}
	if len(in) > 1 && path.Base(in[0]) == "env" {
		in = in[1:]
	}
	in = slices.Clone(in)
	in[0] = path.Base(in[0])
	if in[0] == "sh" || in[0] == "bash" {
		if sh := gitShell(in[0]); sh != "" {
			in[0] = sh
		}
	}
	return in
}

// gitShell returns the path of the given shell, sh or bash, of Git for
// Windows, or "" if it is not found: it is in the bin directory of Git, and
// git is in its cmd directory, or in the bin of one such as mingw64.
func gitShell(sh string) string {
	var dirs []string
	if git, err := exec.LookPath("git"); err == nil {
		dir := filepath.Dir(git)
		dirs = append(dirs, filepath.Dir(dir), filepath.Dir(filepath.Dir(dir)))
	}
	for _, env := range []string{"ProgramFiles", "ProgramW6432"} {
		if pf := os.Getenv(env); pf != "" {
			dirs = append(dirs, filepath.Join(pf, "Git"))
		}
	}
	for _, dir := range dirs {
		file := filepath.Join(dir, "bin", sh+".exe")
		if st, err := os.Stat(file); err == nil && !st.IsDir() {
			return file
		}
	}
	return ""
}

// batchFile returns the code of a Windows batch file that runs the given
// program with its arguments.
func batchFile(args []string) string {
	words := make([]string, len(args))
	ascii := true
	for i, a := range args {
		if i == 0 { // (cmd parses the program itself, in plain quotes)
			words[i] = `"` + strings.ReplaceAll(a, "%", "%%") + `"`
		} else {
			words[i] = batchQuote(a)
		}
		ascii = ascii && !strings.ContainsFunc(a, func(r rune) bool { return r > unicode.MaxASCII })
	}
	code := "@echo off\r\n"
	if !ascii {
		code += "chcp 65001 >nul\r\n" // the file is in UTF-8
	}
	return code + strings.Join(words, " ") + "\r\n"
}

// batchQuote returns the given argument quoted for a Windows batch file:
// in quotes, with those in it escaped as programs parse them, and with all
// of the characters that are special to cmd escaped, including the quotes,
// so that it does not parse them itself. A line cannot have line breaks,
// which are spaces.
func batchQuote(arg string) string {
	var sb strings.Builder
	sb.WriteString(`^"`)
	slashes := 0
	for _, r := range arg {
		switch r {
		case '\\':
			slashes++
			sb.WriteRune(r)
			continue
		case '"':
			// (the backslashes before a quote are escaped, and the quote)
			sb.WriteString(strings.Repeat(`\`, slashes) + `\^"`)
		case '%':
			sb.WriteString("%%")
		case '^', '&', '|', '<', '>', '(', ')', '!':
			sb.WriteRune('^')
			sb.WriteRune(r)
		case '\r', '\n':
			sb.WriteRune(' ')
		default:
			sb.WriteRune(r)
		}
		slashes = 0
	}
	sb.WriteString(strings.Repeat(`\`, slashes) + `^"`)
	return sb.String()
}
