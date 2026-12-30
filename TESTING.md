# Testing

## Running the tests

The CI (`.github/workflows/go.yml`) runs all of the packages that build on Linux:

```sh
go test -short ./...
```

On the CI, Mesa's software GPU (lavapipe) is installed for the tests of `gpu` and `xyz`, and the tests run in an Xvfb display. The desktop driver is tested first in a display of its own, which no other test process uses. The tests that need a GPU call `gpu.SkipIfNoGPU(t)`, which skips them on a machine without a GPU adapter, unless `CORE_REQUIRE_GPU` is set (as on the CI), which makes them fail instead.

The `video` tests need FFmpeg (see go-astiav), which the CI builds.

The coverage report of the CI leaves out generated code: the files with the standard `// Code generated ... DO NOT EDIT.` header (as `enumgen.go` and `typegen.go`).

## Widget tests

Widget tests make a body, and assert its rendered image with `core.AssertRender`, optionally after functions that interact with it, each of which is followed by the handling of all of the events that it causes:

```go
b := core.NewBody()
tf := core.NewTextField(b)
core.AssertRender(t, b, "text-field/typed", core.Locked(b, func() {
	tf.SetFocus()
	core.TypeText(tf, "hello")
	core.SendKeyFunction(tf, keymap.WordLeft)
	core.SendKey(tf, 0, key.CodeRightArrow, key.Shift)
}))
```

- `core.Locked(b, fun)` calls `fun` with the AsyncLock of the body held, which is needed to change widgets from a test.
- `core.SendKey` sends a key chord with modifier flags, `core.TypeText` types text, and `core.SendKeyFunction` sends the key chord of a key function in the active key map, so that tests do not depend on the platform.
- `core.RenderImage` is the rendering part of `AssertRender`, for tests that check things other than the image.
- `core.Popups(b)` returns the scenes of the menus and other popups open over a body, `core.TopScene(b)` returns the scene on top in its window (a popup, or else a dialog in the window, or the window), and `core.ButtonByText(w, text)` finds a button in one, so that a test can click it.
- `core.DragMouse(b, from, to)` drags the mouse through the events of the window, as a real mouse does, for drag and drop and sliding (called without the lock held).
- The offscreen driver has an in-memory clipboard, so copy and paste can be tested.

To see the widgets of a test in a real window with the inspector, as for debugging a layout, set `CORE_TEST_INSPECT` and choose the test with `-run`: the test continues when the window is closed, and images are not compared. The packages with widget tests have `func TestMain(m *testing.M) { core.RunTests(m) }` (in `main_test.go`), which runs the main loop that the windows need.

```sh
CORE_TEST_INSPECT=1 go test -run TestName ./core/
```

See also the [tests page](https://cogentcore.org/core/tests) of the docs.

## Test images

The images of the tests are in the `testdata` directories of the packages, and are not in the repository, except for some that are (as the snapshots of htmlcore). The CI keeps its images as an artifact. A test with a new image saves it on its first run.

To update the images after a change to rendering, run the tests with the `update` build tag. Images with exactly the same pixels are kept as they are.

```sh
go test -tags update -run TestName ./core/
```

## Platforms

The tests above run on the desktop platforms. Others are run locally, when working on those areas:

- web: `core test js ./...` runs the tests compiled to JavaScript by goscript, with the build tags and overrides of `core build js`, of the packages that opt in with a `//core:js-test` line in one of their test files (`core test js` in a package directory runs its tests whether or not it has one). They run in bun, or in Chrome for the packages whose line says `browser`, as core, which has its own test images in testdata/js. Each of these is also compared with the image of the other platforms in testdata, if there is one, in a window of the same size, with tolerances for how the browser draws text and edges, so run the native tests first to have those images. The options of the line (see `goscript.Directive`) also include `skip-typecheck`, which mvmcore uses, as the mvm interpreter has type errors in its compiled code that do not affect what it does (`core build js` does not type check). `core test js` installs the tools first if needed, as `core setup -js` does: goscript, bun, and tsrs, which type checks the compiled code. Tests that the web cannot do call `goscript.Skip`. `-run`, `-bench`, and `-v` work as for go test.
- iOS and Android: `core run iossimulator` and `core run android` run an app in the simulator or emulator.
- The desktop driver (`system/driver/desktop`) has tests for each desktop platform, with build tags (`desktop_darwin_test.go`, `desktop_unix_test.go` for Linux and the BSDs, `desktop_windows_test.go`, and the shared `desktop_test.go`), whose `TestMain` runs the main loop on the main thread:
  - macOS: `go test -short ./system/...` opens a real window, and does a clipboard round trip that restores the clipboard.
  - Linux: `xvfb-run -a go test -short ./system/... ./video/...` (as on the CI), or with a real X or Wayland session. The window and clipboard tests skip without `DISPLAY` or `WAYLAND_DISPLAY`, and the clipboard test only runs with `CI` set (the X11 clipboard cannot tell whether it is safe to overwrite).
  - Windows: `go test -short ./system/...` in a VM. Set `CORE_NO_GUI_TESTS=1` when running over ssh or in a service, which skips the window tests.
