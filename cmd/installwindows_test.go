// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package cmd

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/icons"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWindowsIcon tests the .ico file of an app on Windows: a directory of
// the PNG images of each size, which decode at that size.
func TestWindowsIcon(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("icon.svg", []byte(icons.CogentCore), 0o644))
	file := filepath.Join("out", "app.ico")
	require.NoError(t, writeWindowsIcon(file))
	b, err := os.ReadFile(file)
	require.NoError(t, err)
	le := binary.LittleEndian
	assert.Equal(t, uint16(1), le.Uint16(b[2:]))
	n := int(le.Uint16(b[4:]))
	require.Equal(t, len(windowsIconSizes), n)
	for i, sz := range windowsIconSizes {
		e := b[6+16*i:]
		assert.Equal(t, byte(sz%256), e[0])
		size, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		img, err := png.Decode(bytes.NewReader(b[off : off+size]))
		require.NoError(t, err)
		assert.Equal(t, sz, img.Bounds().Dx())
	}
}

// TestWindowsRegistryValues tests the values of the registry for the types
// of files that an app opens on Windows.
func TestWindowsRegistryValues(t *testing.T) {
	c := &config.Config{Name: "ZZ App", ID: "com.example.zzapp", Opens: []string{"Markdown"}}
	vals, err := windowsRegistryValues(c, `C:\Users\me\go\bin\zzapp.exe`, `C:\ico\ZZ App.ico`)
	require.NoError(t, err)
	require.Greater(t, len(vals), 5)
	assert.Equal(t, []windowsRegistryValue{
		{Key: `Software\Classes\com.example.zzapp`, Value: "ZZ App"},
		{Key: `Software\Classes\com.example.zzapp`, Name: "AppUserModelID", Value: "com.example.zzapp"},
		{Key: `Software\Classes\com.example.zzapp\DefaultIcon`, Value: `C:\ico\ZZ App.ico`},
		{Key: `Software\Classes\com.example.zzapp\shell\open\command`, Value: `"C:\Users\me\go\bin\zzapp.exe" "%1"`},
		{Key: `Software\Classes\.md\OpenWithProgids`, Name: "com.example.zzapp"},
	}, vals[:5])

	vals, err = windowsRegistryValues(&config.Config{Name: "ZZ App"}, "zz.exe", "zz.ico")
	require.NoError(t, err)
	assert.Empty(t, vals)
	assert.Equal(t, "CogentCore.ZZApp", windowsAppID(&config.Config{Name: "ZZ App"}))
}
