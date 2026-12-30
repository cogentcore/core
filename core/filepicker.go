// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"context"
	"fmt"
	"image"
	"io/fs"
	"log"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/mitchellh/go-homedir"

	"cogentcore.org/core/base/dirsort"
	"cogentcore.org/core/base/elide"
	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/sharedfile"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/cursors"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/parse/complete"
	"cogentcore.org/core/tree"
)

// FilePickerSettings are the settings of the [FilePicker] that it keeps
// as the user changes them, such as the widths of its columns, in
// filepicker_settings.json in the Cogent Core data directory, which is
// shared by all apps (see [sharedfile]). It is read again when a file
// picker is opened, if another app has changed it. New settings are
// added as new fields, which are ignored by older versions, and are the
// zero value when read from an older file, so the zero value of each
// field must be its default.
type FilePickerSettings struct {

	// ColumnWidths are the widths of the columns of the table of files,
	// in Dp, by field name, for the columns whose widths the user has set
	// (see [Table.ColumnWidths]); the others have automatic widths.
	ColumnWidths map[string]float32 `json:",omitempty"`
}

// filePickerSettings is the file of the [FilePickerSettings], protected by
// a mutex, as file pickers can be in different windows.
var filePickerSettings struct {
	mu   sync.Mutex
	file sharedfile.File[FilePickerSettings]
}

// filePickerSettingsPath returns the path of the [FilePickerSettings] file.
// It is that of the current app, as it changes in tests.
func filePickerSettingsPath() string {
	return filepath.Join(TheApp.CogentCoreDataDir(), "filepicker_settings.json")
}

// loadFilePickerSettings returns the [FilePickerSettings], read again
// from their file if it has changed since it was last read.
func loadFilePickerSettings() FilePickerSettings {
	fs := &filePickerSettings
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.file.Path = filePickerSettingsPath()
	errors.Log(fs.file.Reload())
	s := fs.file.Data
	s.ColumnWidths = maps.Clone(s.ColumnWidths) // not shared with the file
	return s
}

// updateFilePickerSettings changes the [FilePickerSettings] with the given
// function and saves them, with the changes of other apps (see
// [sharedfile.File.Update]).
func updateFilePickerSettings(change func(s *FilePickerSettings)) error {
	fs := &filePickerSettings
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.file.Path = filePickerSettingsPath()
	return fs.file.Update(change)
}

// FilePicker is a widget for selecting files.
type FilePicker struct {
	Frame

	// Filterer is an optional filtering function for which files to display.
	Filterer FilePickerFilterer `display:"-" json:"-" xml:"-"`

	// SelectDirs makes the file picker select a directory (folder) instead
	// of a file: it only shows directories, and the selected file is the
	// selected directory, or else the current one.
	SelectDirs bool

	// ShowAllFiles shows all of the files: the hidden ones, whose names
	// start with a dot, and, if there are extensions (set with
	// [FilePicker.SetExtensions], or else that of the selected file),
	// those without them. The user can set it with the Show all switch
	// in the toolbar.
	ShowAllFiles bool

	// SaveMode makes the file picker choose a file to save to, which can
	// be a new one: the extension is added to a new name without it, and
	// the dialog of a [FileButton] asks whether to overwrite an existing
	// file when it is accepted.
	SaveMode bool

	// directory is the absolute path to the directory of files to display.
	directory string

	// selectedFilename is the name of the currently selected file,
	// not including the directory. See [FilePicker.SelectedFile]
	// for the full path.
	selectedFilename string

	// extensions is a list of the target file extensions.
	// If there are multiple, they must be comma separated.
	// The extensions must include the dot (".") at the start.
	// They must be set using [FilePicker.SetExtensions].
	extensions string

	// extensionMap is a map of lower-cased extensions from Extensions.
	// It used for highlighting files with one of these extensions;
	// maps onto original Extensions value.
	extensionMap map[string]string

	// toolbarMakers add the items of the app to the toolbar
	// (see [FilePicker.ToolbarMaker]).
	toolbarMakers []func(p *tree.Plan)

	// files for current directory
	files []*fileinfo.FileInfo

	// index of currently selected file in Files list (-1 if none)
	selectedIndex int

	// stopWatch stops watching the current directory for changes, if set.
	stopWatch context.CancelFunc

	// Previous path that was processed via UpdateFiles
	prevPath string

	favoritesTable, filesTable  *Table
	selectField, extensionField *TextField
}

func (fp *FilePicker) Init() {
	fp.Frame.Init()
	fp.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
	})

	fp.OnKeyChord(func(e events.Event) {
		kf := keymap.Of(e.KeyChord())
		if DebugSettings.KeyEventTrace {
			slog.Info("FilePicker KeyInput", "widget", fp, "keyFunction", kf)
		}
		switch kf {
		case keymap.Jump, keymap.WordLeft:
			e.SetHandled()
			fp.directoryUp()
		case keymap.Insert, keymap.InsertAfter, keymap.Open, keymap.SelectMode:
			e.SetHandled()
			if fp.selectFile() {
				fp.Send(events.DoubleClick, e) // will close dialog
			}
		case keymap.Search:
			e.SetHandled()
			sf := fp.selectField
			sf.SetFocus()
		}
	})

	fp.Maker(func(p *tree.Plan) {
		if fp.directory == "" {
			fp.SetFilename("") // default to current directory
		}
		if len(recentPaths) == 0 {
			openRecentPaths()
		}
		recentPaths.AddPath(fp.directory, SystemSettings.SavedPathsMax)
		saveRecentPaths()
		fp.readFiles()

		if fp.prevPath != fp.directory {
			fp.watchDirectory()
			fp.prevPath = fp.directory
		}

		tree.AddAt(p, "path", func(w *Chooser) {
			Bind(&fp.directory, w)
			w.SetEditable(true).SetDefaultNew(true)
			w.AddItemsFunc(func() {
				fp.addRecentPathItems(&w.Items)
			})
			w.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 0)
			})
			w.OnChange(func(e events.Event) {
				fp.updateFilesEvent()
			})
		})
		tree.AddAt(p, "files", func(w *Frame) {
			w.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 1)
			})
			w.Maker(fp.makeFilesRow)
		})
		tree.AddAt(p, "selected", func(w *Frame) {
			w.Styler(func(s *styles.Style) {
				s.Grow.Set(1, 0)
				s.Gap.X.Dp(4)
			})
			w.Maker(fp.makeSelectedRow)
		})
	})
}

func (fp *FilePicker) Destroy() {
	fp.Frame.Destroy()
	if fp.stopWatch != nil {
		fp.stopWatch()
		fp.stopWatch = nil
	}
}

// FilePickerFilterer is a filtering function for files; returns true if the
// file should be visible in the picker, and false if not
type FilePickerFilterer func(fp *FilePicker, fi *fileinfo.FileInfo) bool

// FilePickerDirOnlyFilter is a [FilePickerFilterer] that only shows directories (folders).
func FilePickerDirOnlyFilter(fp *FilePicker, fi *fileinfo.FileInfo) bool {
	return fi.IsDir()
}

// FilePickerExtensionOnlyFilter is a [FilePickerFilterer] that only shows files that
// match the target extensions, and directories.
func FilePickerExtensionOnlyFilter(fp *FilePicker, fi *fileinfo.FileInfo) bool {
	if fi.IsDir() {
		return true
	}
	ext := strings.ToLower(filepath.Ext(fi.Name))
	_, has := fp.extensionMap[ext]
	return has
}

// SetFilename sets the directory and filename of the file picker
// from the given filepath.
func (fp *FilePicker) SetFilename(filename string) *FilePicker {
	fp.directory, fp.selectedFilename = filepath.Split(filename)
	fp.directory = errors.Log1(filepath.Abs(fp.directory))
	return fp
}

// SelectedFile returns the full path to the currently selected file.
func (fp *FilePicker) SelectedFile() string {
	sf := fp.selectField
	sf.editDone()
	return filepath.Join(fp.directory, fp.selectedFilename)
}

// SelectedFileInfo returns the currently selected [fileinfo.FileInfo] or nil.
func (fp *FilePicker) SelectedFileInfo() *fileinfo.FileInfo {
	if fp.selectedIndex < 0 || fp.selectedIndex >= len(fp.files) {
		return nil
	}
	return fp.files[fp.selectedIndex]
}

// selectFile selects the current file as the selection.
// if a directory it opens the directory and returns false.
// if a file it selects the file and returns true.
// if no selection, returns false.
func (fp *FilePicker) selectFile() bool {
	if fi := fp.SelectedFileInfo(); fi != nil {
		if fi.IsDir() {
			fp.directory = filepath.Join(fp.directory, fi.Name)
			fp.selectedFilename = ""
			fp.selectedIndex = -1
			fp.updateFilesEvent()
			return false
		}
		return true
	}
	return false
}

func (fp *FilePicker) MakeToolbar(p *tree.Plan) {
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(fp.directoryUp).SetIcon(icons.ArrowUpward).SetKey(keymap.Jump).SetText("Up")
	})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(fp.addPathToFavorites).SetIcon(icons.Favorite).SetText("Favorite")
	})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(fp.updateFilesEvent).SetIcon(icons.Refresh).SetText("Update")
	})
	tree.Add(p, func(w *FuncButton) {
		w.SetFunc(fp.newFolder).SetIcon(icons.CreateNewFolder)
	})
	tree.Add(p, func(w *Switch) {
		w.SetText("Show all")
		Bind(&fp.ShowAllFiles, w)
		w.OnChange(func(e events.Event) {
			fp.updateFilesEvent()
		})
		w.Updater(func() {
			tip := "Show all of the files, including the hidden ones (whose names start with a dot)"
			if len(fp.extensionMap) > 0 && !fp.SelectDirs {
				tip += ", and those without the extension(s): " + fp.extensions
			}
			w.SetTooltip(tip)
		})
	})
	for _, m := range fp.toolbarMakers {
		m(p)
	}
}

// ToolbarMaker adds the given function that adds items to the toolbar
// of the file picker (see [FilePicker.MakeToolbar]), after its standard
// ones, such as buttons for actions of the app on the selected file.
func (fp *FilePicker) ToolbarMaker(m func(p *tree.Plan)) *FilePicker {
	fp.toolbarMakers = append(fp.toolbarMakers, m)
	return fp
}

// showFile returns whether the given file is shown in the file picker:
// not hidden (a name starting with a dot), a directory when
// [FilePicker.SelectDirs], and else with one of the extensions when
// they are set, unless [FilePicker.ShowAllFiles]; and then as the
// [FilePicker.Filterer] returns.
func (fp *FilePicker) showFile(fi *fileinfo.FileInfo) bool {
	if fp.Filterer != nil && !fp.Filterer(fp, fi) {
		return false
	}
	if fp.SelectDirs && !fi.IsDir() {
		return false
	}
	if fp.ShowAllFiles {
		return true
	}
	if strings.HasPrefix(fi.Name, ".") {
		return false
	}
	if fi.IsDir() || len(fp.extensionMap) == 0 {
		return true
	}
	_, has := fp.extensionMap[strings.ToLower(filepath.Ext(fi.Name))]
	return has
}

func (fp *FilePicker) addRecentPathItems(items *[]ChooserItem) {
	for _, sp := range recentPaths {
		*items = append(*items, ChooserItem{
			Value: sp,
		})
	}
	// TODO: file picker reset and edit recent paths buttons not working
	// *items = append(*items, ChooserItem{
	// 	Value:           "Reset recent paths",
	// 	Icon:            icons.Refresh,
	// 	SeparatorBefore: true,
	// 	Func: func() {
	// 		recentPaths = make(FilePaths, 1, SystemSettings.SavedPathsMax)
	// 		recentPaths[0] = fp.directory
	// 		fp.Update()
	// 	},
	// })
	// *items = append(*items, ChooserItem{
	// 	Value: "Edit recent paths",
	// 	Icon:  icons.Edit,
	// 	Func: func() {
	// 		fp.editRecentPaths()
	// 	},
	// })
}

func (fp *FilePicker) makeFilesRow(p *tree.Plan) {
	tree.AddAt(p, "favorites", func(w *Table) {
		fp.favoritesTable = w
		w.SetSliceRowSelection(-1, nil)
		w.SetReadOnly(true)
		w.ReadOnlyKeyNav = false // keys must go to files, not favorites
		w.Styler(func(s *styles.Style) {
			s.Grow.Set(0, 1)
			s.Min.X.Ch(25)
			s.Overflow.X = styles.OverflowHidden
		})
		w.SetSlice(&SystemSettings.FavPaths)
		w.OnSelect(func(e events.Event) {
			fp.favoritesSelect(w.SelectedIndex())
		})
		w.Updater(func() {
			w.resetSelectedRows()
		})
	})
	tree.AddAt(p, "files", func(w *Table) {
		fp.filesTable = w
		w.SetReadOnly(true)
		w.SetSlice(&fp.files)
		// the widths of the columns that the user sets are kept for all
		// file pickers, of all apps (see [FilePickerSettings]); the table
		// only sends a change for them, as it is read only
		w.ColumnWidths = loadFilePickerSettings().ColumnWidths
		w.OnChange(func(e events.Event) {
			widths := maps.Clone(w.ColumnWidths)
			errors.Log(updateFilePickerSettings(func(s *FilePickerSettings) {
				s.ColumnWidths = widths
			}))
		})
		w.SelectedField = "Name"
		w.SelectedValue = fp.selectedFilename
		// sorted in the sort order of the directory, which the user sets for
		// it, for all apps, by sorting by a column (see [dirsort.For]); when
		// the files are sorted by more than one column, the first one is the
		// sort order of the directory, and when they are not sorted, it is
		// the default
		w.SortFunc = fp.sortFiles
		w.OnSort = func() {
			s := dirsort.Default
			first, _, _ := strings.Cut(w.SortFieldName(), ",")
			if p, ok := dirsort.Parse(first); ok {
				s = p
			}
			errors.Log(dirsort.Set(fp.directory, s))
		}
		w.Updater(func() {
			s := dirsort.For(fp.directory).String()
			if first, _, _ := strings.Cut(w.SortFieldName(), ","); first != s {
				w.SetSortFieldName(s)
			}
		})
		w.TableStyler = func(w Widget, s *styles.Style, row, col int) {
			fn := fp.files[row].Name
			ext := strings.ToLower(filepath.Ext(fn))
			if _, has := fp.extensionMap[ext]; has {
				s.Color = colors.Scheme.Primary.Base
			} else {
				s.Color = colors.Scheme.OnSurface
			}
		}
		w.Styler(func(s *styles.Style) {
			s.Cursor = cursors.Pointer
			s.SetAbilities(true, abilities.Draggable, abilities.Droppable)
		})
		fp.handleFilesDND(w)
		w.OnSelect(func(e events.Event) {
			fp.fileSelect(w.SelectedIndex())
		})
		w.OnDoubleClick(func(e events.Event) {
			if w.clickSelectEvent(e) {
				if !fp.selectFile() {
					e.SetHandled() // don't pass along; keep dialog open
				} else {
					fp.Scene.sendKey(keymap.Accept, e) // activates Ok button code
				}
			}
		})
		w.ContextMenus = nil
		w.AddContextMenu(func(m *Scene, pos image.Point) {
			open := NewButton(m).SetText("Open").SetIcon(icons.Open)
			open.SetTooltip("Open the selected file using the default app")
			open.OnClick(func(e events.Event) {
				TheApp.OpenURL(fsx.FileURL(fp.SelectedFile()))
			})
			if TheApp.Platform() == system.Web {
				open.SetText("Download").SetIcon(icons.Download).SetTooltip("Download this file to your device")
			}
			if si := w.SelectedIndex(); si >= 0 && si < len(fp.files) {
				if fi := fp.files[si]; !fi.IsDir() {
					OpenWithMenuItems(m, fi.Path)
				}
			}
			NewSeparator(m)
			NewButton(m).SetText("Duplicate").SetIcon(icons.FileCopy).
				SetTooltip("Make a copy of the selected file").
				OnClick(func(e events.Event) {
					fn := fp.files[w.SelectedIndex()]
					fn.Duplicate()
					fp.updateFilesEvent()
				})
			tip := "Delete moves the selected file to the trash / recycling bin"
			if TheApp.Platform().IsMobile() {
				tip = "Delete deletes the selected file"
			}
			NewButton(m).SetText("Delete").SetIcon(icons.Delete).
				SetTooltip(tip).
				OnClick(func(e events.Event) {
					fn := fp.files[w.SelectedIndex()]
					fb := NewSoloFuncButton(w).SetFunc(fn.Delete).SetConfirm(true).SetAfterFunc(fp.updateFilesEvent)
					fb.SetTooltip(tip)
					fb.CallFunc()
				})
			NewButton(m).SetText("Rename").SetIcon(icons.EditNote).
				SetTooltip("Rename the selected file").
				OnClick(func(e events.Event) {
					fn := fp.files[w.SelectedIndex()]
					CallRenameFunc(w, fn.Rename, fn.Name, fp.updateFilesEvent)
				})
			NewButton(m).SetText("Info").SetIcon(icons.Info).
				SetTooltip("View information about the selected file").
				OnClick(func(e events.Event) {
					fn := fp.files[w.SelectedIndex()]
					d := NewBody(translate.Sprintf("Info: %s", fn.Name))
					NewForm(d).SetStruct(&fn).SetReadOnly(true)
					d.AddOKOnly().RunWindowDialog(w)
				})
			NewSeparator(m)
			NewFuncButton(m).SetFunc(fp.newFolder).SetIcon(icons.CreateNewFolder)
		})
		// w.Updater(func() {})
	})
}

func (fp *FilePicker) makeSelectedRow(selected *tree.Plan) {
	tree.AddAt(selected, "file-text", func(w *Text) {
		w.SetText("File: ")
		w.SetTooltip("Enter file name here (or select from list above)")
		w.Updater(func() {
			if fp.SelectDirs {
				w.SetText("Folder: ").SetTooltip("Enter the folder name here (or select it in the list above), or leave it empty for the current folder")
			}
		})
		w.Styler(func(s *styles.Style) {
			s.SetTextWrap(false)
		})
	})

	tree.AddAt(selected, "file", func(w *TextField) {
		fp.selectField = w
		w.SetText(fp.selectedFilename)
		w.Updater(func() {
			w.SetTooltip(translate.Sprintf("Enter the file name. Special keys: up/down to move selection; %s or %s to go up to parent folder; %s or %s or %s or %s to select current file (if directory, goes into it, if file, selects and closes); %s or %s for prev / next history item; %s return to this field", keymap.WordLeft.ChordLabel(), keymap.Jump.ChordLabel(), keymap.SelectMode.ChordLabel(), keymap.Insert.ChordLabel(), keymap.InsertAfter.ChordLabel(), keymap.Open.ChordLabel(), keymap.HistPrev.ChordLabel(), keymap.HistNext.ChordLabel(), keymap.Search.ChordLabel()))
		})
		w.SetCompleter(fp, fp.fileComplete, fp.fileCompleteEdit)
		w.Styler(func(s *styles.Style) {
			s.Min.X.Ch(60)
			s.Max.X.Zero()
			s.Grow.Set(1, 0)
		})
		w.OnChange(func(e events.Event) {
			fp.setSelectedFile(w.Text())
		})
		w.OnKeyChord(func(e events.Event) {
			kf := keymap.Of(e.KeyChord())
			if kf == keymap.Accept {
				fp.setSelectedFile(w.Text())
			}
		})
		w.StartFocus()
		w.Updater(func() {
			w.SetText(fp.selectedFilename)
		})
	})

	if fp.SelectDirs {
		fp.extensionField = nil
		return
	}
	tree.AddAt(selected, "extension-text", func(w *Text) {
		w.SetText("Extension(s):").SetTooltip("The extension(s) of the files to show; if there are several, separate them with commas")
		w.Styler(func(s *styles.Style) {
			s.SetTextWrap(false)
		})
	})

	tree.AddAt(selected, "extension", func(w *TextField) {
		fp.extensionField = w
		w.SetText(fp.extensions)
		w.OnChange(func(e events.Event) {
			fp.SetExtensions(w.Text()).updateFilesEvent()
		})
	})
}

// watchDirectory starts watching the current directory for changes
// to its files, updating the file picker after them, and stops
// watching any previous directory.
func (fp *FilePicker) watchDirectory() {
	if fp.stopWatch != nil {
		fp.stopWatch()
		fp.stopWatch = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	err := watchFilePickerDir(ctx, fp.directory, func() {
		// We are not in the event loop, so we update with the lock,
		// only if the file picker is still shown.
		if fp.AsyncLockIfShown() {
			fp.Update()
			fp.AsyncUnlock()
		}
	})
	if err != nil {
		cancel()
		return // e.g., a directory that does not exist
	}
	fp.stopWatch = cancel
}

// updateFilesEvent updates the list of files and other views for the current path.
func (fp *FilePicker) updateFilesEvent() { //types:add
	fp.readFiles()
	fp.Update()
	// sf := fv.SelectField()
	// sf.SetFocusEvent()
}

func (fp *FilePicker) readFiles() {
	effpath, err := filepath.EvalSymlinks(fp.directory)
	if err != nil {
		log.Printf("FilePicker Path: %v could not be opened -- error: %v\n", effpath, err)
		return
	}
	_, err = os.Lstat(effpath)
	if err != nil {
		log.Printf("FilePicker Path: %v could not be opened -- error: %v\n", effpath, err)
		return
	}

	fp.files = make([]*fileinfo.FileInfo, 0, 1000)
	filepath.Walk(effpath, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			emsg := fmt.Sprintf("Path %q: Error: %v", effpath, err)
			// if fv.Scene != nil {
			// 	PromptDialog(fv, DlgOpts{Title: "FilePicker UpdateFiles", emsg, Ok: true, Cancel: false}, nil)
			// } else {
			log.Printf("FilePicker error: %v\n", emsg)
			// }
			return nil // ignore
		}
		if path == effpath { // proceed..
			return nil
		}
		fi, ferr := fileinfo.NewFileInfo(path)
		if ferr == nil && fp.showFile(fi) { // (fi is nil for an error)
			fp.files = append(fp.files, fi)
		}
		if info.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
}

// updateFavorites updates list of files and other views for current path
func (fp *FilePicker) updateFavorites() {
	sv := fp.favoritesTable
	sv.Update()
}

// addPathToFavorites adds the current path to favorites
func (fp *FilePicker) addPathToFavorites() { //types:add
	dp := fp.directory
	if dp == "" {
		return
	}
	_, fnm := filepath.Split(dp)
	hd, _ := homedir.Dir()
	hd += string(filepath.Separator)
	if after, ok := strings.CutPrefix(dp, hd); ok {
		dp = filepath.Join("~", after)
	}
	if fnm == "" {
		fnm = dp
	}
	if _, found := SystemSettings.FavPaths.findPath(dp); found {
		MessageSnackbar(fp, "Error: path is already on the favorites list")
		return
	}
	fi := favoritePathItem{"folder", fnm, dp}
	SystemSettings.FavPaths = append(SystemSettings.FavPaths, fi)
	ErrorSnackbar(fp, SaveSettings(SystemSettings), "Error saving settings")
	// fv.FileSig.Emit(fv.This, int64(FilePickerFavAdded), fi)
	fp.updateFavorites()
}

// directoryUp moves up one directory in the path
func (fp *FilePicker) directoryUp() { //types:add
	pdr := filepath.Dir(fp.directory)
	if pdr == "" {
		return
	}
	fp.directory = pdr
	fp.updateFilesEvent()
}

// newFolder creates a new folder with the given name in the current directory.
func (fp *FilePicker) newFolder(name string) error { //types:add
	dp := fp.directory
	if dp == "" {
		return nil
	}
	np := filepath.Join(dp, name)
	err := os.MkdirAll(np, 0775)
	if err != nil {
		return err
	}
	fp.updateFilesEvent()
	return nil
}

// setSelectedFile sets the currently selected file to the given name, sends
// a selection event, and updates the selection in the table.
func (fp *FilePicker) setSelectedFile(file string) {
	fp.selectedFilename = file
	sv := fp.filesTable
	exts := fp.extensions
	if ef := fp.extensionField; ef != nil {
		exts = ef.Text() // (as the user may be editing it)
	}
	if !sv.selectFieldValue("Name", fp.selectedFilename) && !fp.SelectDirs { // not found: a new file
		extl := strings.Split(exts, ",")
		if len(extl) == 1 {
			if !strings.HasSuffix(fp.selectedFilename, extl[0]) {
				fp.selectedFilename += extl[0]
			}
		}
	}
	fp.selectedIndex = sv.SelectedIndex()
	sf := fp.selectField
	sf.SetText(fp.selectedFilename) // make sure
	fp.Send(events.Select)          // receiver needs to get selectedFile
}

// fileSelect updates the selection with the given selected file index and
// sends a select event.
func (fp *FilePicker) fileSelect(idx int) {
	if idx < 0 {
		return
	}
	fi := fp.files[idx]
	fp.selectedIndex = idx
	fp.selectedFilename = fi.Name
	sf := fp.selectField
	sf.SetText(fp.selectedFilename)
	fp.Send(events.Select)
}

// SetExtensions sets the extensions of the files that the file picker
// shows to the given comma separated list of file extensions, such as
// ".png, .jpg" (the dots are optional), along with the directories.
// The files with the extensions are highlighted, and the user can show
// all of the files with the Show all switch (see [FilePicker.ShowAllFiles]).
// If it is empty, the extension of the selected file is used, if any.
func (fp *FilePicker) SetExtensions(ext string) *FilePicker {
	if ext == "" {
		if fp.selectedFilename != "" {
			ext = strings.ToLower(filepath.Ext(fp.selectedFilename))
		}
	}
	fp.extensions = ext
	exts := strings.Split(fp.extensions, ",")
	fp.extensionMap = make(map[string]string, len(exts))
	for _, ex := range exts {
		ex = strings.TrimSpace(ex)
		if len(ex) == 0 {
			continue
		}
		if ex[0] != '.' {
			ex = "." + ex
		}
		fp.extensionMap[strings.ToLower(ex)] = ex
	}
	return fp
}

// favoritesSelect selects a favorite path and goes there
func (fp *FilePicker) favoritesSelect(idx int) {
	if idx < 0 || idx >= len(SystemSettings.FavPaths) {
		return
	}
	fi := SystemSettings.FavPaths[idx]
	fp.directory, _ = homedir.Expand(fi.Path)
	fp.updateFilesEvent()
}

// sortFiles sorts the files by the field of the given name, up or down,
// in the order of [dirsort.Sort], and returns whether it is a field of it.
func (fp *FilePicker) sortFiles(field string, down bool, indexes []int) bool {
	s, ok := dirsort.Parse(field)
	if !ok {
		return false
	}
	s.Down = down
	slices.SortStableFunc(indexes, func(a, b int) int {
		return s.Compare(fp.files[a], fp.files[b])
	})
	return true
}

// fileComplete finds the possible completions for the file field
func (fp *FilePicker) fileComplete(data any, text string, posLine, posChar int) (md complete.Matches) {
	md.Seed = complete.SeedPath(text)

	var files = []string{}
	for _, f := range fp.files {
		files = append(files, f.Name)
	}

	if len(md.Seed) > 0 { // return all directories
		files = complete.MatchSeedString(files, md.Seed)
	}

	for _, d := range files {
		m := complete.Completion{Text: d}
		md.Matches = append(md.Matches, m)
	}
	return md
}

// fileCompleteEdit is the editing function called when inserting the completion selection in the file field
func (fp *FilePicker) fileCompleteEdit(data any, text string, cursorPos int, c complete.Completion, seed string) (ed complete.Edit) {
	ed = complete.EditWord(text, cursorPos, c.Text, seed)
	return ed
}

// editRecentPaths displays a dialog allowing the user to
// edit the recent paths list.
func (fp *FilePicker) editRecentPaths() {
	d := NewBody("Recent file paths")
	NewText(d).SetType(TextSupporting).SetText("You can delete paths you no longer use")
	NewList(d).SetSlice(&recentPaths)
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar).OnClick(func(e events.Event) {
			saveRecentPaths()
			fp.Update()
		})
	})
	d.RunDialog(fp)
}

// Filename is used to specify an file path.
// It results in a [FileButton] [Value].
type Filename = fsx.Filename

// fileButtonChars is the most characters of the name of the file of a
// [FileButton], which is elided in the middle to it.
const fileButtonChars = 38

// FileButton represents a [Filename] value with a button
// that opens a [FilePicker].
type FileButton struct {
	Button
	Filename string

	// Extensions are the extensions of the files that the file picker
	// shows (see [FilePicker.SetExtensions]).
	Extensions string

	// SelectDirs makes the file picker select a directory (folder)
	// instead of a file (see [FilePicker.SelectDirs]). It is set by the
	// filepicker:"folder" struct tag.
	SelectDirs bool

	// SaveMode makes the file picker choose a file to save to, which can
	// be a new one, asking whether to overwrite an existing one (see
	// [FilePicker.SaveMode]). It is set by the filepicker:"save" struct tag.
	SaveMode bool

	// ShowAllFiles makes the file picker show all of the files at first,
	// instead of only those with the extension of the current one (see
	// [FilePicker.ShowAllFiles]). It is set by the filepicker:"all" struct tag.
	ShowAllFiles bool

	// ConfigFunc, if set, configures the file picker of the dialog,
	// after it is made with the Filename and Extensions, such as to
	// select a directory ([FilePicker.SelectDirs]), filter the files
	// ([FilePicker.Filterer]), or add to its toolbar
	// ([FilePicker.ToolbarMaker]).
	ConfigFunc func(fp *FilePicker) `display:"-" json:"-" xml:"-"`

	// picker is the file picker of the open dialog.
	picker *FilePicker
}

// confirmValueDialog asks whether to overwrite an existing file in
// [FilePicker.SaveMode], accepting the dialog if the user does
// (see [valueDialogConfirmer]).
func (fb *FileButton) confirmValueDialog(accept func()) bool {
	fp := fb.picker
	if fp == nil || !fp.SaveMode {
		return true
	}
	fn := fp.SelectedFile()
	if info, err := os.Stat(fn); err != nil || info.IsDir() {
		return true
	}
	d := NewBody("Overwrite?")
	NewText(d).SetType(TextSupporting).SetText(translate.Sprintf("%s already exists. Do you want to replace it?", fn))
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar).SetText("Overwrite").OnClick(func(e events.Event) {
			accept()
		})
	})
	d.RunDialog(fp)
	return false
}

func (fb *FileButton) WidgetValue() any { return &fb.Filename }

func (fb *FileButton) OnBind(value any, tags reflect.StructTag) {
	if ext, ok := tags.Lookup("extension"); ok {
		fb.SetExtensions(ext)
	}
	switch tags.Get("filepicker") {
	case "folder":
		fb.SelectDirs = true
	case "save":
		fb.SaveMode = true
	case "all":
		fb.ShowAllFiles = true
	}
}

func (fb *FileButton) Init() {
	fb.Button.Init()
	fb.SetType(ButtonTonal).SetIcon(icons.File)
	fb.Updater(func() {
		if fb.Filename == "" {
			fb.SetText("Select file")
		} else {
			fb.SetText(elide.Middle(fb.Filename, fileButtonChars))
		}
	})
	var fp *FilePicker
	InitValueButton(fb, false, func(d *Body) {
		d.Title = "Select file"
		d.DeleteChildByName("body-title") // file picker has its own title
		fp = NewFilePicker(d).SetFilename(fb.Filename).SetExtensions(fb.Extensions)
		fp.SetSelectDirs(fb.SelectDirs).SetSaveMode(fb.SaveMode).SetShowAllFiles(fb.ShowAllFiles)
		fb.picker = fp
		if fb.ConfigFunc != nil {
			fb.ConfigFunc(fp)
		}
		switch {
		case fp.SelectDirs:
			d.Title = "Select folder"
		case fp.SaveMode:
			d.Title = "Save file"
		}
		fb.setFlag(true, widgetValueNewWindow)
		d.AddTopBar(func(bar *Frame) {
			NewToolbar(bar).Maker(fp.MakeToolbar)
		})
	}, func() {
		fb.Filename = fp.SelectedFile()
	})
}

func (fb *FileButton) WidgetTooltip(pos image.Point) (string, image.Point) {
	if fb.Filename == "" {
		return fb.Tooltip, fb.DefaultTooltipPos()
	}
	fnm := "(" + fb.Filename + ")"
	if fb.Tooltip == "" {
		return fnm, fb.DefaultTooltipPos()
	}
	return fnm + " " + fb.Tooltip, fb.DefaultTooltipPos()
}

// handleFilesDND sets up drag-and-drop for the files table:
// files can be dragged out of it, to other widgets, windows and apps,
// and dropped files are copied (or moved) into the current directory.
func (fp *FilePicker) handleFilesDND(w *Table) {
	w.On(events.DragStart, func(e events.Event) {
		fp.filesDragStart(e)
	})
	w.On(events.DragEnter, func(e events.Event) {
		w.SetState(true, states.DragHovered)
		w.NeedsRender()
		e.SetHandled()
	})
	w.On(events.DragLeave, func(e events.Event) {
		w.SetState(false, states.DragHovered)
		w.NeedsRender()
		e.SetHandled()
	})
	w.On(events.Drop, func(e events.Event) {
		fp.filesDrop(e)
	})
}

// filesDragStart starts dragging the file under the mouse.
func (fp *FilePicker) filesDragStart(e events.Event) {
	w := fp.filesTable
	row, _, ok := w.ListGrid.gridRowFromPixel(e.Pos())
	if !ok {
		return
	}
	srow := row + w.StartSliceRow
	idx := w.SliceIndex(srow)
	if idx < 0 || idx >= len(fp.files) {
		return
	}
	if !w.sliceRowIsSelected(srow) {
		w.updateSelectGridRow(row, events.SelectOne)
	}
	path := filepath.Join(fp.directory, fp.files[idx].Name)
	rw, ok := w.gridRowFirstWidget(row)
	if !ok {
		return
	}
	fp.Scene.Events.DragStart(rw.This.(Widget), mimedata.NewText(path), e)
	fp.Scene.Events.SetDragFiles(path)
	e.SetHandled()
}

// filesDrop copies the files dropped on the files table into the
// current directory, or moves them for [events.DropMove], first
// asking whether to overwrite any existing files of the same names.
func (fp *FilePicker) filesDrop(e events.Event) {
	de := e.(*events.DragDrop)
	e.SetHandled()
	fp.filesTable.SetState(false, states.DragHovered)
	paths := DroppedFiles(de)
	var existing []string
	for _, p := range paths {
		tp := filepath.Join(fp.directory, filepath.Base(p))
		if tp != p && fsx.Exists(tp) {
			existing = append(existing, filepath.Base(p))
		}
	}
	move := de.DropMod == events.DropMove
	drop := func() {
		var errs []error
		for _, p := range paths {
			tp := filepath.Join(fp.directory, filepath.Base(p))
			if tp == p {
				continue
			}
			var err error
			if move {
				err = movePath(tp, p)
			} else {
				err = fsx.CopyPath(tp, p)
			}
			errs = append(errs, err)
		}
		fp.updateFilesEvent()
		ErrorSnackbar(fp, errors.Join(errs...), "Error copying file")
	}
	if len(existing) == 0 {
		drop()
		return
	}
	d := NewBody("Overwrite?")
	NewText(d).SetType(TextSupporting).SetText(translate.Sprintf("Overwrite existing file(s) in %s: %s?", fp.directory, strings.Join(existing, ", ")))
	d.AddBottomBar(func(bar *Frame) {
		d.AddCancel(bar)
		d.AddOK(bar).SetText("Overwrite").OnClick(func(e events.Event) {
			drop()
		})
	})
	d.RunDialog(fp)
}

// movePath moves the file or directory at src to dst, overwriting an
// existing file. If it can't be renamed, for example on another drive,
// it is copied, and then deleted if the copy succeeds.
func movePath(dst, src string) error {
	if os.Rename(src, dst) == nil {
		return nil
	}
	if err := fsx.CopyPath(dst, src); err != nil {
		return err
	}
	return os.RemoveAll(src)
}
