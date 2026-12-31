+++
Categories = ["Resources"]
+++

Cogent Core provides all of the more than 4,000 **icons** of [Material Design Symbols](https://fonts.google.com/icons), each in an outlined and a filled version, sourced through [marella/material-symbols](https://github.com/marella/material-symbols). See [[icon]] for information about the icon widget and how to use icons.

Icons are represented directly as an SVG string. To reduce binary size, only the icons your app actually uses are included.

## All icons

This shows all of the standard icons, which are only downloaded (0.8 MB) when you click on the button. Click on an icon to copy its name.

<all-icons>
</all-icons>

## Choosing icons

Users can choose an icon for an [[doc:icons.Icon]] value, as in [[form]]s and [[settings]], with an icon button that opens a dialog with the icons that the app has used. The first time it is opened, it also gets all of the standard icons from this website, which can then be searched by name ([[doc:icons.All]]). On web, the browser downloads them, and on desktop, `curl` (or `wget`), so that apps do not include an HTTP client, which adds several megabytes. On desktop, they are saved in the cache directory of the user, so they are only downloaded again after a month. On mobile, they are only downloaded if the app imports the [[doc:base/fetch/httpfetch]] package, which uses the HTTP client of Go:

```go
import _ "cogentcore.org/core/base/fetch/httpfetch"
```

```Go
core.NewIconButton(b).SetIcon(icons.Home)
```

## Custom icons

Because an icon is just an SVG string, it is easy to add custom icons. If you just have one or two, you can manually embed the SVG data:

```go
import (
	_ "embed"
)

//go:embed myIcon.svg
var myIcon string
```

And then use it like this:

```go
core.NewButton(b).SetIcon(icons.Icon(myIcon))
```

### Icongen

If you have more icons, you can use icongen, a part of the [[generate]] tool. Custom icons are typically placed in a `cicons` (custom icons) directory. In it, you can add all of your custom SVG icon files and an `icons.go` file with the following code:

```go
package cicons

//go:generate core generate -icons .
```

Then, once you run `go generate`, you can access your icons through your cicons package, where icon names are automatically transformed into CamelCase:

```go
core.NewButton(b).SetIcon(cicons.MyIconName)
```

### Image icons

Although only SVG files are supported for icons, you can easily embed a bitmap image file in an SVG file. Cogent Core provides an `svg` command line tool that can do this for you. To install it, run:

```sh
go install cogentcore.org/core/svg/cmd/svg@main
```

Then, to embed an image into an svg file, run:

```sh
svg embed-image my-image.png
```

This will create a file called `my-image.svg` that has the image embedded into it. Then, you can use that SVG file as an icon as described above.

