// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build cgo

package gpu

// The wgpu_native library for 32-bit Windows is built with MSVC, so it
// references helpers of the MSVC runtime that MinGW lacks; msvc_windows_386.c
// defines them, so that Cogent Core apps link for windows/386 (#1276).

import "C"
