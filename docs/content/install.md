You can complete the three steps below to **install** Cogent Core on your system. You can also explore the [[#demo]], [[basics]], [[tutorials]], and [[widgets]]. You can also see how to [[build]] apps.

1. Download and install Go from [the Go website](https://go.dev/doc/install) if you do not already have Go 1.27.0+ installed.

2. Run the following command to install the Cogent Core command line tool. You should run this command again each time you update to a new version of Cogent Core.

```sh
go install cogentcore.org/core@main
```

This installs the `core` command in the directory of the programs that Go installs: `$GOBIN` if it is set, or else the `bin` directory of your Go path (`~/go/bin` by default; run `go env GOPATH` to see it). That directory must be on your `PATH` for you to run `core`; if `core` is not found, add it to your `PATH` in the startup file of your shell (such as `~/.zshrc` or `~/.bashrc`), for example with `export PATH="$PATH:$(go env GOPATH)/bin"`.

3. **After** reading the info for your platform below, run the following command to install platform-specific dependencies. You **must** restart your shell/prompt/terminal after running the command.

```sh
core setup
```

If you will use [[video]] in desktop apps, add `-video` to also install [FFmpeg](https://ffmpeg.org), which it uses to decode videos (with Homebrew on macOS, and as the prebuilt builds of [BtbN](https://github.com/FFmpeg-Builds/FFmpeg-Builds) on Linux and Windows, which the core command builds apps with). Apps that do not need video can be built without FFmpeg with the `novideo` build tag.

```sh
core setup -video
```

On Windows, this also installs a `pkg-config` command if there is none, and adds FFmpeg to your `PATH`, so that apps find it when they run; restart your terminal and any open apps to use it.

On Linux and Windows, `core build`, `core run`, and `core install` then find FFmpeg, but `go build` may not. To also build apps that use video with `go build`, add the lines that `core setup -video` prints to your `~/.bashrc`. On Linux, they are:

```sh
export PKG_CONFIG_PATH="$HOME/.cache/cogentcore/ffmpeg/lib/pkgconfig:$PKG_CONFIG_PATH"
export CGO_LDFLAGS="-Wl,-rpath,$HOME/.cache/cogentcore/ffmpeg/lib"
```

Later, you can update the Cogent Core command line tool and the tools that it uses (such as the [GoScript](https://github.com/s4wave/goscript) compiler and [bun](https://bun.sh) for the js platform) to their latest versions with the following command. Add `-check` to only see which tools have updates.

```sh
core update
```

Add `-video` to also update FFmpeg (see above).

## macOS

This installs the [xcode-tools](https://mac.install.guide/commandlinetools/4). You may need to follow installer prompts.

## Windows

This installs [w64devkit](https://github.com/skeeto/w64devkit) and [Git](https://git-scm.com/download/win). You **must** run the setup command from a shell/prompt/terminal (such as Command Prompt or Git Bash) explicitly ["Run as administrator"](https://www.howtogeek.com/194041/how-to-open-the-command-prompt-as-administrator-in-windows-10/). You may need to follow steps in installers; the default options are good. On ARM64, it installs [llvm-mingw](https://github.com/mstorsjo/llvm-mingw) instead of w64devkit, sets the `go env` settings that it needs, and adds it to your `PATH`, which apps that are already open, such as Cogent Code, only have once you restart them. After running this command, you **must** run all future commands related to Cogent Core in Git Bash.

## Linux

This installs Go, gcc, g++, and various graphics libraries. You may need to enter your password so that it can run `sudo` commands.

If you want to install manually instead, the commands for each distro are listed below.

<!-- To update this, copy the output of [cogentcore.org/core/cmd.TestLinuxDistroString]; DO NOT EDIT manually -->

{collapsed="true" title="Linux install commands"}
```sh
Debian/Ubuntu:  sudo apt install gcc g++ libgl1-mesa-dev libegl1-mesa-dev mesa-vulkan-drivers xorg-dev libwayland-dev libxkbcommon-dev
Fedora:         sudo dnf install gcc gcc-c++ libX11-devel libXcursor-devel libXrandr-devel libXinerama-devel mesa-libGL-devel libXi-devel libXxf86vm-devel mesa-vulkan-drivers wayland-devel libxkbcommon-devel
Arch:           sudo pacman -S xorg-server-devel libxcursor libxrandr libxinerama libxi vulkan-swrast wayland libxkbcommon
Solus:          sudo eopkg it -c system.devel mesalib-devel libxrandr-devel libxcursor-devel libxi-devel libxinerama-devel vulkan wayland-devel libxkbcommon-devel
openSUSE:       sudo zypper install gcc gcc-c++ libXcursor-devel libXrandr-devel Mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel libvulkan1 wayland-devel libxkbcommon
Void:           sudo xbps-install -S base-devel xorg-server-devel libXrandr-devel libXcursor-devel libXinerama-devel vulkan-loader wayland-devel libxkbcommon-devel
Alpine:         sudo apk add gcc g++ libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev linux-headers mesa-dev vulkan-loader wayland-dev libxkbcommon-dev
NixOS:          nix-shell -p libGL pkg-config xorg.libX11.dev xorg.libXcursor xorg.libXi xorg.libXinerama xorg.libXrandr xorg.libXxf86vm mesa.drivers vulkan-loader wayland libxkbcommon
```

## FreeBSD

FreeBSD support is experimental. Install the packages listed in [[desktop#freebsd]] first, as the `core` command needs them itself.

## Demo

You can run the Cogent Core Demo to verify Cogent Core is properly installed on your system:

```sh
go run cogentcore.org/core/examples/demo@main
```

You can also see the [web version of the demo](https://cogentcore.org/core/demo).

## Troubleshooting

If you run into any issues while installing Cogent Core or trying to run the demo, please re-read all of the install instructions above and make sure that you have followed them.

If the problem still happens, it is probably related to the GPU drivers that WebGPU uses (Metal, Vulkan, or DirectX 12). See [[desktop]] for what each platform needs and how to check it, including the Vulkan drivers on [[desktop#linux|Linux]] and running in a [[desktop#vm|virtual machine]].

If you still have problems, please file an [issue](https://github.com/cogentcore/core/issues). Please include the output of [webgpuinfo](https://github.com/cogentcore/core/tree/main/gpu/cmd/webgpuinfo) in your bug report. If you are on Linux, please also include the output of `vulkaninfo --summary`.

After the demo is working, you can explore the [[basics]], [[tutorials]], and [[widgets]]. You can also see how to [[build]] apps.
