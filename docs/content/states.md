+++
Categories = ["Concepts"]
+++

**States** are flags that describe the current transient state of a [[widget]] based on the [[event]]s it has received. States are stored in the [[style]] object. They are similar to [CSS pseudo-classes](https://developer.mozilla.org/en-US/docs/Web/CSS/Pseudo-classes).

You can style an element based on its state:

```Go
bt := core.NewButton(b).SetText("Hover")
bt.Styler(func(s *styles.Style) {
    if s.Is(states.Hovered) {
        s.Background = colors.Scheme.Success.Base
    }
})
```

## Setting states

Most states are set by the [[event]]s that a widget receives, but you can also set them yourself, with `SetState`. Stylers only run when a widget is styled, so after you change a state outside of a styler, you need to call `Restyle` to apply the styles for it (`SetSelected` does both):

```Go
fr := core.NewFrame(b)
fr.Styler(func(s *styles.Style) {
    s.Min.Set(units.Em(5))
    s.Background = colors.Scheme.SurfaceContainerHigh
    if s.Is(states.Selected) {
        s.Background = colors.Scheme.Select.Container
    }
})
core.NewButton(b).SetText("Select").OnClick(func(e events.Event) {
    fr.SetState(!fr.StateIs(states.Selected), states.Selected)
    fr.Restyle()
})
```

You can also set a state in a styler, from a value of your own, with `s.SetState`, as in `s.SetState(show, states.Displayable)`. Then you need to call `Restyle` after you change that value. `Restyle` does not lay out the widget again, so for a state that changes its size, such as `Displayable` (which all widgets have by default; without it, a widget is hidden, and takes no space), call `Update` instead (see [[update]]).

Whether the user can interact with a widget at all, or edit it, are not states but the [[abilities#enabled]] and [[abilities#editable]] abilities.
