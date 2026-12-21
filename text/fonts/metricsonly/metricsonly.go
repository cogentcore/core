// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command metricsonly extracts font metrics from font files,
// discarding all the glyph outlines and other data.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/cli"
	"cogentcore.org/core/text/fonts"
)

//go:generate core generate -add-types -add-funcs

// ExtractMetrics writes the metrics of the given font file to the given
// output file (see [fonts.MetricsOnly]).
func ExtractMetrics(fname, outfile string, debug bool) error {
	if debug {
		fmt.Println(fname, "->", outfile)
	}
	if same, _ := sameFile(fname, outfile); same {
		return fmt.Errorf("metricsonly: the output file %s is the font file itself: set the output directory with -o", outfile)
	}
	b, err := os.ReadFile(fname)
	if err != nil {
		return err
	}
	content, err := fonts.MetricsOnly(b)
	if err != nil {
		return err
	}
	return os.WriteFile(outfile, content, 0666)
}

// sameFile returns whether the two paths are the same existing file.
func sameFile(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}

type Config struct {
	// Files to extract metrics from.
	Files []string `flag:"f,files" posarg:"all"`

	// directory to output the metrics only files.
	Output string `flag:"output,o"`

	// emit debug info while processing. todo: use verbose for this!
	Debug bool `flag:"d,debug"`
}

// Extract reads fonts and extracts metrics, saving to given output directory.
func Extract(c *Config) error {
	if c.Output != "" {
		err := os.MkdirAll(c.Output, 0777)
		if err != nil {
			return err
		}
	}
	var errs []error
	for _, fn := range c.Files {
		_, fname := filepath.Split(fn)
		outfile := filepath.Join(c.Output, fname)
		err := ExtractMetrics(fn, outfile, c.Debug)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func main() { //types:skip
	opts := cli.DefaultOptions("metricsonly", "metricsonly extracts font metrics from font files, discarding all the glyph outlines and other data.")
	cli.Run(opts, &Config{}, Extract)
}
