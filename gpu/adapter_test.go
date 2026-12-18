// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"testing"

	"github.com/oliverbestmann/webgpu/wgpu"
	"github.com/stretchr/testify/assert"
)

// TestAdapterScore tests that a CPU adapter is never chosen over a GPU,
// even a discrete NVIDIA one on windows (#1480).
func TestAdapterScore(t *testing.T) {
	nvidia := &wgpu.AdapterInfo{Vendor: "0x10de", AdapterType: wgpu.AdapterTypeDiscreteGPU, BackendType: wgpu.BackendTypeVulkan}
	amd := &wgpu.AdapterInfo{Vendor: "0x1002", AdapterType: wgpu.AdapterTypeDiscreteGPU, BackendType: wgpu.BackendTypeVulkan}
	intel := &wgpu.AdapterInfo{Vendor: "0x8086", AdapterType: wgpu.AdapterTypeIntegratedGPU, BackendType: wgpu.BackendTypeD3D12}
	intelGL := &wgpu.AdapterInfo{Vendor: "0x8086", AdapterType: wgpu.AdapterTypeIntegratedGPU, BackendType: wgpu.BackendTypeOpenGL}
	cpu := &wgpu.AdapterInfo{Vendor: "0x1414", AdapterType: wgpu.AdapterTypeCPU, BackendType: wgpu.BackendTypeD3D12}
	bad := &wgpu.AdapterInfo{AdapterType: wgpu.AdapterTypeDiscreteGPU, BackendType: wgpu.BackendTypeNull}

	score := func(ai *wgpu.AdapterInfo, compute bool, goos string) int {
		return adapterScore(ai, compute, goos)
	}
	for _, goos := range []string{"windows", "linux", "darwin"} {
		for _, compute := range []bool{false, true} {
			assert.Greater(t, score(nvidia, compute, goos), score(cpu, compute, goos), goos)
			assert.Greater(t, score(intel, compute, goos), score(cpu, compute, goos), goos)
			assert.Greater(t, score(amd, compute, goos), score(intel, compute, goos), goos)
			assert.Greater(t, score(intel, compute, goos), score(intelGL, compute, goos), goos)
			assert.Greater(t, score(cpu, compute, goos), score(bad, compute, goos), goos)
		}
	}
	// graphics on windows and linux prefers an integrated GPU to NVIDIA (#1247)
	assert.Greater(t, score(intel, false, "windows"), score(nvidia, false, "windows"))
	assert.Greater(t, score(nvidia, true, "windows"), score(intel, true, "windows"))
	assert.Greater(t, score(nvidia, false, "darwin"), score(intel, false, "darwin"))
}
