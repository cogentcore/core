// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !windows

package desktop

// setAppUserModelID does nothing: the AppUserModelID is only on Windows.
func setAppUserModelID() {}
