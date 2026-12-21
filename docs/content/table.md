+++
Categories = ["Widgets"]
+++

A **table** is a [[widget]] that allows you to display a slice of structs to users as a table and have them edit it ([[doc:core.Table]]). Users can use [[context menu]]s and [[events#drag-and-drop]] to add, remove, and move rows. Also, users can sort the table by clicking on the headers of columns, which goes through up, down, and not sorted, and sort it by more than one column by shift (or command) clicking on the headers of the other columns.

For a slice of non-structs, use a [[list]] instead. For a single struct, use a [[form]]. For a map, use a [[keyed list]]. For a nested tree, use a [[tree]], and for a tree of structs, use a [[tree table]].

Sorting does not change the slice: the rows show its items in their sorted order, and in the order of the slice when the table is not sorted. The selection is of items, so [[doc:core.ListBase.SelectedIndex]] and [[doc:core.ListBase.SelectedIndexes]] are their indexes in the slice, which is what you use to get them, as is the case for all of the methods with `Index` in their names. A **slice row** is the position of an item as shown, which [[doc:core.ListBase.SliceIndex]] and [[doc:core.ListBase.SliceRow]] convert to and from its index.

Users can also set the width of a column by dragging the handle after its header, and double click the handle to make it automatic again. These widths are in `Table.ColumnWidths`, which you can save and restore, and changing them sends a [[events#change]] event.

## Properties

You can make a table from any pointer to a slice of structs:

```Go
type language struct {
    Name   string
    Rating int
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

You can prevent users from editing a table:

```Go
type language struct {
    Name   string
    Rating int
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}}).SetReadOnly(true)
```

## Events

You can detect when a user [[events#change]]s the value of a table:

```Go
type language struct {
    Name   string
    Rating int
}
sl := []language{{"Go", 10}, {"Python", 5}}
core.NewTable(b).SetSlice(&sl).OnChange(func(e events.Event) {
    core.MessageSnackbar(b, fmt.Sprintf("Languages: %v", sl))
})
```

You can get the selected item when the user selects a row, as by clicking on it, with its index in the slice, which is not its row when the table is sorted:

```Go
type language struct {
    Name   string
    Rating int
}
sl := []language{{"Go", 10}, {"Python", 5}}
tb := core.NewTable(b).SetSlice(&sl)
tb.OnSelect(func(e events.Event) {
    if i := tb.SelectedIndex(); i >= 0 {
        core.MessageSnackbar(b, "Selected "+sl[i].Name)
    }
})
```

## Struct tags

*See [[struct tags]] for a concise overview of all struct tags.*

You can hide certain columns from the user:

```Go
type language struct {
    Name   string
    Rating int `display:"-"`
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

You can also use the `table` struct tag, which overrides the `display` struct tag. This allows you to have a struct field displayed in a form but not a table, or vice versa:

```Go
type language struct {
    Name   string
    Rating int `display:"-" table:"+"`
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

You can prevent the user from editing certain columns:

```Go
type language struct {
    Name   string `edit:"-"`
    Rating int
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

You can change the label of a column:

```Go
type language struct {
    Name   string
    Rating int `label:"Score"`
}
core.NewTable(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

## Column headers

You can set the text, icon, and tooltip of the header of each column with a function, which is called after they are set from the field, as for an icon instead of the label of a narrow column (whose label stays in the tooltip):

```Go
type email struct {
    Subject     string
    Attachments int
}
core.NewTable(b).SetHeaderFunc(func(field reflect.StructField, header *core.Button) {
    if field.Name == "Attachments" {
        header.SetIcon(icons.AttachFile).SetText("")
    }
}).SetSlice(&[]email{{"Hello", 1}, {"Lunch?", 0}})
```

The function is also how to show the labels in the language of the user. The table calls it again whenever it is updated:

```Go
type language struct {
    Name   string `label:"lang_name"`
    Rating int
}
labels := map[string]string{"lang_name": "Nom", "Rating": "Note"}
core.NewTable(b).SetHeaderFunc(func(field reflect.StructField, header *core.Button) {
    key := field.Name
    if lbl, ok := field.Tag.Lookup("label"); ok {
        key = lbl
    }
    if tr, ok := labels[key]; ok {
        header.SetText(tr)
    }
}).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

## List button

You can make a [[button]] that opens a [[dialog]] with a table:

```Go
type language struct {
    Name   string
    Rating int
}
core.NewListButton(b).SetSlice(&[]language{{"Go", 10}, {"Python", 5}})
```

## Generate

You can make it so that the documentation comments for struct fields are used as [[tooltip]]s for the column headers and value widgets of a table by adding the type to [[generate#types]] and running [[generate]]:

```go
// Add this once per package:
//go:generate core generate

// Add types:add for every type you want the documentation for:
type language struct { //types:add

    // This comment will be displayed in the tooltip for this field
    Name string
}
```
