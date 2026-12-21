// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"encoding/json"
	"go/format"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cogentcore.org/core/cmd/config"
	"github.com/cogentcore/typesetting/font"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// variableFonts is the directory of the variable fonts of the tests.
const variableFonts = "../text/shaped/shapers/shapedgt/testdata/variable"

// TestFontNames tests the names of the directories, files and variables
// of added fonts.
func TestFontNames(t *testing.T) {
	assert.Equal(t, "opensans", fontDirName("Open Sans"))
	assert.Equal(t, "ibmplexsans", fontDirName("IBM Plex Sans"))
	assert.Equal(t, "opensans", fontDirName("opensans"))
	assert.Equal(t, "OpenSans-Italic-VariableFont_wdth,wght.ttf", fontFileName("OpenSans-Italic[wdth,wght].ttf"))
	assert.Equal(t, "Lato-Bold.ttf", fontFileName("Lato-Bold.ttf"))
	assert.Equal(t, "IBMPlexSans", fontVarName("IBM Plex Sans", "ibmplexsans"))
	assert.Equal(t, "Font3dfont", fontVarName("3D Font", "3dfont"))
	assert.True(t, isLicenseFile("OFL.txt"))
	assert.False(t, isLicenseFile("METADATA.pb"))
}

// loadFontFile returns the font file of the given file.
func loadFontFile(t *testing.T, file string) fontFile {
	t.Helper()
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	face, err := font.ParseTTF(bytes.NewReader(data))
	require.NoError(t, err)
	return fontFile{name: filepath.Base(file), data: data, face: face}
}

// TestGoogleFontsCSS tests the URLs of the CSS of Google Fonts for
// variable and static fonts.
func TestGoogleFontsCSS(t *testing.T) {
	stix := loadFontFile(t, filepath.Join(variableFonts, "STIXTwoText-subset.ttf"))
	assert.Equal(t, "https://fonts.googleapis.com/css2?family=STIX+Two+Text:wght@400..700&display=swap", googleFontsCSS("STIX Two Text", []fontFile{stix}))

	var noto []fontFile
	for _, f := range []string{"NotoSans-Italic.ttf", "NotoSans-Bold.ttf", "NotoSans-Regular.ttf", "NotoSans-BoldItalic.ttf", "NotoSans-Medium.ttf"} {
		noto = append(noto, loadFontFile(t, filepath.Join("../text/fonts/noto", f)))
	}
	assert.Equal(t, "https://fonts.googleapis.com/css2?family=Noto+Sans:ital,wght@0,400;0,500;0,700;1,400;1,700&display=swap", googleFontsCSS("Noto Sans", noto))
}

// TestAddWebStyle tests adding web styles to core.toml files.
func TestAddWebStyle(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "core.toml")
	add := func(start, style, want string, added bool) {
		t.Helper()
		if start != "-" {
			require.NoError(t, os.WriteFile(file, []byte(start), 0o644))
		}
		got, err := addWebStyle(file, style)
		require.NoError(t, err)
		assert.Equal(t, added, got)
		b, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Equal(t, want, string(b))
	}
	os.Remove(file)
	add("-", "a.css", "[Web]\n  Styles = [\"a.css\"]\n", true)
	add("-", "a.css", "[Web]\n  Styles = [\"a.css\"]\n", false)
	add("-", "b.css", "[Web]\n  Styles = [\"b.css\", \"a.css\"]\n", true)
	add("Name = \"app\"", "a.css", "Name = \"app\"\n\n[Web]\n  Styles = [\"a.css\"]\n", true)
	add("[Web]\n  Port = \"80\"\n\n[Build]\n  Styles = [\"x\"]\n", "a.css", "[Web]\n  Styles = [\"a.css\"]\n  Port = \"80\"\n\n[Build]\n  Styles = [\"x\"]\n", true)
	add("[Web]\n  Styles = []\n", "a.css", "[Web]\n  Styles = [\"a.css\"]\n", true)
}

// TestFontAdd tests adding a font family from a server like the GitHub
// API of the repository of Google Fonts, with the Commissioner font.
func TestFontAdd(t *testing.T) {
	fontData, err := os.ReadFile(filepath.Join(variableFonts, "Commissioner-subset.ttf"))
	require.NoError(t, err)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contents/ofl/commissioner":
			json.NewEncoder(w).Encode([]fontEntry{
				{Name: "Commissioner[FLAR,VOLM,slnt,wght].ttf", Type: "file", DownloadURL: srv.URL + "/files/font"},
				{Name: "OFL.txt", Type: "file", DownloadURL: srv.URL + "/files/ofl"},
				{Name: "METADATA.pb", Type: "file", DownloadURL: srv.URL + "/files/metadata"},
				{Name: "static", Type: "dir"},
			})
		case "/files/font":
			w.Write(fontData)
		case "/files/ofl":
			w.Write([]byte("SIL Open Font License"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := googleFontsContents
	googleFontsContents = srv.URL + "/contents/"
	defer func() { googleFontsContents = old }()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.go"), []byte("package myapp\n"), 0o644))
	c := &config.Config{}
	c.Font.Dir = dir
	c.Font.Families = []string{"Commissioner"}
	require.NoError(t, FontAdd(c))

	fname := "Commissioner-VariableFont_FLAR,VOLM,slnt,wght.ttf"
	b, err := os.ReadFile(filepath.Join(dir, "commissioner", fname))
	require.NoError(t, err)
	assert.Equal(t, fontData, b)
	assert.FileExists(t, filepath.Join(dir, "commissioner", "OFL.txt"))
	assert.NoFileExists(t, filepath.Join(dir, "commissioner", "METADATA.pb"))
	m, err := os.ReadFile(filepath.Join(dir, "commissionerjs", fname))
	require.NoError(t, err)
	assert.Less(t, len(m), len(fontData)/2, "the metrics")

	for file, want := range map[string]string{
		"commissioner.go":    "//go:build !js\n\npackage myapp\n",
		"commissioner_js.go": "//go:build js\n\npackage myapp\n",
	} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		require.NoError(t, err)
		assert.True(t, strings.HasPrefix(string(b), want), file)
		f, err := format.Source(b)
		require.NoError(t, err)
		assert.Equal(t, string(f), string(b), "%s is formatted", file)
	}
	b, err = os.ReadFile(filepath.Join(dir, "commissioner.go"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "//go:embed commissioner\nvar Commissioner embed.FS")

	b, err = os.ReadFile(filepath.Join(dir, "core.toml"))
	require.NoError(t, err)
	assert.Equal(t, "[Web]\n  Styles = [\"https://fonts.googleapis.com/css2?family=Commissioner:wght@100..900&display=swap\"]\n", string(b))

	c.Font.Families = []string{"No Such Font"}
	assert.ErrorContains(t, FontAdd(c), "not in Google Fonts")
}
