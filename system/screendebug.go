// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package system

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// ScreenDebug turns on logging of what happens when the screens change, as
// when a monitor is plugged in or unplugged: the screens, the windows, and
// what is restored for them. It is on when the COGENT_SCREEN_DEBUG
// environment variable is set. If that is the absolute path of a file, the log
// is written to it, as for an app that captures its standard error output.
var ScreenDebug = os.Getenv("COGENT_SCREEN_DEBUG") != ""

// screenLogger returns the logger of [ScreenLogf].
var screenLogger = sync.OnceValue(func() *log.Logger {
	var w io.Writer = os.Stderr
	if fn := os.Getenv("COGENT_SCREEN_DEBUG"); filepath.IsAbs(fn) {
		f, err := os.Create(fn)
		if err != nil {
			log.Println("COGENT_SCREEN_DEBUG:", err)
		} else {
			w = f // open until the app exits
		}
	}
	return log.New(w, "ScreenDebug: ", log.Ltime|log.Lmicroseconds|log.Lmsgprefix)
})

// ScreenLogf logs the given message if [ScreenDebug] is on.
func ScreenLogf(format string, args ...any) {
	if ScreenDebug {
		screenLogger().Printf(format, args...)
	}
}
