// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/system"
	"github.com/godbus/dbus/v5"
)

// The D-Bus names of the launcher entry API of Unity, which the docks and
// task managers of several desktops implement for the badges of the icons
// of apps (Ubuntu Dock, Dash to Dock, KDE Plasma, and others).
const (
	launcherEntryPath   = "/org/cogentcore/LauncherEntry"
	launcherEntryUpdate = "com.canonical.Unity.LauncherEntry.Update"
)

// SetBadge sets the badge of the app's icon in the dock or task manager,
// as a count, with the launcher entry API of Unity, which only supports
// numbers: a label that is not a number removes the badge, as an empty one
// does. The app is identified by its desktop file (see [desktopFileID]).
func (a *App) SetBadge(label string) {
	conn, err := dbus.SessionBus()
	if errors.Log(err) != nil {
		return
	}
	uri, props := launcherEntry(desktopFileID(a.Name(), system.AppID), label)
	errors.Log(conn.Emit(launcherEntryPath, launcherEntryUpdate, uri, props))
}

// launcherEntry returns the app URI and the properties of the update
// signal of the launcher entry API for the given desktop file ID and badge.
func launcherEntry(id, label string) (string, map[string]dbus.Variant) {
	n, err := strconv.ParseInt(label, 10, 64)
	visible := err == nil
	if !visible {
		n = 0
	}
	return "application://" + id, map[string]dbus.Variant{
		"count":         dbus.MakeVariant(n),
		"count-visible": dbus.MakeVariant(visible),
	}
}

// desktopFileID returns the ID of the desktop file of the app with the
// given name and [system.AppID]: that of the desktop file it was launched
// from, if the launcher says (GIO_LAUNCHED_DESKTOP_FILE,
// BAMF_DESKTOP_FILE_HINT), and otherwise the app ID if there is a desktop
// file for it, as "com.cogent.mail.desktop", which core install makes, or
// else the name in kebab case, as "cogent-mail.desktop", the name of the
// desktop file that core pack makes.
func desktopFileID(name, appID string) string {
	envs := []string{"GIO_LAUNCHED_DESKTOP_FILE", "BAMF_DESKTOP_FILE_HINT"}
	// a process started by the launched app inherits its environment
	if pid := os.Getenv("GIO_LAUNCHED_DESKTOP_FILE_PID"); pid != "" && pid != strconv.Itoa(os.Getpid()) {
		envs = envs[1:]
	}
	for _, env := range envs {
		if f := os.Getenv(env); strings.HasSuffix(f, ".desktop") {
			return filepath.Base(f)
		}
	}
	if appID != "" && hasDesktopFile(appID+".desktop") {
		return appID + ".desktop"
	}
	return strcase.ToKebab(name) + ".desktop"
}

// hasDesktopFile returns whether there is a desktop file with the given
// ID in the applications directories of the user or the system.
func hasDesktopFile(id string) bool {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		home = filepath.Join(os.Getenv("HOME"), ".local", "share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	for _, dir := range append([]string{home}, filepath.SplitList(dirs)...) {
		if _, err := os.Stat(filepath.Join(dir, "applications", id)); err == nil {
			return true
		}
	}
	return false
}
