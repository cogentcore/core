// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"cogentcore.org/core/gpu/nbuffs"
)

// NBuffs is the number of buffers of a multi-buffer variable, and the
// number of values in each: see [ExpandNBuffs] and [nbuffs.Expand].
type NBuffs = nbuffs.NBuffs

// ExpandNBuffs returns the given WGSL code with its regions of template
// code for the buffers of multi-buffer variables repeated for each of
// their buffers, for the given numbers of buffers and values per buffer
// by variable name: see [nbuffs.Expand], which documents the template code.
// A multi-buffer variable has its data split across a number of storage
// buffers, of a number of values each, which are decided when the shaders
// are made, as by gosl with //gosl:nbuffs (see [Device.NBuffs]).
func ExpandNBuffs(code string, nb map[string]NBuffs) string {
	return nbuffs.Expand(code, nb)
}

// NBuffs returns the number of buffers for a multi-buffer variable (see
// [ExpandNBuffs]) of values of the given size in bytes, and the number of
// values in each. Each buffer has as many values as this device allows in
// one ([wgpu.Limits.MaxStorageBufferBindingSize] and MaxBufferSize), up to
// the given maxSize in bytes, if > 0. The buffers are as many as this device
// allows per shader ([wgpu.Limits.MaxStorageBuffersPerShaderStage]), along
// with the given number of other storage buffers that the shaders that use
// it have (the most of any), between the given minN and maxN, and no more
// than are needed for 4G values (as indexed by a u32 index): minN is the number
// for the WebGPU minimum limits (and browsers), and maxN the number of
// buffers that the shaders allow (as of binding numbers reserved for them).
func (dv *Device) NBuffs(valueSize, minN, maxN, others int, maxSize int) NBuffs {
	lm := &dv.Limits
	bytes := uint64(lm.MaxStorageBufferBindingSize)
	if lm.MaxBufferSize > 0 && lm.MaxBufferSize < bytes {
		bytes = lm.MaxBufferSize
	}
	if maxSize > 0 && (bytes == 0 || uint64(maxSize) < bytes) {
		bytes = uint64(maxSize)
	}
	if bytes == 0 {
		bytes = 1 << 27 // the WebGPU default limit of 128 MB
	}
	if align := uint64(lm.MinStorageBufferOffsetAlignment); align > 1 {
		bytes -= bytes % align
	}
	size := int(bytes / uint64(valueSize))
	n := int(lm.MaxStorageBuffersPerShaderStage) - others
	n = max(min(n, maxN), minN)
	// no more than can be indexed by a u32 index: all of the values
	n = min(n, int(((uint64(1)<<32)+uint64(size)-1)/uint64(size)))
	return NBuffs{N: n, Size: size}
}
