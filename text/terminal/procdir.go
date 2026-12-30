// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package terminal

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// processDir returns the working directory of the process of the given
// id, or "" if it cannot be found: from /proc on Linux, with procstat, which
// is in the base system, on FreeBSD, and with lsof on macOS and other BSDs.
func processDir(pid int) string {
	switch runtime.GOOS {
	case "linux", "android":
		dir, _ := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
		return dir
	case "freebsd":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/usr/bin/procstat", "--libxo", "json", "-f", strconv.Itoa(pid)).Output()
		if err != nil {
			return ""
		}
		return procstatDir(out)
	case "darwin", "netbsd", "openbsd", "dragonfly":
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		lsof, err := exec.LookPath("lsof")
		if err != nil {
			lsof = "/usr/sbin/lsof" // (often not in the path)
		}
		out, err := exec.CommandContext(ctx, lsof, "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-Fn").Output()
		if err != nil {
			return ""
		}
		for line := range strings.Lines(string(out)) {
			if dir, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "n"); ok {
				return dir
			}
		}
	}
	return ""
}

// procstatDir returns the working directory in the given JSON output of
// procstat -f for a process, or "" if there is none.
func procstatDir(out []byte) string {
	var res struct {
		Procstat struct {
			Files map[string]struct {
				Files []struct {
					FD   any // a number, or a name such as "cwd"
					Path string
				}
			}
		}
	}
	if json.Unmarshal(out, &res) != nil {
		return ""
	}
	for _, p := range res.Procstat.Files {
		for _, f := range p.Files {
			if f.FD == "cwd" && strings.HasPrefix(f.Path, "/") {
				return f.Path
			}
		}
	}
	return ""
}
