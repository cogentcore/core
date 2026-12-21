+++
Categories = ["Widgets"]
+++

**Splits** allow you to divide space among [[widget]]s and have the user customize how much space each widget gets using draggable handles ([[doc:core.Splits]]).

Users can double-click on a handle to collapse the smaller of the widgets on either side of it, and double-click on it again to expand that widget back to its previous size. The context menu of a handle (right-click) has these actions for both sides, even sizes, and the named layouts of the splits (see below).

## Properties

You can make splits without any custom options:

```Go
sp := core.NewSplits(b)
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
```

You can add as much content as you want to each splits item:

```Go
sp := core.NewSplits(b)
first := core.NewFrame(sp)
core.NewButton(first).SetText("First")
core.NewTextField(first).SetText("First")
second := core.NewFrame(sp)
core.NewButton(second).SetText("Second")
core.NewTextField(second).SetText("Second")
```

You can add as many items as you want to splits:

```Go
sp := core.NewSplits(b)
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
core.NewText(sp).SetText("Third")
core.NewText(sp).SetText("Fourth")
```

You can change the default amount of space that each widget receives:

```Go
sp := core.NewSplits(b).SetSplits(0.2, 0.8)
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
```

You can use [[doc:core.Splits.Tiles]] to create 2D arrangements of widgets without having to nest multiple splits:

```Go
sp := core.NewSplits(b)
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
core.NewText(sp).SetText("Third")
core.NewText(sp).SetText("Fourth")
sp.SetTiles(core.TileSpan, core.TileSecondLong)
```

You can save the layout of splits (the sizes of the widgets and their tiles) as the user changes it, with a name for the splits that is unique in your app. The layout is saved for each screen, in the data directory of the app, and restored when the window is shown and when it moves to another screen, so that users can have a different layout on a laptop screen than on a big external monitor:

```Go
sp := core.NewSplits(b)
sp.SaveName = "docs-example"
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
```

You can provide named layouts ([[doc:core.SplitsLayout]]) that users can choose in the context menu of the handles. With a save name, users can also save the current layout with a name, which is then available in all of the windows of the app that have splits with the same save name:

```Go
sp := core.NewSplits(b)
sp.SaveName = "docs-layouts"
sp.Layouts = []core.SplitsLayout{
    {Name: "Wide", Tiles: []core.SplitsTiles{core.TileSpan, core.TileSpan, core.TileSpan}, Splits: []float32{0.2, 0.4, 0.4}},
    {Name: "Compact", Tiles: []core.SplitsTiles{core.TileSpan, core.TileSplit}, Splits: []float32{0.3, 0.7, 0.3}},
}
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
core.NewText(sp).SetText("Third")
```

## Styles

You can arrange widgets in a column (by default, split widgets are arranged in a row on wide screens and a column on compact screens):

```Go
sp := core.NewSplits(b)
sp.Styler(func(s *styles.Style) {
    s.Direction = styles.Column
})
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
```

You can arrange widgets in a row:

```Go
sp := core.NewSplits(b)
sp.Styler(func(s *styles.Style) {
    s.Direction = styles.Row
})
core.NewText(sp).SetText("First")
core.NewText(sp).SetText("Second")
```
