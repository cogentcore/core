+++
Categories = ["Concepts"]
+++

Cogent Core can **translate** the text of an [[app]] to the language of the user, which is that of the system by default, and can be set in the Appearance [[settings]].

You write the text of your app in English, as usual, and [[widget]]s display its translation when there is one:

```Go
core.NewButton(b).SetText("Save") // displays Speichern in German
```

The text of a widget (`Text`, `Tooltip`, `Placeholder`) stays in English in your code, so nothing else depends on the language. Widgets that display data are not translated: see [[abilities#translate]].

## Text with values

Text that is built from parts can only be translated as a whole sentence, because the order of the words depends on the language. Use `translate.Sprintf`, and `translate.Plural` for a number of things, as languages have different plural forms:

```go
core.MessageSnackbar(b, translate.Sprintf("Saved %s", filename))
core.MessageSnackbar(b, translate.Plural(n, "%d file deleted", "%d files deleted", n))
```

This text is translated when it is built, so for a widget that stays on the screen, set it in an [[update|Updater]].

Text that is in a variable before a widget displays it is translated as usual, but `core translate` (see below) does not find it there, so mark it: `msg := translate.Mark("Not found")`.

## Labels of values and functions

The labels and tooltips that widgets make from your code are translated too: the fields of the structs in [[form]]s and [[table]]s, the values of enums, and the functions of [[func button]]s, with their documentation. `core translate` collects them for the types and functions that your app uses in this way.

## Making translations

Run this in the directory of your app to collect its text and make a file for German:

```sh
core translate de
```

This makes a `translations` package with a file for each language, which your app needs to import:

```go
import _ "example.com/myapp/translations"
```

Fill in the `Text` of each message in the file, with a `Status` of `draft`, or `reviewed` when someone who knows the language has checked it. Run `core translate` again whenever the text of your app changes: it adds the new text to all of the files, and marks the translations that are no longer used. Use `core translate -built` to list the text in your app that is built from parts without the functions above.

The text of Cogent Core itself is translated in the same way, in its own files. It has translations for 30 languages: Arabic, Brazilian Portuguese, Chinese (simplified and traditional), Czech, Danish, Dutch, Finnish, French, German, Greek, Hebrew, Hindi, Hungarian, Indonesian, Italian, Japanese, Korean, Norwegian, Persian, Polish, Romanian, Russian, Spanish, Swedish, Thai, Turkish, Ukrainian, Urdu, and Vietnamese. They are drafts that need review by people who know the languages well: corrections and new languages are welcome, in `docs/translations`.

## Languages written from right to left

In languages such as Arabic and Hebrew, the whole app is laid out from the right: rows start on the right, and the left and right sides of the `Padding`, `Margin`, and `Border` of each widget are exchanged, as are arrow icons and the left and right arrow keys. You do not need to do anything for this.

Content that has its own direction, such as code, sets it in a [[style]]r. The widgets for editing code, HTML, and the pages of [[content]] already do:

```Go
fr := core.NewFrame(b)
fr.Styler(func(s *styles.Style) {
    s.Text.Direction = rich.RTL
})
core.NewButton(fr).SetText("First")
core.NewButton(fr).SetText("Second")
core.NewTextField(fr).SetText("שלום")
```

## Downloading translations

By default, your app includes the translations for all of the languages. To only have the one that the user needs, which the app then downloads, put the files on a website, and set its URL in the `core.toml` file of your app:

```toml
[Translate]
  URL = "https://example.com/myapp/translations"
```

`core translate` then makes the `translations` package with a call of [[doc:base/translate.AddURL]] instead of the files. The website of your app itself can have them, if you build it with `core build js`:

```toml
[Web]
  Files = ["translations/*.json"]
```

The app downloads the file for the language of the user in the background when it starts, or when the user selects another language, and then updates its windows. On desktop, it saves the file in the cache directory of the user, so the next time it is there from the start, also without a network connection, and it gets a new one after a week, so better translations reach the users without a new version of the app.

Cogent Core gets its own translations in this way, from this website. As with all of the standard [[icons#choosing icons|icons]], the browser downloads them on web, and `curl` (or `wget`) on desktop, and on mobile the app must import the [[doc:base/fetch/httpfetch]] package.

To include all of the translations, those of Cogent Core too, build the app with the `embedtranslations` build tag. This is also how to try new translations that are not on the website yet:

```sh
go run -tags embedtranslations .
```

## Downloading other files

The [[doc:base/fetch]] package, which does this, can get other files that you do not want to include in your app. Call it in a goroutine:

```go
f := fetch.File{URL: "https://example.com/myapp/data.json", Cache: "My App/data.json", MaxAge: 24 * time.Hour}
b, err := f.Get()
```

## Different translations of the same text

If a word has different translations in different places, add a message with the same `Source` and a `Context`, which is the directory or the file of the code that it is for:

```json
{"Source": "Open", "Text": "Öffnen", "Status": "reviewed"},
{"Source": "Open", "Context": "door/state.go", "Text": "Offen", "Status": "reviewed"}
```

The file is known for widgets added with `tree.Add` in a [[plan]], and for all of the widgets in them.

## Testing

Select the Test language in the settings to display all of the text that can be translated with accents, in brackets, and longer than in English, as many translations are. Text that is displayed as usual cannot be translated yet, and text that does not fit is easy to see.
