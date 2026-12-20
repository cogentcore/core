+++
Categories = ["Platforms"]
+++

Cogent Core apps run natively on **desktop** platforms (macOS, Linux, and Windows), where they draw their windows with the GPU through [WebGPU](https://www.w3.org/TR/webgpu/). Most install problems on desktop come from the graphics drivers. This page explains what each platform needs, and how to find and fix GPU problems. See [[install]] to install Cogent Core, and [[build]] to build apps.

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
