// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build cgo

// Stub for MSVC's const type_info::vftable, referenced by the MSVC-built
// wgpu_native library for Rust panics, which MinGW lacks. It is weak, so
// that the same stub that core setup links on Windows ARM64 (in CGO_LDFLAGS)
// takes precedence instead of being a duplicate symbol.
__attribute__((weak)) const void* type_info_vftable[2] __asm__("??_7type_info@@6B@") = {0, 0};
