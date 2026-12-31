+++
Categories = ["Platforms"]
+++

Cogent Core apps run natively on **desktop** platforms (macOS, Linux, and Windows), where they draw their windows with the GPU through [WebGPU](https://www.w3.org/TR/webgpu/). Most install problems on desktop come from the graphics drivers. This page explains what each platform needs, and how to find and fix GPU problems. See [[install]] to install Cogent Core, [[build]] to build apps, and [[#cross compiling]] to build them for another desktop platform.

## WebGPU

On desktop, WebGPU is provided by [wgpu](https://github.com/gfx-rs/wgpu), through [wgpu-native](https://github.com/gfx-rs/wgpu-native) and its Go wrapper [webgpu](https://github.com/oliverbestmann/webgpu), which is linked into every app. wgpu translates WebGPU onto the native graphics API of each platform, called its _backend_:

| Platform | Backend | Fallbacks |
|----------|---------|-----------|
| macOS | [Metal](https://developer.apple.com/metal/) | none |
| Linux | [Vulkan](https://www.vulkan.org/) | OpenGL (EGL) |
| Windows | [DirectX 12](https://learn.microsoft.com/en-us/windows/win32/direct3d12/directx-12-programming-guide) | Vulkan, OpenGL |

So the app does not need anything installed for WebGPU itself, but it does need a working driver for the backend of its platform. See the [wgpu README](https://github.com/gfx-rs/wgpu#supported-platforms) for the details of each backend.

Each GPU that a backend reports is an _adapter_. When there are several (such as an integrated and a discrete GPU, or the same GPU through two backends), the [[gpu]] package picks one: a discrete GPU first, then an integrated one, with OpenGL after the others, and a software (CPU) adapter last of all. On Linux and Windows, an integrated GPU is used before a discrete NVIDIA one for windows, as some NVIDIA drivers have crashed when windows are resized ([#1247](https://github.com/cogentcore/core/issues/1247)). Set the `GPU_DEVICE` environment variable to the number or name of an adapter to use it instead (see [[gpu#selecting a gpu device]]).

To see the adapters that WebGPU finds on your system, and the one that is selected, run `webgpuinfo`:

```sh
go run cogentcore.org/core/gpu/cmd/webgpuinfo@main
```

If an app can not get any adapter, it exits with a message saying so, instead of opening a window. Include the output of `webgpuinfo` in any bug report about graphics problems.

## macOS

macOS apps use Metal, which every Mac that runs a supported version of macOS has, with its drivers built into the system, so there is nothing to install for graphics. Apple's [Metal developer page](https://developer.apple.com/metal/) has more about Metal.

Problems on macOS are rarely about the GPU: check that `core setup` installed the Xcode command line tools (`xcode-select -p` prints their path), which are needed to build apps (see [[install]]).

## Linux

Linux apps use Vulkan, which needs the Vulkan loader and a Vulkan driver for your GPU. `core setup` installs the loader and the [Mesa](https://docs.mesa3d.org/) Vulkan drivers, which support AMD (RADV), Intel (ANV), and other GPUs, plus a software driver for systems without one (see the Linux install commands in [[install]]).

* **NVIDIA:** the Mesa drivers do not support most NVIDIA GPUs well: install the proprietary NVIDIA driver from your distro (such as `ubuntu-drivers install` on Ubuntu) or from [NVIDIA](https://www.nvidia.com/en-us/drivers/), which includes its Vulkan driver.
* **Checking Vulkan:** run `vulkaninfo --summary` (in the `vulkan-tools` package) to list the Vulkan devices. If it shows only `llvmpipe`, Vulkan is running in software on the CPU: apps work, but more slowly, and you should install the driver for your GPU. See these [instructions](https://linuxconfig.org/install-and-test-vulkan-on-linux) (or other ones for your distro) to install and test the Vulkan drivers for your device.
* **Wayland and X11:** windows use Wayland when it is available (when `WAYLAND_DISPLAY` is set), and X11 otherwise. If you have problems with windows on Wayland, you can try X11 (through XWayland) by running the app with `WAYLAND_DISPLAY` unset: `WAYLAND_DISPLAY= ./myapp`.

## FreeBSD

FreeBSD support is experimental: apps build and run there with X11 and Vulkan, tested on FreeBSD 15.2 (arm64) with the software Vulkan driver of Mesa. It works as on Linux (and [[doc:system.App.Platform]] is `Linux` there), except that there is no prebuilt wgpu-native for FreeBSD, so you need to build it first. The code also has build tags for NetBSD and OpenBSD, which are **not** tested.

`core setup` installs the X11 and Wayland libraries and Mesa, but it is itself a Cogent Core app that needs wgpu-native, so install the packages first:

```sh
sudo pkg install go127 git rust llvm pkgconf libX11 libXcursor libXrandr libXinerama libXi libXxf86vm wayland libxkbcommon libepoll-shim mesa-libs mesa-dri vulkan-loader
```

Then build the version of wgpu-native that the `webgpu` module uses (`VERSION` in its `update-wgpu.sh`), and copy its library and headers to a directory, here `~/wgpu`:

```sh
git clone --depth 1 --branch v29.0.1.1 --recurse-submodules https://github.com/gfx-rs/wgpu-native
cd wgpu-native
LIBCLANG_PATH=$(llvm-config --libdir) cargo build --release
mkdir -p ~/wgpu/lib ~/wgpu/include
cp target/release/libwgpu_native.a ~/wgpu/lib
cp ffi/wgpu.h ffi/webgpu-headers/webgpu.h ~/wgpu/include
llvm-objcopy --remove-section=.llvmbc --remove-section=.llvmcmd ~/wgpu/lib/libwgpu_native.a
```

Set these environment variables to build apps with it (such as in `~/.profile`):

```sh
export PATH="/usr/local/go127/bin:$HOME/go/bin:$PATH"
export CGO_CFLAGS="-O2 -g -I$HOME/wgpu/include"
export CGO_LDFLAGS="-O2 -g -L$HOME/wgpu/lib -lwgpu_native -lm -lpthread"
```

`core build`, `core run`, and `core install` then work as on Linux. Windows use Wayland or X11 as on Linux, but only X11 has been tested on FreeBSD. Add the `novideo` tag for apps that use [[video]], unless you have the version of FFmpeg that it needs.

## Windows

Windows apps use DirectX 12, which is part of Windows 10 and 11, with Vulkan and OpenGL as fallbacks. The driver comes with your GPU: if apps do not open a window or draw incorrectly, update it from the maker of your GPU ([NVIDIA](https://www.nvidia.com/en-us/drivers/), [AMD](https://www.amd.com/en/support/download/drivers.html), or [Intel](https://www.intel.com/content/www/us/en/support/detect.html)), as the drivers that Windows Update installs can be old.

You can see your GPU and its DirectX version by running `dxdiag` (the DirectX Diagnostic Tool). A computer without a supported GPU can still run apps with the software DirectX 12 adapter, [WARP](https://learn.microsoft.com/en-us/windows/win32/direct3darticles/directx-warp), which is slower.

See [[install]] for the build tools that `core setup` installs on Windows, and for running commands in Git Bash.

## VM

In a virtual machine (VM), apps need a GPU adapter inside the VM, which is a virtual GPU passed through by the VM, or a software one:

* **Linux VMs:** most VMs (such as [UTM](https://docs.getutm.app/) and [QEMU](https://www.qemu.org/) on macOS, or [VirtualBox](https://www.virtualbox.org/)) do not give a Linux guest a Vulkan GPU, so apps use the software Mesa driver, [lavapipe](https://docs.mesa3d.org/drivers/llvmpipe.html) (shown as `llvmpipe` by `vulkaninfo`). It is installed by `core setup` (as `mesa-vulkan-drivers` on Debian and Ubuntu), and it works well for most apps, as long as the VM has a few CPU cores. Turning on 3D acceleration in the settings of the VM, where it has them, can give a faster virtual GPU.
* **Windows VMs:** Windows guests use the virtual GPU of the VM if it supports DirectX 12, Vulkan, or OpenGL, and otherwise the WARP software adapter (see [[#windows]]).
* **WSL:** on Windows, Linux apps in [WSL 2](https://learn.microsoft.com/en-us/windows/wsl/tutorials/gui-apps) open windows through WSLg, which can give them the GPU of Windows through Mesa, depending on the distro and its Mesa version, and otherwise use lavapipe. Building and running the Windows version of the app directly is usually faster.
* **Remote desktops** (such as over SSH with X11 forwarding, or VNC) generally can not use the GPU of the remote machine for windows: run apps on the machine with the display instead.

## Cross compiling

On desktop, Cogent Core apps use cgo (C code) for their windows ([GLFW](https://www.glfw.org/)) and the GPU (wgpu-native), and Go turns cgo off when it builds for another platform, so a plain `GOOS=windows go build` fails with errors about undefined types in the `webgpu` package (such as `undefined: Texture`). Building for another desktop platform needs cgo and a C compiler for that platform. `core build -target` sets that up. For example, to build a Windows app on a Mac or Linux, with [zig](https://ziglang.org/download) as the C compiler:

```sh
brew install zig
core build -target windows/amd64
```

That makes the `.exe` of the app in the current directory, which you can copy to a Windows machine and run. Each target is an `os/arch` pair:

| Target | Built from | Needs |
|--------|------------|-------|
| `windows/amd64`, `windows/arm64`, `windows/386` | macOS, Linux | a C compiler for the target (zig, or MinGW-w64 / llvm-mingw) |
| `linux/amd64`, `linux/arm64` | macOS, Windows, Linux of another architecture | a C compiler for the target (zig, or a Linux GCC cross compiler), and the headers and libraries of the target (see below) |
| `darwin/amd64`, `darwin/arm64` | a Mac only (either architecture) | Xcode, as for building on the Mac |

The C compiler: `core build` uses a cross compiler for the target if one is installed (`x86_64-w64-mingw32-clang` or `x86_64-w64-mingw32-gcc` of [MinGW-w64](https://www.mingw-w64.org/) or [llvm-mingw](https://github.com/mstorsjo/llvm-mingw) for `windows/amd64`, `aarch64-w64-mingw32-clang` for `windows/arm64`, `i686-w64-mingw32-clang` or `i686-w64-mingw32-gcc` for `windows/386`, `x86_64-linux-gnu-gcc` for `linux/amd64`, `aarch64-linux-gnu-gcc` for `linux/arm64`), and otherwise zig, whose `zig cc` compiles C for all of them. To use another compiler, set `CC` (and `CXX`) to it, as in `CC="zig cc -target x86_64-windows-gnu"`. When cross compiling, the `CGO_CFLAGS`, `CGO_CXXFLAGS` and `CGO_LDFLAGS` of `go env` are not used, as they are for the current platform (such as the `-no_warn_duplicate_libraries` flag of the macOS linker): set them in the environment instead.

### Linux targets

Windows targets need nothing more than the C compiler. Linux targets also need the development headers and libraries of the target that the app links with: X11, Wayland, xkbcommon and GL. Copy them from a Linux machine (or virtual machine or container) of the same architecture as the target, with the development packages installed (on Debian and Ubuntu: `xorg-dev libgl1-mesa-dev libegl1-mesa-dev libwayland-dev libxkbcommon-dev`, which `core setup` installs). For example, for `linux/arm64` from a machine reachable as `linuxbox` (use `x86_64-linux-gnu` for `linux/amd64`):

```sh
mkdir -p ~/linux-arm64/include ~/linux-arm64/lib
ssh linuxbox 'cd /usr/include && tar czf - X11 GL KHR EGL xkbcommon wayland-*.h' | tar xzf - -C ~/linux-arm64/include
ssh linuxbox 'cd /usr/lib/aarch64-linux-gnu && tar czhf - libX11.so libXrandr.so libXinerama.so libXcursor.so libXi.so libXxf86vm.so libGL.so libwayland-client.so libwayland-cursor.so libwayland-egl.so libxkbcommon.so' | tar xzf - -C ~/linux-arm64/lib
```

Then pass their directories (they only need to be copied once):

```sh
CGO_CFLAGS="-O2 -g -I$HOME/linux-arm64/include" CGO_LDFLAGS="-O2 -g -L$HOME/linux-arm64/lib" core build -target linux/arm64
```

It is often simpler to build Linux apps on Linux, including in a container or a virtual machine (see [[#vm]]). Building for macOS needs the macOS SDK, so macOS apps can only be built on a Mac. See [[mobile]] and [[web]] for those platforms, which `core` builds from any platform, and [[build]] for the `core build` command.

### Without the core tool

With zig, `core build` also passes some linker flags that zig needs: for `windows/amd64` and Linux targets, `-lunwind` (the unwinder that wgpu-native needs); for Linux targets, `-Wl,--allow-shlib-undefined` (the libraries of the target may need a newer glibc than zig links by default); and for Windows targets, the directory of an empty `libruntimeobject.a`, which the MinGW of zig does not have. To build with `go build` instead, set the same: for example, after `mkdir -p ~/stubs && printf '!<arch>\n' > ~/stubs/libruntimeobject.a`,

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC="zig cc -target x86_64-windows-gnu" CGO_LDFLAGS="-O2 -g -L$HOME/stubs -lunwind" go build
```

and for `windows/arm64`, `GOARCH=arm64`, `CC="zig cc -target aarch64-windows-gnu"` and `CGO_LDFLAGS="-O2 -g -L$HOME/stubs"`.

### Troubleshooting

* `undefined: Texture` (and other undefined types in the `webgpu` package): cgo is off. Use `core build -target`, or set `CGO_ENABLED=1` and `CC` as above.
* `needs a C compiler for it`: `core build` found no C compiler for the target: install zig or one of the cross compilers above, or set `CC`.
* `'X11/Xlib.h' file not found` or `'wayland-client-core.h' file not found`, or `unable to find dynamic system library "X11"`: the headers or libraries of a Linux target are missing (see [[#linux targets]]).
* `unsupported linker arg` (such as `-no_warn_duplicate_libraries`) or `unable to find dynamic system library "runtimeobject"` with `go build`: unset the flags of the current platform in `CGO_LDFLAGS`, and add the stub directory, as above.
* `undefined symbol: _Unwind_Resume` (or other `_Unwind` symbols) with `go build` and zig: add `-lunwind` to `CGO_LDFLAGS`.
