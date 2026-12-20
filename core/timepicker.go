// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"cogentcore.org/core/colors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
)

// TimePicker is a widget for picking a time.
type TimePicker struct {
	Frame

	// Time is the time that we are viewing.
	Time time.Time

	// the raw input hour
	hour int

	// whether we are in pm mode (so we have to add 12h to everything)
	pm bool
}

func (tp *TimePicker) WidgetValue() any { return &tp.Time }

func (tp *TimePicker) Init() {
	tp.Frame.Init()
	spinnerInit := func(w *Spinner) {
		w.Styler(func(s *styles.Style) {
			s.Font.Size.Dp(57)
			s.Min.X.Ch(7)
			s.IconSize.Set(units.Dp(32))
		})
	}
	tree.AddChild(tp, func(w *Spinner) {
		spinnerInit(w)
		w.SetStep(1).SetEnforceStep(true)
		w.Updater(func() {
			if SystemSettings.Clock24() {
				tp.hour = tp.Time.Hour()
				w.SetMax(24).SetMin(0)
			} else {
				tp.hour = tp.Time.Hour() % 12
				if tp.hour == 0 {
					tp.hour = 12
				}
				w.SetMax(12).SetMin(1)
			}
			w.SetValue(float32(tp.hour))
		})
		w.OnChange(func(e events.Event) {
			hr := int(w.Value)
			if hr == 12 && !SystemSettings.Clock24() {
				hr = 0
			}
			tp.hour = hr
			if tp.pm {
				// only add to local variable
				hr += 12
			}
			// we set our hour and keep everything else
			tt := tp.Time
			tp.Time = time.Date(tt.Year(), tt.Month(), tt.Day(), hr, tt.Minute(), tt.Second(), tt.Nanosecond(), tt.Location())
			tp.SendChange()
		})
	})
	tree.AddChild(tp, func(w *Text) {
		w.SetType(TextDisplayLarge).SetText(":")
		w.Styler(func(s *styles.Style) {
			s.SetTextWrap(false)
			s.Min.X.Ch(1)
		})
	})
	tree.AddChild(tp, func(w *Spinner) {
		spinnerInit(w)
		w.SetStep(1).SetEnforceStep(true).
			SetMin(0).SetMax(59).SetFormat("%02d")
		w.Updater(func() {
			w.SetValue(float32(tp.Time.Minute()))
		})
		w.OnChange(func(e events.Event) {
			// we set our minute and keep everything else
			tt := tp.Time
			tp.Time = time.Date(tt.Year(), tt.Month(), tt.Day(), tt.Hour(), int(w.Value), tt.Second(), tt.Nanosecond(), tt.Location())
			tp.SendChange()
		})
	})
	tp.Maker(func(p *tree.Plan) {
		if !SystemSettings.Clock24() {
			tree.Add(p, func(w *Switches) {
				w.SetMutex(true).SetAllowNone(false).SetType(SwitchSegmentedButton).SetItems(SwitchItem{Value: "AM"}, SwitchItem{Value: "PM"})
				tp.pm = tp.Time.Hour() >= 12
				w.Styler(func(s *styles.Style) {
					s.Direction = styles.Column
				})
				w.Updater(func() {
					if tp.pm {
						w.SelectValue("PM")
					} else {
						w.SelectValue("AM")
					}
				})
				w.OnChange(func(e events.Event) {
					si := w.SelectedItem()
					tt := tp.Time
					if tp.hour == 12 {
						tp.hour = 0
					}
					switch si.Value {
					case "AM":
						tp.pm = false
						tp.Time = time.Date(tt.Year(), tt.Month(), tt.Day(), tp.hour, tt.Minute(), tt.Second(), tt.Nanosecond(), tt.Location())
					case "PM":
						tp.pm = true
						tp.Time = time.Date(tt.Year(), tt.Month(), tt.Day(), tp.hour+12, tt.Minute(), tt.Second(), tt.Nanosecond(), tt.Location())
					}
					tp.SendChange()
				})
			})
		}
	})
}

var shortMonths = []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

// DatePicker is a widget for picking a date.
type DatePicker struct {
	Frame

	// Time is the time that we are viewing.
	Time time.Time

	// getTime converts the given calendar grid index to its corresponding time.
	// We must store this logic in a closure so that it can always be recomputed
	// correctly in the inner closures of the grid maker; otherwise, the local
	// variables needed would be stale.
	getTime func(i int) time.Time

	// som is the start of the month (must be set here to avoid stale variables).
	som time.Time
}

// setTime sets the source time and updates the picker.
func (dp *DatePicker) setTime(tim time.Time) {
	dp.SetTime(tim).UpdateChange()
}

func (dp *DatePicker) Init() {
	dp.Frame.Init()
	dp.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
	})

	tree.AddChild(dp, func(w *Frame) {
		w.Styler(func(s *styles.Style) {
			s.Gap.Zero()
		})
		arrowStyle := func(s *styles.Style) {
			s.Padding.SetHorizontal(units.Dp(12))
			s.Color = colors.Scheme.OnSurfaceVariant
		}
		tree.AddChild(w, func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.NavigateBefore)
			w.OnClick(func(e events.Event) {
				dp.setTime(dp.Time.AddDate(0, -1, 0))
			})
			w.Styler(arrowStyle)
		})
		tree.AddChild(w, func(w *Chooser) {
			sms := make([]ChooserItem, len(shortMonths))
			for i, sm := range shortMonths {
				sms[i] = ChooserItem{Value: sm}
			}
			w.SetItems(sms...)
			w.Updater(func() {
				w.SetCurrentIndex(int(dp.Time.Month() - 1))
			})
			w.OnChange(func(e events.Event) {
				// set our month
				dp.setTime(dp.Time.AddDate(0, w.CurrentIndex+1-int(dp.Time.Month()), 0))
			})
		})
		tree.AddChild(w, func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.NavigateNext)
			w.OnClick(func(e events.Event) {
				dp.setTime(dp.Time.AddDate(0, 1, 0))
			})
			w.Styler(arrowStyle)
		})
		tree.AddChild(w, func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.NavigateBefore)
			w.OnClick(func(e events.Event) {
				dp.setTime(dp.Time.AddDate(-1, 0, 0))
			})
			w.Styler(arrowStyle)
		})
		tree.AddChild(w, func(w *Chooser) {
			w.Updater(func() {
				yr := dp.Time.Year()
				var yrs []ChooserItem
				// we go 100 in each direction from the current year
				for i := yr - 100; i <= yr+100; i++ {
					yrs = append(yrs, ChooserItem{Value: i})
				}
				w.SetItems(yrs...)
				w.SetCurrentValue(yr)
			})
			w.OnChange(func(e events.Event) {
				// we are centered at current year with 100 in each direction
				nyr := w.CurrentIndex + dp.Time.Year() - 100
				// set our year
				dp.setTime(dp.Time.AddDate(nyr-dp.Time.Year(), 0, 0))
			})
		})
		tree.AddChild(w, func(w *Button) {
			w.SetType(ButtonAction).SetIcon(icons.NavigateNext)
			w.OnClick(func(e events.Event) {
				dp.setTime(dp.Time.AddDate(1, 0, 0))
			})
			w.Styler(arrowStyle)
		})
	})
	tree.AddChild(dp, func(w *Frame) {
		w.Styler(func(s *styles.Style) {
			s.Display = styles.Grid
			s.Columns = 7
		})
		w.Maker(func(p *tree.Plan) {
			// start of the month
			som := dp.Time.AddDate(0, 0, -dp.Time.Day()+1)
			// end of the month
			eom := dp.Time.AddDate(0, 1, -dp.Time.Day())
			// start of the week containing the start of the month
			somw := som.AddDate(0, 0, -int(som.Weekday()))
			// end of the week containing the end of the month
			eomw := eom.AddDate(0, 0, int(6-eom.Weekday()))
			// the number of days from somw to eomw, which can be in
			// different years (in January and December)
			ndays := 0
			for d := somw; !d.After(eomw); d = d.AddDate(0, 0, 1) {
				ndays++
			}
			dp.getTime = func(i int) time.Time {
				return somw.AddDate(0, 0, i)
			}
			dp.som = som
			for i := range ndays {
				tree.AddAt(p, strconv.Itoa(i), func(w *Button) {
					w.SetType(ButtonAction)
					w.Updater(func() {
						w.SetText(strconv.Itoa(dp.getTime(i).Day()))
					})
					w.OnClick(func(e events.Event) {
						dp.setTime(dp.getTime(i))
					})
					w.Styler(func(s *styles.Style) {
						s.CenterAll()
						s.Min.Set(units.Dp(32))
						s.Padding.Set(units.Dp(6))
						dt := dp.getTime(i)
						if dt.Month() != dp.som.Month() {
							s.Color = colors.Scheme.OnSurfaceVariant
						}
						if dt.Year() == time.Now().Year() && dt.YearDay() == time.Now().YearDay() {
							s.Border.Width.Set(units.Dp(1))
							s.Border.Color.Set(colors.Scheme.Primary.Base)
							s.Color = colors.Scheme.Primary.Base
						}
						if dt.Year() == dp.Time.Year() && dt.YearDay() == dp.Time.YearDay() {
							s.Background = colors.Scheme.Primary.Base
							s.Color = colors.Scheme.Primary.On
						}
					})
					tree.AddChildInit(w, "text", func(w *Text) {
						w.FinalUpdater(func() {
							w.SetType(TextBodyLarge)
						})
					})
				})
			}
		})
	})
}

// TimeInput presents two text fields for editing a date and time,
// both of which can pull up corresponding picker dialogs.
// The zero time is shown as blank, and clearing the date makes it zero.
type TimeInput struct {
	Frame
	Time time.Time

	// DisplayDate is whether the date input is displayed (default true).
	DisplayDate bool

	// DisplayTime is whether the time input is displayed (default true).
	DisplayTime bool
}

func (ti *TimeInput) WidgetValue() any { return &ti.Time }

func (ti *TimeInput) OnBind(value any, tags reflect.StructTag) {
	switch tags.Get("display") {
	case "date":
		ti.DisplayTime = false
	case "time":
		ti.DisplayDate = false
	}
}

func (ti *TimeInput) Init() {
	ti.Frame.Init()

	ti.DisplayDate = true
	ti.DisplayTime = true

	style := func(s *styles.Style) {
		s.Min.X.Em(8)
		s.Max.X.Em(10)
		if ti.IsReadOnly() { // must inherit abilities when read only for table
			s.Abilities = ti.Styles.Abilities
		}
	}

	// pickTime is the time for the pickers to start at, which is
	// the current time for the zero time
	pickTime := func() time.Time {
		if ti.Time.IsZero() {
			return time.Now()
		}
		return ti.Time
	}

	ti.Maker(func(p *tree.Plan) {
		if ti.DisplayDate {
			tree.Add(p, func(w *TextField) {
				w.SetLeadingIcon(icons.CalendarToday, func(e events.Event) {
					d := NewBody("Select date")
					dp := NewDatePicker(d).SetTime(pickTime())
					d.AddBottomBar(func(bar *Frame) {
						d.AddCancel(bar)
						d.AddOK(bar).OnClick(func(e events.Event) {
							ti.Time = dp.Time
							ti.UpdateChange()
						})
					})
					d.RunDialog(w)
				})
				w.Styler(style)
				w.Updater(func() {
					w.SetReadOnly(ti.IsReadOnly())
					w.SetTooltip("The date, as " + layoutText(SystemSettings.DateLayout()))
					if ti.Time.IsZero() {
						w.SetText("")
					} else {
						w.SetText(ti.Time.Format(SystemSettings.DateLayout()))
					}
				})
				w.SetValidator(func() error {
					if strings.TrimSpace(w.Text()) == "" {
						ti.Time = time.Time{}
						ti.SendChange()
						return nil
					}
					d, err := time.Parse(parseLayout(SystemSettings.DateLayout()), strings.TrimSpace(w.Text()))
					if err != nil {
						return err
					}
					// new date and old time, which is midnight for the zero time
					loc := ti.Time.Location()
					if ti.Time.IsZero() {
						loc = time.Local
					}
					ti.Time = time.Date(d.Year(), d.Month(), d.Day(), ti.Time.Hour(), ti.Time.Minute(), ti.Time.Second(), ti.Time.Nanosecond(), loc)
					ti.SendChange()
					return nil
				})
			})
		}

		if ti.DisplayTime {
			tree.Add(p, func(w *TextField) {
				w.SetLeadingIcon(icons.Schedule, func(e events.Event) {
					d := NewBody("Edit time")
					tp := NewTimePicker(d).SetTime(pickTime())
					d.AddBottomBar(func(bar *Frame) {
						d.AddCancel(bar)
						d.AddOK(bar).OnClick(func(e events.Event) {
							ti.Time = tp.Time
							ti.UpdateChange()
						})
					})
					d.RunDialog(w)
				})
				w.Styler(style)
				w.Updater(func() {
					w.SetReadOnly(ti.IsReadOnly())
					w.SetTooltip("The time, as " + layoutText(SystemSettings.TimeLayout()))
					if ti.Time.IsZero() {
						w.SetText("")
					} else {
						w.SetText(timeText(ti.Time))
					}
				})
				w.SetValidator(func() error {
					if strings.TrimSpace(w.Text()) == "" {
						if ti.DisplayDate {
							return nil // the date can be cleared
						}
						ti.Time = time.Time{}
						ti.SendChange()
						return nil
					}
					t, err := time.Parse(parseLayout(SystemSettings.TimeLayout()), strings.TrimSpace(strings.ReplaceAll(w.Text(), "\u00a0", " ")))
					if err != nil {
						return err
					}
					// old date, which is today for the zero time, and new time
					old := pickTime()
					ti.Time = time.Date(old.Year(), old.Month(), old.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), old.Location())
					ti.SendChange()
					return nil
				})
			})
		}
	})
}

// DurationInput represents a [time.Duration] value with a spinner and unit chooser.
type DurationInput struct {
	Frame

	Duration time.Duration

	// Unit is the unit of time.
	Unit string
}

func (di *DurationInput) WidgetValue() any { return &di.Duration }

func (di *DurationInput) Init() {
	di.Frame.Init()
	tree.AddChild(di, func(w *Spinner) {
		w.SetStep(1).SetPageStep(10)
		w.SetTooltip("The value of time")
		w.Updater(func() {
			if di.Unit == "" {
				di.setAutoUnit()
			}
			w.SetValue(float32(di.Duration) / float32(durationUnitsMap[di.Unit]))
			w.SetReadOnly(di.IsReadOnly())
		})
		w.OnChange(func(e events.Event) {
			di.Duration = durationOf(w.Value, durationUnitsMap[di.Unit])
			di.SendChange()
		})
	})
	tree.AddChild(di, func(w *Chooser) {
		Bind(&di.Unit, w)

		units := make([]ChooserItem, len(durationUnits))
		for i, u := range durationUnits {
			units[i] = ChooserItem{Value: u}
		}

		w.SetItems(units...)
		w.SetTooltip("The unit of time")
		w.Updater(func() {
			w.SetReadOnly(di.IsReadOnly())
		})
		w.OnChange(func(e events.Event) {
			di.Update()
		})
	})
}

// setAutoUnit sets the [DurationInput.Unit] automatically based on the current duration.
func (di *DurationInput) setAutoUnit() {
	di.Unit = durationUnits[0]
	for _, u := range durationUnits {
		if durationUnitsMap[u] > di.Duration {
			break
		}
		di.Unit = u
	}
}

var durationUnits = []string{
	"nanoseconds",
	"microseconds",
	"milliseconds",
	"seconds",
	"minutes",
	"hours",
	"days",
	"weeks",
	"months",
	"years",
}

var durationUnitsMap = map[string]time.Duration{
	"nanoseconds":  time.Nanosecond,
	"microseconds": time.Microsecond,
	"milliseconds": time.Millisecond,
	"seconds":      time.Second,
	"minutes":      time.Minute,
	"hours":        time.Hour,
	"days":         24 * time.Hour,
	"weeks":        7 * 24 * time.Hour,
	"months":       30 * 24 * time.Hour,
	"years":        365 * 24 * time.Hour,
}

// timeText returns the text of the time of the given time, in the time
// format of the system settings, with no-break spaces, so that it is not
// split onto two lines (as in a narrow column of a table, which would make
// its row taller than the others), while its field can still be narrower
// than it prefers, down to the width of the time, as when a table is just
// too narrow.
func timeText(t time.Time) string {
	return strings.ReplaceAll(t.Format(SystemSettings.TimeLayout()), " ", "\u00a0")
}

// durationOf returns the duration of the given value of a spinner in the
// given unit, exactly as it is shown: the value is rounded to the six
// significant digits that a float32 holds, and the product is computed in
// float64, so that 1 minute is 1m0s, not 1m0.000002048s (#1566).
func durationOf(value float32, unit time.Duration) time.Duration {
	v := float64(value)
	if v == 0 {
		return 0
	}
	scale := math.Pow(10, 6-math.Ceil(math.Log10(math.Abs(v))))
	v = math.Round(v*scale) / scale
	return time.Duration(math.Round(v * float64(unit)))
}
