// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"image"
	"image/color"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/iox/jsonx"
	"cogentcore.org/core/base/iox/tomlx"
	"cogentcore.org/core/base/option"
	"cogentcore.org/core/base/reflectx"
	"cogentcore.org/core/base/stringsx"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/colors/gradient"
	"cogentcore.org/core/colors/matcolor"
	"cogentcore.org/core/cursors/cursorimg"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/printer"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/text"
	"cogentcore.org/core/tree"
	tslanguage "github.com/cogentcore/typesetting/language"
)

// AllSettings is a global slice containing all of the user [Settings]
// that the user will see in the settings window. It contains the base Cogent Core
// settings by default and should be modified by other apps to add their
// app settings.
var AllSettings = []Settings{AppearanceSettings, SystemSettings, &printer.Settings, DynamicsSettings, DebugSettings}

// AddAppSettings inserts app-specific settings after the AppearanceSettings
// and SystemSettings, which are loaded in that order, so that the settings
// of the system, as the key map, apply when those of the app are applied.
// Their tabs come first in the settings editor (see [SettingsEditor]).
func AddAppSettings(sets ...Settings) {
	i := slices.Index(AllSettings, Settings(SystemSettings)) + 1 // (0 if none)
	if i == 0 {
		i = min(1, len(AllSettings))
	}
	AllSettings = slices.Insert(AllSettings, i, sets...)
	appSettings = append(appSettings, sets...)
}

// appSettings are the app-specific settings added by [AddAppSettings].
var appSettings []Settings

// editorSettings returns [AllSettings] in the order of the tabs of the
// settings editor: the app-specific settings first, then the others.
func editorSettings() []Settings {
	var app, others []Settings
	for _, se := range AllSettings {
		if slices.Contains(appSettings, se) {
			app = append(app, se)
		} else {
			others = append(others, se)
		}
	}
	return append(app, others...)
}

// Settings is the interface that describes the functionality common
// to all settings data types.
type Settings interface {

	// Label returns the label text for the settings.
	Label() string

	// Filename returns the full filename/filepath at which the settings are stored.
	Filename() string

	// Defaults sets the default values for all of the settings.
	Defaults()

	// Apply does anything necessary to apply the settings to the app.
	Apply()

	// MakeToolbar is an optional method that settings objects can implement in order to
	// configure the settings view toolbar with settings-related actions that the user can
	// perform.
	MakeToolbar(p *tree.Plan)
}

// SettingsOpener is an optional additional interface that
// [Settings] can satisfy to customize the behavior of [openSettings].
type SettingsOpener interface {
	Settings

	// Open opens the settings
	Open() error
}

// SettingsSaver is an optional additional interface that
// [Settings] can satisfy to customize the behavior of [SaveSettings].
type SettingsSaver interface {
	Settings

	// Save saves the settings
	Save() error
}

// SettingsBase contains base settings logic that other settings data types can extend.
type SettingsBase struct {

	// Name is the name of the settings.
	Name string `display:"-" save:"-"`

	// File is the full filename/filepath at which the settings are stored.
	File string `display:"-" save:"-"`

	// Tooltip is the tooltip of the tab of the settings in the settings
	// window, which says what they are for.
	Tooltip string `display:"-" save:"-"`
}

// SettingsTooltiper is an optional interface for [Settings] with a tooltip
// for their tab in the settings window, which [SettingsBase] implements.
type SettingsTooltiper interface {

	// SettingsTooltip returns the tooltip, or "" for the default one.
	SettingsTooltip() string
}

// Label returns the label text for the settings.
func (sb *SettingsBase) Label() string {
	return sb.Name
}

// Filename returns the full filename/filepath at which the settings are stored.
func (sb *SettingsBase) Filename() string {
	return sb.File
}

// SettingsTooltip returns the tooltip of the tab of the settings.
func (sb *SettingsBase) SettingsTooltip() string {
	return sb.Tooltip
}

// Defaults does nothing by default and can be extended by other settings data types.
func (sb *SettingsBase) Defaults() {}

// Apply does nothing by default and can be extended by other settings data types.
func (sb *SettingsBase) Apply() {}

// MakeToolbar does nothing by default and can be extended by other settings data types.
func (sb *SettingsBase) MakeToolbar(p *tree.Plan) {}

// openSettings opens the given settings from their [Settings.Filename].
// The settings are assumed to be in TOML unless they have a .json file
// extension. If they satisfy the [SettingsOpener] interface,
// [SettingsOpener.Open] will be used instead.
func openSettings(se Settings) error {
	if so, ok := se.(SettingsOpener); ok {
		return so.Open()
	}
	fnm := se.Filename()
	if filepath.Ext(fnm) == ".json" {
		return jsonx.Open(se, fnm)
	}
	return tomlx.Open(se, fnm)
}

// SaveSettings saves the given settings to their [Settings.Filename].
// The settings will be encoded in TOML unless they have a .json file
// extension. If they satisfy the [SettingsSaver] interface,
// [SettingsSaver.Save] will be used instead. Any non default
// fields are not saved, following [reflectx.NonDefaultFields].
func SaveSettings(se Settings) error {
	if ss, ok := se.(SettingsSaver); ok {
		return ss.Save()
	}
	fnm := se.Filename()
	ndf := reflectx.NonDefaultFields(se)
	if filepath.Ext(fnm) == ".json" {
		return jsonx.Save(ndf, fnm)
	}
	return tomlx.Save(ndf, fnm)
}

// resetSettings resets the given settings to their default values.
func resetSettings(se Settings) error {
	err := os.RemoveAll(se.Filename())
	if err != nil {
		return err
	}
	npv := reflectx.NonPointerValue(reflect.ValueOf(se))
	// we only reset the non-default fields to avoid removing the base
	// information (name, filename, etc)
	ndf := reflectx.NonDefaultFields(se)
	for f := range ndf {
		rf := npv.FieldByName(f)
		rf.Set(reflect.Zero(rf.Type()))
	}
	return LoadSettings(se)
}

// resetAllSettings resets all of the settings to their default values.
func resetAllSettings() error { //types:add
	for _, se := range AllSettings {
		err := resetSettings(se)
		if err != nil {
			return err
		}
	}
	UpdateAll()
	return nil
}

// LoadSettings sets the defaults of, opens, and applies the given settings,
// as [LoadAllSettings] does for [AllSettings], as for those of a package
// that are not in the settings window of an app. It processes their
// `default:` struct tags in addition to calling their [Settings.Defaults]
// method.
func LoadSettings(se Settings) error {
	errors.Log(reflectx.SetFromDefaultTags(se))
	se.Defaults()
	err := openSettings(se)
	// we always apply the settings even if we can't open them
	// to apply at least the default values
	se.Apply()
	if errors.Is(err, fs.ErrNotExist) {
		return nil // it is okay for settings to not be saved
	}
	return err
}

// LoadAllSettings sets the defaults of, opens, and applies [AllSettings].
func LoadAllSettings() error {
	errs := []error{}
	for _, se := range AllSettings {
		err := LoadSettings(se)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// UpdateSettings applies and saves the given settings in the context of the given
// widget and then updates all windows and triggers a full render rebuild.
func UpdateSettings(ctx Widget, se Settings) {
	se.Apply()
	ErrorSnackbar(ctx, SaveSettings(se), translate.Sprintf("Error saving %s settings", translate.Text(se.Label())))
	UpdateAll()
}

// UpdateAll updates all windows and triggers a full render rebuild.
// It is typically called when user settings are changed.
// The windows are updated by their event loops (see [runInEachWindow]),
// so the rebuild happens after the current event of each window.
func UpdateAll() { //types:add
	// Some caches are invalid now:
	gradient.ClearCache()
	cursorimg.ClearCache()

	runInEachWindow(func(w *renderWindow, rc *renderContext) {
		rc.logicalDPI = w.logicalDPI()
		rc.rebuild = true // trigger full rebuild
		if st := w.mains.top(); st != nil {
			w.SetStageTitle(st.Title) // in the current language
		}
	})
}

// restyleAll restyles and lays out all windows, as is needed when the fonts
// that texts are measured with have changed.
func restyleAll() {
	runInEachWindow(func(w *renderWindow, rc *renderContext) {
		rc.restyle = true
	})
}

// AppearanceSettings are the currently active global Cogent Core appearance settings.
var AppearanceSettings = &AppearanceSettingsData{
	Name:    "Appearance",
	File:    filepath.Join(TheApp.CogentCoreDataDir(), "appearance-settings.toml"),
	Tooltip: "The look of all apps: the color theme, zoom, spacing, and fonts",
}

// AppearanceSettingsData is the data type for the global Cogent Core appearance settings.
type AppearanceSettingsData struct { //types:add
	SettingsBase

	// the color theme.
	Theme Themes `default:"Auto"`

	// the language of the text of user interfaces, which is that of the
	// system by default. Text that there is no translation of is in English.
	Language LanguageName

	// the primary color used to generate the color scheme.
	Color color.RGBA `default:"#4285f4"`

	// overall zoom factor as a percentage of the default zoom.
	// Use Control +/- keyboard shortcut to change zoom level anytime.
	// Screen-specific zoom factor will be used if present, see 'Screens' field.
	Zoom float32 `default:"100" min:"10" max:"500" step:"10" format:"%g%%"`

	// the overall spacing factor as a percentage of the default amount of spacing
	// (higher numbers lead to more space and lower numbers lead to higher density).
	// Its default depends on the platform (see [DefaultSpacing]), so that
	// it is always saved, as there is no fixed default value to compare with.
	Spacing float32 `min:"10" max:"500" step:"10" format:"%g%%"`

	// the overall font size factor applied to all text as a percentage
	// of the default font size (higher numbers lead to larger text).
	FontSize float32 `default:"100" min:"10" max:"500" step:"10" format:"%g%%"`

	// Font size factor applied only to documentation and other
	// dense text contexts, not normal interactive elements.
	// It is a percentage of the base Font size setting (higher numbers
	// lead to larger text).
	DocsFontSize float32 `default:"100" min:"10" max:"500" step:"10" format:"%g%%"`

	// the size of the mouse cursor, as a percentage of its default size
	// (32 dp), which can be larger for accessibility.
	CursorSize float32 `default:"100" min:"50" max:"400" step:"25" format:"%g%%"`

	// the amount that alternating rows are highlighted when showing
	// tabular data (set to 0 to disable zebra striping).
	ZebraStripes float32 `default:"0" min:"0" max:"100" step:"10" format:"%g%%"`

	// screen-specific settings, which will override overall defaults if set,
	// so different screens can use different zoom levels.
	// Use 'Save screen zoom' in the toolbar to save the current zoom for the current
	// screen, and Control +/- keyboard shortcut to change this zoom level anytime.
	Screens map[string]ScreenSettings `edit:"-"`

	// text highlighting style / theme.
	Highlighting HighlightingName `default:"emacs"`

	// Text specifies text settings including the language, and the
	// font families for different styles of fonts.
	Text rich.SettingsData

	// only support closing the currently selected active tab;
	// if this is set to true, pressing the close button on other tabs
	// will take you to that tab, from which you can close it.
	OnlyCloseActiveTab bool `default:"false"`

	// the maximum number of items in a menu popup panel;
	// scroll bars are enforced beyond that size, or for
	// completion, this is the max number of items shown.
	MenuMax int `default:"30" min:"5" step:"1"`

	// length of inline elements to display for containers in Form widgets.
	InlineLengths InlineLengths `display:"inline"`
}

func (as *AppearanceSettingsData) Defaults() {
	as.Text.Defaults()
	as.Spacing = DefaultSpacing()
}

// DefaultSpacing returns the default [AppearanceSettingsData.Spacing] for
// the current platform: 100% on mobile platforms, which follows the
// touch-first sizes of Material Design 3, and 60% elsewhere, which is
// closer to the denser spacing of desktop platforms. It is 100% on the
// offscreen platform, so that the images of tests have the standard spacing.
func DefaultSpacing() float32 {
	if TheApp == nil {
		return 100
	}
	if p := TheApp.SystemPlatform(); p.IsMobile() || p == system.Offscreen {
		return 100
	}
	return 60
}

// InlineLengths has the length of inline elements to display for containers in Form widgets.
type InlineLengths struct {
	// the number of map elements at or below which an inline representation
	// of the map will be presented, which is more convenient for small #'s of properties
	Map int `default:"2" min:"1" step:"1"`

	// the number of elemental struct fields at or below which an inline representation
	// of the struct will be presented, which is more convenient for small structs
	Struct int `default:"4" min:"2" step:"1"`

	// the number of slice elements below which inline will be used
	Slice int `default:"4" min:"2" step:"1"`
}

// ConstantSpacing returns a spacing value (padding, margin, gap)
// that will remain constant regardless of changes in the
// [AppearanceSettings.Spacing] setting.
func ConstantSpacing(value float32) float32 {
	return value * 100 / AppearanceSettings.Spacing
}

// Themes are the different possible themes that a user can select in their settings.
type Themes int32 //enums:enum -trim-prefix Theme

const (
	// ThemeAuto indicates to use the theme specified by the operating system
	ThemeAuto Themes = iota

	// ThemeLight indicates to use a light theme
	ThemeLight

	// ThemeDark indicates to use a dark theme
	ThemeDark
)

func (as *AppearanceSettingsData) ShouldDisplay(field string) bool {
	switch field {
	case "Color":
		return !ForceAppColor
	}
	return true
}

// AppColor is the default primary color used to generate the color
// scheme. The user can still change the primary color used to generate
// the color scheme through [AppearanceSettingsData.Color] unless
// [ForceAppColor] is set to true, but this value will always take
// effect if the settings color is the default value. It defaults to
// Google Blue (#4285f4).
var AppColor = color.RGBA{66, 133, 244, 255}

// ForceAppColor is whether to prevent the user from changing the color
// scheme and make it always based on [AppColor].
var ForceAppColor bool

func (as *AppearanceSettingsData) Apply() { //types:add
	if ForceAppColor || (as.Color == color.RGBA{66, 133, 244, 255}) {
		colors.SetSchemes(AppColor)
	} else {
		colors.SetSchemes(as.Color)
	}
	switch as.Theme {
	case ThemeLight:
		colors.SetScheme(false)
	case ThemeDark:
		colors.SetScheme(true)
	case ThemeAuto:
		colors.SetScheme(system.TheApp.IsDark())
	}
	if as.Highlighting == "" {
		as.Highlighting = "emacs"
	}
	tag := as.Language.tag()
	translate.SetLanguage(tag)
	as.Text.Language = tslanguage.NewLanguage(tag)
	if rich.Settings != as.Text { // (only when changed, as it is read in other goroutines)
		rich.Settings = as.Text
	}

	// TODO(kai): move HiStyle to a separate text editor settings
	// if TheViewInterface != nil {
	// 	TheViewInterface.SetHiStyleDefault(as.HiStyle)
	// }

	as.applyCursorSize()
	as.applyDPI()
}

// applyCursorSize sets the size of the mouse cursor from [AppearanceSettingsData.CursorSize].
func (as *AppearanceSettingsData) applyCursorSize() {
	if as.CursorSize <= 0 {
		as.CursorSize = 100
	}
	system.TheApp.Cursor(nil).SetSize(units.Dp(32 * as.CursorSize / 100))
}

// updateLogicalDPI updates the screen LogicalDPI values according to current
// settings and zoom factor. set this as [system.UpdateLogicalDPIFunc] function.
func (as *AppearanceSettingsData) updateLogicalDPI() {
	// zoom is percentage, but LogicalDPIScale is multiplier
	if scale := as.Zoom / 100; system.LogicalDPIScale != scale {
		system.LogicalDPIScale = scale // (only when changed, as it is read in other goroutines)
	}
	// fmt.Println("system ldpi:", system.LogicalDPIScale)
	n := system.TheApp.NScreens()
	for i := range n {
		sc := system.TheApp.Screen(i)
		if sc == nil {
			continue
		}
		if scp, ok := as.Screens[sc.Name]; ok {
			// zoom is percentage, but LogicalDPIScale is multiplier
			system.SetLogicalDPIScale(sc.Name, scp.Zoom/100)
		}
		sc.UpdateLogicalDPI()
	}
}

// applyDPI updates the screen LogicalDPI values according to current
// settings and zoom factor, and then updates all open windows as well.
func (as *AppearanceSettingsData) applyDPI() {
	as.updateLogicalDPI()
	for _, w := range AllRenderWindows.Windows() {
		w.SystemWindow.SetLogicalDPI(w.SystemWindow.Screen().LogicalDPI)
		// this isn't DPI-related, but this is the most efficient place to do it
		w.SystemWindow.SetTitleBarIsDark(matcolor.SchemeIsDark)
	}
}

// deleteSavedWindowGeometries deletes the file that saves the position and size of
// each window, by screen, and clear current in-memory cache. You shouldn't generally
// need to do this, but sometimes it is useful for testing or windows that are
// showing up in bad places that you can't recover from.
func (as *AppearanceSettingsData) deleteSavedWindowGeometries() { //types:add
	theWindowGeometrySaver.deleteAll()
}

// ZebraStripesWeight returns a 0 to 0.2 alpha opacity factor to use in computing
// a zebra stripe color.
func (as *AppearanceSettingsData) ZebraStripesWeight() float32 {
	return as.ZebraStripes * 0.002
}

// DynamicsSettings are the global settings of the dynamics of user
// interactions: their times, distances and speeds.
var DynamicsSettings = &DynamicsSettingsData{
	Name:    "Dynamics",
	File:    filepath.Join(TheApp.CogentCoreDataDir(), "dynamics-settings.toml"),
	Tooltip: "How apps respond to you: the times, distances, and speeds of clicks, scrolling, swipes, drags, and tooltips. Only the settings that differ from their default values are saved.",
}

// SaveScreenZoom saves the current zoom factor for the current screen,
// which will then be used for this screen instead of overall default.
// Use the Control +/- keyboard shortcut to modify the screen zoom level.
func (as *AppearanceSettingsData) SaveScreenZoom() { //types:add
	sc := system.TheApp.Screen(0)
	sp, ok := as.Screens[sc.Name]
	if !ok {
		sp = ScreenSettings{}
	}
	sp.Zoom = as.Zoom
	if as.Screens == nil {
		as.Screens = make(map[string]ScreenSettings)
	}
	as.Screens[sc.Name] = sp
	errors.Log(SaveSettings(as))
}

// DynamicsSettingsData is the data type for the dynamics settings.
type DynamicsSettingsData struct { //types:add
	SettingsBase

	// SnackbarTimeout is the default amount of time until snackbars
	// disappear (snackbars show short updates about app processes
	// at the bottom of the screen)
	SnackbarTimeout time.Duration `default:"5s"`

	// The maximum time interval between button press events to count as a double-click
	DoubleClickInterval time.Duration `default:"500ms" min:"100ms" step:"50ms"`

	// How fast the scroll wheel moves, which is typically pixels per wheel step
	// but units can be arbitrary. It is generally impossible to standardize speed
	// and variable across devices, and we don't have access to the system settings,
	// so unfortunately you have to set it here.
	ScrollWheelSpeed float32 `default:"1" min:"0.01" step:"1"`

	// The duration over which the current scroll widget retains scroll focus,
	// such that subsequent scroll events are sent to it.
	ScrollFocusTime time.Duration `default:"1s" min:"100ms" step:"50ms"`

	// The distance of a swipe, as to switch tabs or go back to the previous
	// page, or of a pull down to refresh, before the content starts to move
	// with it, in dp (1/160 inch). A higher distance has more resistance.
	SwipeStartDistance float32 `default:"48" min:"0" max:"500" step:"4"`

	// The time for the content to move into place after a swipe
	SwipeAnimationTime time.Duration `default:"200ms" min:"0ms" max:"2s" step:"10ms"`

	// The amount of time to wait before initiating a slide event
	// (as opposed to a basic press event)
	SlideStartTime time.Duration `default:"50ms" min:"5ms" max:"1s" step:"5ms"`

	// The amount of time to wait before initiating a drag (drag and drop) event
	// (as opposed to a basic press or slide event)
	DragStartTime time.Duration `default:"150ms" min:"5ms" max:"1s" step:"5ms"`

	// The amount of time to wait between each repeat click event,
	// when the mouse is pressed down.  The first click is 8x this.
	RepeatClickTime time.Duration `default:"100ms" min:"5ms" max:"1s" step:"5ms"`

	// The number of pixels that must be moved before initiating a slide/drag
	// event (as opposed to a basic press event)
	DragStartDistance int `default:"4" min:"0" max:"100" step:"1"`

	// The amount of time to wait before initiating a long hover event (e.g., for opening a tooltip)
	LongHoverTime time.Duration `default:"250ms" min:"10ms" max:"10s" step:"10ms"`

	// The maximum number of pixels that mouse can move and still register a long hover event
	LongHoverStopDistance int `default:"5" min:"0" max:"1000" step:"1"`

	// The amount of time to wait before initiating a long press event (e.g., for opening a tooltip)
	LongPressTime time.Duration `default:"500ms" min:"10ms" max:"10s" step:"10ms"`

	// The maximum number of pixels that mouse/finger can move and still register a long press event
	LongPressStopDistance int `default:"50" min:"0" max:"1000" step:"1"`

	// the amount of time to wait before offering completions
	CompleteWaitDuration time.Duration `default:"0ms" min:"0ms" max:"10s" step:"10ms"`

	// The amount of time to wait after a change in a document before checking
	// the spelling of all of it
	SpellCheckDelay time.Duration `default:"750ms" min:"0ms" max:"10s" step:"50ms"`

	// time interval for cursor blinking on and off -- set to 0 to disable blinking
	CursorBlinkTime time.Duration `default:"500ms" min:"0ms" max:"1s" step:"5ms"`

	// The amount of time to wait before trying to autoscroll again
	LayoutAutoScrollDelay time.Duration `default:"25ms" min:"1ms" step:"5ms"`

	// number of steps to take in PageUp / Down events in terms of number of items
	LayoutPageSteps int `default:"10" min:"1" step:"1"`

	// the amount of time between keypresses to combine characters into name
	// to search for within layout -- starts over after this delay.
	LayoutFocusNameTimeout time.Duration `default:"500ms" min:"0ms" max:"5s" step:"20ms"`

	// the amount of time since last focus name event to allow tab to focus
	// on next element with same name.
	LayoutFocusNameTabTime time.Duration `default:"2s" min:"10ms" max:"10s" step:"100ms"`
}

func (ts *DynamicsSettingsData) Defaults() {
}

func (ts *DynamicsSettingsData) Apply() {
	events.ScrollWheelSpeed = ts.ScrollWheelSpeed
}

// ScreenSettings are per-screen settings that override the global settings.
type ScreenSettings struct { //types:add

	// overall zoom factor as a percentage of the default zoom
	Zoom float32 `default:"100" min:"10" max:"1000" step:"10" format:"%g%%"`
}

// SystemSettings are the currently active Cogent Core system settings.
var SystemSettings = &SystemSettingsData{
	Name:    "System",
	File:    filepath.Join(TheApp.CogentCoreDataDir(), "system-settings.toml"),
	Tooltip: "Keyboard shortcuts, text editing, your user information, and favorite paths",
}

// SystemSettingsData is the data type of the global Cogent Core settings.
type SystemSettingsData struct { //types:add
	SettingsBase

	// The keyboard shortcut map to use
	KeyMap keymap.MapName

	// The keyboard shortcut maps available as options for Key map.
	// To modify the standard default maps, click Set on, and then
	// you can edit the maps -- any changes will be saved. To use
	// the standard maps, including automatic updates from updated
	// versions of the software, leave Set off.
	KeyMaps option.Option[keymap.Maps]

	// text editor settings
	Editor text.EditorSettings

	// DateFormat is the format of dates of the system, as set in its
	// settings for language and region, which is used by date inputs.
	DateFormat string `edit:"-" save:"-"`

	// TimeFormat is the format of times of the system, as set in its
	// settings for language and region (as a 24-hour clock), which is used
	// by time inputs.
	TimeFormat string `edit:"-" save:"-"`

	// formats are the formats of dates and times of the system,
	// as Go layouts (see [SystemSettingsData.Formats]).
	formats system.LocaleFormats

	// user info, which is partially filled-out automatically if empty
	// when settings are first created.
	User User

	// the limit of file size, above which user will be prompted before
	// opening / copying, etc.
	BigFileSize int `default:"10000000"`

	// maximum number of saved paths to save in FilePicker
	SavedPathsMax int `default:"50"`

	// favorite paths, shown in FilePicker and also editable there
	FavPaths favoritePaths
}

func (ss *SystemSettingsData) Defaults() {
	ss.KeyMap = keymap.DefaultMap
	ss.KeyMaps.Value = keymap.AvailableMaps
	ss.FavPaths.setToDefaults()
	ss.updateUser()
	ss.updateFormats()
}

// Apply detailed settings to all the relevant settings.
func (ss *SystemSettingsData) Apply() { //types:add
	if ss.KeyMaps.Valid {
		keymap.AvailableMaps = ss.KeyMaps.Value
	}
	if ss.KeyMap != "" {
		keymap.SetActiveMapName(ss.KeyMap)
	}
	ss.updateFormats()
	np := len(ss.FavPaths)
	for i := range np {
		if ss.FavPaths[i].Icon == "" || ss.FavPaths[i].Icon == "folder" {
			ss.FavPaths[i].Icon = icons.Folder
		}
	}
}

func (ss *SystemSettingsData) Open() error {
	fnm := ss.Filename()
	err := tomlx.Open(ss, fnm)
	if len(ss.FavPaths) == 0 {
		ss.FavPaths.setToDefaults()
	}
	return err
}

// updateFormats updates the formats of dates and times from the system,
// which can change while the app runs, and their display.
func (ss *SystemSettingsData) updateFormats() {
	if TheApp == nil || TheApp.App == nil {
		return
	}
	ss.formats = TheApp.LocaleFormats()
	ss.DateFormat = layoutText(ss.formats.Date)
	ss.TimeFormat = layoutText(ss.formats.Time)
}

// Formats returns the formats of dates and times of the system, as Go
// [time] layouts, as set by the user in its settings for language and
// region (#1138).
func (ss *SystemSettingsData) Formats() system.LocaleFormats {
	if ss.formats.Date == "" {
		ss.updateFormats()
	}
	if ss.formats.Date == "" { // (no app yet)
		return system.DefaultLocaleFormats("en-US")
	}
	return ss.formats
}

// DateLayout returns the Go [time] layout for displaying dates
// to the user, and parsing them, from the system settings.
func (ss *SystemSettingsData) DateLayout() string {
	return ss.Formats().Date
}

// TimeLayout returns the Go [time] layout for displaying times of day
// to the user, and parsing them, from the system settings.
func (ss *SystemSettingsData) TimeLayout() string {
	return ss.Formats().Time
}

// Clock24 returns whether times are shown with a 24-hour clock
// (instead of AM and PM), from the system settings.
func (ss *SystemSettingsData) Clock24() bool {
	return ss.Formats().Clock24()
}

// layoutTokens are the parts of Go time layouts and their text for
// users, for [layoutText], longest first where one is a prefix of another.
var layoutTokens = []struct{ layout, text string }{
	{"January", "MMMM"}, {"Jan", "MMM"}, {"Monday", "dddd"}, {"Mon", "ddd"},
	{"2006", "YYYY"}, {"15", "HH"}, {"01", "MM"}, {"02", "DD"}, {"03", "hh"},
	{"04", "mm"}, {"05", "ss"}, {"PM", "AM/PM"},
	{"1", "M"}, {"2", "D"}, {"3", "h"}, {"4", "m"}, {"5", "s"},
}

// layoutText returns the text for users of the given Go time layout,
// such as MM/DD/YYYY for 01/02/2006.
func layoutText(layout string) string {
	var b strings.Builder
outer:
	for len(layout) > 0 {
		for _, t := range layoutTokens {
			if strings.HasPrefix(layout, t.layout) {
				b.WriteString(t.text)
				layout = layout[len(t.layout):]
				continue outer
			}
		}
		b.WriteByte(layout[0])
		layout = layout[1:]
	}
	return b.String()
}

// parseLayout returns the given Go time layout for parsing what users type,
// which accepts numbers with or without leading zeros (1 or 01).
func parseLayout(layout string) string {
	return strings.NewReplacer("01", "1", "02", "2", "03", "3").Replace(layout)
}

// updateUser gets the user info from the OS
func (ss *SystemSettingsData) updateUser() {
	usr, err := user.Current()
	if err == nil {
		ss.User.User = *usr
	}
}

// User basic user information that might be needed for different apps
type User struct { //types:add
	user.User

	// default email address -- e.g., for recording changes in a version control system
	Email string
}

////////  FavoritePaths

// favoritePathItem represents one item in a favorite path list, for display of
// favorites. Is an ordered list instead of a map because user can organize
// in order
type favoritePathItem struct { //types:add

	// icon for item
	Icon icons.Icon

	// name of the favorite item
	Name string `width:"20"`

	// the path of the favorite item
	Path string `table:"-select"`
}

// Label satisfies the Labeler interface
func (fi favoritePathItem) Label() string {
	return fi.Name
}

// favoritePaths is a list (slice) of favorite path items
type favoritePaths []favoritePathItem

// setToDefaults sets the paths to default values
func (pf *favoritePaths) setToDefaults() {
	*pf = make(favoritePaths, len(defaultPaths))
	copy(*pf, defaultPaths)
}

// findPath returns index of path on list, or -1, false if not found
func (pf *favoritePaths) findPath(path string) (int, bool) {
	for i, fi := range *pf {
		if fi.Path == path {
			return i, true
		}
	}
	return -1, false
}

// defaultPaths are default favorite paths
var defaultPaths = favoritePaths{
	{icons.Home, "home", "~"},
	{icons.DesktopMac, "Desktop", "~/Desktop"},
	{icons.Document, "Documents", "~/Documents"},
	{icons.Download, "Downloads", "~/Downloads"},
	{icons.Computer, "root", "/"},
}

////////  FilePaths

// FilePaths represents a set of file paths.
type FilePaths []string

// recentPaths are the recently opened paths in the file picker.
var recentPaths FilePaths

// Open file paths from a json-formatted file.
func (fp *FilePaths) Open(filename string) error { //types:add
	err := jsonx.Open(fp, filename)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errors.Log(err)
	}
	return err
}

// Save file paths to a json-formatted file.
func (fp *FilePaths) Save(filename string) error { //types:add
	return errors.Log(jsonx.Save(fp, filename))
}

// AddPath inserts a path to the file paths (at the start), subject to max
// length -- if path is already on the list then it is moved to the start.
func (fp *FilePaths) AddPath(path string, max int) {
	stringsx.InsertFirstUnique((*[]string)(fp), path, max)
}

// savedPathsFilename is the name of the saved file paths file in
// the Cogent Core data directory.
const savedPathsFilename = "saved-paths.json"

// saveRecentPaths saves the active RecentPaths to data dir
func saveRecentPaths() {
	pdir := TheApp.CogentCoreDataDir()
	pnm := filepath.Join(pdir, savedPathsFilename)
	errors.Log(recentPaths.Save(pnm))
}

// openRecentPaths loads the active RecentPaths from data dir
func openRecentPaths() {
	pdir := TheApp.CogentCoreDataDir()
	pnm := filepath.Join(pdir, savedPathsFilename)
	err := recentPaths.Open(pnm)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errors.Log(err)
	}
}

////////  DebugSettings

// DebugSettings are the currently active debugging settings
var DebugSettings = &DebugSettingsData{
	Name:    "Debug",
	File:    filepath.Join(TheApp.CogentCoreDataDir(), "debug-settings.toml"),
	Tooltip: "Traces of updates, rendering, layout, and events, for developers",
}

// DebugSettingsData is the data type for debugging settings.
type DebugSettingsData struct { //types:add
	SettingsBase

	// Print a trace of updates that trigger re-rendering
	UpdateTrace bool

	// Print a trace of the nodes rendering
	RenderTrace bool

	// Print a trace of all layouts
	LayoutTrace bool

	// Print more detailed info about the underlying layout computations
	LayoutTraceDetail bool

	// Print a trace of window events
	WindowEventTrace bool

	// Print the stack trace leading up to win publish events
	// which are expensive
	WindowRenderTrace bool

	// Print a trace of window geometry saving / loading functions
	WindowGeometryTrace bool

	// Print a trace of keyboard events
	KeyEventTrace bool

	// Print a trace of event handling
	EventTrace bool

	// Print a trace of focus changes
	FocusTrace bool

	// Print a trace of DND event handling
	DNDTrace bool

	// DisableWindowGeometrySaver disables the saving and loading of window geometry
	// data to allow for easier testing of window manipulation code.
	DisableWindowGeometrySaver bool

	// Print a trace of Go language completion and lookup process
	GoCompleteTrace bool

	// Print a trace of Go language type parsing and inference process
	GoTypeTrace bool

	// TextDisplayCheck checks that each render of a text editor shows the
	// text of its lines, as they are wrapped, at its scroll position, and
	// logs the state of the editor and the keys typed before when it does
	// not (as for the start of a line not shown after typing at its end).
	TextDisplayCheck bool
}

func (db *DebugSettingsData) Defaults() {
	// TODO(kai/binsize): figure out how to do this without dragging in parse langs dependency
	// db.GoCompleteTrace = golang.CompleteTrace
	// db.GoTypeTrace = golang.TraceTypes
}

func (db *DebugSettingsData) Apply() {
	// golang.CompleteTrace = db.GoCompleteTrace
	// golang.TraceTypes = db.GoTypeTrace
}

// settingsEditorToolbarBase is the base toolbar configuration
// function used in [SettingsEditor].
func settingsEditorToolbarBase(p *tree.Plan) {
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(AppearanceSettings.SaveScreenZoom).SetIcon(icons.ZoomIn)
		w.SetAfterFunc(func() {
			AppearanceSettings.Apply()
			UpdateAll()
		})
	})
}

// SettingsWindow opens a window for editing user settings.
func SettingsWindow() { //types:add
	if RecycleMainWindow(&AllSettings) {
		return
	}
	d := NewBody("Settings").SetData(&AllSettings)
	SettingsEditor(d)
	d.RunWindow()
}

// SettingsEditor adds to the given body an editor of user settings.
func SettingsEditor(b *Body) {
	b.AddTopBar(func(bar *Frame) {
		tb := NewToolbar(bar)
		tb.Maker(settingsEditorToolbarBase)
		for _, se := range editorSettings() {
			tb.Maker(se.MakeToolbar)
		}
		tb.AddOverflowMenu(func(m *Scene, pos image.Point) {
			NewFuncButton(m).SetFunc(resetAllSettings).SetConfirm(true).SetText("Reset settings").SetIcon(icons.Delete)
			NewFuncButton(m).SetFunc(AppearanceSettings.deleteSavedWindowGeometries).SetConfirm(true).SetIcon(icons.Delete)
			NewFuncButton(m).SetFunc(ProfileToggle).SetShortcut("Control+Alt+R").SetText("Profile performance").SetIcon(icons.Analytics)
		})
	})

	tabs := NewTabs(b)

	for _, se := range editorSettings() { // the app settings first
		fr, tab := tabs.NewTab(se.Label())
		if st, ok := se.(SettingsTooltiper); ok {
			if tt := st.SettingsTooltip(); tt != "" {
				tab.SetTooltip(tt)
			}
		}

		NewForm(fr).SetStruct(se).OnChange(func(e events.Event) {
			UpdateSettings(fr, se)
		})
	}
}
