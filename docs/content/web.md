+++
Categories = ["Platforms"]
+++

To build or run (on http://localhost:8080) for the web use one of the two  following platforms for `core build` or `core run` commands: 

* `js`: compiles to JavaScript (via TypeScript) with [GoScript](https://github.com/s4wave/goscript).

* `wasm`: compiles the to WebAssembly using the standard Go wasm complier.

The `js` platform installs GoScript and [bun](https://bun.sh) automatically if they are not already installed. We recommend `js`, which is what this website uses: it produces smaller load-time bundles, and allows considerably greater flexibility, because the result is entirely a native JS app.

Note: `core run wasm` and `core run js` are mainly used for serving an app locally for testing; to deploy an app on the web, you can use `core build wasm` or `core build js` and a static site host (here is an [example](https://github.com/cogentcore/cogentcore.github.io/blob/main/.github/workflows/core.yml) using GitHub Pages).

## Getting data from a server

An app on the web is a set of static files, but it can get data from any server, with `net/http` as on other platforms: you host the app on a static site host and run your own server for the data, which keeps private data on that server. The server must allow requests from the origin of the app with [CORS](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CORS). The [backend example](https://github.com/cogentcore/core/tree/main/examples/backend) has a server that serves the public columns of a CSV file and an app that shows them in a [[table]], updated when the file changes.

## Web index preview page

When building for web, the `core` tool generates an `index.html` file that loads the app. While the app is loading, it shows a preview of the app, which is automatically pre-rendered as HTML at build time. This preview is also what search engines and social media sites see.

You can replace that automatic preview with your own content by making an `index.html` or `index.md` file (converted from markdown) in your app directory. If both exist, `index.html` is used. These files specify the body content, and are imported within a page that loads the app and sets default styles. Do not include `&lt;html&gt;`, `&lt;head&gt;`, or `&lt;body&gt;` elements.

You can include a `&lt;script&gt;` element in your index page, and it will run, but note that the entire loader element is removed as soon as the app finishes its first render. Anything that the script registered, such as a timer or an event listener, keeps running after that, so it must clean up after itself.

## Link previews

Social networks and messaging apps (such as Slack, Discord, X, LinkedIn, and iMessage) show a preview card for a link to a website, with the title, description, and image of the page, which they read from its [Open Graph](https://ogp.me) meta tags. The `core` tool writes those tags in each page, from the name and description (`About`) of the app, and for [[content]] apps, from the name and the start of each page.

The URLs of the image and the page in those tags must be absolute, so set the public URL of the website in the `[Web]` section of `core.toml`:

```toml
[Web]
  URL = "https://example.com/myapp"
```

The image of a page is the `Image` in its front matter, or else the first image in it (except SVG images, which social networks do not show), or else the `Image` of the `[Web]` section of `core.toml`, which should be about 1200×630 pixels. If none of those exist and `URL` is set, the `core` tool generates a preview card image for the page, with the icon and name of the app, and the title and description of the page. Otherwise, the image is the icon of the app, shown as a small square.

## Content websites

**Cogent [[Content]]** is a [[widget]] for creating content-focused sites consisting of Markdown, HTML, and interactive Go code that users can edit and run dynamically on the web (via the [[mvm]] Go interpreter). This website that you are reading right now is made entirely using content.

To support indexing (SEO), previews, and even static standalone websites without any Go-based code, each content page is pre-rendered as its own HTML page, along with navigation trees for the table of contents and categories and a search of the names and text of the pages, which use [Vue.js](https://vuejs.org) and closely replicate the content app. Math is rendered with [KaTeX](https://katex.org). Code blocks are shown with syntax highlighting, but interactive Go examples are not run, so their resulting widgets are not shown. Any non-page files in the content directory, such as images, are copied into the website. These pages are shown while the app is loading, and they are what search engines see.

You can also build a freestanding website that consists only of these static HTML pages, without any corresponding Go-driven app, using `core build wasm -htmlonly`. The pages are the same, except that they do not load the app.

### Code blocks of content apps

In a [[content]] app, a `Go` (or `Goal` ) code block in a page is an interactive example: the page shows the code in a text editor and runs it, showing the widgets that it makes below it. `core build`, `core run`, `core install`, `core pack`, and `core generate` compile these code blocks into the app: they write a `contentcode_gen.go` file to the main package of the app with a Go function for each code block, and the page runs that function directly, without an interpreter, on all platforms (on `js`, GoScript compiles it with the rest of the app). This is faster, and the code blocks are type checked at build time.

This happens automatically for any main package that imports the content package and embeds a directory of markdown files. The generated file records a hash of the code blocks, the options, and the `go.mod` file of the app, and nothing is done if that hash has not changed, so this only takes time (a few seconds) after you change a code block. You should commit the generated file, so that `go build` and `go run` also work.

Code blocks are written as before: a list of statements that use the parent widget `b` and the Cogent Core packages without importing them, or a program with a `main` function. Unused variables are allowed. A code block that does not compile is left out and listed at the end of the generated file, and the command prints its errors at their place in the markdown file (such as `content/button.md:15:25: undefined: x`). The code blocks can only be compiled if the rest of the app compiles, so `core generate` fails with the errors of the app if it does not.

When someone edits a code block, the edited code runs in the [mvm](https://github.com/cogentcore/mvm) Go interpreter if the app includes it, by importing `cogentcore.org/core/mvmcore`; otherwise, edited code can not run. On the `js` platform, you can load the interpreter only when code is first edited, so that it does not slow down the startup of the app: instead of importing `mvmcore` for its side effects, set `content.BindTextEditor = mvmcore.BindTextEditor` in an `init` function of the app, and add `DeferredFunctions = ["cogentcore.org/core/mvmcore.BindTextEditor"]` to the `[Web]` section of `core.toml`. This website does that.

### Goal code blocks

`Goal` code blocks, written in [Goal](https://cogentcore.org/lab/goal), are compiled too, if the module of the app requires [Cogent Lab](https://cogentcore.org/lab), whose Goal transpiler turns them into Go (otherwise, the command says so, and they run in the Goal interpreter, if the app includes it). As in the Goal interpreter, the Goal code blocks of a page run in order and share their variables: a block can use the variables and functions of the blocks before it on its page. Goal code can use the Cogent Lab packages (`tensor`, `plot`, `matrix`, ...) without importing them. A page is compiled up to its first Goal code block that does not compile; that block and the ones after it run in the Goal interpreter, if the app includes it.

The Goal interpreter of edited code is `mvmlab.BindTextEditor` (`cogentcore.org/lab/mvmlab`), or that of another package that adds more symbols to it. As for Go, set `content.BindTextEditor` to it in an `init` function and add it to `DeferredFunctions` in the `[Web]` section of `core.toml` (for example `DeferredFunctions = ["cogentcore.org/lab/mvmlab.BindTextEditor"]`), so that `js` builds load it when code is first edited.

### Options

Options for compiling code blocks go in the `[ContentCode]` section of `core.toml`:

```toml
[ContentCode]
  # other packages that code blocks use without importing them (path or name=path)
  Imports = ["github.com/me/sim/wavesim"]
  # whether Goal math mode records its variables in tensorfs, as mvmlab does
  # (on by default; turn it off if the Goal interpreter of the app does not)
  GoalRecord = false
  # pages whose code blocks run in the interpreter instead of being compiled
  # (markdown files in the content directory, with or without .md; wildcards ok)
  Interpret = ["channel-plots"]
```

Code that few pages use, such as that of interactive plots on one page, can be kept out of the startup of a `js` app with `Interpret`: the code blocks of those pages are not compiled into the app, so they run in the interpreter, which is then loaded (as a deferred function, with the packages that the code uses) only when one of those pages is shown.

If you prefer `go generate`, you can add `//go:generate go run cogentcore.org/core/content/cmd/contentcode` to the main package of the app instead; the `core` tool then uses the same arguments (such as `-o` for the output file, `-import name=path` for other packages that code blocks use without importing them, `-interpret page` for pages whose code blocks run in the interpreter, or `-goal-record=false`), together with the options of `core.toml`.


