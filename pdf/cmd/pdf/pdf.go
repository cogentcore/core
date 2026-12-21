// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command pdf renders the pages of PDF files to images, SVG, or PDF.
package main

//go:generate core generate -add-types -add-funcs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/cli"
	_ "cogentcore.org/core/paint/renderers" // the renderers
	"cogentcore.org/core/pdf"
)

func main() { //types:skip
	opts := cli.DefaultOptions("pdf", "Command line tools for rendering pdf files")
	cli.Run(opts, &Config{}, Render, Info)
}

type Config struct {

	// Input is the filename of the input file.
	Input string `posarg:"0"`

	// Output is the filename of the output file: a .png, .jpg, .svg,
	// or .pdf file. Defaults to the input with the extension .png
	// (and the page number, for a page after the first).
	Output string `flag:"o,output"`

	// Page is the page to render, starting at 1.
	Page int `default:"1"`

	// DPI is the resolution of rendered images, in dots per inch.
	DPI float32 `default:"144"`
}

// Render renders a page of the input pdf file to the output file.
//
//cli:cmd -root
func Render(c *Config) error {
	doc, err := pdf.Open(c.Input)
	if err != nil {
		return err
	}
	if c.Page < 1 || c.Page > doc.NumPages() {
		return fmt.Errorf("page %d is not in 1-%d", c.Page, doc.NumPages())
	}
	p := doc.Pages[c.Page-1]
	out := c.Output
	if out == "" {
		out = strings.TrimSuffix(c.Input, filepath.Ext(c.Input))
		if c.Page > 1 {
			out += fmt.Sprintf("-%d", c.Page)
		}
		out += ".png"
	}
	scale := c.DPI / 72
	switch strings.ToLower(filepath.Ext(out)) {
	case ".svg":
		return os.WriteFile(out, p.RenderSVG(scale), 0666)
	case ".pdf":
		return os.WriteFile(out, p.RenderPDF(), 0666)
	}
	return imagex.Save(p.RenderImage(scale), out)
}

// Info prints the number of pages and the page sizes of the input pdf file.
func Info(c *Config) error {
	doc, err := pdf.Open(c.Input)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %d pages\n", c.Input, doc.NumPages())
	for i, p := range doc.Pages {
		sz := p.Size()
		fmt.Printf("page %d: %g x %g pt, rotate %d\n", i+1, sz.X, sz.Y, p.Rotate)
	}
	return nil
}
