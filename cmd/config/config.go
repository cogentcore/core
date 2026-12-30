// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package config contains the configuration
// structs for the Cogent Core tool.
package config

//go:generate core generate

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/exec"
	"cogentcore.org/core/base/iox/tomlx"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/enums/enumgen"
	"cogentcore.org/core/types/typegen"
)

// Config is the main config struct that contains all of the configuration
// options for the Cogent Core command line tool.
type Config struct { //types:add

	// Name is the user-friendly name of the project.
	// The default is based on the current directory name.
	Name string

	// NamePrefix is the prefix to add to the default name of the project
	// and any projects nested below it. A separating space is automatically included.
	NamePrefix string

	// ID is the bundle / package ID to use for the project
	// (required for building for mobile platforms and packaging
	// for desktop platforms). It is typically in the format com.org.app
	// (eg: com.cogent.mail). It defaults to com.parentDirectory.currentDirectory.
	ID string

	// About is the about information for the project, which can be viewed via
	// the "About" button in the app bar. It is also used when packaging the app.
	About string

	// the version of the project to release
	Version string `cmd:"release" posarg:"0" save:"-"`

	// Content, if specified, indicates that the app has core content pages
	// located at this directory. If so, a directory tree will be made for all
	// of the pages when building for the js and wasm platforms. This defaults
	// to "content" when building an app for js or wasm that imports content.
	Content string

	// Opens are the types of files that the app opens, which the pack and
	// install commands declare, so that the systems offer the app in their
	// Open with choices of apps for those files, without making it their
	// default app: categories of files (as Code or Text) or known types of
	// files (as Markdown or TeX), as in cogentcore.org/core/base/fileinfo.
	// The app gets the files to open as [events.OSOpenFiles] events,
	// [system.App.OpenFiles] when it starts, or its arguments on Linux.
	Opens []string

	// AppGoSymlink makes the app installed in /Applications on macOS run
	// the executable installed by go install (in the Go bin directory),
	// which the install command also does, so that go install is enough to
	// update the app after that, as for apps that are updated often: the
	// app copies it into itself, and signs it, when it starts after it
	// changes, as macOS only allows notifications for an executable in
	// the app. It is typically set in the core.toml of the user (see
	// [UserFile]), for all apps, and a project can set it to false, as when
	// its go install executable has the same name as that of another app.
	AppGoSymlink bool

	// Video installs (setup) or updates (update) FFmpeg, which the video
	// package (cogentcore.org/core/video) needs on desktop platforms:
	// with Homebrew on macOS, and as the prebuilt builds of BtbN on Linux
	// and Windows, which the core command builds and runs apps with.
	Video bool `cmd:"setup,update"`

	// AndroidSim installs (setup) the Android SDK, with the Android
	// emulator, and makes an Android virtual device for it (named Cogent),
	// which core run android boots when no Android device is connected.
	AndroidSim bool `cmd:"setup"`

	// JS installs (setup) the tools of the js platform: GoScript and bun,
	// which build apps to JavaScript, and tsrs, the TypeScript type checker
	// that core test js uses.
	JS bool `cmd:"setup"`

	// Print prints (setup) the system packages that setup installs for the
	// current platform, separated by spaces, without installing anything:
	// on Linux, the packages for the package manager of its distribution
	// (nothing on other platforms). Continuous integration workflows use
	// it to install and cache the packages (as the setup-core action of
	// the cogentcore/core repository does), so that the list is only
	// defined here. Use it with -q, so that only the packages are printed.
	Print bool `cmd:"setup"`

	// the configuration options for the build, install, run, and pack commands
	// (and the target platform of the test command)
	Build Build `cmd:"build,install,run,pack,test"`

	// the configuration options for the test command
	Test Test `cmd:"test"`

	// the configuration information for the pack command
	Pack Pack `cmd:"pack"`

	// the configuration information for web
	Web Web `cmd:"build,install,run,pack"`

	// the configuration options for the log and run commands
	Log Log `cmd:"log,run"`

	// the configuration options for the generate command
	Generate Generate `cmd:"generate"`

	// ContentCode has the options for compiling the code blocks of content
	// apps into them, which the build, install, run, pack, and generate
	// commands do (see cogentcore.org/core/content/contentcode).
	ContentCode ContentCode `cmd:"build,install,run,pack,generate"`

	// the configuration options for the update command
	Update Update `cmd:"update"`

	// the configuration options for the font add command
	Font Font `cmd:"font add"`

	// the configuration options for the translate command
	Translate Translate `cmd:"translate"`
}

// Translate has the options of the translate command.
type Translate struct { //types:add

	// Languages are the languages to add files for, as de or zh-Hans,
	// besides those that there are already files for.
	Languages []string `posarg:"leftover" required:"-"`

	// Dir is the directory of the package with the files, which is made if
	// there is none. Apps import it for its translations to be used.
	Dir string `default:"translations"`

	// URL is the URL of the directory of the website that you put the files in
	// (as with [Web.Files]). If it is set, apps download the translations
	// for the language of the user from it when they need them, instead of
	// including those for all languages, which they still do if they are
	// built with the embedtranslations build tag.
	URL string

	// Exclude are the directories and files, relative to the current directory,
	// that the text to translate is not collected from, besides directories
	// named testdata or examples, and those of other modules.
	Exclude []string

	// Built lists the uses of text that is built from parts in the source
	// code, as with fmt.Sprintf, which cannot be translated: those
	// must use the functions of the translate package instead.
	Built bool
}

// Font has the options of the font add command.
type Font struct { //types:add

	// Families are the font families of Google Fonts to add, such as
	// "Open Sans" (quoted, as it has a space) or opensans.
	Families []string `posarg:"all"`

	// Dir is the directory of the app to add the fonts to.
	Dir string `default:"."`

	// NoWeb does not add the font metrics and the style of the fonts for
	// the web (js) platform.
	NoWeb bool
}

// Test has the options of the test command.
type Test struct { //types:add

	// Packages are the packages to test, as for go test. They default to
	// the package in the current directory. For the js platform, a pattern
	// with ... in it only matches the packages that opt in with a
	// //core:js-test line in one of their test files (see the goscript
	// package in base).
	Packages []string `posarg:"leftover" required:"-"`

	// Run, if non-empty, only runs the tests matching this regular
	// expression, as with go test -run.
	Run string

	// Bench, if non-empty, runs the benchmarks matching this regular
	// expression, as with go test -bench.
	Bench string

	// BenchTime is the minimum time to run each benchmark, as a duration
	// such as 2s, as with go test -benchtime.
	BenchTime string

	// Timeout, if non-empty, is the maximum time to run the tests of each
	// package, as a duration such as 10m, as with go test -timeout (for the
	// js platform, it replaces the timeout of a //core:js-test line).
	Timeout string

	// Browser runs the tests of all of the packages for the js platform
	// in Chrome, instead of only those whose //core:js-test line says so
	// (the others run in bun).
	Browser bool
}

type Build struct { //types:add

	// the target platforms to build executables for
	Target []Platform `flag:"t,target" posarg:"0" required:"-" save:"-"`

	// Dir is the directory to build the app from.
	// It defaults to the current directory.
	Dir string

	// Output is the directory to output the built app to.
	// It defaults to the current directory for desktop executables
	// and "bin/{platform}" for all other platforms and command "pack".
	// A desktop executable is named after the directory of the app
	// (see [Config.Executable]), as with go build.
	Output string `flag:"o,output"`

	// Debug is whether to build/run the app in debug mode, which sets
	// the "debug" tag when building and prevents the default stripping
	// of debug symbols. On iOS and Android, this also prints the program output.
	Debug bool `flag:"d,debug"`

	// Ldflags are optional additional linker flags to pass to go build commands.
	Ldflags string

	// Trimpath is whether to replace file system paths with module paths
	// in the resulting executable. It is on by default for commands other
	// than core run.
	Trimpath bool `default:"true"`

	// Windowsgui is whether to make this a "Windows GUI" application that
	// opens without a terminal window on Windows. It is on by default for
	// commands other than core run.
	Windowsgui bool `default:"true"`

	// the minimum version of the iOS SDK to compile against
	IOSVersion string `default:"13.0"`

	// the minimum supported Android SDK (uses-sdk/android:minSdkVersion in AndroidManifest.xml)
	AndroidMinSDK int `default:"23" min:"23"`

	// the target Android SDK version (uses-sdk/android:targetSdkVersion in AndroidManifest.xml)
	AndroidTargetSDK int `default:"35"`
}

type Pack struct { //types:add

	// whether to build a .dmg file on macOS in addition to a .app file.
	// This is automatically disabled for the install command.
	DMG bool `default:"true"`
}

type Log struct { //types:add

	// the target platform to view the logs for (ios or android)
	Target string `default:"android"`

	// whether to keep the previous log messages or clear them
	Keep bool `default:"false"`

	// messages not generated from your app equal to or above this log level will be shown
	All string `default:"F"`
}

// Update has the options for the update command, which updates the core
// command and the tools that it uses.
type Update struct { //types:add

	// Check only reports which tools have updates, without updating them.
	Check bool

	// Force updates tools that were built from a local source checkout
	// (such as with go install in a clone), or that are newer than the
	// latest version, which are otherwise left as they are, so that such
	// a version is not replaced by accident.
	Force bool
}

type Generate struct { //types:add

	// the enum generation configuration options passed to enumgen
	Enumgen enumgen.Config

	// the generation configuration options passed to typegen
	Typegen typegen.Config

	// the source directory to run generate on (can be multiple through ./...)
	Dir string `default:"." posarg:"0" required:"-" nest:"-"`

	// Icons, if specified, indicates to generate an icongen.go file with
	// icon variables for the icon svg files in the specified folder.
	Icons string

	// IconsJSON, if specified with Icons, is the file to write all of the
	// icons to, as a JSON object of their names (the names of their
	// variables) and their SVG data, which apps can download to offer all
	// of them, as the icons of core do (see icons.All).
	IconsJSON string
}

// ContentCode has the options for compiling the code blocks of content apps
// into them (see cogentcore.org/core/content/contentcode). They add to the
// arguments of a go:generate directive that runs contentcode, if there is one.
type ContentCode struct { //types:add

	// Imports are other packages that code blocks can use without
	// importing them, as import paths or name=path.
	Imports []string

	// GoalRecord is whether Goal math mode records its variables in tensorfs
	// and lists tensorfs to the output of the code block, as the Goal
	// interpreter of Cogent Lab (cogentcore.org/lab/mvmlab) does. Turn it
	// off for sites whose Goal interpreter does not.
	GoalRecord bool `default:"true"`

	// Interpret are pages whose code blocks are not compiled into the app,
	// so that they run in the interpreter, as markdown files in the content
	// directory, with or without the .md extension, which can have the
	// wildcards of path.Match. On the web, an interpreter that is in
	// Web.DeferredFunctions is then loaded, with the packages that the code
	// uses, only when such a page is shown.
	Interpret []string
}

// UserFile returns the path of the configuration file of the user for all
// projects, which is opened before the core.toml files of a project, so
// that those override it: core.toml in the Cogent Core data directory of
// the user (~/Library/Cogent Core on macOS, ~/.config/Cogent Core on Linux,
// and AppData/Roaming/Cogent Core on Windows), as for options of the user
// that are not committed with a project, such as AppGoSymlink.
// It is "" if the home directory of the user is unknown.
func UserFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	dir := filepath.Join(home, ".config")
	switch runtime.GOOS {
	case "darwin":
		dir = filepath.Join(home, "Library")
	case "windows":
		dir = filepath.Join(home, "AppData", "Roaming")
	}
	return filepath.Join(dir, "Cogent Core", "core.toml")
}

// Executable returns the path of the desktop executable built for the
// given OS in [Build.Output]: it is named after the current directory
// (that of the app, after [Build.Dir] is applied), as with go build,
// not after the output directory, with .exe on Windows (#1503, #1630).
func (c *Config) Executable(goos string) string {
	name := "app"
	if wd, err := os.Getwd(); err == nil {
		name = filepath.Base(wd)
	}
	if goos == "windows" {
		name += ".exe"
	}
	return filepath.Join(c.Build.Output, name)
}

func (c *Config) OnConfig(cmd string) error {
	// if we have no target, we assume it is our current platform,
	// unless we are in init, in which case we do not want to set
	// the config file to be specific to our platform
	if len(c.Build.Target) == 0 && cmd != "init" {
		c.Build.Target = []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	}
	if c.Build.Output == "" && len(c.Build.Target) > 0 {
		t := c.Build.Target[0]
		if cmd == "pack" || t.OS == "wasm" || t.OS == "js" || t.OS == "android" || t.OS == "ios" || t.OS == "iossimulator" {
			c.Build.Output = filepath.Join("bin", t.OS)
		}
	}
	// we must make the output dir absolute before changing the current directory
	out, err := filepath.Abs(c.Build.Output)
	if err != nil {
		return err
	}
	c.Build.Output = out
	if c.Build.Dir != "" {
		err := os.Chdir(c.Build.Dir)
		if err != nil {
			return err
		}
		// re-read the config file from the new location if it exists
		err = tomlx.Open(c, "core.toml")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	// we must do auto-naming after we apply any directory change above
	if c.Name == "" || c.ID == "" {
		cdir, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("error finding current directory: %w", err)
		}
		base := filepath.Base(cdir)
		if c.Name == "" {
			c.Name = strcase.ToTitle(base)
			if c.NamePrefix != "" {
				c.Name = c.NamePrefix + " " + c.Name
			}
		}

		if c.ID == "" {
			dir := filepath.Dir(cdir)
			// if our directory starts with a v and then has only digits, it is a version directory
			// so we go up another directory to get to the actual directory
			if len(dir) > 1 && dir[0] == 'v' && !strings.ContainsFunc(dir[1:], func(r rune) bool {
				return !unicode.IsDigit(r)
			}) {
				dir = filepath.Dir(dir)
			}
			dir = filepath.Base(dir)
			// we ignore anything after any dot in the directory name
			dir, _, _ = strings.Cut(dir, ".")
			// the default ID is "com.dir.base", which is relatively likely
			// to be close to "com.org.app", the intended format
			c.ID = "com." + dir + "." + base
		}
	}
	if cmd == "run" {
		c.Build.Trimpath = false
		c.Build.Windowsgui = false
	}
	return nil
}

// linkerX returns the -X linker flag (with a space after it) that sets the
// given string variable to the given value. The go command splits the
// -ldflags into flags with quotes, but a quoted flag can not have its quote
// character in it, as there are no escapes, so the flag is quoted with single
// quotes, or with double quotes if the value has single quotes in it (as
// "O'Reilly" does). If the value has both, its single quotes are replaced with
// the given replacement, such as the typographic apostrophe for text and the
// &#39; character reference for SVG.
func linkerX(name, value, replace string) string {
	q := "'"
	if strings.Contains(value, "'") {
		if strings.Contains(value, `"`) {
			value = strings.ReplaceAll(value, "'", replace)
		} else {
			q = `"`
		}
	}
	return "-X " + q + name + "=" + value + q + " "
}

// LinkerFlags returns the ld linker flags that specify the app and core version,
// the app about information, the app icon, and the optional [Build.Ldflags].
func LinkerFlags(c *Config) string {
	res := ""

	if c.Build.Ldflags != "" {
		res += c.Build.Ldflags + " "
	}

	if !c.Build.Debug {
		// See https://stackoverflow.com/questions/30005878/avoid-debugging-information-on-golang and go.dev/issues/25148.
		res += "-s -w "
	}

	if c.ID != "" {
		res += linkerX("cogentcore.org/core/system.AppID", c.ID, "")
	}

	if c.About != "" {
		res += linkerX("cogentcore.org/core/core.AppAbout", c.About, "’")
	}

	b, err := os.ReadFile("icon.svg")
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			errors.Log(err)
		}
	} else {
		res += linkerX("cogentcore.org/core/core.AppIcon", string(b), "&#39;")
	}

	// TODO: maybe replace this linker flag version injection logic with
	// [debug.ReadBuildInfo] at some point; we currently support it as a
	// backup in system/app.go, but it is less reliable and formats worse,
	// so we won't use it as a full replacement yet (see
	// https://github.com/cogentcore/core/issues/1370).

	av, err := exec.Silent().Output("git", "describe", "--tags")
	if err == nil {
		res += "-X cogentcore.org/core/system.AppVersion=" + av + " "
	}

	// workspaces can interfere with getting the right version
	cv, err := exec.Silent().SetEnv("GOWORK", "off").Output("go", "list", "-m", "-f", "{{.Version}}", "cogentcore.org/core")
	if err == nil {
		// we must be in core itself if it is blank
		if cv == "" {
			cv = av
		}
		res += "-X cogentcore.org/core/system.CoreVersion=" + cv
	}
	return res
}
