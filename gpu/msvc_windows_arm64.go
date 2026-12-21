// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build cgo

package gpu

// The wgpu_native library for Windows ARM64 is built with MSVC, so it
// references the MSVC type_info vftable that MinGW lacks;
// msvc_windows_arm64.c defines it, so that Cogent Core apps link for
// windows/arm64, also when cross compiled (#1107).

import "C"
