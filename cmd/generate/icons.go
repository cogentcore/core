// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package generate

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"

	"cogentcore.org/core/base/generate"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/cmd/config"
)

// iconData contains the data for an icon
type iconData struct {
	Dir          string // Dir is the directory in which the icon is contained
	Snake        string // Snake is the snake_case name of the icon
	Camel        string // Camel is the CamelCase name of the icon
	IconsPackage string // IconsPackage is "icons." or ""
}

var iconTmpl = template.Must(template.New("icon").Parse(
	`
	//go:embed {{.Dir}}{{.Snake}}.svg
	{{.Camel}} {{.IconsPackage}}Icon`,
))

// Icons does any necessary generation for icons.
func Icons(c *config.Config) error {
	if c.Generate.Icons == "" {
		return nil
	}
	b := &bytes.Buffer{}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	generate.PrintHeader(b, filepath.Base(wd))
	b.WriteString(`import _ "embed"

var (`)

	all := map[string]string{}
	fs.WalkDir(os.DirFS(c.Generate.Icons), ".", func(path string, d fs.DirEntry, err error) error {
		if d.IsDir() || filepath.Ext(path) != ".svg" {
			return nil
		}
		name := strings.TrimSuffix(path, ".svg")
		// ignore blank icon, as we define the constant for that separately
		if name == "blank" {
			return nil
		}
		camel := strcase.ToCamel(name)
		// identifier names can't start with a digit
		if unicode.IsDigit([]rune(camel)[0]) {
			camel = "X" + camel
		}
		if c.Generate.IconsJSON != "" {
			svg, err := os.ReadFile(filepath.Join(c.Generate.Icons, path))
			if err != nil {
				return err
			}
			all[camel] = string(svg)
		}
		data := iconData{
			Snake: name,
			Camel: camel,
		}
		data.Dir = c.Generate.Icons + "/"
		if data.Dir == "./" {
			data.Dir = ""
		}
		if !strings.HasSuffix(wd, filepath.Join("core", "icons")) {
			data.IconsPackage = "icons."
		}
		return iconTmpl.Execute(b, data)
	})
	b.WriteString("\n)\n")
	if c.Generate.IconsJSON != "" {
		if err := writeIconsJSON(c.Generate.IconsJSON, all); err != nil {
			return err
		}
	}
	return generate.Write("icongen.go", b.Bytes(), nil)
}

// writeIconsJSON writes the given icons, by name, to the given JSON file,
// one per line, in the order of their names.
func writeIconsJSON(file string, all map[string]string) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(all); err != nil {
		return err
	}
	return os.WriteFile(file, b.Bytes(), 0o644)
}
