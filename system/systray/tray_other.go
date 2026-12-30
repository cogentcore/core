// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !((darwin && !ios) || windows || (linux && !android) || freebsd || netbsd || openbsd)

package systray

// Run does nothing on platforms without a system tray.
func (t *Tray) Run() {}

// Update does nothing on platforms without a system tray.
func (t *Tray) Update() {}
