// Copyright 2018 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// based on golang.org/x/exp/shiny:
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
int setThreadPri(double p);
void clipClear();
bool clipIsEmpty();
void clipReadText();
void clipReadImage();
void clipReadFiles();
void pasteWriteAddText(char* data, int dlen);
bool clipWrite();
void pushCursor(int);
void popCursor();
void setCursor(int);
void hideCursor();
void showCursor();
*/
import "C"

import (
	"fmt"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"unsafe"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/system"
)

/////////////////////////////////////////////////////////////////
// OS-specific methods

func SetThreadPri(p float64) error {
	rv := C.setThreadPri(C.double(p))
	if rv != 0 {
		err := fmt.Errorf("SetThreadPri failed: %v\n", rv)
		fmt.Println(err)
		return err
	}
	return nil
}

func (a *App) Platform() system.Platforms {
	return system.MacOS
}

func (a *App) OpenURL(url string) {
	cmd := exec.Command("open", url)
	errors.Log(cmd.Run())
}

func (a *App) DataDir() string {
	usr, err := user.Current()
	if errors.Log(err) != nil {
		return "/tmp"
	}
	return filepath.Join(usr.HomeDir, "Library")
}

/////////////////////////////////////////////////////////////////
// system.Clipboard impl

// TheClipboard is the single [system.Clipboard] for MacOS
var TheClipboard = &Clipboard{}

// Clipboard is the [system.Clipboard] implementation for MacOS
type Clipboard struct {
	// Data is the current clipboard data
	Data mimedata.Mimes
}

// CurMimeData is the current mime data to write to from cocoa side
var CurMimeData *mimedata.Mimes

// The clipboard is used on the main thread, as AppKit requires.

// onMain runs the given function on the main thread,
// directly if this is the main thread.
func onMain(f func()) {
	if onMainThread() {
		f()
		return
	}
	TheApp.RunOnMain(f)
}

func (cl *Clipboard) IsEmpty() bool {
	var ise C.bool
	onMain(func() {
		ise = C.clipIsEmpty()
	})
	return bool(ise)
}

func (cl *Clipboard) Read(types []string) mimedata.Mimes {
	if len(types) == 0 {
		return nil
	}
	cl.Data = nil
	CurMimeData = &cl.Data

	switch {
	case types[0] == fileinfo.TextURIList:
		onMain(func() {
			C.clipReadFiles() // calls addMimeData
		})
		return cl.Data
	case strings.HasPrefix(types[0], "image/"):
		onMain(func() {
			C.clipReadImage() // calls addMimeData, as image/png
		})
		return cl.Data
	}

	wantText := mimedata.IsText(types[0])

	if wantText {
		onMain(func() {
			C.clipReadText() // calls addMimeText
		})
		if len(cl.Data) == 0 {
			return nil
		}
		dat := cl.Data[0].Data
		isMulti, mediaType, boundary, body := mimedata.IsMultipart(dat)
		if isMulti {
			return mimedata.FromMultipart(body, boundary)
		} else {
			if mediaType != "" { // found a mime type encoding
				return mimedata.NewMime(mediaType, dat)
			} else {
				// we can't really figure out type, so just assume..
				return mimedata.NewMime(types[0], dat)
			}
		}
	}
	return cl.Data
}

func (cl *Clipboard) WriteText(b []byte) {
	sz := len(b)
	cdata := C.malloc(C.size_t(sz))
	copy((*[1 << 30]byte)(cdata)[0:sz], b)
	C.pasteWriteAddText((*C.char)(cdata), C.int(sz))
	C.free(unsafe.Pointer(cdata))
}

func (cl *Clipboard) Write(data mimedata.Mimes) error {
	if len(data) == 0 {
		return nil
	}
	ok := C.bool(true)
	onMain(func() {
		C.clipClear()
		if len(data) > 1 { // multipart
			cl.WriteText(data.ToMultipart())
		} else if d := data[0]; mimedata.IsText(d.Type) {
			cl.WriteText(d.Data)
		}
		ok = C.clipWrite()
	})
	if !ok {
		return errors.Log(errors.New("the clipboard was not written"))
	}
	return nil
}

func (cl *Clipboard) Clear() {
	onMain(func() {
		C.clipClear()
	})
}

//export addMimeText
func addMimeText(cdata *C.char, datalen C.int) {
	if *CurMimeData == nil {
		*CurMimeData = make(mimedata.Mimes, 1)
		(*CurMimeData)[0] = &mimedata.Data{Type: mimedata.TextPlain}
	}
	md := (*CurMimeData)[0]
	if len(md.Type) == 0 {
		md.Type = mimedata.TextPlain
	}
	data := C.GoBytes(unsafe.Pointer(cdata), datalen)
	md.Data = append(md.Data, data...)
}

//export addMimeData
func addMimeData(ctyp *C.char, typlen C.int, cdata *C.char, datalen C.int) {
	if *CurMimeData == nil {
		*CurMimeData = make(mimedata.Mimes, 0)
	}
	typ := C.GoStringN(ctyp, typlen)
	data := C.GoBytes(unsafe.Pointer(cdata), datalen)
	*CurMimeData = append(*CurMimeData, &mimedata.Data{Type: typ, Data: data})
}

// note: this does not happen in time for main startup
// due to the delayed initialization of all the gui stuff.

//export macReopen
func macReopen() {
	go TheApp.ShowHidden()
}

//export macQuitReq
func macQuitReq() {
	go TheApp.QuitReq()
}

//export macOpenFile
func macOpenFile(fname *C.char, flen C.int) {
	ofn := C.GoString(fname)
	if TheApp.NWindows() == 0 {
		TheApp.OpenFls = append(TheApp.OpenFls, ofn)
	} else {
		win := TheApp.Window(0)
		win.Events().OSOpenFiles([]string{ofn})
	}
}
