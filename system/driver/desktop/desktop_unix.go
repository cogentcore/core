// Copyright 2018 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"log"
	"os/exec"
	"os/user"
	"path/filepath"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/system"
	"github.com/cogentcore/glfw4/v3.4/glfw"
)

// Notes on intermixing glfw and xgb: bottom line, can't do:
//
// can include Xlib-xcb.h to get XGetXCBConnection method, which can get the
// xcb_connection from the Display: https://xcb.freedesktop.org/MixingCalls/
// which glfw can return, in GetX11Display().
// BUT, BurntSushi/xgb does NOT seem to directly use the xcb_connection
// and instead is a complete ground-up rewrite using net.Conn connection protocol
// not sure if we can have 2 separate connections..
// and really, maybe we don't need it after all!?  just use the
// text-based clipboard mechanisms to write mime-encoded content, and
// cursor impl has full support for creating new cursors, so..

/////////////////////////////////////////////////////////////////
// OS-specific methods

// Platform returns [system.Linux] on the BSDs too, which have the same
// desktops as Linux.
func (a *App) Platform() system.Platforms {
	return system.Linux
}

func (a *App) OpenURL(url string) {
	cmd := exec.Command("xdg-open", url)
	errors.Log(cmd.Run())
}

func (a *App) DataDir() string {
	usr, err := user.Current()
	if err != nil {
		log.Print(err)
		return "/tmp"
	}
	return filepath.Join(usr.HomeDir, ".config")
}

/////////////////////////////////////////////////////////////////
//   Clipboard

// TheClipboard is the single [system.Clipboard] for Linux and the BSDs
var TheClipboard = &Clipboard{}

// Clipboard is the [system.Clipboard] implementation for Linux and the BSDs
type Clipboard struct{}

func (cl *Clipboard) IsEmpty() bool {
	// todo: GetClipboardString hangs with some non-zero probability
	// and this call spams the thing, so we just bail here with a
	// permissive not-empty, instead of:
	// return len(glfw.GetClipboardString()) == 0
	return false
}

// The clipboard is used on the main thread, as glfw requires.

func (cl *Clipboard) Read(types []string) mimedata.Mimes {
	var str string
	TheApp.RunOnMain(func() {
		str = glfw.GetClipboardString()
	})
	if len(str) == 0 {
		return nil
	}
	wantText := mimedata.IsText(types[0])
	if wantText {
		bstr := []byte(str)
		isMulti, mediaType, boundary, body := mimedata.IsMultipart(bstr)
		if isMulti {
			return mimedata.FromMultipart(body, boundary)
		}
		if mediaType != "" { // found a mime type encoding
			return mimedata.NewMime(mediaType, bstr)
		}
		// we can't really figure out type, so just assume..
		return mimedata.NewMime(types[0], bstr)
	}
	// todo: deal with image formats etc
	return nil
}

func (cl *Clipboard) Write(data mimedata.Mimes) error {
	if len(data) == 0 {
		return nil
	}
	var str string
	if len(data) > 1 { // multipart
		str = string(data.ToMultipart())
	} else if d := data[0]; mimedata.IsText(d.Type) {
		str = string(d.Data)
	} else {
		return nil
	}
	TheApp.RunOnMain(func() {
		glfw.SetClipboardString(str)
	})
	return nil
}

func (cl *Clipboard) Clear() {
	// nop
}
