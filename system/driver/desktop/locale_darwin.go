// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#include <stdlib.h>
char* localeDateFormat();
char* localeTimeFormat();
*/
import "C"

import (
	"unsafe"

	"cogentcore.org/core/system"
)

// LocaleFormats returns the formats of the short date and time styles of
// the current locale, which include the changes of the user in the
// settings for language and region (as a 24-hour clock).
func (a *App) LocaleFormats() system.LocaleFormats {
	lf := system.DefaultLocaleFormats(a.SystemLocale())
	if d := localeString(C.localeDateFormat()); d != "" {
		lf.Date = system.PatternLayout(d)
	}
	if t := localeString(C.localeTimeFormat()); t != "" {
		lf.Time = system.PatternLayout(t)
	}
	return lf
}

// localeString returns the Go string of the given C string, freeing it.
func localeString(cs *C.char) string {
	if cs == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cs))
	return C.GoString(cs)
}
