// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

//go:generate core generate -add-types -add-funcs

import (
	"path/filepath"
	"strings"

	"cogentcore.org/core/cli"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/math32"
	_ "cogentcore.org/core/paint/renderers" // the renderer of the image
	"cogentcore.org/core/svg"
)

func main() { //types:skip
	opts := cli.DefaultOptions("svg", "Command line tools for rendering and creating svg files")
	cli.Run(opts, &Config{}, Render, EmbedImage)
}

type Config struct {

	// Input is the filename of the input file
	Input string `posarg:"0"`

	// Output is the filename of the output file.
	// Defaults to input with the extension changed to the output format.
	Output string `flag:"o,output"`

	// Fill, if specified, indicates to fill the background of
	// the svg with the specified color in CSS format.
	Fill string

	// Width is the width of the rendered image, in pixels.
	// Defaults to the width of the drawing (its width attribute, or else
	// that of its view box), or to the width for the given Height,
	// in the proportions of the drawing.
	Width int `flag:"w,width"`

	// Height is the height of the rendered image, in pixels.
	// Defaults to the height for the Width, in the proportions
	// of the drawing.
	Height int `flag:"height"`
}

// Render renders the input svg file to the output image file.
//
//cli:cmd -root
func Render(c *Config) error {
	sv := svg.NewSVG(math32.Vec2(0, 0))
	err := ApplyFill(c, sv)
	if err != nil {
		return err
	}
	err = sv.OpenXML(c.Input)
	if err != nil {
		return err
	}
	size := math32.Vec2(sv.PhysicalWidth.Dots, sv.PhysicalHeight.Dots)
	if size.X <= 0 || size.Y <= 0 {
		size = sv.Root.ViewBox.Size
	}
	if size.X <= 0 || size.Y <= 0 {
		size = math32.Vec2(1280, 1280)
	}
	w, h := float32(c.Width), float32(c.Height)
	switch {
	case w > 0 && h <= 0:
		h = w * size.Y / size.X
	case h > 0 && w <= 0:
		w = h * size.X / size.Y
	case w <= 0 && h <= 0:
		w, h = size.X, size.Y
	}
	sv.Geom.Size = math32.Vec2(w, h).ToPointCeil()
	if c.Output == "" {
		c.Output = strings.TrimSuffix(c.Input, filepath.Ext(c.Input)) + ".png"
	}
	return sv.SaveImage(c.Output)
}

// EmbedImage embeds the input image file into the output svg file.
func EmbedImage(c *Config) error {
	sv := svg.NewSVG(math32.Vec2(0, 0))
	err := ApplyFill(c, sv)
	if err != nil {
		return err
	}
	img := svg.NewImage(sv.Root)
	err = img.OpenImage(c.Input, 0, 0)
	if err != nil {
		return err
	}
	sz := img.Pixels.Image.Bounds().Size()
	sv.Root.ViewBox.Size.SetPoint(sz)
	if c.Output == "" {
		c.Output = strings.TrimSuffix(c.Input, filepath.Ext(c.Input)) + ".svg"
	}
	return sv.SaveXML(c.Output)
}

// ApplyFill applies [Config.Fill] to the given [svg.SVG].
func ApplyFill(c *Config, sv *svg.SVG) error { //types:skip
	if c.Fill == "" {
		return nil
	}
	bg, err := gradient.FromString(c.Fill)
	if err != nil {
		return err
	}
	sv.Background = bg
	return nil
}
