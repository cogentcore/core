// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"fmt"
	"testing"

	"github.com/oliverbestmann/webgpu/wgpu"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpandNBuffs(t *testing.T) {
	code := `@group(0) @binding(0)
var<storage, read> A: array<f32>;
	//gpu:nbuffs D 1
@group(0) @binding({{binding}})
var<storage, read_write> D{{bi}}: array<f32>;
	//gpu:end
fn DGet(ix: u32) -> f32 {
	switch ix / {{D.size}} {
	//gpu:nbuffs D 0
	{{case}}: {
		return D{{bi}}[ix - {{offset}}];
	}
	//gpu:end
	}
}`
	want := `@group(0) @binding(0)
var<storage, read> A: array<f32>;
@group(0) @binding(1)
var<storage, read_write> D0: array<f32>;
@group(0) @binding(2)
var<storage, read_write> D1: array<f32>;
fn DGet(ix: u32) -> f32 {
	switch ix / 4 {
	case u32(0): {
		return D0[ix - 0];
	}
	default: {
		return D1[ix - 4];
	}
	}
}`
	assert.Equal(t, want, ExpandNBuffs(code, map[string]NBuffs{"D": {N: 2, Size: 4}}))
	assert.Equal(t, "no template", ExpandNBuffs("no template", nil))
	assert.Panics(t, func() { ExpandNBuffs(code, nil) })
	assert.Panics(t, func() { ExpandNBuffs("//gpu:nbuffs D 0\nx", map[string]NBuffs{"D": {N: 1, Size: 4}}) })
}

func TestDeviceNBuffs(t *testing.T) {
	g2 := uint64(1) << 31
	dv := &Device{Limits: wgpu.Limits{MaxStorageBuffersPerShaderStage: 16, MaxStorageBufferBindingSize: g2, MaxBufferSize: 0xFFFFFF00, MinStorageBufferOffsetAlignment: 256}}
	assert.Equal(t, NBuffs{N: 6, Size: 1 << 29}, dv.NBuffs(4, 6, 16, 10, 0))       // as many as allowed
	assert.Equal(t, NBuffs{N: 8, Size: 1 << 29}, dv.NBuffs(4, 6, 16, 4, 0))        // u32 index: 8 of 2 GB
	assert.Equal(t, NBuffs{N: 6, Size: 1 << 29}, dv.NBuffs(4, 6, 16, 12, 0))       // min
	assert.Equal(t, NBuffs{N: 12, Size: 1 << 20}, dv.NBuffs(4, 6, 12, 4, 1<<22))   // max size, maxN
	dv.Limits.MaxStorageBufferBindingSize = 1 << 34                                // native: up to MaxBufferSize
	assert.Equal(t, NBuffs{N: 5, Size: 0xFFFFFF00 / 4}, dv.NBuffs(4, 6, 16, 4, 0)) // 5 of 4 GB index all 4G values
}

// nbuffsShader copies the values of the multi-buffer variable D, of 4
// values per buffer, to Out, through its DGet function, plus the value of
// Extra, the variable after it in its group, whose binding number is after
// the 4 that are reserved for the buffers of D.
const nbuffsShader = `
@group(0) @binding(0)
var<storage, read_write> Out: array<f32>;
//gpu:nbuffs D 1
@group(0) @binding({{binding}})
var<storage, read> D{{bi}}: array<f32>;
//gpu:end
@group(0) @binding(5)
var<storage, read> Extra: array<f32>;

fn DGet(ix: u32) -> f32 {
	switch ix / {{D.size}} {
	//gpu:nbuffs D 0
	{{case}}: {
		return D{{bi}}[ix - {{offset}}];
	}
	//gpu:end
	}
}

@compute
@workgroup_size(64,1,1)
fn main(@builtin(workgroup_id) wgid: vec3<u32>, @builtin(num_workgroups) nwg: vec3<u32>, @builtin(local_invocation_index) loci: u32) {
	let idx = loci + (wgid.x + wgid.y * nwg.x + wgid.z * nwg.x * nwg.y) * 64;
	if (idx >= 12) {
		return;
	}
	Out[idx] = DGet(idx) + Extra[0];
}
`

// TestNBuffsShader runs a shader with a multi-buffer variable of 3 buffers,
// expanded with [ExpandNBuffs], and checks that it reads each value from
// its buffer.
func TestNBuffsShader(t *testing.T) {
	gp := NewComputeGPU()
	require.NotNil(t, gp)
	defer gp.Release()
	sy := NewComputeSystem(gp, "nbuffs")
	defer sy.Release()
	pl := sy.AddComputePipeline("nbuffs")
	sh := pl.AddShader("nbuffs")
	require.NoError(t, sh.OpenCode(ExpandNBuffs(nbuffsShader, map[string]NBuffs{"D": {N: 3, Size: 4}})))
	pl.AddEntry(sh, ComputeShader, "main")
	sgp := sy.Vars().AddGroup(Storage, "Data")
	out := sgp.Add("Out", Float32, 1, ComputeShader)
	var vr *Var
	for bi := range 3 {
		vr = sgp.Add(fmt.Sprintf("D%d", bi), Float32, 1, ComputeShader)
		vr.ReadOnly = true
	}
	vr.BindingSkip = 4 - 3 // reserved for a 4th buffer
	extra := sgp.Add("Extra", Float32, 1, ComputeShader)
	extra.ReadOnly = true
	sgp.SetNValues(1)
	sy.Config()
	for bi := range 3 {
		v, err := sy.Vars().ValueByIndex(0, fmt.Sprintf("D%d", bi), 0)
		require.NoError(t, err)
		vals := make([]float32, 4)
		for i := range vals {
			vals[i] = float32(100*bi + i)
		}
		require.NoError(t, SetValueFrom(v, vals))
	}
	require.NoError(t, SetValueFrom(extra.Values.CurrentValue(), []float32{1000}))
	assert.Equal(t, 5, extra.Binding)
	ov := out.Values.CurrentValue()
	require.NoError(t, SetValueFrom(ov, make([]float32, 12)))

	ce, err := sy.BeginComputePass()
	require.NoError(t, err)
	require.NoError(t, pl.Dispatch1D(ce, 12, 64))
	ce.End()
	require.NoError(t, ov.GPUToRead(sy.CommandEncoder))
	require.NoError(t, sy.EndComputePass())
	require.NoError(t, ov.ReadSync())
	res := make([]float32, 12)
	require.NoError(t, ReadToBytes(ov, res))
	assert.Equal(t, []float32{1000, 1001, 1002, 1003, 1100, 1101, 1102, 1103, 1200, 1201, 1202, 1203}, res)
}
