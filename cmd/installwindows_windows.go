// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	shell32              = windows.NewLazySystemDLL("shell32.dll")
	procSHChangeNotify   = shell32.NewProc("SHChangeNotify")

	clsidShellLink    = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW    = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile   = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPropertyStore = windows.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}

	// pkeyAppUserModelID is PKEY_AppUserModel_ID, the AppUserModelID
	// of a shortcut.
	pkeyAppUserModelID = propertyKey{
		fmtid: windows.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}},
		pid:   5,
	}
)

// COM vtable method indexes, in the order declared in the Windows headers
// (shobjidl_core.h, objidl.h, propsys.h), after those of IUnknown (0-2).
const (
	vtQueryInterface = 0
	vtRelease        = 2

	// IShellLinkW
	vtSetDescription  = 7
	vtSetWorkingDir   = 9
	vtSetIconLocation = 17
	vtSetPath         = 20

	// IPersistFile
	vtSave = 6

	// IPropertyStore
	vtSetValue = 6
	vtCommit   = 7
)

// comObject is a pointer to a COM object, whose first field is a pointer
// to its vtable.
type comObject = *struct {
	vtbl *[32]uintptr
}

// comCall calls the vtable method at index i with the object and args,
// returning an error for a failed HRESULT.
func comCall(o comObject, i int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtbl[i], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(r) < 0 {
		return fmt.Errorf("COM call failed: HRESULT 0x%08X", uint32(r))
	}
	return nil
}

// comRelease releases the object if it is not nil.
func comRelease(o comObject) {
	if o != nil {
		comCall(o, vtRelease)
	}
}

// propertyKey is a PROPERTYKEY.
type propertyKey struct {
	fmtid windows.GUID
	pid   uint32
}

// propVariant is a PROPVARIANT with a pointer value.
type propVariant struct {
	vt       uint16
	reserved [3]uint16
	ptr      *uint16
	pad      uintptr
}

// vtLPWSTR is the type of a PROPVARIANT of a UTF-16 string.
const vtLPWSTR = 31

// windowsShortcut makes the given shortcut (.lnk) to the given executable,
// with the given description, icon file, and AppUserModelID, replacing
// the one that is there.
func windowsShortcut(lnk, exe, desc, ico, appID string) error {
	if err := os.MkdirAll(filepath.Dir(lnk), 0o755); err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil {
		// S_FALSE: COM is already initialized on this thread
		if !errors.Is(err, windows.Errno(1)) {
			return err
		}
	}
	defer windows.CoUninitialize()

	var link comObject
	r, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, uintptr(windows.CLSCTX_INPROC_SERVER), uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if int32(r) < 0 {
		return fmt.Errorf("making a ShellLink: HRESULT 0x%08X", uint32(r))
	}
	defer comRelease(link)

	str := func(s string) uintptr {
		return uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(s)))
	}
	if err := comCall(link, vtSetPath, str(exe)); err != nil {
		return err
	}
	if err := comCall(link, vtSetWorkingDir, str(filepath.Dir(exe))); err != nil {
		return err
	}
	if err := comCall(link, vtSetDescription, str(desc)); err != nil {
		return err
	}
	if err := comCall(link, vtSetIconLocation, str(ico), 0); err != nil {
		return err
	}

	var store comObject
	if err := comCall(link, vtQueryInterface, uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&store))); err != nil {
		return err
	}
	defer comRelease(store)
	pv := &propVariant{vt: vtLPWSTR, ptr: windows.StringToUTF16Ptr(appID)}
	if err := comCall(store, vtSetValue, uintptr(unsafe.Pointer(&pkeyAppUserModelID)), uintptr(unsafe.Pointer(pv))); err != nil {
		return err
	}
	runtime.KeepAlive(pv)
	if err := comCall(store, vtCommit); err != nil {
		return err
	}

	var file comObject
	if err := comCall(link, vtQueryInterface, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&file))); err != nil {
		return err
	}
	defer comRelease(file)
	return comCall(file, vtSave, str(lnk), 1)
}

// windowsSetRegistry sets the given values in the registry of the current
// user, and tells Explorer that the types of files have changed.
func windowsSetRegistry(vals []windowsRegistryValue) error {
	if len(vals) == 0 {
		return nil
	}
	for _, v := range vals {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, v.Key, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("registry key %s: %w", v.Key, err)
		}
		err = k.SetStringValue(v.Name, v.Value)
		k.Close()
		if err != nil {
			return fmt.Errorf("registry key %s: %w", v.Key, err)
		}
	}
	// SHCNE_ASSOCCHANGED, SHCNF_IDLIST
	procSHChangeNotify.Call(0x08000000, 0, 0, 0)
	return nil
}
