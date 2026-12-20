+++
Categories = ["Concepts"]
+++

**Abilities** are flags that specify what [[states]] and [[event]]s a [[widget]] can have. Abilities are stored in the [[style]] object.

You can add abilities (try hovering and clicking on the frame below):

```Go
fr := core.NewFrame(b)
fr.Styler(func(s *styles.Style) {
    s.SetAbilities(true, abilities.Hoverable, abilities.Activatable)
    s.Background = colors.Scheme.SurfaceContainerHigh
    s.Min.Set(units.Em(5))
})
```

You can remove abilities:

```Go
bt := core.NewButton(b).SetText("Not clickable")
bt.Styler(func(s *styles.Style) {
    s.SetAbilities(false, abilities.Activatable, abilities.DoubleClickable, abilities.TripleClickable)
})
bt.OnClick(func(e events.Event) {
    core.MessageSnackbar(b, "This will never happen")
})
```

## Enabled

All widgets have the `Enabled` ability by default. A widget that is not enabled (disabled) is displayed grayed out, and effectively has no other abilities:

```Go
bt := core.NewButton(b).SetText("Disabled")
bt.SetEnabled(false)
```

## Editable

All widgets also have the `Editable` ability by default. A widget that is not editable (read-only) can still be selected, but its value cannot be changed:

```Go
core.NewTextField(b).SetText("Read-only").SetReadOnly(true)
```

Unlike the other abilities, `Enabled` and `Editable` are kept when a widget is styled again, so you can set them with `SetEnabled` and `SetReadOnly` outside of a styler (then call `Restyle`), or with `s.SetEnabled` and `s.SetReadOnly` in a styler.
