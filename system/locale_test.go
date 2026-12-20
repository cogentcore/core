// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package system

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPatternLayout(t *testing.T) {
	for pattern, layout := range map[string]string{
		"M/d/yy":       "1/2/2006",   // macOS en_US short
		"dd/MM/y":      "02/01/2006", // en_GB
		"y-MM-dd":      "2006-01-02",
		"dd.MM.yy":     "02.01.2006", // de
		"y/MM/dd":      "2006/01/02", // ja
		"M/d/yyyy":     "1/2/2006",   // Windows en-US
		"h:mm a":       "3:04 PM",
		"h:mm\u202fa":  "3:04 PM", // newer CLDR
		"h:mm:ss a":    "3:04 PM",
		"HH:mm":        "15:04",
		"H:mm":         "15:04",
		"h:mm tt":      "3:04 PM", // Windows
		"HH:mm:ss":     "15:04",
		"'h'H'h'mm":    "h15h04",
		"ddd, MMM d":   "Mon, Jan 2", // Windows day name
		"EEEE d MMMM":  "Monday 2 January",
		"a h:mm":       "PM 3:04",
		"dd'.'MM'.'yy": "02.01.2006",
	} {
		assert.Equal(t, layout, PatternLayout(pattern), pattern)
	}
}

func TestStrftimeLayout(t *testing.T) {
	for format, layout := range map[string]string{
		"%m/%d/%y":    "01/02/2006", // en_US.UTF-8 D_FMT
		"%d/%m/%y":    "02/01/2006", // en_GB
		"%d.%m.%Y":    "02.01.2006", // de_DE
		"%Y-%m-%d":    "2006-01-02",
		"%-m/%-d/%Y":  "1/2/2006",
		"%r":          "03:04 PM", // en_US T_FMT_AMPM
		"%I:%M:%S %p": "03:04 PM",
		"%H:%M:%S":    "15:04",
		"%T":          "15:04",
		"%R":          "15:04",
		"%l:%M %p":    "3:04 PM",
		"%D":          "01/02/2006",
		"%e %b %Y":    "2 Jan 2006",
	} {
		assert.Equal(t, layout, StrftimeLayout(format), format)
	}
}

func TestDefaultLocaleFormats(t *testing.T) {
	assert.Equal(t, LocaleFormats{Date: "1/2/2006", Time: "3:04 PM"}, DefaultLocaleFormats("en-US"))
	assert.Equal(t, LocaleFormats{Date: "1/2/2006", Time: "3:04 PM"}, DefaultLocaleFormats("en"))
	assert.Equal(t, LocaleFormats{Date: "02/01/2006", Time: "15:04"}, DefaultLocaleFormats("en-GB"))
	assert.Equal(t, LocaleFormats{Date: "02/01/2006", Time: "3:04 PM"}, DefaultLocaleFormats("en-AU"))
	assert.True(t, DefaultLocaleFormats("de-DE").Clock24())
	assert.False(t, DefaultLocaleFormats("en-US").Clock24())
}
