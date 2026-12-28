// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package imagex

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"cogentcore.org/core/base/num"
)

// TestingT is an interface wrapper around *testing.T
type TestingT interface {
	Errorf(format string, args ...any)
}

// UpdateTestImages indicates whether to update currently saved test
// images in [AssertImage] instead of comparing against them.
// It is automatically set if the build tag "update" is specified,
// or if the environment variable "CORE_UPDATE_TESTDATA" is set to "true".
// It should typically only be set through those methods. It should only be
// set when behavior has been updated that causes test images to change,
// and it should only be set once and then turned back off.
var UpdateTestImages = updateTestImages

// UpdateTestImagesFor turns on [UpdateTestImages] for the given test, for
// images that are only for looking at, which are not compared, and restores
// its previous value at the end of the test, so that the update mode of the
// build tag or environment variable still applies to the other tests.
func UpdateTestImagesFor(t interface{ Cleanup(func()) }) {
	prev := UpdateTestImages
	UpdateTestImages = true
	t.Cleanup(func() { UpdateTestImages = prev })
}

// Uint8Equal returns true if two numbers are within tol
func Uint8Equal(cc, ic uint8, tol int) bool {
	d := int(cc) - int(ic)
	if d < -tol {
		return false
	}
	if d > tol {
		return false
	}
	return true
}

// ColorsEqual returns true if two colors equal within tol
func ColorsEqual(cc, ic color.RGBA, tol int) bool {
	if !Uint8Equal(cc.R, ic.R, tol) {
		return false
	}
	if !Uint8Equal(cc.G, ic.G, tol) {
		return false
	}
	if !Uint8Equal(cc.B, ic.B, tol) {
		return false
	}
	if !Uint8Equal(cc.A, ic.A, tol) {
		return false
	}
	return true
}

// DiffImage returns the difference between two images,
// with pixels having the abs of the difference between pixels.
// Images must have the same bounds.
func DiffImage(a, b image.Image) image.Image {
	ab := a.Bounds()
	di := image.NewRGBA(ab)
	for y := ab.Min.Y; y < ab.Max.Y; y++ {
		for x := ab.Min.X; x < ab.Max.X; x++ {
			cc := color.RGBAModel.Convert(a.At(x, y)).(color.RGBA)
			ic := color.RGBAModel.Convert(b.At(x, y)).(color.RGBA)
			r := uint8(num.Abs(int(cc.R) - int(ic.R)))
			g := uint8(num.Abs(int(cc.G) - int(ic.G)))
			b := uint8(num.Abs(int(cc.B) - int(ic.B)))
			c := color.RGBA{r, g, b, 255}
			di.Set(x, y, c)
		}
	}
	return di
}

// ImagesEqual compares two images, returns false if not equal,
// based on bounds or content. If a content difference, then
// the colors and pixel where they first differ are returned.
// The first image is considered the reference, correct one.
// Tol is the color tolerance.
func ImagesEqual(a, b image.Image, tol int) (bounds, content bool, ac, bc color.RGBA, x, y int) {
	abounds := a.Bounds()
	bbounds := b.Bounds()
	if bbounds != abounds {
		return
	}
	bounds = true
	for y = abounds.Min.Y; y < abounds.Max.Y; y++ {
		for x = abounds.Min.X; x < abounds.Max.X; x++ {
			ac = color.RGBAModel.Convert(a.At(x, y)).(color.RGBA)
			bc = color.RGBAModel.Convert(b.At(x, y)).(color.RGBA)
			if !ColorsEqual(ac, bc, tol) {
				return
			}
		}
	}
	content = true
	return
}

// DifferentPixels returns the number of pixels of the two images, which must
// be of the same size, that differ from all the pixels of the other image up
// to the given distance away by more than tol in any color component. Thus,
// unlike [ImagesEqual], it ignores differences in the antialiasing of edges
// and small shifts, as those between images drawn by different renderers.
func DifferentPixels(a, b image.Image, dist, tol int) int {
	ra, rb := CloneAsRGBA(a), CloneAsRGBA(b)
	sz := ra.Bounds().Size()

	// different returns whether the pixel of p at the given position differs
	// from all of those of q near it.
	different := func(p, q *image.RGBA, x, y int) bool {
		pc := p.RGBAAt(p.Rect.Min.X+x, p.Rect.Min.Y+y)
		if ColorsEqual(pc, q.RGBAAt(q.Rect.Min.X+x, q.Rect.Min.Y+y), tol) {
			return false // (most of them)
		}
		for qy := max(0, y-dist); qy <= min(sz.Y-1, y+dist); qy++ {
			for qx := max(0, x-dist); qx <= min(sz.X-1, x+dist); qx++ {
				if ColorsEqual(pc, q.RGBAAt(q.Rect.Min.X+qx, q.Rect.Min.Y+qy), tol) {
					return false
				}
			}
		}
		return true
	}
	n := 0
	for y := range sz.Y {
		for x := range sz.X {
			if different(ra, rb, x, y) || different(rb, ra, x, y) {
				n++
			}
		}
	}
	return n
}

// DifferentBlocks returns the number of square blocks of the given size, in
// pixels, each half over the next one, whose average colors in the two
// images, which must be of the same size, differ by more than tol in any
// color component. Unlike [DifferentPixels], it finds small differences in
// the colors of larger areas, as those of shadows, but not of thin lines.
func DifferentBlocks(a, b image.Image, size, tol int) int {
	ra, rb := CloneAsRGBA(a), CloneAsRGBA(b)
	sz := ra.Bounds().Size()

	// different returns whether the averages of the block at the given
	// position differ.
	different := func(x, y int) bool {
		var sums [4]int
		for by := y; by < y+size; by++ {
			ao := ra.PixOffset(ra.Rect.Min.X+x, ra.Rect.Min.Y+by)
			bo := rb.PixOffset(rb.Rect.Min.X+x, rb.Rect.Min.Y+by)
			for i := range 4 * size {
				sums[i%4] += int(ra.Pix[ao+i]) - int(rb.Pix[bo+i])
			}
		}
		for _, s := range sums {
			if num.Abs(s) > tol*size*size {
				return true
			}
		}
		return false
	}
	step := max(1, size/2)
	n := 0
	for y := 0; y+size <= sz.Y; y += step {
		for x := 0; x+size <= sz.X; x += step {
			if different(x, y) {
				n++
			}
		}
	}
	return n
}

// Assert asserts that the given image is equivalent
// to the image stored at the given filename in the testdata directory,
// with ".png" added to the filename if there is no extension
// (eg: "button" becomes "testdata/button.png"). Forward slashes are
// automatically replaced with backslashes on Windows.
// If it is not, it fails the test with an error, but continues its
// execution. If there is no image at the given filename in the testdata
// directory, it creates the image.
// optional tolerance argument specifies the maximum color difference,
// which defaults to 10.
func Assert(t TestingT, img image.Image, filename string, tols ...int) {
	filename = filepath.Join("testdata", filename)
	if filepath.Ext(filename) == "" {
		filename += ".png"
	}
	err := os.MkdirAll(filepath.Dir(filename), 0750)
	if err != nil {
		t.Errorf("error making testdata directory: %v", err)
	}

	tol := 10
	if len(tols) == 1 {
		tol = tols[0]
	}

	ext := filepath.Ext(filename)
	failFilename := strings.TrimSuffix(filename, ext) + ".fail" + ext
	diffFilename := strings.TrimSuffix(filename, ext) + ".diff" + ext

	if UpdateTestImages {
		// an existing image with exactly the same pixels is kept, so that
		// its file only changes when the image does, not when the png
		// encoding does (as with a different version of Go).
		if fimg, _, err := Open(filename); err == nil {
			if bounds, content, _, _, _, _ := ImagesEqual(fimg, img, 0); bounds && content {
				os.RemoveAll(failFilename)
				os.RemoveAll(diffFilename)
				return
			}
		}
		err := Save(img, filename)
		if err != nil {
			t.Errorf("AssertImage: error saving updated image: %v", err)
		}
		err = os.RemoveAll(failFilename)
		if err != nil {
			t.Errorf("AssertImage: error removing old fail image: %v", err)
		}
		os.RemoveAll(diffFilename)
		return
	}

	fimg, _, err := Open(filename)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("AssertImage: error opening saved image: %v", err)
			return
		}
		// we don't have the file yet, so we make it
		err := Save(img, filename)
		if err != nil {
			t.Errorf("AssertImage: error saving new image: %v", err)
		}
		return
	}

	// TODO(#1456): reduce tolerance to 1 after we fix rendering inconsistencies
	bounds, content, ac, bc, x, y := ImagesEqual(fimg, img, tol)

	if !bounds || !content {
		if !bounds {
			t.Errorf("AssertImage: expected bounds %v for image for %s, but got bounds %v; see %s", fimg.Bounds(), filename, img.Bounds(), failFilename)
		} else {
			t.Errorf("AssertImage: image for %s is not the same as expected; see %s; expected color %v at (%d, %d), but got %v", filename, failFilename, ac, x, y, bc)

		}
		err := Save(img, failFilename)
		if err != nil {
			t.Errorf("AssertImage: error saving fail image: %v", err)
		}
		err = Save(DiffImage(img, fimg), diffFilename)
		if err != nil {
			t.Errorf("AssertImage: error saving diff image: %v", err)
		}
	} else {
		err := os.RemoveAll(failFilename)
		if err != nil {
			t.Errorf("AssertImage: error removing old fail image: %v", err)
		}
		os.RemoveAll(diffFilename)
	}
}
