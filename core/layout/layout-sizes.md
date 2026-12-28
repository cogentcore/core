# Minimum and preferred sizes in layout

These are notes on the design of the sizes that the layout uses, for working on this package. The [layout page](../../docs/content/layout.md) of the docs describes how the layout behaves, for using it.

## The problem

If a widget has only one size from `SizeUp`, it is both the least that the widget needs and the size that it starts from. These differ for anything that wraps. Text needs only the width of its longest word, but it is best on one line when there is room. With one size, text is either too narrow, does not wrap when it should, or makes the frame that it is in scroll.

Having a minimum and a preferred size in both dimensions everywhere is complicated. CSS gets most of the benefit with less, and the layout does the same: only widths have both, and heights follow from the content at the width that a widget is given.

## The sizes

`SizeUp` sets these for each widget, in `GeomSize`:

| Field | CSS name | Meaning |
|---|---|---|
| `MinWidth` | min-content | The content overflows below this width. |
| `PrefWidth` | max-content | The width without any wrapping. |
| `Preferred` | | The `Actual` size at the end of `SizeUp`, before the parent allocates less. |

`Actual` remains the size that the widget has, and `Alloc` the size that its parent gives it. `Min` and `Max` limit both widths.

`Text.SizeUp` in core sets the widths of text. `Container.IntrinsicWidths` (`intrinsic.go`) combines those of the items of a container:

- A row has the sum of each, plus the gaps.
- A column has the largest of each.
- A wrapped row has the largest minimum, and the sum of the preferred widths.
- A grid does this per column, with items that span columns widening them evenly (`columns.go`).

A container that scrolls in width has no minimum. A widget with parts, such as a button, has the same minimum and preferred width, because its parts are laid out in its actual size, so it is not narrowed.

## The rules for widths

- A widget starts at its preferred width, and is only narrowed, toward its minimum, when there is too little room (`shrinkWidths`). `Shrink` 0 means a factor of 1.
- When the columns had to shrink to fit, their widths are final. They do not also grow, which would use cell widths from an earlier iteration.
- When the columns fit, `growWidths` grows those that grow into the width that is left. What a column cannot take beyond its `Max` goes to the others.
- A column that grows up to a `Max` starts shrinking from it, as from a flex basis. An item with `GrowsFromContent`, such as a text field, starts from its preferred width instead.
- In a column, a frame is narrowed to the width of the column even below its minimum, and its content then overflows it, as for a block in CSS. Other widgets are not narrowed below their minimum, because the text shaper would break words (`narrowTo`).
- A container is never allocated less than its own `Min`.
- Content that visibly overflows an item is carried up to the container that scrolls, which scrolls over all of it (`SizeOverflow`).
- A window or dialog that is sized to its content limits the preferred width of text to 70 characters (`contentSizingMeasure` in core). Otherwise, a long message would be as wide as the screen.

## Special cases that are still needed

These look as if the two widths should replace them, but they do not:

- **`nosz` in `FitContent`**: a wrapped row has no size of its own in `SizeUp`. Starting every wrapped row on one line changes nothing visible in most cases, but a window that is sized to its content would then be as wide as all of the items on one line.
- **`Shrink.X = 1` in htmlcore**: this is not redundant with the default factor, as `Shrink` > 0 on a wrapped row also means that it starts on one line, and on a frame that scrolls, that it starts at the width of its content.
- **`GrowWrap`**: this is only for text that is not aligned at the start, such as centered text, which is aligned within all of the available width. Removing it needs the shaper to align lines within a given width, instead of that of the widest line.
- **`GrowExtra`** (`childSpace`): the items of a container that does not grow only grow within its actual size, while other items, such as `GrowWrap` text, get all of the extra allocation.
- **`Preferred` in toolbars**: a toolbar counts the items that grow at this size, not at the size that they grew to, to decide which items go in the overflow menu.

The `Max` of 40ch of text fields is not needed for the layout to work. It keeps a text field from growing across a whole form or window, and is a choice of design.

## Changing the layout

Small changes in the order of the steps, or in rounding, move pixels in many places. The tests that are most likely to show a problem are:

- the unit tests here, on plain numbers;
- `TestLayout*` in `core/layout_test.go`, which test one behavior each, and compare images;
- the snapshots and the comparisons of real pages in htmlcore, which are the only tests of some cases, such as wrapping text again when its width changes in a late iteration.
