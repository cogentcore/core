+++
Categories = ["Widgets"]
+++

A **time picker** is a [[widget]] that allows users to select an hour and minute ([[doc:core.TimePicker]]).

Also see a [[date picker]] for selecting a year, month, and day.

## Properties

You can make a time picker and set its starting value:

```Go
core.NewTimePicker(b).SetTime(time.Now())
```

## Events

You can detect when a user [[events#change]]s the time:

```Go
tp := core.NewTimePicker(b).SetTime(time.Now())
tp.OnChange(func(e events.Event) {
    core.MessageSnackbar(tp, tp.Time.Format(core.SystemSettings.TimeLayout()))
})
```

## Time input

You can create a unified time input that allows users to select both a date and time using [[text field]]s and [[dialog]]s:

```Go
core.NewTimeInput(b).SetTime(time.Now())
```

You can hide the date or time part of a unified time input:

```Go
core.NewTimeInput(b).SetTime(time.Now()).SetDisplayDate(false)
```

You can detect when a user [[events#change]]s the value of a unified time input:

```Go
ti := core.NewTimeInput(b).SetTime(time.Now())
ti.OnChange(func(e events.Event) {
    core.MessageSnackbar(ti, ti.Time.Format(core.SystemSettings.DateLayout()+" "+core.SystemSettings.TimeLayout()))
})
```

You can set the earliest and latest time that users can enter (here, between today and a week from today); a time outside of them is an error:

```Go
now := time.Now()
ti := core.NewTimeInput(b).SetTime(now).SetDisplayTime(false)
ti.SetMin(now.Truncate(24 * time.Hour)).SetMax(now.AddDate(0, 0, 7))
```

In a [[form]], use the `min` and `max` [[struct tags]] of a field, as a date (`min:"2020-01-01"`), a date and time (`min:"2020-01-01 09:00"`), or a time of day (`min:"09:00"`).

## Duration input

You can also create a duration input that allows users to select a duration of time:

```Go
core.NewDurationInput(b).SetDuration(3 * time.Second)
```

You can detect when a user changes the value of a duration input:

```Go
di := core.NewDurationInput(b).SetDuration(3 * time.Second)
di.OnChange(func(e events.Event) {
    core.MessageSnackbar(di, di.Duration.String())
})
```

You can set the minimum, maximum and step of a duration input:

```Go
core.NewDurationInput(b).SetDuration(10 * time.Second).SetMin(time.Second).SetMax(time.Minute).SetStep(5 * time.Second)
```

In a [[form]], use the `min`, `max` and `step` [[struct tags]] of a field, as durations (`max:"1h30m"`) or numbers of seconds.
