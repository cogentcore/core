// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build (linux && !android) || freebsd || netbsd || openbsd

package desktop

import (
	"testing"

	"cogentcore.org/core/system"
	"github.com/stretchr/testify/assert"
)

// TestNotifyArgs tests that the body of a notification is shown as it is,
// also by a service with markup, and that it has the desktop file.
func TestNotifyArgs(t *testing.T) {
	n := &system.Notification{ID: "a", Title: "A <b>", Body: "1 < 2 && <b>bold</b>"}
	body, hints := notifyArgs(n, true, "com.cogent.mail.desktop")
	assert.Equal(t, "1 &lt; 2 &amp;&amp; &lt;b&gt;bold&lt;/b&gt;", body)
	assert.Equal(t, "com.cogent.mail", hints["desktop-entry"].Value())
	body, _ = notifyArgs(n, false, "com.cogent.mail.desktop")
	assert.Equal(t, n.Body, body)
}
