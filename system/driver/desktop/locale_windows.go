// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build windows

package desktop

import (
	"unsafe"

	"cogentcore.org/core/system"
	"golang.org/x/sys/windows"
)

var procGetLocaleInfoEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLocaleInfoEx")

// the LCTYPEs of the short date and time formats
const (
	localeShortDate = 0x1F
	localeShortTime = 0x79
)

// LocaleFormats returns the short date and time formats of the user
// locale, which include the changes of the user in the settings for
// region (as a 24-hour clock).
func (a *App) LocaleFormats() system.LocaleFormats {
	lf := system.DefaultLocaleFormats(a.SystemLocale())
	if d := localeInfo(localeShortDate); d != "" {
		lf.Date = system.PatternLayout(d)
	}
	if t := localeInfo(localeShortTime); t != "" {
		lf.Time = system.PatternLayout(t)
	}
	return lf
}

// localeInfo returns the given information of the user locale
// (LOCALE_NAME_USER_DEFAULT), or "" if it cannot be read.
func localeInfo(lctype uint32) string {
	if procGetLocaleInfoEx.Find() != nil {
		return ""
	}
	buf := make([]uint16, 128)
	n, _, _ := procGetLocaleInfoEx.Call(0, uintptr(lctype), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
