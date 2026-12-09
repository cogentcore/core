// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package offscreen

import (
	"strings"
	"sync"

	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/system"
)

// Clipboard is an in-memory [system.Clipboard] shared by all of the
// windows of the offscreen app, so that copy and paste can be tested.
// Like the desktop clipboards, it holds text: multiple items are
// encoded as a multipart MIME string, and text types are read back.
// As the macOS clipboard has images and files (text/uri-list), a single
// item of another type (as image/png or text/uri-list) is kept as it is,
// and read back by its type.
type Clipboard struct {
	mu sync.Mutex

	// text is the text on the clipboard, nil if it is empty.
	text []byte

	// other is the single item of another type on the clipboard, if any.
	other *mimedata.Data
}

var _ system.Clipboard = &Clipboard{}

// TheClipboard is the single [Clipboard] of the offscreen app.
var TheClipboard = &Clipboard{}

func (a *App) Clipboard(win system.Window) system.Clipboard {
	return TheClipboard
}

func (cl *Clipboard) IsEmpty() bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	return cl.text == nil && cl.other == nil
}

func (cl *Clipboard) Read(types []string) mimedata.Mimes {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if len(types) == 0 {
		return nil
	}
	if cl.other != nil {
		if cl.other.Type == types[0] || (strings.HasPrefix(types[0], "image/") && strings.HasPrefix(cl.other.Type, "image/")) {
			return mimedata.NewMime(cl.other.Type, cl.other.Data)
		}
		return nil
	}
	if cl.text == nil || !mimedata.IsText(types[0]) || types[0] == fileinfo.TextURIList {
		return nil
	}
	isMulti, mediaType, boundary, body := mimedata.IsMultipart(cl.text)
	if isMulti {
		return mimedata.FromMultipart(body, boundary)
	}
	if mediaType != "" {
		return mimedata.NewMime(mediaType, cl.text)
	}
	return mimedata.NewMime(types[0], cl.text)
}

func (cl *Clipboard) Write(data mimedata.Mimes) error {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.text = nil
	cl.other = nil
	if len(data) == 1 && (!mimedata.IsText(data[0].Type) || data[0].Type == fileinfo.TextURIList) {
		cl.other = &mimedata.Data{Type: data[0].Type, Data: append([]byte{}, data[0].Data...)}
	} else if len(data) > 1 {
		cl.text = data.ToMultipart()
	} else if len(data) == 1 && mimedata.IsText(data[0].Type) {
		cl.text = append([]byte{}, data[0].Data...)
	}
	return nil
}

func (cl *Clipboard) Clear() {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	cl.text = nil
	cl.other = nil
}
