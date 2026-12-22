// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !js && !android && !ios

package icons

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func init() {
	Fetch = fetchCommand
}

// fetchCommands are the commands that [fetchCommand] tries, with their
// arguments before the URL: curl, which macOS, Windows (since Windows 10)
// and most Linux systems have, and wget, which other Linux systems have.
var fetchCommands = [][]string{
	{"curl", "-fsSL", "--max-time", "120"},
	{"wget", "-q", "-T", "120", "-O", "-"},
}

// fetchCommand returns the content at the given URL with the first of
// [fetchCommands] that is installed, so that desktop apps do not include
// an HTTP client for it.
func fetchCommand(url string) ([]byte, error) {
	for _, fc := range fetchCommands {
		path, err := exec.LookPath(fc[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, append(fc[1:], url)...)
		hideConsole(cmd)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("icons: fetching %s with %s: %w: %s", url, fc[0], err, strings.TrimSpace(stderr.String()))
		}
		return b, nil
	}
	return nil, errors.New("icons: fetching " + url + ": neither curl nor wget is installed")
}
