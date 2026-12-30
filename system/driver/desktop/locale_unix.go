// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

/*
#define _GNU_SOURCE
#include <locale.h>
#include <langinfo.h>
#include <stdlib.h>
#include <string.h>

// localeInfo returns the given information (as D_FMT) of the LC_TIME
// locale of the environment, as a C string to free, or NULL.
static char* localeInfo(nl_item item) {
	locale_t loc = newlocale(LC_TIME_MASK, "", (locale_t)0);
	if (loc == (locale_t)0) {
		return NULL;
	}
	char* res = strdup(nl_langinfo_l(item, loc));
	freelocale(loc);
	return res;
}
*/
import "C"

import (
	"os/exec"
	"strings"
	"unsafe"

	"cogentcore.org/core/system"
	"github.com/godbus/dbus/v5"
)

// LocaleFormats returns the date and time formats of the LC_TIME locale
// of the environment, with the 24-hour clock setting of GNOME (and other
// desktops that use its settings), if any.
func (a *App) LocaleFormats() system.LocaleFormats {
	lf := system.DefaultLocaleFormats(a.SystemLocale())
	if d := localeInfo(C.D_FMT); d != "" {
		lf.Date = system.StrftimeLayout(d)
	}
	if t := localeInfo(C.T_FMT); t != "" {
		lf.Time = system.StrftimeLayout(t)
	}
	switch clockFormat() {
	case "24h":
		lf.Time = "15:04"
	case "12h":
		if lf.Clock24() {
			lf.Time = "3:04 PM"
		}
	}
	return lf
}

// localeInfo returns the given information of the LC_TIME locale.
func localeInfo(item C.nl_item) string {
	cs := C.localeInfo(item)
	if cs == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(cs))
	return C.GoString(cs)
}

// clockFormat returns the clock-format setting of GNOME ("24h" or "12h"),
// through the settings of the desktop portal, or else gsettings, or "".
func clockFormat() string {
	const ns, key = "org.gnome.desktop.interface", "clock-format"
	if conn, err := dbus.ConnectSessionBus(); err == nil {
		defer conn.Close()
		obj := conn.Object(portalDest, portalPath)
		var v dbus.Variant
		err := obj.Call(portalSettings+".ReadOne", 0, ns, key).Store(&v)
		if err != nil { // (see readColorScheme)
			err = obj.Call(portalSettings+".Read", 0, ns, key).Store(&v)
		}
		if err == nil {
			for {
				if inner, ok := v.Value().(dbus.Variant); ok {
					v = inner
					continue
				}
				break
			}
			if s, ok := v.Value().(string); ok {
				return s
			}
		}
	}
	out, err := exec.Command("gsettings", "get", ns, key).Output()
	if err != nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(string(out)), "'")
}
