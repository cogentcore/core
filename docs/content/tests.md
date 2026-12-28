+++
Categories = ["Developers"]
+++

**Tests** of Cogent Core [[widget]]s and [[app]]s are normal Go tests, run with `go test`, which render widgets offscreen (without a window on the screen) and compare their images with saved images. The tests of the Cogent Core repository itself are run on the CI for every pull request; see also [TESTING.md](https://github.com/cogentcore/core/blob/main/TESTING.md) for the details of running them on each platform.

## Widget tests

A widget test makes a [[body]], adds the widgets to test to it, and asserts its rendered image with `core.AssertRender`:

```go
func TestButton(t *testing.T) {
	b := core.NewBody()
	core.NewButton(b).SetText("Hello")
	core.AssertRender(t, b, "button/hello")
}
```

`AssertRender` shows the body in a new offscreen window, waits until all of its events have been handled and it is rendered, compares its image with `testdata/button/hello.png`, and closes the window.

It also takes functions to call after the window is shown, which interact with the widgets. All of the events that each one causes are handled before the next one is called, and before the image is taken. Changing widgets from a test, outside of the event loop, needs the lock of their window, which `core.Locked` holds while calling a function:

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

Other helpers for tests in the `core` package:

- `core.RenderImage` is the rendering part of `AssertRender`: it returns the image instead of comparing it, for tests that check other things, such as the state of the widgets after the functions, or particular pixels.
- `core.TypeText` types text into a widget, `core.SendKey` sends a key chord with modifiers, and `core.SendKeyFunction` sends the key chord of a [[keymaps|key function]] in the active key map, so that tests do not depend on the platform.
- `core.DragMouse` drags the mouse from one point to another through the events of the window, as a real mouse does, for drag and drop and sliders. It is called without the lock held.
- `core.Popups` returns the scenes of the menus and other popups open over a body, `core.TopScene` returns the scene on top in its window, and `core.ButtonByText` finds a button in one, so that a test can click it.
- `core.TrackWindows` closes the windows that a test opens, such as dialogs in new windows: `defer core.TrackWindows()()`.
- The offscreen driver has an in-memory clipboard, so copy and paste can be tested.

Images that are not of widgets, such as those of `paint` and `svg`, are compared with `imagex.Assert`, which `AssertRender` uses. The tests that need a GPU, such as those of `gpu` and [[xyz]], call `gpu.SkipIfNoGPU(t)`.

## Test images

The saved images of the tests are in the `testdata` directories of the packages, and they are **not** in the repository (with a few exceptions, such as the snapshots of `htmlcore`). They depend on the fonts and rendering of the machine they are made on, so each machine keeps its own:

- A test whose image does not exist yet saves it, and passes. So the first run of the tests on a machine makes its images, and later runs compare with them.
- When an image is not the same (within a small tolerance of color differences), the test fails, and saves the new image next to the saved one with a `.fail.png` extension, and an image of the differences with `.diff.png`, so that you can look at what changed.
- When a change to rendering is intended, update the saved images by running the tests with the `update` build tag. Images with exactly the same pixels are kept as they are, and the `.fail.png` and `.diff.png` images are removed. The `CORE_UPDATE_TESTDATA=true` environment variable does the same, and `imagex.UpdateTestImagesFor(t)` does it for one test.

```sh
go test -tags update -run TestButton ./core
```

The CI keeps its images separately, as an artifact of its runs (`testdata`), which each run downloads from the last one and uploads again. When a pull request changes rendering, its tests fail on the CI until the images are updated there: run the `Go` workflow on the branch with `Run workflow` in the Actions tab of GitHub, with `Update testdata images` checked, which saves the new images, and then run the checks of the pull request again. The images of a failed run are kept as the `testdata-fail` artifact, to see what changed.

Test images should never be committed: only the test code is.

## Inspecting tests

To see the widgets of a test as it renders them, for example to debug a [[layout]], set the `CORE_TEST_INSPECT` environment variable (to anything), and choose the test with `-run`:

```sh
CORE_TEST_INSPECT=1 go test -run TestButton ./core
```

The tests then run with real windows instead of offscreen: after the functions of the test, its body is shown in a window, with the [[inspector]] for it, where you can select widgets and look at their geometry and styles, and edit them. The test continues when you close the window. The images are not compared in this mode, as those of real windows are not the same as those of the tests.

The windows need the main loop of the app on the main thread, which `core.RunTests` runs, with the tests in another goroutine. A package whose tests use it has this in a test file (all of the packages of Cogent Core with widget tests have it, in `main_test.go`):

```go
func TestMain(m *testing.M) { core.RunTests(m) }
```

Without `CORE_TEST_INSPECT`, `RunTests` just runs the tests offscreen.

## Environment variables

These environment variables change how tests run:

- `CORE_TEST_INSPECT`: show the bodies of tests in real windows with the inspector (see above).
- `CORE_UPDATE_TESTDATA=true`: update the saved test images, as the `update` build tag does.
- `CORE_REQUIRE_GPU`: fail the tests that need a GPU when there is none, instead of skipping them (as on the CI, which has a software GPU).
- `CORE_NO_GUI_TESTS`: skip the tests of the desktop driver that open real windows, as when running over ssh.

## Other platforms

The tests normally run on the desktop platforms. The tests of the packages that opt in with a `//core:js-test` line run on the [[web]] with `core test js ./...`, compiled to JavaScript, in bun or in Chrome, with their own images in `testdata/js`. These are also compared, with some tolerance, with those of the desktop platforms in `testdata`. Apps can be run on [[mobile]] simulators and emulators with `core run iossimulator` and `core run android`. See [TESTING.md](https://github.com/cogentcore/core/blob/main/TESTING.md) for more.
