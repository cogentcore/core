// Copyright 2026 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux && !freebsd && !netbsd && !openbsd

package desktop

// setPlatformHint does nothing here, where glfw has only one platform.
func setPlatformHint() {}
