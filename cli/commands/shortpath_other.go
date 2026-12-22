// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !windows

package commands

// shortPath returns the given path, which only has a short form on Windows.
func shortPath(file string) string { return file }
