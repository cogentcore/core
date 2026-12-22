// Copyright (c) 2022, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gpu

import (
	"fmt"

	"cogentcore.org/core/base/errors"
	"github.com/oliverbestmann/webgpu/wgpu"
)

// Device holds Device and associated Queue info.
// A Device is a usable instance of the GPU Adapter hardware.
// Each device has one Queue.
type Device struct {
	// logical device
	Device *wgpu.Device

	// queue for device
	Queue *wgpu.Queue

	// Limits are the limits of the device, as granted when it was made,
	// which the buffers and pipelines are checked against, as by
	// [Value.CreateBuffer] and [ComputePipeline.Config].
	Limits wgpu.Limits
}

// NewDevice returns a new device for given GPU.
// It gets the Queue for this device.
func NewDevice(gpu *GPU) (*Device, error) {
	wdev, err := gpu.GPU.RequestDevice(nil)
	if errors.Log(err) != nil {
		return nil, err
	}
	dev := &Device{Device: wdev}
	dev.Queue = wdev.GetQueue()
	dev.Limits = wdev.GetLimits()
	return dev, nil
}

// NewComputeDevice returns a new device for given GPU,
// for compute functionality, which requests maximum buffer sizes.
// It gets the Queue for this device.
func NewComputeDevice(gpu *GPU) (*Device, error) {
	// we only request max buffer sizes so compute can go as big as it needs to
	// the limits of the adapter, which it always supports, whereas the
	// default limits (wgpu.DefaultLimits, which are those of the WebGPU
	// spec) are not supported by downlevel adapters, such as in virtual
	// machines (https://github.com/cogentcore/core/issues/1362)
	limits := gpu.Limits
	// note: on web / chromium / dawn, limited to 10: https://issues.chromium.org/issues/366151398?pli=1
	limits.MaxStorageBuffersPerShaderStage = gpu.Limits.MaxStorageBuffersPerShaderStage
	// fmt.Println("MaxStorageBuffersPerShaderStage:", gpu.Limits.MaxStorageBuffersPerShaderStage)
	// note: these limits are being processed and allow the MaxBufferSize to be the
	// controlling factor -- if we don't set these, then the slrand example doesn't
	// work above a smaller limit.
	// TODO: converting these limits to int may cause issues on 32-bit systems
	limits.MaxUniformBufferBindingSize = uint64(MemSizeAlignDown(int(gpu.Limits.MaxUniformBufferBindingSize), int(gpu.Limits.MinUniformBufferOffsetAlignment)))

	limits.MaxStorageBufferBindingSize = uint64(MemSizeAlignDown(int(gpu.Limits.MaxStorageBufferBindingSize), int(gpu.Limits.MinStorageBufferOffsetAlignment)))
	// note: this limit is not working properly:
	g4 := uint64(0xFFFFFF00)
	limits.MaxBufferSize = uint64(MemSizeAlignDown(int(min(gpu.Limits.MaxBufferSize, g4)), int(gpu.Limits.MinStorageBufferOffsetAlignment)))
	if limits.MaxBufferSize == 0 {
		limits.MaxBufferSize = g4
	}
	// limits.MaxBindGroups = gpu.Limits.MaxBindGroups // note: no point in changing -- web constraint

	// Immediates are not used, and on web, the limits of the adapter have
	// a MaxImmediateSize of 128 that webgpu sets instead of the one that
	// the browser reports, which adapters that support less, such as that
	// of headless Chrome (64), refuse.
	limits.MaxImmediateSize = wgpu.LimitU32Undefined

	if Debug {
		fmt.Printf("Requesting sizes: MaxStorageBufferBindingSize: %X  MaxBufferSize: %X\n", limits.MaxStorageBufferBindingSize, limits.MaxBufferSize)
	}
	desc := wgpu.DeviceDescriptor{
		RequiredLimits: &limits,
	}
	wdev, err := gpu.GPU.RequestDevice(&desc)
	if errors.Log(err) != nil {
		return nil, err
	}
	dev := &Device{Device: wdev}
	dev.Queue = wdev.GetQueue()
	dev.Limits = wdev.GetLimits()
	return dev, nil
}

func (dv *Device) Release() {
	if dv.Device == nil {
		return
	}
	dv.Queue.OnSubmittedWorkDone(func(wgpu.QueueWorkDoneStatus) {
		dv.Device.Release()
		dv.Device = nil
		dv.Queue = nil
	})
}

// WaitDoneFunc waits until the device is idle and then calls
// given function, if the device is ready. If it is in some other
// bad state, that generates a panic.
func (dv *Device) WaitDoneFunc(fun func()) {
	dv.Queue.OnSubmittedWorkDone(func(stat wgpu.QueueWorkDoneStatus) {
		if stat == wgpu.QueueWorkDoneStatusSuccess {
			fun()
			return
		}
		panic("Device.WaitDoneFunc: bad queue status: " + stat.String())
	})
}

// WaitDone does a blocking wait until the device is done with current work.
func (dv *Device) WaitDone() {
	if dv.Device == nil {
		return
	}
	dv.Device.Poll(true, nil)
}
