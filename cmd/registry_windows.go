// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"cogentcore.org/core/base/logx"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// windowsRegistryAddPath adds the given filepath to the system path in the
// Windows registry. If you are adding multiple paths, put a semicolon between
// them, but do NOT add a leading or trailing semicolon; these will be handled
// automatically.
func windowsRegistryAddPath(path string) error {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `System\CurrentControlSet\Control\Session Manager\Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	s, _, err := k.GetStringValue("Path")
	if err != nil {
		return err
	}
	scpath := ";" + path + ";"
	if strings.Contains(s, scpath) || strings.HasPrefix(s, path+";") || strings.HasSuffix(s, ";"+path) {
		fmt.Printf("Path %s already in existing Path: %s\n", path, s)
		return nil
	}
	if strings.HasSuffix(s, ";") {
		s += path + ";"
	} else {
		s += scpath
	}
	err = k.SetStringValue("Path", s)
	if err != nil {
		return err
	}
	logx.PrintfDebug("Path %q added to system PATH\n", path)
	return nil
}

// windowsUserAddPath adds the given directory to the PATH of the user in the
// registry, which does not need the rights of an administrator, unless that
// or the system PATH has it, and tells the running programs, such as
// Explorer, which starts programs with it from then on.
func windowsUserAddPath(dir string) error {
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `System\CurrentControlSet\Control\Session Manager\Environment`, registry.QUERY_VALUE); err == nil {
		s, _, err := k.GetStringValue("Path")
		k.Close()
		if err == nil && pathListWith(s, dir) == s {
			return nil
		}
	}
	changed, err := registryAddPath(registry.CURRENT_USER, "Environment", dir)
	if err != nil || !changed {
		return err
	}
	logx.PrintlnWarn("added to your PATH:", dir)
	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x1a
		smtoAbortIfHung = 2
	)
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 1000, 0)
	return nil
}

// registryAddPath adds the given directory to the Path value of the given
// registry key, keeping its type, unless it has it, and returns whether it
// changed.
func registryAddPath(root registry.Key, key, dir string) (bool, error) {
	k, err := registry.OpenKey(root, key, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	s, typ, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		typ = registry.EXPAND_SZ
	} else if err != nil {
		return false, err
	}
	ns := pathListWith(s, dir)
	if ns == s {
		return false, nil
	}
	if typ == registry.SZ {
		return true, k.SetStringValue("Path", ns)
	}
	return true, k.SetExpandStringValue("Path", ns)
}
