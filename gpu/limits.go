// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"fmt"

	"cogentcore.org/core/base/datasize"
)

// checkBufferSize panics with a message that says what to do if a buffer
// of the given size in bytes, for this value, is more than its device
// allows: [wgpu.Limits.MaxBufferSize] for any buffer, and the binding size
// limits for a Storage or Uniform variable, which apply when it is bound
// to a shader. readBuffer is for the read buffer of a Storage value,
// which is only subject to the MaxBufferSize. A limit of 0 is unknown,
// and not checked.
func (vl *Value) checkBufferSize(sz int, readBuffer bool) {
	lm := &vl.device.Limits
	check := func(limit uint64, what string) {
		if limit == 0 || uint64(sz) <= limit {
			return
		}
		panic(fmt.Sprintf("gpu: the %s buffer of variable %q needs %s, but this GPU device allows at most %s (%s): use less data, or split it across more variables (as gosl does with //gosl:nbuffs)", vl.role, vl.vvar.Name, datasize.Size(sz), datasize.Size(limit), what))
	}
	check(lm.MaxBufferSize, "maxBufferSize")
	if readBuffer {
		return
	}
	switch vl.role {
	case Storage:
		check(lm.MaxStorageBufferBindingSize, "maxStorageBufferBindingSize")
	case Uniform:
		check(lm.MaxUniformBufferBindingSize, "maxUniformBufferBindingSize")
	}
}

// checkStorageBuffers panics with a message if this pipeline uses more
// storage buffers than its device allows per shader stage
// ([wgpu.Limits.MaxStorageBuffersPerShaderStage]): all of the Storage
// variables of its system, or only [ComputePipeline.VarsUsed] if set.
func (pl *ComputePipeline) checkStorageBuffers() {
	limit := pl.System.Device().Limits.MaxStorageBuffersPerShaderStage
	if limit == 0 {
		return
	}
	n := 0
	if len(pl.VarsUsed) > 0 {
		for _, vr := range pl.VarsUsed {
			if vr.Role == Storage {
				n++
			}
		}
	} else {
		vs := pl.System.Vars()
		for _, vg := range vs.Groups {
			for _, vr := range vg.Vars {
				if vr.Role == Storage {
					n++
				}
			}
		}
	}
	if uint32(n) > limit {
		panic(fmt.Sprintf("gpu: compute pipeline %q uses %d storage buffers, but this GPU device allows at most %d per shader (maxStorageBuffersPerShaderStage): use fewer variables in the shader, or fewer buffers for a variable split across buffers (as by gosl with //gosl:nbuffs)", pl.Name, n, limit))
	}
}
