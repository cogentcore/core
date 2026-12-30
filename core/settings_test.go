// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"cogentcore.org/core/base/iox/tomlx"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testSettingsFile opens the given settings file in testdata/settings,
// which was written by the previous pelletier/go-toml/v2 based version
// of tomlx (see testdata/settings/pelletier/main.go), on top of the
// defaults, and checks that saving the settings again writes the same file.
func testSettingsFile(t *testing.T, se Settings, file string) {
	t.Helper()
	filename := filepath.Join("testdata", "settings", file)
	reflectx.SetFromDefaultTags(se)
	se.Defaults()
	if ss, ok := se.(*SystemSettingsData); ok {
		ss.User = User{} // not machine-dependent
	}
	require.NoError(t, tomlx.Open(se, filename))

	want, err := os.ReadFile(filename)
	require.NoError(t, err)
	b, err := tomlx.WriteBytes(reflectx.NonDefaultFields(se))
	require.NoError(t, err)
	assert.Equal(t, string(want), string(b))
}

func TestAppearanceSettingsFile(t *testing.T) {
	as := &AppearanceSettingsData{}
	testSettingsFile(t, as, "appearance.toml")
	assert.Equal(t, ThemeDark, as.Theme)
	assert.Equal(t, LanguageName("de"), as.Language)
	assert.Equal(t, color.RGBA{200, 50, 100, 255}, as.Color)
	assert.Equal(t, map[string]ScreenSettings{"Built-in Retina Display": {Zoom: 150}, "DELL U2720Q": {Zoom: 90}}, as.Screens)
	assert.Equal(t, 3, as.InlineLengths.Map)
	assert.Equal(t, 4, as.InlineLengths.Struct)
}

func TestSystemSettingsFile(t *testing.T) {
	ss := &SystemSettingsData{}
	testSettingsFile(t, ss, "system.toml")
	assert.Equal(t, keymap.MapName("MacEmacs"), ss.KeyMap)
	assert.True(t, ss.KeyMaps.Valid)
	assert.Equal(t, keymap.StandardMaps[:2], ss.KeyMaps.Value)
	assert.Equal(t, 8, ss.Editor.TabSize)
	assert.Equal(t, "test@example.com", ss.User.Email)
	assert.Equal(t, "Test User", ss.User.Name)
	assert.Len(t, ss.FavPaths, 6)
	assert.Equal(t, "~/work", ss.FavPaths[5].Path)
}

func TestDynamicsSettingsFile(t *testing.T) {
	ts := &DynamicsSettingsData{}
	testSettingsFile(t, ts, "timing.toml")
	assert.Equal(t, 10*time.Second, ts.SnackbarTimeout)
	assert.Equal(t, 400*time.Millisecond, ts.DoubleClickInterval)
	assert.Equal(t, time.Duration(0), ts.CursorBlinkTime)
	assert.Equal(t, 1500*time.Millisecond, ts.LongHoverTime)
	assert.Equal(t, time.Second, ts.ScrollFocusTime)
	assert.Equal(t, float32(2.5), ts.ScrollWheelSpeed)
}

// TestSettingsEditorTooltips tests that the tabs of the settings window
// have tooltips that say what the settings are for.
func TestSettingsEditorTooltips(t *testing.T) {
	b := NewBody()
	SettingsEditor(b)
	RenderImage(b, func() {
		tips := map[string]string{}
		b.WidgetWalkDown(func(cw Widget, cwb *WidgetBase) bool {
			if tab, ok := cw.(*Tab); ok {
				tips[tab.Text] = tab.Tooltip
			}
			return tree.Continue
		})
		for _, se := range AllSettings {
			assert.Greater(t, len(tips[se.Label()]), len(se.Label())+10, se.Label())
		}
		assert.Contains(t, tips["Dynamics"], "differ from their default values")
	})
}

// TestSettingsDefaults tests that all of the dynamics settings have a default
// tag, and that the default tags of all of the settings are those of their
// default values, as only the values that differ from them are saved.
func TestSettingsDefaults(t *testing.T) {
	typ := reflect.TypeFor[DynamicsSettingsData]()
	for i := range typ.NumField() {
		if f := typ.Field(i); !f.Anonymous {
			assert.NotEmpty(t, f.Tag.Get("default"), f.Name)
		}
	}
	for _, se := range AllSettings {
		def := reflect.New(reflect.TypeOf(se).Elem())
		require.NoError(t, reflectx.SetFromDefaultTags(def.Interface()))
		def.Interface().(Settings).Defaults()
		for i := range def.Elem().NumField() {
			f := def.Elem().Type().Field(i)
			if tag, ok := f.Tag.Lookup("default"); ok {
				assert.True(t, reflectx.ValueIsDefault(def.Elem().Field(i), tag), "%s.%s: %v is not the default %s", se.Label(), f.Name, def.Elem().Field(i), tag)
			}
		}
	}
}

// testSettingsData are settings for the tests, in a temporary file.
type testSettingsData struct {
	SettingsBase
	Count   int    `default:"3"`
	Name2   string `default:"none"`
	applied int
}

func (ts *testSettingsData) Apply() { ts.applied++ }

// newTestSettings returns test settings in a file of the given extension
// in a temporary directory.
func newTestSettings(t *testing.T, ext string) *testSettingsData {
	return &testSettingsData{Name: "Test", File: filepath.Join(t.TempDir(), "test"+ext)}
}

// TestSettingsSaveLoadReset tests saving, loading, and resetting settings,
// in TOML and JSON, where only the non-default values are saved.
func TestSettingsSaveLoadReset(t *testing.T) {
	skipOnWeb(t, "it saves the settings in files of a temporary directory")
	for _, ext := range []string{".toml", ".json"} {
		ts := newTestSettings(t, ext)
		require.NoError(t, LoadSettings(ts), "not saved yet is fine")
		assert.Equal(t, 3, ts.Count, "the default")
		assert.Equal(t, 1, ts.applied)
		assert.Equal(t, "Test", ts.Label())
		assert.Equal(t, ts.File, ts.Filename())

		ts.Count = 7
		require.NoError(t, SaveSettings(ts))
		data, err := os.ReadFile(ts.File)
		require.NoError(t, err)
		assert.Contains(t, string(data), "7")
		assert.NotContains(t, string(data), "none", "default values are not saved")

		ld := newTestSettings(t, ext)
		ld.File = ts.File
		require.NoError(t, LoadSettings(ld))
		assert.Equal(t, 7, ld.Count, ext)

		require.NoError(t, resetSettings(ld))
		assert.Equal(t, 3, ld.Count, "reset to the default")
		_, err = os.Stat(ld.File)
		assert.True(t, os.IsNotExist(err), "the file is removed")
	}
	bad := newTestSettings(t, ".toml")
	require.NoError(t, os.WriteFile(bad.File, []byte("Count = ["), 0o644))
	assert.Error(t, LoadSettings(bad))
	assert.Equal(t, 1, bad.applied, "applied even with an error")
}

// TestUpdateSettings tests applying and saving settings in a window, and
// adding app settings.
func TestUpdateSettings(t *testing.T) {
	skipOnWeb(t, "it saves the settings in a file of a temporary directory")
	ts := newTestSettings(t, ".toml")
	b := NewBody()
	tx := NewText(b).SetText("settings")
	RenderImage(b, Locked(b, func() {
		ts.Count = 9
		UpdateSettings(tx, ts)
		assert.Equal(t, 1, ts.applied)
		_, err := os.Stat(ts.File)
		assert.NoError(t, err, "saved")
		restyleAll()
	}))

	all, app := slices.Clone(AllSettings), slices.Clone(appSettings)
	defer func() { AllSettings, appSettings = all, app }()
	AddAppSettings(ts)
	assert.Same(t, ts, AllSettings[2], "loaded after the appearance and system settings")
	assert.Same(t, Settings(SystemSettings), AllSettings[1])
	assert.Len(t, AllSettings, len(all)+1)
	assert.Same(t, ts, editorSettings()[0], "its tab is first")
	assert.Len(t, editorSettings(), len(all)+1)
}

// TestSettingsHelpers tests the smaller helpers of the settings.
func TestSettingsHelpers(t *testing.T) {
	force := ForceAppColor
	defer func() { ForceAppColor = force }()
	ForceAppColor = true
	assert.False(t, AppearanceSettings.ShouldDisplay("Color"))
	assert.True(t, AppearanceSettings.ShouldDisplay("Zoom"))
	ForceAppColor = false
	assert.True(t, AppearanceSettings.ShouldDisplay("Color"))

	var fp favoritePaths
	fp.setToDefaults()
	i, ok := fp.findPath("~/Documents")
	assert.True(t, ok)
	assert.Equal(t, "Documents", fp[i].Label())
	_, ok = fp.findPath("/nowhere")
	assert.False(t, ok)

	var db DebugSettingsData
	db.Defaults()
	db.Apply()
	var sb SettingsBase
	sb.Defaults()
	sb.Apply()
	sb.MakeToolbar(nil)
}
