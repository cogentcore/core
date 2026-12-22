// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fonts provides the fonts that are embedded in apps (Noto Sans and
// Roboto Mono by default), the fonts added at run time, and their information.
package fonts

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"cogentcore.org/core/base/errors"
	"github.com/cogentcore/typesetting/font/opentype"
	"github.com/cogentcore/typesetting/fontscan"
)

// Embedded are embedded filesystems to get fonts from. By default,
// this includes a set of Noto Sans and Roboto Mono fonts. System fonts are
// automatically supported separate from this. Use [AddEmbedded] to add
// to this. This must be called before the text shaper is created to have an effect.
//
// On web, Embedded is only used for font metrics, as the actual font
// rendering happens through web fonts. See https://cogentcore.org/core/font for
// more information.
var Embedded = []fs.FS{Default}

// AddEmbedded adds to [Embedded] for font loading.
func AddEmbedded(fsys ...fs.FS) {
	Embedded = append(Embedded, fsys...)
}

// UseEmbeddedInMap adds the fonts from the current [Embedded] list to the given map.
func UseEmbeddedInMap(fontMap *fontscan.FontMap) error {
	return UseInMap(fontMap, Embedded)
}

// IsFontFile returns whether the given file name has the extension of
// a font file that can be added: .ttf, .otf, .ttc or .otc (any case).
func IsFontFile(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".ttf", ".otf", ".ttc", ".otc":
		return true
	}
	return false
}

// UseInMap adds the fonts from given file systems to the given map.
// Only font files are added (see [IsFontFile]), so the file systems can
// have other files, such as the license files of the fonts. A font that
// cannot be added does not keep the others from being added: the errors
// are all returned.
func UseInMap(fontMap *fontscan.FontMap, fss []fs.FS) error {
	var errs []error
	for _, fsys := range fss {
		err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !IsFontFile(path) {
				return nil
			}
			errs = append(errs, useFont(fontMap, fsys, path))
			return nil
		})
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// useFont adds the font of the given file to the given map.
func useFont(fontMap *fontscan.FontMap, fsys fs.FS, path string) error {
	f, err := fsys.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	resource, ok := f.(opentype.Resource)
	if !ok {
		return fmt.Errorf("file %q cannot be used as an opentype.Resource", path)
	}
	if err := fontMap.AddFont(resource, path, ""); err != nil {
		return fmt.Errorf("font %q: %w", path, err)
	}
	return nil
}
