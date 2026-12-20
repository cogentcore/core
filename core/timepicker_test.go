// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"testing"
	"time"

	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/system"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testTime = time.Date(2021, 1, 4, 11, 16, 0, 0, time.UTC)

func TestTimeInput(t *testing.T) {
	b := NewBody()
	NewTimeInput(b).SetTime(testTime)
	AssertRender(t, b, "time-input/basic")
}

func TestTimeInputDate(t *testing.T) {
	b := NewBody()
	NewTimeInput(b).SetTime(testTime).SetDisplayTime(false)
	AssertRender(t, b, "time-input/date")
}

func TestTimeInputTime(t *testing.T) {
	b := NewBody()
	NewTimeInput(b).SetTime(testTime).SetDisplayDate(false)
	AssertRender(t, b, "time-input/time")
}

func TestDurationInput(t *testing.T) {
	b := NewBody()
	NewDurationInput(b).SetDuration(2 * time.Minute)
	AssertRender(t, b, "duration-input/basic")
}

func TestDurationInputReadOnly(t *testing.T) {
	b := NewBody()
	NewDurationInput(b).SetDuration(2 * time.Minute).SetReadOnly(true)
	AssertRender(t, b, "duration-input/read-only")
}

// TestTimeInputZero tests that the zero time is blank, and that clearing
// the date makes the time zero again.
func TestTimeInputZero(t *testing.T) {
	b := NewBody()
	ti := NewTimeInput(b)
	AssertRender(t, b, "time-input/zero", func() {
		b.AsyncLock()
		defer b.AsyncUnlock()
		date, tm := ti.Child(0).(*TextField), ti.Child(1).(*TextField)
		assert.Equal(t, "", date.Text())
		assert.Equal(t, "", tm.Text())

		date.SetText("3/4/2026").SendChange()
		assert.Equal(t, time.Date(2026, 3, 4, 0, 0, 0, 0, time.Local), ti.Time)
		tm.SetText(time.Date(1, 1, 1, 14, 30, 0, 0, time.UTC).Format(SystemSettings.TimeLayout())).SendChange()
		assert.Equal(t, time.Date(2026, 3, 4, 14, 30, 0, 0, time.Local), ti.Time)

		date.SetText("").SendChange()
		assert.True(t, ti.Time.IsZero(), "cleared")
		ti.Update()
		assert.Equal(t, "", tm.Text())
	})
}

// TestTimeInputFormats tests that a time input shows and parses dates and
// times in the formats of the system (#1138), here those of the UK, with
// numbers with or without leading zeros.
func TestTimeInputFormats(t *testing.T) {
	formats := SystemSettings.Formats()
	SystemSettings.formats = system.DefaultLocaleFormats("en-GB")
	defer func() { SystemSettings.formats = formats }()
	assert.True(t, SystemSettings.Clock24())

	b := NewBody()
	ti := NewTimeInput(b).SetTime(time.Date(2026, 3, 4, 14, 30, 0, 0, time.Local))
	RenderImage(b, Locked(b, func() {
		date, tm := ti.Child(0).(*TextField), ti.Child(1).(*TextField)
		assert.Equal(t, "04/03/2026", date.Text())
		assert.Equal(t, "14:30", tm.Text())
		assert.Equal(t, "The date, as DD/MM/YYYY", date.Tooltip)
		assert.Equal(t, "The time, as HH:mm", tm.Tooltip)

		date.SetText("5/6/2027").SendChange()
		assert.Equal(t, time.Date(2027, 6, 5, 14, 30, 0, 0, time.Local), ti.Time)
		date.SetText("07/08/2027").SendChange()
		assert.Equal(t, time.Date(2027, 8, 7, 14, 30, 0, 0, time.Local), ti.Time)
		tm.SetText("9:05").SendChange()
		assert.Equal(t, time.Date(2027, 8, 7, 9, 5, 0, 0, time.Local), ti.Time)
	}))
}

func TestLayoutText(t *testing.T) {
	assert.Equal(t, "M/D/YYYY", layoutText("1/2/2006"))
	assert.Equal(t, "DD.MM.YYYY", layoutText("02.01.2006"))
	assert.Equal(t, "YYYY-MM-DD", layoutText("2006-01-02"))
	assert.Equal(t, "h:mm AM/PM", layoutText("3:04 PM"))
	assert.Equal(t, "HH:mm", layoutText("15:04"))
	assert.Equal(t, "ddd, MMM D", layoutText("Mon, Jan 2"))
}

// datePickerDays returns the day buttons of the given date picker.
func datePickerDays(dp *DatePicker) []*Button {
	var days []*Button
	for _, c := range dp.Child(1).AsTree().Children {
		days = append(days, c.(*Button))
	}
	return days
}

// TestDatePickerGrid tests that the grid of days of a date picker is
// whole weeks, from the start of the week of the first day of the month
// to the end of the week of the last, including months whose weeks cross
// into another year.
func TestDatePickerGrid(t *testing.T) {
	for _, tm := range []time.Time{
		time.Date(2021, 1, 4, 0, 0, 0, 0, time.UTC),  // starts the week before, in 2020
		time.Date(2021, 6, 15, 0, 0, 0, 0, time.UTC), // within one year
		time.Date(2021, 12, 4, 0, 0, 0, 0, time.UTC), // ends the week after, in 2022
		time.Date(2024, 12, 4, 0, 0, 0, 0, time.UTC), // a leap year
		time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),  // exactly four weeks
	} {
		b := NewBody()
		dp := NewDatePicker(b).SetTime(tm)
		RenderImage(b, Locked(b, func() {
			days := datePickerDays(dp)
			n := len(days)
			assert.Equal(t, 0, n%7, "%v: %d days is not whole weeks", tm, n)
			first, last := dp.getTime(0), dp.getTime(n-1)
			assert.Equal(t, time.Sunday, first.Weekday(), "%v", tm)
			assert.Equal(t, time.Saturday, last.Weekday(), "%v", tm)
			assert.False(t, first.After(time.Date(tm.Year(), tm.Month(), 1, 0, 0, 0, 0, time.UTC)), "%v", tm)
			assert.Equal(t, tm.Month(), last.AddDate(0, 0, -6).Month(), "%v: the last week has a day of the month", tm)
		}))
	}
}

// TestDatePickerNavigate tests changing the month and year of a date
// picker with its buttons, and picking a day.
func TestDatePickerNavigate(t *testing.T) {
	b := NewBody()
	dp := NewDatePicker(b).SetTime(time.Date(2021, 1, 31, 0, 0, 0, 0, time.UTC))
	changes := 0
	dp.OnChange(func(e events.Event) { changes++ })
	AssertRender(t, b, "date-picker/navigate", Locked(b, func() {
		bar := dp.Child(0).AsTree()
		prevMonth, nextMonth := bar.Child(0).(*Button), bar.Child(2).(*Button)
		prevYear, nextYear := bar.Child(3).(*Button), bar.Child(5).(*Button)
		nextMonth.Send(events.Click)
		assert.Equal(t, time.March, dp.Time.Month(), "Jan 31 + 1 month normalizes")
		prevMonth.Send(events.Click)
		assert.Equal(t, time.February, dp.Time.Month())
		nextYear.Send(events.Click)
		assert.Equal(t, 2022, dp.Time.Year())
		prevYear.Send(events.Click)
		prevYear.Send(events.Click)
		assert.Equal(t, 2020, dp.Time.Year())

		dp.SetTime(time.Date(2021, 6, 15, 0, 0, 0, 0, time.UTC)).Update()
		days := datePickerDays(dp)
		days[len(days)-1].Send(events.Click)
		assert.Equal(t, time.Date(2021, 7, 3, 0, 0, 0, 0, time.UTC), dp.Time, "the last day shown")
		assert.Equal(t, 6, changes)
	}))
}

// TestTimePicker tests changing the hour, minute, and AM/PM of a time
// picker, with a 12 hour clock.
func TestTimePicker(t *testing.T) {
	formats := SystemSettings.Formats()
	SystemSettings.formats = system.DefaultLocaleFormats("en-US") // (12-hour clock)
	defer func() { SystemSettings.formats = formats }()

	b := NewBody()
	tp := NewTimePicker(b).SetTime(time.Date(2021, 1, 4, 11, 16, 0, 0, time.UTC))
	AssertRender(t, b, "time-picker/basic", Locked(b, func() {
		hour, minute := tp.Child(0).(*Spinner), tp.Child(2).(*Spinner)
		ampm := tp.Child(3).(*Switches)
		assert.Equal(t, float32(11), hour.Value)

		hour.SetValue(12).SendChange()
		assert.Equal(t, 0, tp.Time.Hour(), "12 AM is midnight")
		minute.SetValue(45).SendChange()
		assert.Equal(t, 45, tp.Time.Minute())

		ampm.SelectValue("PM")
		ampm.SendChange()
		assert.Equal(t, 12, tp.Time.Hour(), "12 PM is noon")
		hour.SetValue(3).SendChange()
		assert.Equal(t, 15, tp.Time.Hour())
		ampm.SelectValue("AM")
		ampm.SendChange()
		assert.Equal(t, 3, tp.Time.Hour())
		assert.Equal(t, 4, tp.Time.Day(), "the date is kept")
	}))
}

// TestKeyChordButton tests that a key chord button records the key
// chord typed while it has the focus, which a click gives it (quietly
// before, without the focused state, so that it ignored the chords), and
// clears it from its menu.
func TestKeyChordButton(t *testing.T) {
	b := NewBody()
	kc := NewKeyChordButton(b)
	AssertRender(t, b, "key-chord-button/basic", Locked(b, func() {
		SendKey(kc, 'a', key.CodeA, key.Control)
		assert.Equal(t, "", string(kc.Chord), "not recorded without the focus")
		kc.Send(events.Click)
		assert.True(t, kc.StateIs(states.Focused), "focused by a click")
		SendKey(kc, 'a', key.CodeA, key.Control)
		assert.Equal(t, "Control+A", string(kc.Chord))
		assert.Equal(t, kc.Chord.Label(), kc.Text)

		m := NewScene()
		for _, f := range kc.ContextMenus {
			f(m, image.Point{})
		}
		clear := m.Child(0).(*Button)
		assert.Equal(t, "Clear", clear.Text)
		clear.Send(events.Click)
		assert.Equal(t, "", string(kc.Chord))
	}))
}

// TestValueButtons tests the buttons that represent values that are
// edited in dialogs, in a form.
func TestValueButtons(t *testing.T) {
	type values struct {
		KeyMap       keymap.MapName
		Chord        key.Chord
		Font         FontName
		Highlighting HighlightingName
		Image        image.Image
	}
	v := &values{KeyMap: "MacStandard", Chord: "Control+S", Highlighting: "emacs",
		Image: image.NewRGBA(image.Rect(0, 0, 3, 2))}
	b := NewBody()
	NewForm(b).SetStruct(v)
	AssertRender(t, b, "form/value-buttons")
}

// TestDurationInputValue tests that the duration of the value of a duration
// input in a unit is exactly what it shows, without the rounding error of
// a float32, as 1 minute being 1m0.000002048s (#1566).
func TestDurationInputValue(t *testing.T) {
	tests := []struct {
		value float32
		unit  string
		want  time.Duration
	}{
		{1, "minutes", time.Minute},
		{1, "hours", time.Hour},
		{0.1, "hours", 6 * time.Minute},
		{2.5, "seconds", 2500 * time.Millisecond},
		{1.5, "days", 36 * time.Hour},
		{0, "minutes", 0},
	}
	for _, tt := range tests {
		b := NewBody()
		di := NewDurationInput(b).SetDuration(time.Second)
		di.Unit = tt.unit
		RenderImage(b, func() {
			b.AsyncLock()
			defer b.AsyncUnlock()
			sp := di.Child(0).(*Spinner)
			sp.SetValue(tt.value)
			sp.SendChange()
			assert.Equal(t, tt.want, di.Duration, "%v %s", tt.value, tt.unit)
		})
	}
}

// TestDurationInputLimits tests the min, max and step tags of durations (#816).
func TestDurationInputLimits(t *testing.T) {
	type settings struct {
		Delay time.Duration `min:"1s" max:"1m" step:"5s"`
		Any   time.Duration `min:"0"`
	}
	st := &settings{Delay: 10 * time.Second}
	b := NewBody()
	fm := NewForm(b).SetStruct(st)
	RenderImage(b, Locked(b, func() {
		var dis []*DurationInput
		fm.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if di, ok := cw.(*DurationInput); ok {
				dis = append(dis, di)
			}
			return true
		})
		require.Len(t, dis, 2)
		di := dis[0]
		assert.Equal(t, time.Second, di.Min)
		assert.Equal(t, time.Minute, di.Max)
		assert.Equal(t, 5*time.Second, di.Step)
		assert.True(t, dis[1].hasMin)
		assert.Equal(t, time.Duration(0), dis[1].Max)

		sp := di.Child(0).(*Spinner)
		assert.Equal(t, "seconds", di.Unit)
		assert.Equal(t, float32(5), sp.Step)
		assert.Equal(t, float32(60), sp.Max)
		sp.SetValue(100)
		sp.SendChange()
		assert.Equal(t, time.Minute, st.Delay)

		di.Unit = "minutes"
		di.Update()
		assert.InDelta(t, 1.0/60, sp.Min, 1e-6)
		assert.Equal(t, float32(1), sp.Max)
	}))
	_, err := parseDurationTag("1.5")
	assert.NoError(t, err)
	_, err = parseDurationTag("abc")
	assert.Error(t, err)
}

// TestTimeInputLimits tests the min and max tags of times (#816).
func TestTimeInputLimits(t *testing.T) {
	ti := NewTimeInput(NewBody())
	ti.OnBind(nil, `min:"2020-01-01" max:"2030-12-31 23:59:59"`)
	assert.Equal(t, time.Date(2020, 1, 1, 0, 0, 0, 0, time.Local), ti.Min)
	assert.NoError(t, ti.inRange(time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)))
	assert.Error(t, ti.inRange(time.Date(2019, 12, 31, 23, 0, 0, 0, time.Local)))
	assert.Error(t, ti.inRange(time.Date(2031, 1, 1, 0, 0, 0, 0, time.Local)))
	assert.Equal(t, ti.Min, ti.clamp(time.Date(2000, 1, 1, 0, 0, 0, 0, time.Local)))
	assert.NoError(t, ti.inRange(time.Time{}), "the zero time is blank")

	// times of day
	tt := NewTimeInput(NewBody())
	tt.OnBind(nil, `display:"time" min:"09:00" max:"17:30"`)
	assert.Equal(t, 0, tt.Min.Year())
	day := func(h, m int) time.Time { return time.Date(2026, 3, 4, h, m, 0, 0, time.Local) }
	assert.NoError(t, tt.inRange(day(12, 0)))
	assert.Error(t, tt.inRange(day(8, 59)))
	assert.Error(t, tt.inRange(day(17, 31)))
	assert.Equal(t, day(17, 30), tt.clamp(day(20, 0)))

	_, err := parseTimeTag("tomorrow")
	assert.Error(t, err)
}
