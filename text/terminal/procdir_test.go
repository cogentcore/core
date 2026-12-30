// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcstatDir(t *testing.T) {
	out := `{"__version": "1", "procstat": {"files": {"20811": {"process_id":20811,"command":"sh", "files": [{"fd":"text","fd_type":"vnode","path":"/bin/sh"}, {"fd":"cwd","fd_type":"vnode","path":"/tmp/a b"}, {"fd":0,"fd_type":"pipe","path":"-"}]}}}}`
	assert.Equal(t, "/tmp/a b", procstatDir([]byte(out)))
	assert.Equal(t, "", procstatDir([]byte(`{"procstat": {}}`)))
	assert.Equal(t, "", procstatDir([]byte("procstat: no such process")))
}

// TestProcessDir tests the working directory of a process of the test.
func TestProcessDir(t *testing.T) {
	switch runtime.GOOS {
	case "linux", "freebsd":
	case "darwin":
		if _, err := os.Stat("/usr/sbin/lsof"); err != nil {
			t.Skip("no lsof")
		}
	default:
		t.Skip("needs /proc, procstat, or lsof")
	}
	dir := filepath.Join(t.TempDir(), "a b")
	require.NoError(t, os.Mkdir(dir, 0o755))
	dir, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	cmd := exec.Command("sleep", "10")
	cmd.Dir = dir
	require.NoError(t, cmd.Start())
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
	}()
	assert.Equal(t, dir, processDir(cmd.Process.Pid))
}
