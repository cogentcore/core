// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cli

import (
	"runtime/debug"
)

// Version returns the version of the running program, from its build
// information: the version of its main module, which Go sets for a
// program installed with go install of a module version (such as
// go install cogentcore.org/core/cmd/core@main), and, since Go 1.24,
// for one built in a git checkout (with +dirty for uncommitted changes).
// Otherwise, it is the git revision and time of the build, if known,
// or else "dev".
func Version() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	return buildVersion(bi)
}

// buildVersion returns the version of the given build information,
// as described in [Version].
func buildVersion(bi *debug.BuildInfo) string {
	if v := bi.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	revision, time := "", ""
	for _, set := range bi.Settings {
		switch set.Key {
		case "vcs.revision":
			revision = set.Value
		case "vcs.time":
			time = set.Value
		}
	}
	switch {
	case revision != "" && time != "":
		return revision + " (" + time + ")"
	case revision != "":
		return revision
	}
	return "dev"
}
