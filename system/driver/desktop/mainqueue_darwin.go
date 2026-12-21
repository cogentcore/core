// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package desktop

// serveMainQueue runs the functions waiting to run on the main thread
// (see [base.App.RunOnMain]), without waiting for more. It is called on the
// main thread, from outside of [App.MainLoop], as during a live resize.
func (a *App) serveMainQueue() {
	for {
		select {
		case f := <-a.MainQueue:
			f.F()
			if f.Done != nil {
				f.Done <- struct{}{}
			}
		default:
			return
		}
	}
}
