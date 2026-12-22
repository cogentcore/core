// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cogentcore.org/core/base/logx"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/text/fonts"
	"github.com/cogentcore/typesetting/font"
	"github.com/cogentcore/typesetting/font/opentype"
)

// googleFontsContents is the URL of the GitHub API for the contents of
// the repository of Google Fonts, which has a directory of each family
// in a directory of its license: ofl, apache or ufl. It is a variable
// for tests.
var googleFontsContents = "https://api.github.com/repos/google/fonts/contents/"

// googleFontsLicenses are the directories of the licenses of the
// repository of Google Fonts.
var googleFontsLicenses = []string{"ofl", "apache", "ufl"}

// FontAdd adds the given font families of Google Fonts to the app in the
// current directory (or -dir), downloading their font files,
// with their license, to a directory of each family (opensans for
// Open Sans), which a Go file of the same name embeds. Variable fonts are
// downloaded as they are. For the web (js) platform, unless -no-web,
// it adds the metrics of the fonts (in opensansjs), the Go file that
// embeds them (opensans_js.go), and the CSS of the family from Google
// Fonts to the web styles in core.toml. See https://cogentcore.org/core/font.
//
//cli:cmd -name "font add"
func FontAdd(c *config.Config) error { //types:add
	if len(c.Font.Families) == 0 {
		return errors.New("font add: no font families given")
	}
	for _, family := range c.Font.Families {
		if err := addFont(c, family); err != nil {
			return fmt.Errorf("font add %q: %w", family, err)
		}
	}
	return nil
}

// fontDirName returns the name of the directory of the given font family
// in the repository of Google Fonts, its lowercase letters and digits
// (opensans for Open Sans), which is also the name of the directory and
// files that it is added as.
func fontDirName(family string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(family) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fontEntry is an entry of the contents of a directory in the GitHub API.
type fontEntry struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	DownloadURL string `json:"download_url"`
}

// fontFile is a downloaded font file.
type fontFile struct {
	name string
	data []byte
	face *font.Face
}

// addFont adds the given font family to the app (see [FontAdd]).
func addFont(c *config.Config, family string) error {
	name := fontDirName(family)
	if name == "" {
		return errors.New("not a font family name")
	}
	entries, err := googleFontEntries(name)
	if err != nil {
		return err
	}

	// The font files and licenses are downloaded.
	var files []fontFile
	var licenses []fontEntry
	for _, e := range entries {
		switch {
		case e.Type != "file" || e.DownloadURL == "":
		case fonts.IsFontFile(e.Name):
			data, err := fontGet(e.DownloadURL)
			if err != nil {
				return err
			}
			face, err := font.ParseTTF(bytes.NewReader(data))
			if err != nil {
				return fmt.Errorf("font %s: %w", e.Name, err)
			}
			files = append(files, fontFile{name: fontFileName(e.Name), data: data, face: face})
		case isLicenseFile(e.Name):
			licenses = append(licenses, e)
		}
	}
	if len(files) == 0 {
		return fmt.Errorf("no font files in %s", name)
	}

	// They are written to the directory of the family, with the Go file
	// that embeds them.
	dir := filepath.Join(c.Font.Dir, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	for _, l := range licenses {
		data, err := fontGet(l.DownloadURL)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, l.Name), data, 0o644); err != nil {
			return err
		}
	}
	fam := files[0].face.Describe().Family
	pkg, v := goPackageName(c.Font.Dir), fontVarName(fam, name)
	if err := writeFontEmbed(c.Font.Dir, pkg, name, v, false); err != nil {
		return err
	}
	logx.PrintlnWarn(fmt.Sprintf("Added %s to %s, with %d font files", fam, dir, len(files)))

	// For the web, the metrics of the fonts are written, with the Go file
	// that embeds them, and the CSS of the family is added to the styles.
	if !c.Font.NoWeb {
		jsdir := filepath.Join(c.Font.Dir, name+"js")
		if err := os.MkdirAll(jsdir, 0o755); err != nil {
			return err
		}
		for _, f := range files {
			m, err := fonts.MetricsOnly(f.data)
			if err != nil {
				return fmt.Errorf("metrics of %s: %w", f.name, err)
			}
			if err := os.WriteFile(filepath.Join(jsdir, f.name), m, 0o644); err != nil {
				return err
			}
		}
		if err := writeFontEmbed(c.Font.Dir, pkg, name, v, true); err != nil {
			return err
		}
		css := googleFontsCSS(fam, files)
		added, err := addWebStyle(filepath.Join(c.Font.Dir, "core.toml"), css)
		if err != nil {
			return err
		}
		if added {
			logx.PrintlnWarn("Added the web style " + css + " to core.toml")
		}
	}
	logx.PrintlnWarn(`Use it with s.Font.Family = rich.Custom and s.Font.CustomFont = "` + fam + `"`)
	return nil
}

// googleFontEntries returns the entries of the directory of the font
// family of the given directory name in the repository of Google Fonts,
// in the directory of its license.
func googleFontEntries(name string) ([]fontEntry, error) {
	for _, lic := range googleFontsLicenses {
		data, err := fontGet(googleFontsContents + lic + "/" + name)
		if errors.Is(err, errFontNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var entries []fontEntry
		if err := json.Unmarshal(data, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}
	return nil, fmt.Errorf("the font family %s is not in Google Fonts (https://github.com/google/fonts): see its name on https://fonts.google.com", name)
}

// errFontNotFound is the error of [fontGet] for a URL that is not found.
var errFontNotFound = errors.New("not found")

// fontGet returns the content of the given URL.
func fontGet(u string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errFontNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("getting %s: %s", u, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// variableFontName matches the names of the variable font files of
// Google Fonts, such as OpenSans-Italic[wdth,wght].ttf.
var variableFontName = regexp.MustCompile(`^(.*)\[([^\]]*)\](\.[^.]+)$`)

// fontFileName returns the name that a font file of Google Fonts is
// saved as: variable fonts as in the downloads of Google Fonts
// (OpenSans-Italic-VariableFont_wdth,wght.ttf), without brackets.
func fontFileName(name string) string {
	m := variableFontName.FindStringSubmatch(name)
	if m == nil {
		return name
	}
	return m[1] + "-VariableFont_" + m[2] + m[3]
}

// isLicenseFile returns whether the given file name is that of a license
// of a font family.
func isLicenseFile(name string) bool {
	switch strings.ToUpper(name) {
	case "OFL.TXT", "LICENSE.TXT", "UFL.TXT", "LICENSE":
		return true
	}
	return false
}

// goPackageName returns the name of the Go package in the given
// directory, from the package clause of its first Go file, or main.
func goPackageName(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	pkgClause := regexp.MustCompile(`(?m)^package\s+(\w+)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if m := pkgClause.FindSubmatch(b); m != nil {
			return string(m[1])
		}
	}
	return "main"
}

// writeFontEmbed writes the Go file that embeds the fonts of the given
// directory name (opensans.go) in a variable of the given name, or their
// metrics for the web (opensans_js.go).
func writeFontEmbed(dir, pkg, name, v string, js bool) error {
	file, tag, edir := name+".go", "!js", name
	if js {
		file, tag, edir, v = name+"_js.go", "js", name+"js", v+"JS"
	}
	src := fmt.Sprintf(`//go:build %s

package %s

import (
	"embed"

	"cogentcore.org/core/text/fonts"
)

// %s has the fonts of %s, which are added by the core font add command.
//
//go:embed %s
var %s embed.FS

func init() {
	fonts.AddEmbedded(%s)
}
`, tag, pkg, v, edir, edir, v, v)
	if js {
		src = strings.Replace(src, "has the fonts of", "has the font metrics of", 1)
	}
	return os.WriteFile(filepath.Join(dir, file), []byte(src), 0o644)
}

// fontVarName returns the name of the variable of the embedded fonts of
// the given family, its letters and digits (OpenSans for Open Sans), or
// else of its directory name.
func fontVarName(family, name string) string {
	var b strings.Builder
	for _, r := range family {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	v := b.String()
	if v == "" || !unicode.IsLetter([]rune(v)[0]) {
		v = "Font" + name
	}
	return v
}

// googleFontsCSS returns the URL of the CSS of the given family of Google
// Fonts, with the italic style, width and weights of the given files: the
// ranges of the axes of the variable ones.
func googleFontsCSS(family string, files []fontFile) string {
	type tuple struct {
		ital       bool
		wdth, wght string
		hasWdth    bool
	}
	var tuples []tuple
	hasItal, hasWdth := false, false
	for _, f := range files {
		d := f.face.Describe()
		t := tuple{ital: d.Aspect.Style == font.StyleItalic}
		t.wght = strconv.Itoa(int(d.Aspect.Weight))
		for _, a := range f.face.Font.VariationAxes() {
			r := fmt.Sprintf("%g..%g", a.Minimum, a.Maximum)
			switch a.Tag {
			case opentype.MustNewTag("wght"):
				t.wght = r
			case opentype.MustNewTag("wdth"):
				t.wdth, t.hasWdth = r, true
			}
		}
		hasItal = hasItal || t.ital
		hasWdth = hasWdth || t.hasWdth
		tuples = append(tuples, t)
	}
	slices.SortFunc(tuples, func(a, b tuple) int {
		if a.ital != b.ital {
			if a.ital {
				return 1
			}
			return -1
		}
		return compareRange(a.wght, b.wght)
	})
	var specs []string
	for _, t := range tuples {
		var vals []string
		if hasItal {
			vals = append(vals, map[bool]string{false: "0", true: "1"}[t.ital])
		}
		if hasWdth {
			w := t.wdth
			if w == "" {
				w = "100"
			}
			vals = append(vals, w)
		}
		vals = append(vals, t.wght)
		s := strings.Join(vals, ",")
		if !slices.Contains(specs, s) {
			specs = append(specs, s)
		}
	}
	var axes []string
	if hasItal {
		axes = append(axes, "ital")
	}
	if hasWdth {
		axes = append(axes, "wdth")
	}
	axes = append(axes, "wght")
	fam := strings.ReplaceAll(url.QueryEscape(family), "%20", "+")
	return "https://fonts.googleapis.com/css2?family=" + fam + ":" + strings.Join(axes, ",") + "@" + strings.Join(specs, ";") + "&display=swap"
}

// compareRange compares weights or ranges of weights by their start.
func compareRange(a, b string) int {
	start := func(s string) float64 {
		s, _, _ = strings.Cut(s, "..")
		f, _ := strconv.ParseFloat(s, 64)
		return f
	}
	sa, sb := start(a), start(b)
	switch {
	case sa < sb:
		return -1
	case sa > sb:
		return 1
	}
	return 0
}

// webSection and webStyles match the [Web] section of a core.toml file
// and the Styles of a section.
var (
	webSection = regexp.MustCompile(`(?m)^\[Web\][ \t]*\n`)
	webStyles  = regexp.MustCompile(`(?m)^[ \t]*Styles[ \t]*=[ \t]*\[`)
	tomlTable  = regexp.MustCompile(`(?m)^\[`)
)

// addWebStyle adds the given URL to the web styles of the given
// core.toml file, which is made if it does not exist, unless it has it.
// It edits the text of the file, to keep its comments and order.
func addWebStyle(file, style string) (bool, error) {
	b, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	s := string(b)
	quoted := strconv.Quote(style)
	if strings.Contains(s, quoted) {
		return false, nil
	}
	loc := webSection.FindStringIndex(s)
	if loc == nil { // a new section
		if s != "" && !strings.HasSuffix(s, "\n") {
			s += "\n"
		}
		if s != "" {
			s += "\n"
		}
		s += "[Web]\n  Styles = [" + quoted + "]\n"
	} else {
		// The Styles of the section, before the next table.
		start := loc[1]
		end := len(s)
		if next := tomlTable.FindStringIndex(s[start:]); next != nil {
			end = start + next[0]
		}
		if st := webStyles.FindStringIndex(s[start:end]); st != nil {
			at := start + st[1]
			sep := ", "
			if strings.HasPrefix(strings.TrimSpace(s[at:]), "]") {
				sep = ""
			}
			s = s[:at] + quoted + sep + s[at:]
		} else {
			s = s[:start] + "  Styles = [" + quoted + "]\n" + s[start:]
		}
	}
	return true, os.WriteFile(file, []byte(s), 0o644)
}
