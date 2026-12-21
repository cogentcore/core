// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

// SetShowInTaskbar sets whether the app has an icon in the taskbar, or the
// dock on macOS (see [system.App.SetShowInTaskbar]), for all of its windows,
// and those that are opened later.
func (a *App) SetShowInTaskbar(show bool) {
	if a.hideTaskbar.Load() == !show {
		return
	}
	a.hideTaskbar.Store(!show)
	a.RunOnMain(func() {
		setAppTaskbar(show)
		for _, w := range a.Windows {
			if w.Glw != nil {
				w.setTaskbar(show)
			}
		}
	})
}
