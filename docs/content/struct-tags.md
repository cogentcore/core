+++
Categories = ["Concepts"]
+++

A cheat sheet of all possible **struct tags** and their meanings. See the linked pages for further explanations with examples.

* `edit:"-"` — prevent users from editing a field in a [[form]] or [[table]]
* `tab:"-"` — skip a field in a [[form]] when moving the focus with Tab and Shift+Tab (it can still be clicked)
* `label:"{Label}"` — change the label text for a field in a [[form]] or [[table]]
* `default:"{value}"` — specify a default value for a field in a [[form]], [[cli]], or [[settings]]
* `set:"-"` — do not [[generate]] a [[generate#setter]]
* `save:"-"` — do not save a field in [[settings]]
* `json:"-"`, `xml:"-"`, `toml:"-"` — do not save/load a field with JSON/XML/TOML
* `copier:"-"` — do not copy a field when copying/cloning a widget
* `min:"{number}"`, `max:"{number}"`, `step:"{number}"` — customize the min/max/step of a [[spinner]] or [[slider]]
* `min:"{duration}"`, `max:"{duration}"`, `step:"{duration}"` — customize the min/max/step of a [[time picker#duration input]], as `1h30m` or a number of seconds
* `min:"{time}"`, `max:"{time}"` — customize the earliest/latest time of a [[time picker#time input]], as a date (`2006-01-02`), a date and time (`2006-01-02 15:04`), or a time of day (`15:04`)
* `width:"{number}"`, `height:"{number}"`, `max-width:"{number}"`, `max-height:"{number}"` — specifies the size of the field's value widget in a [[form]] or [[table]], setting the [[styles#min]] (no prefix) or [[styles#max]] width in `Ch` (chars) or height in `Em` (font height units).
* `grow:"{number}"`, `grow-y:"{number}"` — specifies the [[styles#grow]] factor for the field's value widget in the X or Y dimension.
* `new-window:"+"` — causes a struct field in a [[form]] or [[table]] to open in a new popup dialog window by default, instead of requiring a `Shift` key to do so. The default is to open a full window dialog (see [[dialog#types|dialog types]]).
* `drag-moves:"+"` — causes dragging the rows of the [[list]] or [[table]] that a slice field in a [[form]] or [[table]] opens to move them by default, instead of copying them, which otherwise requires the `Shift` key; `Shift` then copies them.
* `display` — customize the appearance of a field in a [[form]] or [[table]]
    - `display:"-"` — hide a field
    - `display:"add-fields"` — expand subfields in a [[form]]
    - `display:"{inline|no-inline}"` — display a slice/map/struct inline or not inline
    - `display:"{switch-type}"` — customize the type of a [[switch]]
    - `display:"{date|time}"` — only display the date or time of a [[time picker#time input]]
* `filepicker` — customize the [[file picker#file button]] of a [[doc:core.Filename]] field
    - `filepicker:"folder"` — select a folder instead of a file
    - `filepicker:"all"` — show all of the files at first, instead of only those with the extension of the current file
    - `filepicker:"save"` — choose a file to save to, which can be a new one, asking whether to overwrite an existing file
* `extension:"{.ext,...}"` — show only the files with the given extensions (and the folders) in the [[file picker#file button]] of a [[doc:core.Filename]] field
* `table` — override the value of `display` in a [[table]]
    - `table:"-"` — hide a column in a [[table]]
    - `table:"+"` — show a column in a [[table]]
