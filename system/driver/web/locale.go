// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build js

package web

import (
	"strings"
	"syscall/js"

	"cogentcore.org/core/system"
)

// LocaleFormats returns the formats of numeric dates and of times of the
// browser, which follows the language and region of the user, as
// Intl.DateTimeFormat formats them.
func (a *App) LocaleFormats() system.LocaleFormats {
	lf := system.DefaultLocaleFormats(a.SystemLocale())
	intl := js.Global().Get("Intl")
	if intl.IsUndefined() {
		return lf
	}
	// a date whose parts can be told apart: 2006-01-02 15:04
	date := js.Global().Get("Date").New(2006, 0, 2, 15, 4)
	format := func(opts map[string]string) string {
		o := js.Global().Get("Object").New()
		for k, v := range opts {
			o.Set(k, v)
		}
		parts := intl.Get("DateTimeFormat").New(js.Undefined(), o).Call("formatToParts", date)
		return partsPattern(parts)
	}
	if d := format(map[string]string{"year": "numeric", "month": "numeric", "day": "numeric"}); d != "" {
		lf.Date = system.PatternLayout(d)
	}
	if t := format(map[string]string{"hour": "numeric", "minute": "2-digit"}); t != "" {
		lf.Time = system.PatternLayout(t)
	}
	return lf
}

// partsPattern returns the Unicode date pattern (see [system.PatternLayout])
// of the given parts of Intl.DateTimeFormat.formatToParts of 2006-01-02
// 15:04, as the digits of the parts show how they are formatted.
func partsPattern(parts js.Value) string {
	var b strings.Builder
	for i := range parts.Length() {
		p := parts.Index(i)
		v := p.Get("value").String()
		switch p.Get("type").String() {
		case "year":
			b.WriteString("y")
		case "month":
			b.WriteString(map[bool]string{true: "MM", false: "M"}[len(v) == 2])
		case "day":
			b.WriteString(map[bool]string{true: "dd", false: "d"}[len(v) == 2])
		case "hour":
			switch v {
			case "15":
				b.WriteString("H")
			case "03":
				b.WriteString("hh")
			default:
				b.WriteString("h")
			}
		case "minute":
			b.WriteString("mm")
		case "dayPeriod":
			b.WriteString("a")
		default: // literal
			b.WriteString("'" + strings.ReplaceAll(v, "'", "''") + "'")
		}
	}
	return b.String()
}
