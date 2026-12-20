+++
Categories = ["Platforms"]
+++

All Cogent Core apps can be **built** using normal `go` commands (`go build`, `go run`, `go install`, etc). This means that things such as tests, debuggers, and race detectors work as usual.

However, the Cogent Core command line tool `core` provides a build process optimized for cross-platform Cogent Core development. This tool automatically sets appropriate linker flags to reduce binary sizes, optimizes binaries for running as standalone GUI apps, and provides support for building for [[mobile]] and [[web]] platforms.

The `core` command line tool provides four main build commands, as documented below. In general, you should use `core run` during development.

1. `core build` builds a standalone binary executable for the app.

2. `core run` builds a standalone binary executable for the app and then runs it on the target device.

3. `core pack` packages the app into a self-contained package and builds an installer for it.

4. `core install` installs the app on the target system.

You can build for [[mobile]] and [[web]] platforms by adding the platform name after the command. For example, you can run `core run android` to build and run an app on an Android device, `core build ios` to build an app for an iOS device, and `core run js` or `core run wasm` to serve an app on the web (on https://localhost:8080).

If there is an `icon.svg` file in the current directory, it will be used as the app icon on all platforms.

The `core` command also builds the icon into the app, as [[doc:core.AppIcon]], which is the icon of its windows, and on macOS its icon in the Dock while it runs. `go build` and `go install` do not, so an app built with them has the default Cogent Core icon in its windows, and keeps the icon of its app bundle in the Dock, as for an app installed with `AppGoSymlink` (see below). To have the icon of the app either way, embed `icon.svg` in the main package and set it at the start of `main`:

```go
//go:embed icon.svg
var appIcon string

func main() {
	core.AppIcon = appIcon
	...
}
```

For the setup for building for iOS and Android, and running apps in their simulators, see [[mobile]].

## Config file

The `core` command reads the settings of an app from a `core.toml` file in its directory, in the [TOML](https://toml.io) format. All of the settings are optional. The settings of the commands for building (such as `Ldflags`) go in a `[Build]` section, and those of the web platforms in a `[Web]` section. For example:

```toml
Name = "My App"
ID = "com.example.myapp"
About = "My App is an app that does things."

[Build]
  Ldflags = "-X main.mode=release"

[Web]
  Styles = ["https://example.com/myfont.css"]
```

Each setting is also a flag of the commands that use it, with the same name in kebab-case, which overrides the file: for example, `core build -ldflags "-X main.mode=debug"`, and `-styles` for `Styles` in the `[Web]` section. Run a command with `-h` (as in `core build -h`) to see all of its settings and what they do, which are the fields of [[doc:cmd/config.Config]].

## Cross compiling

On desktop, Cogent Core apps use cgo (C code) for their windows and the GPU, and Go turns cgo off when it builds for another platform, so a plain `GOOS=windows go build` fails with errors about undefined types in the `webgpu` package. Building for another desktop platform needs cgo and a C compiler for that platform. `core build -target` sets that up: for example, `core build -target windows/amd64` on a Mac or Linux builds a Windows app.

For Windows and Linux targets, `core build` uses a cross compiler for the target if one is installed (`x86_64-w64-mingw32-gcc` or `-clang` of [MinGW-w64](https://www.mingw-w64.org/) or [llvm-mingw](https://github.com/mstorsjo/llvm-mingw) for `windows/amd64`, `aarch64-w64-mingw32-clang` for `windows/arm64`, `x86_64-linux-gnu-gcc` for `linux/amd64`, and so on), and otherwise [zig](https://ziglang.org/download), whose `zig cc` compiles C for all of them (`brew install zig` on macOS). To use another compiler, set `CC` (and `CXX`) to it. When cross compiling, the `CGO_CFLAGS` and `CGO_LDFLAGS` of `go env` are not used, as they are for the current platform: set them in the environment instead.

Windows targets need nothing more. Linux targets also need the development headers and libraries of the target that the app links with: X11, Wayland, xkbcommon and GL. Copy them from a Linux machine of the same architecture, with `libx11-dev libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev libxxf86vm-dev libgl-dev libwayland-dev libxkbcommon-dev` installed (on Ubuntu): `/usr/include/{X11,GL,KHR,EGL,xkbcommon}` and `/usr/include/wayland-*.h`, and the `libX11.so libXrandr.so libXinerama.so libXcursor.so libXi.so libXxf86vm.so libGL.so libwayland-client.so libwayland-cursor.so libwayland-egl.so libxkbcommon.so` files of `/usr/lib/aarch64-linux-gnu` (or `x86_64-linux-gnu`), following links. Then pass their directories:

```sh
CGO_CFLAGS="-O2 -g -I$HOME/linux-arm64/include" CGO_LDFLAGS="-O2 -g -L$HOME/linux-arm64/lib" core build -target linux/arm64
```

It is often simpler to build Linux apps on Linux, including in a container or a virtual machine. Building for macOS needs the macOS SDK, so macOS apps can only be built on a Mac (where both `darwin/arm64` and `darwin/amd64` work). See [[mobile]] and [[web]] for those platforms, which `core` builds from any platform.

With zig, `core build` also passes some linker flags that zig needs: for `windows/amd64` and Linux, `-lunwind`; for Linux, `-Wl,--allow-shlib-undefined`; and for Windows, the directory of an empty `libruntimeobject.a`, which zig does not have. To build without `core`, pass the same: for example, after `mkdir -p ~/stubs && printf '!<arch>\n' > ~/stubs/libruntimeobject.a`,

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC="zig cc -target x86_64-windows-gnu" CGO_LDFLAGS="-O2 -g -L$HOME/stubs -lunwind" go build
```

## Details

The file(s) produced by `core build` are `.exe` on Windows, `.app` on iOS, `.apk` on Android, `.wasm` (or `.js` for `js`) and associated `.html` and `.js` files on the web, and no extension on macOS and Linux. The file(s) are placed in the current directory for desktop platforms, and `bin/{platform}` for other platforms (eg: `bin/android`).

For desktop platforms, `core run` just runs the executable directly. For mobile platforms, it installs the executable package on the target device (which can be a simulator or a real connected device) using `core install` and then starts it. For `js` and `wasm`, it serves the files in `bin/js` or `bin/wasm` at http://localhost:8080.

On mobile and web platforms, `core pack` is the same as `core build`, as that already makes a package on those platforms. On macOS, it makes a `.app` bundle file and a `.dmg` disk image installer file. On Windows, it makes a `.exe` installer file. On Linux, it makes a `.deb` package file.

For macOS, `core install` means running `core pack` and then copying the resulting `.app` file to `Applications`. On Linux and Windows, it installs the app for you alone, without root or administrator rights: it runs `go install` with the same flags as `core build`, and adds the app to the desktop, running that executable, so that a later `go install` updates the app. On Linux, that is a desktop entry in `~/.local/share/applications` and its icons in `~/.local/share/icons`. On Windows, it is a Start menu shortcut, with an icon (`.ico`) in `AppData\Local\Programs\<Name>`, and the types of files of `Opens` in the registry of the user (`HKEY_CURRENT_USER\Software\Classes`). For mobile platforms, it installs the executable package on the target device, which can be a simulator or a real connected device. For web, it is not applicable.

For an app that is updated often, `AppGoSymlink = true` in its `core.toml` makes `core install` on macOS also install it with `go install`, and make the executable of the app in `Applications` a symbolic link to that one, so that `go install` is enough to update the app after that.

Settings like this one are often your own, not those of the project, so the `core` command also reads a `core.toml` of yours for all projects, before the `core.toml` of the project, which overrides it: `~/Library/Cogent Core/core.toml` on macOS, `~/.config/Cogent Core/core.toml` on Linux, and `AppData/Roaming/Cogent Core/core.toml` in your home directory on Windows. For example, with `AppGoSymlink = true` in it, `core install` makes the symbolic link for all of your apps, except those with `AppGoSymlink = false` in their `core.toml`.

`Opens` in the `core.toml` of an app lists the types of files that it opens, which `core pack` and `core install` declare, so that the system offers the app in its "Open with" choices for those files, without making it their default app: categories of files (such as `Code` or `Text`) or known types of files (such as `Markdown` or `TeX`), as in [[doc:base/fileinfo]]. For example, Cogent Code has `Opens = ["Code", "Text", "Markdown", "TeX"]` (and more). The app gets the files to open as [[doc:events.OSOpenFiles]] events, or as arguments on Linux and Windows.

To silence this annoying warning on Mac: `ld: warning: ignoring duplicate libraries: '-lobjc'` do this in the terminal:

```sh
go env -w CGO_LDFLAGS="-O2 -g -Wl,-no_warn_duplicate_libraries"
```

