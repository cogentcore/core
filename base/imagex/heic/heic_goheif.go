// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ((linux && !android) || freebsd || windows) && cgo

package heic

import (
	"bufio"
	"bytes"
	"image"
	"io"
	"os"

	"cogentcore.org/core/base/imagex"

	"github.com/jdeng/goheif"
)

// goheif registers itself with the image package.

// Decode decodes a HEIC image, as stored, with goheif.
func Decode(r io.Reader) (image.Image, error) { return goheif.Decode(r) }

// DecodeConfig returns the size of a HEIC image, as stored.
func DecodeConfig(r io.Reader) (image.Config, error) { return goheif.DecodeConfig(r) }

// Open opens the image of the given HEIC file, as stored, at its full size:
// goheif cannot scale it down (see the Mac version). Its colors are
// converted to sRGB.
func Open(filename string, maxSize int) (image.Image, error) {
	b, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	im, err := goheif.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return imagex.ToSRGB(im, b), nil
}

// Size returns the size of the image of the given HEIC file, as stored.
func Size(filename string) (image.Point, error) {
	f, err := os.Open(filename)
	if err != nil {
		return image.Point{}, err
	}
	defer f.Close()
	cfg, err := goheif.DecodeConfig(bufio.NewReader(f))
	return image.Pt(cfg.Width, cfg.Height), err
}

// Exif returns the raw EXIF metadata of the given HEIC data, or nil if it
// is not found.
func Exif(r io.ReaderAt) []byte {
	raw, err := goheif.ExtractExif(r)
	if err != nil {
		return nil
	}
	return raw
}
