// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js && !novideo

package video

/*
#cgo pkg-config: libswscale libavutil
#include <libavutil/frame.h>
#include <libavutil/pixdesc.h>
#include <libswscale/swscale.h>

// newScaler returns a scaler of frames like the given one to RGBA images
// of the given size, or NULL. The conversion is that of the given color
// space (as of a frame), and of the full range of values if full, or if the
// pixel format is of it (yuvj420p).
static struct SwsContext* newScaler(const AVFrame* f, int w, int h, int space, int full) {
	struct SwsContext* c = sws_getContext(f->width, f->height, f->format, w, h, AV_PIX_FMT_RGBA, SWS_BILINEAR, NULL, NULL, NULL);
	const AVPixFmtDescriptor* desc = av_pix_fmt_desc_get(f->format);
	if (!c || !desc || (desc->flags & AV_PIX_FMT_FLAG_RGB)) {
		return c;
	}
	int *inv, *table;
	int srcRange, dstRange, brightness, contrast, saturation;
	if (sws_getColorspaceDetails(c, &inv, &srcRange, &table, &dstRange, &brightness, &contrast, &saturation) < 0) {
		return c; // (not of a format with a color space, such as gray)
	}
	sws_setColorspaceDetails(c, sws_getCoefficients(space), srcRange || full, table, dstRange, brightness, contrast, saturation);
	return c;
}
*/
import "C"

import (
	"errors"

	"github.com/asticode/go-astiav"
)

// scaler converts video frames to RGBA images of a size, with the color
// space and range of the frames, which [astiav.SoftwareScaleContext] cannot
// set: it converts all of them as standard definition video (BT.601).
type scaler struct {
	context *C.struct_SwsContext

	// source is the kind of frames that it converts.
	source scalerSource
}

// scalerSource has the properties of the frames that a [scaler] converts.
type scalerSource struct {
	width, height int
	format        astiav.PixelFormat
	space         astiav.ColorSpace
	colorRange    astiav.ColorRange
}

// newScalerSource returns the properties of the given frame.
func newScalerSource(f *astiav.Frame) scalerSource {
	return scalerSource{f.Width(), f.Height(), f.PixelFormat(), frameColorSpace(f), f.ColorRange()}
}

// frameColorSpace returns the color space of the given frame. If it does
// not say, it is that of high definition video (BT.709) for a frame larger
// than those of standard definition, as other players take it to be, and
// that of standard definition (BT.601) otherwise.
func frameColorSpace(f *astiav.Frame) astiav.ColorSpace {
	if s := f.ColorSpace(); s != astiav.ColorSpaceUnspecified {
		return s
	}
	if f.Width() >= 1280 || f.Height() > 576 {
		return astiav.ColorSpaceBt709
	}
	return astiav.ColorSpaceSmpte170M
}

// newScaler returns a scaler of frames like the given one to the given size.
func newScaler(f *astiav.Frame, w, h int) (*scaler, error) {
	src := newScalerSource(f)
	full := C.int(0)
	if src.colorRange == astiav.ColorRangeJpeg {
		full = 1
	}
	// the values of the color spaces that swscale has coefficients for are
	// those of frames, and it takes others to be the default
	c := C.newScaler((*C.AVFrame)(f.UnsafePointer()), C.int(w), C.int(h), C.int(src.space), full)
	if c == nil {
		return nil, errors.New("no conversion of the frames")
	}
	return &scaler{context: c, source: src}, nil
}

// scale converts the given frame into the other one.
func (sc *scaler) scale(src, dst *astiav.Frame) error {
	if r := C.sws_scale_frame(sc.context, (*C.AVFrame)(dst.UnsafePointer()), (*C.AVFrame)(src.UnsafePointer())); r < 0 {
		return astiav.Error(r)
	}
	return nil
}

// free frees the scaler.
func (sc *scaler) free() {
	C.sws_freeContext(sc.context)
	sc.context = nil
}
