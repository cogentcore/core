+++
Categories = ["Widgets"]
+++

**Text** is a [[widget]] that can display many kinds of text ([[doc:core.Text]]).

You can render plain text:

```Go
core.NewText(b).SetText("Hello, world!")
```

You can render long text, which will automatically wrap by default:

```Go
core.NewText(b).SetText("This is a very long sentence that demonstrates how text content will overflow onto multiple lines when the size of the text exceeds the size of its surrounding container; text widgets are customizable widget that Cogent Core provides, allowing you to display many kinds of text")
```

You can use HTML formatting in text:

```Go
core.NewText(b).SetText(`<b>You</b> can use <i>HTML</i> <u>formatting</u> inside of <b><i><u>Cogent Core</u></i></b> text, including <span style="color:red;background-color:yellow">custom styling</span> and <a href="https://example.com">links</a>`)
```

## Styles

You can use one of the 15 preset text types to customize the appearance of text:

```Go
core.NewText(b).SetType(core.TextHeadlineMedium).SetText("Hello, world!")
```

You can also use a [[style]]r to further customize the appearance of text (see [[styles#text|text styles]] for more details):

```Go
core.NewText(b).SetText("Hello,\n\tworld!").Styler(func(s *styles.Style) {
    s.Font.Size.Dp(21)
    s.Font.Weight = rich.Bold
    s.Font.Slant = rich.Italic
    s.Font.SetDecoration(rich.Underline, rich.LineThrough)
    s.Text.WhiteSpace = text.WhiteSpacePre
    s.Color = colors.Scheme.Success.Base
    s.Font.Family = rich.Monospace
})
```

The `Type` of text provides predefined size values according to the Material 3 standards, with the default being `TextBodyLarge`:

```Go
	for _, typ := range core.TextTypesValues() {
		s := strcase.ToSentence(typ.String())
		core.NewText(b).SetType(typ).SetText(s)
	}
```


## Dynamic text updating

When you change the text of a text widget often, as in a status display or a counter, you can call `UpdateRender` instead of `Update`, which renders the new text without a new layout of the whole scene, so it is much faster (see [[async]] for updating from another goroutine). However, the text only gets the space that it was given in the last layout: by default, just what its text needed then, even if its parent has more room. So if the new text may be longer, you need to reserve the space for it with a minimum size in a [[style]]r:

```Go
tx := core.NewText(b).SetText("Count: 0")
tx.Styler(func(s *styles.Style) {
    s.Min.X.Ch(20) // room for the longer counts, without a new layout
})
n := 0
core.NewButton(b).SetText("Count").OnClick(func(e events.Event) {
    n += 1234
    tx.SetText(fmt.Sprintf("Count: %d", n)).UpdateRender()
})
```

If you can't know how much space the text will need, call `Update` instead, which lays it out again.
