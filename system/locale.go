// Copyright (c) 2025, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package system

import (
	"slices"
	"strings"
)

// Locale represents a https://www.rfc-editor.org/rfc/bcp/bcp47.txt standard
// language tag, consisting of language and region, e.g., "en-US", "fr-FR", "ja-JP".
type Locale string

// Language returns the language portion of the locale tag (e.g., en, fr, ja)
func (l Locale) Language() string {
	lang, _, _ := strings.Cut(string(l), "-")
	return lang
}

// Region returns the region portion of the locale tag (e.g., US, FR, JA)
func (l Locale) Region() string {
	_, region, _ := strings.Cut(string(l), "-")
	return region
}

// LocaleFormats are the formats of dates and times of a system, as set by
// the user in its settings for language and region, as Go [time] layouts.
type LocaleFormats struct {

	// Date is the layout of short, numeric dates, with a four-digit
	// year, such as "1/2/2006" (in the US) or "02/01/2006".
	Date string

	// Time is the layout of times of day, in hours and minutes,
	// such as "3:04 PM" or "15:04" (with a 24-hour clock).
	Time string
}

// Clock24 returns whether the [LocaleFormats.Time] uses a 24-hour clock,
// without AM and PM.
func (lf LocaleFormats) Clock24() bool {
	return !strings.Contains(lf.Time, "PM")
}

// monthFirstRegions and clock12Regions are the regions that write dates as
// month/day/year, and those that use a 12-hour clock, for
// [DefaultLocaleFormats]; others use day/month/year and a 24-hour clock.
var (
	monthFirstRegions = []string{"US", "PH", "FM", "MH", "PW", "BZ"}
	clock12Regions    = []string{"US", "CA", "AU", "NZ", "IN", "PH", "PK", "BD", "EG", "SA", "MY", "CO", "MX"}
)

// DefaultLocaleFormats returns the default formats of the given locale,
// for the platforms that do not have settings for them, and when those
// cannot be read. It is month/day/year with a 12-hour clock in the US
// (and other regions that use those), and day/month/year with a 24-hour
// clock elsewhere, or for the US without a region.
func DefaultLocaleFormats(l Locale) LocaleFormats {
	region := strings.ToUpper(l.Region())
	if region == "" {
		region = "US"
	}
	lf := LocaleFormats{Date: "02/01/2006", Time: "15:04"}
	if slices.Contains(monthFirstRegions, region) {
		lf.Date = "1/2/2006"
	}
	if slices.Contains(clock12Regions, region) {
		lf.Time = "3:04 PM"
	}
	return lf
}

// PatternLayout returns the Go [time] layout of the given date or time
// pattern of Unicode (CLDR / ICU), as used by macOS, iOS and Android
// (Java), or of Windows, which is the same other than tt for AM and PM
// and ddd(d) for the day of the week, for [LocaleFormats]. Years always
// have four digits (2006), and seconds are left out.
func PatternLayout(pattern string) string {
	var b strings.Builder
	rs := []rune(pattern)
	for i := 0; i < len(rs); {
		c := rs[i]
		if c == '\'' { // quoted literal text; '' is a quote
			j := i + 1
			if j < len(rs) && rs[j] == '\'' {
				b.WriteRune('\'')
				i = j + 1
				continue
			}
			for j < len(rs) && rs[j] != '\'' {
				b.WriteRune(rs[j])
				j++
			}
			i = j + 1
			continue
		}
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			b.WriteRune(c)
			i++
			continue
		}
		n := 1
		for i+n < len(rs) && rs[i+n] == c {
			n++
		}
		i += n
		switch c {
		case 'y', 'u', 'Y':
			b.WriteString("2006")
		case 'M', 'L':
			b.WriteString([]string{"1", "01", "Jan", "January"}[min(n, 4)-1])
		case 'd':
			b.WriteString([]string{"2", "02", "Mon", "Monday"}[min(n, 4)-1]) // ddd(d): Windows
		case 'E', 'c', 'e':
			if n >= 4 {
				b.WriteString("Monday")
			} else {
				b.WriteString("Mon")
			}
		case 'h', 'K':
			b.WriteString([]string{"3", "03"}[min(n, 2)-1])
		case 'H', 'k':
			b.WriteString("15")
		case 'm':
			b.WriteString([]string{"4", "04"}[min(n, 2)-1])
		case 's':
			b.WriteString("05")
		case 'a', 't', 'b', 'B':
			b.WriteString("PM")
		}
	}
	return cleanLayout(b.String())
}

// StrftimeLayout returns the Go [time] layout of the given strftime
// format, as of the C locale (nl_langinfo) on Linux, for [LocaleFormats].
// Years always have four digits (2006), and seconds are left out.
func StrftimeLayout(format string) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' || i+1 >= len(format) {
			b.WriteByte(c)
			continue
		}
		i++
		unpadded := false
		for i < len(format) && strings.IndexByte("-_0^#EO", format[i]) >= 0 { // flags
			unpadded = unpadded || format[i] == '-'
			i++
		}
		if i >= len(format) {
			break
		}
		pad := func(padded, plain string) string {
			if unpadded {
				return plain
			}
			return padded
		}
		switch format[i] {
		case 'Y', 'y', 'C', 'G', 'g':
			b.WriteString("2006")
		case 'm':
			b.WriteString(pad("01", "1"))
		case 'd':
			b.WriteString(pad("02", "2"))
		case 'e':
			b.WriteString("2")
		case 'b', 'h':
			b.WriteString("Jan")
		case 'B':
			b.WriteString("January")
		case 'a':
			b.WriteString("Mon")
		case 'A':
			b.WriteString("Monday")
		case 'H', 'k':
			b.WriteString("15")
		case 'I':
			b.WriteString(pad("03", "3"))
		case 'l':
			b.WriteString("3")
		case 'M':
			b.WriteString("04")
		case 'S':
			b.WriteString("05")
		case 'p', 'P':
			b.WriteString("PM")
		case 'r':
			b.WriteString("03:04:05 PM")
		case 'T':
			b.WriteString("15:04:05")
		case 'R':
			b.WriteString("15:04")
		case 'D':
			b.WriteString("01/02/2006")
		case 'F':
			b.WriteString("2006-01-02")
		case '%':
			b.WriteByte('%')
		}
	}
	return cleanLayout(b.String())
}

// cleanLayout removes the seconds of the given layout, and any space
// left at its ends, and replaces no-break spaces (as before AM and PM in
// newer versions of the CLDR) with normal ones, so that times typed with
// normal spaces can be parsed.
func cleanLayout(layout string) string {
	layout = strings.NewReplacer("\u202f", " ", "\u00a0", " ").Replace(layout)
	layout = strings.ReplaceAll(layout, ":05", "")
	layout = strings.ReplaceAll(layout, ".05", "")
	return strings.TrimSpace(layout)
}
