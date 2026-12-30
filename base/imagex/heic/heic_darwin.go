// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && !ios

package heic

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func init() {
	// the brands of HEIC and HEIF images, after the size of their ftyp box
	for _, brand := range []string{"heic", "heix", "hevc", "heim", "heis", "mif1", "msf1"} {
		image.RegisterFormat("heic", "????ftyp"+brand, Decode, DecodeConfig)
	}
}

// srgbProfile is the color profile of sRGB on the Mac.
const srgbProfile = "/System/Library/ColorSync/Profiles/sRGB Profile.icc"

// Decode decodes a HEIC image, as stored, with sips. Its colors are those
// of its color profile (see [cogentcore.org/core/base/imagex.ToSRGB]).
func Decode(r io.Reader) (image.Image, error) {
	var im image.Image
	err := withFile(r, func(filename string) error {
		var err error
		im, err = open(filename, 0)
		return err
	})
	return im, err
}

// DecodeConfig returns the size of a HEIC image, as stored, with sips.
func DecodeConfig(r io.Reader) (image.Config, error) {
	var sz image.Point
	err := withFile(r, func(filename string) error {
		var err error
		sz, err = Size(filename)
		return err
	})
	return image.Config{ColorModel: color.YCbCrModel, Width: sz.X, Height: sz.Y}, err
}

// withFile calls the given function with a temporary file of the data of
// the given reader, for sips.
func withFile(r io.Reader, fun func(filename string) error) error {
	dir, err := os.MkdirTemp("", "cogent-heic-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	filename := filepath.Join(dir, "image.heic")
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return fun(filename)
}

// Open opens the image of the given HEIC file, as stored, scaled down to
// fit in the given maximum size if it is larger, which is much faster than
// decoding it at its full size, which 0 does. On the Mac, it is decoded
// with sips, which uses the hardware decoder. Its colors are converted to
// sRGB.
func Open(filename string, maxSize int) (image.Image, error) {
	return open(filename, maxSize, "-m", srgbProfile)
}

// open is [Open] with the given arguments for sips, without converting the
// colors.
func open(filename string, maxSize int, options ...string) (image.Image, error) {
	tmp, err := os.CreateTemp("", "cogent-heic-*.jpg")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	args := append(options, "-s", "format", "jpeg", "-s", "formatOptions", "90")
	if maxSize > 0 {
		args = append(args, "-Z", strconv.Itoa(maxSize))
	}
	args = append(args, filename, "--out", tmp.Name())
	if out, err := exec.Command("sips", args...).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("sips: %w: %s", err, out)
	}
	b, err := os.ReadFile(tmp.Name())
	if err != nil {
		return nil, err
	}
	return jpeg.Decode(bytes.NewReader(b))
}

// Size returns the size of the image of the given HEIC file, as stored.
func Size(filename string) (image.Point, error) {
	out, err := exec.Command("sips", "-g", "pixelWidth", "-g", "pixelHeight", filename).Output()
	if err != nil {
		return image.Point{}, err
	}
	var sz image.Point
	for _, line := range strings.Split(string(out), "\n") {
		name, val, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		v, _ := strconv.Atoi(strings.TrimSpace(val))
		switch name {
		case "pixelWidth":
			sz.X = v
		case "pixelHeight":
			sz.Y = v
		}
	}
	if sz.X == 0 || sz.Y == 0 {
		return sz, fmt.Errorf("heic: no size of %s from sips", filename)
	}
	return sz, nil
}

// Exif returns nil on the Mac, where goheif is not built: the EXIF metadata
// of HEIC files is found by searching for it in them.
func Exif(r io.ReaderAt) []byte { return nil }
