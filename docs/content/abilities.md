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

Unlike the other abilities, `Enabled`, `Editable`, and `Translate` are kept when a widget is styled again, so you can set them with `SetEnabled` and `SetReadOnly` outside of a styler (then call `Restyle`), or with `s.SetEnabled` and `s.SetReadOnly` in a styler.

## Translate

All widgets have the `Translate` ability by default: the text that they display is [[translate]]d to the language of the user. It is turned off for widgets that display data, such as [[list]]s, [[tree]]s, and content, and you can turn it off for your own:

```Go
tx := core.NewText(b).SetText("Open")
tx.Styles.SetAbilities(false, abilities.Translate) // a name, not the action
```

## Inheritance

`Enabled`, `Editable`, and `Translate` are inherited: when a widget is disabled or read-only, so are all of the widgets in it, whatever their own setting is, which applies again when the widget that they are in is enabled or editable again. For example, you can disable a whole group of widgets at once:

```Go
on := true
sw := core.NewSwitch(b).SetText("Enabled")
fr := core.NewFrame(b)
core.NewTextField(fr).SetText("Name")
core.NewButton(fr).SetText("Send")
core.Bind(&on, sw)
sw.OnChange(func(e events.Event) {
    fr.SetEnabled(on).Restyle()
})
```

Controls that do not change the content of what they are in, such as scrollbars, the handles of [[splits]], and the buttons that open and close the items of a [[tree]], still work when it is read-only. You can do the same for your own controls with `w.Styles.SetInherited(false, abilities.Editable)`.
