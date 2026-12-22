// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRun tests the output for packages that require others, in a
// directory with a space.
func TestRun(t *testing.T) {
	root := filepath.Join(t.TempDir(), "a dir")
	dir := filepath.Join(root, "lib", "pkgconfig")
	require.NoError(t, os.MkdirAll(dir, 0o777))
	write := func(name, text string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name+".pc"), []byte(text), 0o666))
	}
	head := "prefix=${pcfiledir}/../..\r\nlibdir=${prefix}/lib # comment\r\nincludedir=${prefix}/include\r\n\r\n"
	write("codec", head+"Name: codec\nVersion: 62.1.100\nRequires: util >= 60.1, \nRequires.private: priv\nLibs: -L${libdir} -lcodec\nLibs.private: -lm\nCflags: -I${includedir} -DX=\"a b\"\n")
	write("format", head+"Version: 62.2\nRequires: codec >= 62, util\nLibs: -L${libdir} \\\n -lformat\nCflags: -I${includedir}\n")
	write("util", head+"Version: 60.8\nLibs: -L${libdir} -lutil\nCflags: -I${includedir}\n")
	write("priv", "Version: 1\nLibs: -lpriv\nCflags: -DPRIV\n")
	write("broken", "Version: 1\nRequires: none\n")

	esc := strings.ReplaceAll(filepath.ToSlash(dir), " ", `\ `) + "/../.."
	get := func(args ...string) string {
		t.Helper()
		out, err := run([]string{filepath.Join(root, "missing"), dir}, args)
		require.NoError(t, err)
		return out
	}
	assert.Equal(t, "-I"+esc+`/include -DX=a\ b -DPRIV`, get("--cflags", "--", "format", "codec"))
	assert.Equal(t, "-L"+esc+"/lib -lformat -lcodec -lutil", get("--libs", "--", "util", "format"))
	assert.Equal(t, "-L"+esc+"/lib -lcodec -lm -lutil -lpriv", get("--static", "--libs", "codec"))
	assert.Equal(t, "62.1.100\n60.8", get("--modversion", "codec", "util"))
	assert.Equal(t, "", get("--exists", "codec"))

	fails := func(msg string, args ...string) {
		t.Helper()
		_, err := run([]string{dir}, args)
		assert.ErrorContains(t, err, msg)
	}
	fails("package none was not found", "--libs", "none")
	fails("(required by broken)", "--libs", "broken")
	fails("unknown option --other", "--other", "util")
	fails("versions are not supported", "--exists", "util >= 2")
	fails("no package names", "--libs")
}

func TestSplitWords(t *testing.T) {
	ws, err := splitWords(`-I/a\ b  "-DX=a b" '-DY=\' ""`)
	require.NoError(t, err)
	assert.Equal(t, []string{"-I/a b", "-DX=a b", `-DY=\`, ""}, ws)
	_, err = splitWords(`"a`)
	assert.Error(t, err)
}
