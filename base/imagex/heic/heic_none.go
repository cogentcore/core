// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !((darwin && !ios) || (((linux && !android) || freebsd || windows) && cgo))

package heic

import (
	"errors"
	"image"
	"io"
)

// errUnsupported is the error of decoding HEIC images where they are not
// decoded here.
var errUnsupported = errors.New("heic: HEIC images are not decoded on this platform")

// Decode returns an error: HEIC images are not decoded on this platform.
func Decode(r io.Reader) (image.Image, error) { return nil, errUnsupported }

// DecodeConfig returns an error: HEIC images are not decoded on this platform.
func DecodeConfig(r io.Reader) (image.Config, error) { return image.Config{}, errUnsupported }

// Open returns an error: HEIC images are not decoded on this platform.
func Open(filename string, maxSize int) (image.Image, error) { return nil, errUnsupported }

// Size returns an error: HEIC images are not decoded on this platform.
func Size(filename string) (image.Point, error) { return image.Point{}, errUnsupported }

// Exif returns nil: the EXIF metadata can be searched for in the file.
func Exif(r io.ReaderAt) []byte { return nil }
