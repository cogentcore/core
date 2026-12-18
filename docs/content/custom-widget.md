+++
Categories = ["Concepts"]
+++

You can customize the existing [[widget]]s, and make **custom widgets** of your own, which work like the standard ones.

## Customizing widgets

Most customization does not need a new widget: you can add [[style]]rs to change how a widget looks, [[event]] handlers to change what it does, and [[update]]rs to change it as your data changes. To customize the parts of a widget (such as the [[icon]] of a [[button]]), use [[plan#addinit|AddInit]].

## Making a widget

A custom widget is a type that embeds a standard widget, usually [[frame|core.Frame]] for a widget that has other widgets in it, and defines an `Init` method, which calls the `Init` of the embedded widget and then adds the stylers, event handlers, and makers of the widget. Its fields hold its data. For example, here is a counter, with a [[text]] that shows its count and a [[button]] that increments it:

```go
// Counter is a widget with a count and a button that increments it.
type Counter struct {
	core.Frame

	// Count is the current count.
	Count int
}

func (c *Counter) Init() {
	c.Frame.Init()
	c.Styler(func(s *styles.Style) {
		s.Align.Items = styles.Center
	})
	c.Maker(func(p *tree.Plan) {
		tree.Add(p, func(w *core.Text) {
			w.Updater(func() {
				w.SetText(strconv.Itoa(c.Count))
			})
		})
		tree.Add(p, func(w *core.Button) {
			w.SetText("Increment").SetIcon(icons.Add)
			w.OnClick(func(e events.Event) {
				c.Count++
				c.Update()
			})
		})
	})
}
```

Add the widgets in a custom widget with a maker, using `tree.Add` (see [[plan]]), not with `core.New` functions in `Init`: the maker makes them again as needed when the widget is updated, and it deletes the widgets that are not in its plan.

You make a custom widget with `tree.New`, as in `tree.New[Counter](b)`. To get a `NewCounter` function and `Set` methods for its fields like those of the standard widgets, add a `//types:add` comment to the type and a `//go:generate core generate` line to the package, and run `core generate` (see [[form#generate]]).

## Drawing

A widget that draws its own content embeds [[doc:core.WidgetBase]] and defines a `Render` method, which calls the `Render` of the embedded widget (which draws its background and border) and then draws in the content box of the widget, with the painter of its [[scene]]:

```go
// Dot is a widget that draws a dot.
type Dot struct {
	core.WidgetBase
}

func (d *Dot) Init() {
	d.WidgetBase.Init()
	d.Styler(func(s *styles.Style) {
		s.Min.Set(units.Em(2))
	})
}

func (d *Dot) Render() {
	d.WidgetBase.Render()
	pc := &d.Scene.Painter
	pos := d.Geom.Pos.Content
	sz := d.Geom.Size.Actual.Content
	pc.Circle(pos.X+sz.X/2, pos.Y+sz.Y/2, min(sz.X, sz.Y)/2)
	pc.Fill.Color = colors.Scheme.Primary.Base
	pc.Draw()
}
```

For simple drawing, you can also use a [[canvas]] without making a widget.

## Value widgets

A value widget represents a value of some type, as in [[form]]s, [[table]]s, and [[bind|value binding]]. It is a [[doc:core.Value]]: a widget with a `WidgetValue` method that returns a pointer to the value that it shows, and that sends a change event when the user changes it. To use it for all of the values of your type, register it with [[doc:core.AddValueType]] (or give your type a `Widget` method, as in [[doc:core.Valuer]]). For example, here is a rating with five stars, which forms then use for every `Stars` field:

```go
// Stars is a rating from 0 to 5.
type Stars int

// StarsValue represents a [Stars] value with five star buttons.
type StarsValue struct {
	core.Frame
	Stars Stars
}

func (sv *StarsValue) WidgetValue() any { return &sv.Stars }

func (sv *StarsValue) Init() {
	sv.Frame.Init()
	sv.Maker(func(p *tree.Plan) {
		for i := range 5 {
			tree.AddAt(p, strconv.Itoa(i), func(w *core.Button) {
				w.SetType(core.ButtonAction)
				w.Updater(func() {
					if Stars(i) < sv.Stars {
						w.SetIcon(icons.StarFill)
					} else {
						w.SetIcon(icons.Star)
					}
				})
				w.OnClick(func(e events.Event) {
					sv.Stars = Stars(i + 1)
					sv.SendChange(e)
					sv.Update()
				})
			})
		}
	})
}

func init() {
	core.AddValueType[Stars, StarsValue]()
}
```

The value widgets of the standard types, such as [[doc:core.ColorButton]] and [[doc:core.KeyChordButton]], are more examples.
