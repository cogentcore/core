// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package android

import (
	"sync/atomic"

	"cogentcore.org/core/events/key"
)

// textEditing is whether the hidden text edit of the activity that the
// keyboard types in is shown, between [App.ShowVirtualKeyboard] and
// [App.HideVirtualKeyboard]. Its changes are sent as typed text and
// backspaces (see keyboardTyped and keyboardDelete).
var textEditing atomic.Bool

// skipKey returns whether the key event of the given key code is not sent,
// as the text edit sends it (see textEditing): the backspace of the virtual
// keyboard (or of a physical one) is a key event that the activity gets,
// and that the text edit then also gets, deleting a character from it,
// which it sends as a backspace, so that every backspace deleted two
// characters (#764).
func skipKey(code key.Codes) bool {
	return code == key.CodeBackspace && textEditing.Load()
}
