+++
Categories = ["Concepts"]
+++

Apps come with the default **fonts** of [Noto Sans](https://fonts.google.com/noto/specimen/Noto+Sans) and [Roboto Mono](https://fonts.google.com/specimen/Roboto+Mono). Apps automatically use system fonts for international text and emojis, so all characters are rendered in some font if possible. You can add custom fonts to your app on all platforms.

## Styles

To specify the font used for [[text]], see [[styles#font family|font family styles]].

## Custom fonts

**Note:** after you get your custom font set up by following the steps below, see [[styles#font family|font family styles]] for how to use it.

### Google Fonts

To add a font family of [Google Fonts](https://fonts.google.com/) to your app on all platforms, run this in your app directory:

```sh
core font add "Open Sans"
```

This downloads the font files of the family, with its license, to a new folder called `opensans`, and adds a file called `opensans.go` that embeds them. For web, it adds the [[#web metrics]] of the fonts and the [[#web]] style of the family to your `core.toml` file. You can add more than one family at once, and run it again to update a family. It then prints the name to use the font with, as in `s.Font.CustomFont = "Open Sans"`.

For other fonts, follow the steps below.

### Variable fonts

Variable fonts, which have all of the weights (and often widths) of a font in one file, such as `OpenSans-VariableFont_wdth,wght.ttf`, work like the font files of each weight:

* The weight (`s.Font.Weight`) uses the weight axis of the font (`wght`), within its range.
* The width (`s.Font.Stretch`) uses its width axis (`wdth`), as in `rich.Condensed`.
* The italic style (`s.Font.Slant`) uses the italic font file if there is one, as in `OpenSans-Italic-VariableFont_wdth,wght.ttf`, or else the italic axis of the font (`ital`), or else its slant axis (`slnt`).

### Desktop and mobile

To add a custom font to your app, you need one or more `.ttf` (TrueType Font) files (`.otf` files also work), which can be [[#variable fonts]].

1. Place all of your `.ttf` files in a new folder in your app directory called `myfontname` (ex: `opensans`). You can also place the license file of your font there (ex: `OFL.txt`), as the license of most fonts requires.

2. Make a new file in your app directory called `myfontname.go` and add this code, replacing `myfontname` with your font name:

```go
//go:build !js

package main

import (
    "embed"

    "cogentcore.org/core/text/fonts"
)

//go:embed myfontname
var MyFontName embed.FS

func init() {
    fonts.AddEmbedded(MyFontName)
}
```

### Web

1. Find or make a CSS file that includes your font.

If your font is available on [Google Fonts](https://fonts.google.com/), you can click on `Get font` from the font's page, and then click on `Get embed code`. In the `Web` section under `Embed code in the &lt;head&gt; of your html`, you can find the download URL for the font as the `href` attribute of the last `&lt;link&gt;` element. Copy that URL. It should look something like this: `https://fonts.googleapis.com/css2?family=Noto+Sans:ital,wght@0,100..900;1,100..900&display=swap`

Otherwise, if your font is not on Google Fonts, you can make a CSS file with [font-face](https://developer.mozilla.org/en-US/docs/Web/CSS/@font-face) to load the font. Host that CSS file on your website or somewhere else and then copy its URL (it can be relative or absolute).

2. If you don't already have one, make a `core.toml` file in your app directory.

3. Add this somewhere in your `core.toml` file:

```toml
[Web]
  Styles = ["the_url_that_you_copied_in_step_one"]
```

On web, the browser draws the text, so the name of a custom font (`s.Font.CustomFont`) must be its `font-family` name in that CSS file, which may differ from the name of its `.ttf` files: for example, the CSS of [mononoki](https://fontlibrary.org/en/face/mononoki) names its regular face `mononokiRegular`.

### Web metrics

To get more accurate text layout on web for your custom font, you can embed the font metrics. This is not always necessary, and you only need to do this if your text is getting positioned strangely. The metrics of [[#variable fonts]] keep their axes, so they have the metrics of each weight and width.

**Note:** If your font has a small file size or load time is not an issue, you can instead just include the normal embedded fonts for [[#desktop and mobile]] on web as well (by removing the `//go:build !js` build tag), but it is more optimal to do the web metrics approach.

1. Install the `metricsonly` tool:

```sh
go install cogentcore.org/core/text/fonts/metricsonly@main
```

2. Run `metricsonly` on your `myfontname` directory:

```sh
metricsonly myfontname/*.ttf -o myfontnamejs
```

For example:

```sh
metricsonly opensans/*.ttf -o opensansjs
```

3. Make a new file in your app directory called `myfontname_js.go` and add this code, replacing `myfontname` with your font name:

```go
//go:build js

package main

import (
    "embed"

    "cogentcore.org/core/text/fonts"
)

//go:embed myfontnamejs/*.ttf
var MyFontNameJS embed.FS

func init() {
    fonts.AddEmbedded(MyFontNameJS)
}
```
