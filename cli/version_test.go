// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestBuildVersion tests the version of a program from its build information.
func TestBuildVersion(t *testing.T) {
	vcs := []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}, {Key: "vcs.time", Value: "2026-12-20T10:00:00Z"}}
	bi := &debug.BuildInfo{Main: debug.Module{Version: "v0.5.68-0.20261220115521-b6acda966c6e"}, Settings: vcs}
	assert.Equal(t, "v0.5.68-0.20261220115521-b6acda966c6e", buildVersion(bi))
	bi.Main.Version = "(devel)"
	assert.Equal(t, "abc123 (2026-12-20T10:00:00Z)", buildVersion(bi))
	bi.Settings = vcs[:1]
	assert.Equal(t, "abc123", buildVersion(bi))
	bi.Settings = nil
	assert.Equal(t, "dev", buildVersion(bi))
}
