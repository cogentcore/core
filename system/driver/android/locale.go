// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build android

package android

import "C"

import (
	"sync/atomic"

	"cogentcore.org/core/system"
)

// localeDate and localeTime are the patterns of the date and time formats
// of the user, which Java sends (see [App.LocaleFormats]).
var localeDate, localeTime atomic.Value

//export setLocaleFormats
func setLocaleFormats(date, tm *C.char) {
	localeDate.Store(C.GoString(date))
	localeTime.Store(C.GoString(tm))
}

// LocaleFormats returns the date and time formats of the user, which
// include the 24-hour clock setting.
func (a *App) LocaleFormats() system.LocaleFormats {
	lf := system.DefaultLocaleFormats(a.SystemLocale())
	if d, _ := localeDate.Load().(string); d != "" {
		lf.Date = system.PatternLayout(d)
	}
	if t, _ := localeTime.Load().(string); t != "" {
		lf.Time = system.PatternLayout(t)
	}
	return lf
}
