+++
Categories = ["Widgets"]
+++

A **file picker** is a [[widget]] for selecting files ([[doc:core.FilePicker]]). It supports sorting, navigation, searching, favorites, and history.

For a nested filesystem tree, use a [[file tree]] instead.

## Properties

You can make a file picker:

```Go
core.NewFilePicker(b)
```

You can set the starting file of a file picker:

```Go
core.NewFilePicker(b).SetFilename(core.TheApp.DataDir())
```

Files and folders whose names start with a dot are hidden. The **Show all** switch in the toolbar of a file picker [[dialog]] shows them, and the files without the extensions: those set, or else that of the selected file, if any.

You can show only the files with certain extensions, along with the folders:

```Go
core.NewFilePicker(b).SetExtensions(".png, .jpg")
```

You can make a file picker select a folder instead of a file, which only shows the folders:

```Go
core.NewFilePicker(b).SetSelectDirs(true)
```

You can choose which files are shown with any function:

```Go
core.NewFilePicker(b).SetFilterer(func(fp *core.FilePicker, fi *fileinfo.FileInfo) bool {
    return fi.IsDir() || fi.Size > 1000
})
```

## Events

You can detect when a user selects a file:

```Go
fp := core.NewFilePicker(b)
fp.OnSelect(func(e events.Event) {
    core.MessageSnackbar(fp, fp.SelectedFile())
})
```

## File button

You can make a [[button]] that opens a file picker [[dialog]]:

```Go
core.NewFileButton(b)
```

You can detect when a user selects a file using the dialog:

```Go
fb := core.NewFileButton(b)
fb.OnChange(func(e events.Event) {
    core.MessageSnackbar(fb, fb.Filename)
})
```

You can show only the files with certain extensions in the dialog:

```Go
core.NewFileButton(b).SetExtensions(".png, .jpg")
```

You can configure the file picker of the dialog in any way, such as to select a folder, and add widgets to its toolbar:

```Go
fb := core.NewFileButton(b)
fb.SetConfigFunc(func(fp *core.FilePicker) {
    fp.SetSelectDirs(true)
    fp.ToolbarMaker(func(p *tree.Plan) {
        tree.Add(p, func(w *core.Button) {
            w.SetText("Home").SetIcon(icons.Home)
            w.OnClick(func(e events.Event) {
                fp.SetFilename(core.TheApp.DataDir() + "/")
                fp.Update()
            })
        })
    })
})
```

You can make the dialog choose a file to save to, which can be a new one, asking whether to overwrite an existing file:

```Go
core.NewFileButton(b).SetSaveMode(true).SetExtensions(".json")
```

You can make it select a folder:

```Go
core.NewFileButton(b).SetSelectDirs(true)
```

In a [[form]], the `filepicker:"save"`, `filepicker:"folder"`, `filepicker:"all"` and `extension:".json"` [[struct tags]] of a [[doc:core.Filename]] field do the same.
