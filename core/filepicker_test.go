// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package core

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"cogentcore.org/core/base/dirsort"
	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/sharedfile"
	"cogentcore.org/core/events"
	"cogentcore.org/core/events/key"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilePicker(t *testing.T) {
	b := NewBody()
	// The files of the directory do not change, unlike those of the
	// current directory, which are shown by default.
	NewFilePicker(b).SetFilename("testdata/file-picker/files/")
	AssertRender(t, b, "file-picker/basic")
}

// TestFilePickerSort tests that the files of a directory are in its sort
// order (see [dirsort.For]), and that sorting them by a column sets it.
func TestFilePickerSort(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := t.TempDir()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, f := range []struct {
		name string
		size int
	}{{"B.txt", 20}, {"a.txt", 10}, {"c.txt", 20}} {
		fn := filepath.Join(dir, f.name)
		os.WriteFile(fn, make([]byte, f.size), 0644)
		mt := t0.Add(time.Duration(i) * time.Hour)
		os.Chtimes(fn, mt, mt)
	}
	// (the times of files are all the same in tests)
	assert.NoError(t, dirsort.Set(dir, dirsort.Sort{By: dirsort.Size, Down: true}))
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	names := func() []string { // in the order of the rows
		var ns []string
		for row := range fp.files {
			ns = append(ns, fp.files[fp.filesTable.SliceIndex(row)].Name)
		}
		return ns
	}
	RenderImage(b, func() {}, func() {
		b.AsyncLock() // (it is rendered meanwhile)
		defer b.AsyncUnlock()
		tb := fp.filesTable
		assert.Equal(t, "Size:down", tb.SortFieldName())
		assert.Equal(t, []string{"c.txt", "B.txt", "a.txt"}, names(), "equal sizes by name, down")
		size := slices.IndexFunc(tb.visibleFields, func(f reflect.StructField) bool { return f.Name == "Size" })
		tb.SortColumn(size) // (as by clicking on its header, again: not sorted)
		assert.Equal(t, "Name:up", tb.SortFieldName(), "the default for the directory")
		assert.Equal(t, []string{"a.txt", "B.txt", "c.txt"}, names())
		s, ok := dirsort.Saved(dir)
		assert.True(t, ok)
		assert.Equal(t, dirsort.Default, s, "set for the directory")
		tb.SortColumn(size) // (up)
		s, _ = dirsort.Saved(dir)
		assert.Equal(t, dirsort.Sort{By: dirsort.Size}, s)
		name := slices.IndexFunc(tb.visibleFields, func(f reflect.StructField) bool { return f.Name == "Name" })
		tb.SortColumn(name)
		tb.SortColumn(name) // (down)
		assert.Equal(t, []string{"c.txt", "B.txt", "a.txt"}, names(), "ignoring case")
		tb.AddSortColumn(size) // (sorted by name, then size: kept)
		assert.Equal(t, "Name:down,Size:up", tb.SortFieldName())
		s, _ = dirsort.Saved(dir)
		assert.Equal(t, dirsort.Sort{Down: true}, s, "the first column")
	})
}

func TestFilePickerWatch(t *testing.T) {
	skipOnWeb(t, "watches the files of the operating system")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0644)
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	b.runAndShowNewWindow()
	has := func(name string) bool {
		b.AsyncLock()
		defer b.AsyncUnlock()
		return slices.ContainsFunc(fp.files, func(fi *fileinfo.FileInfo) bool { return fi.Name == name })
	}
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for", what)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !has("a.txt") {
		t.Fatal("a.txt not listed")
	}
	time.Sleep(300 * time.Millisecond) // watcher start
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b\n"), 0644)
	waitFor("b.txt listed", func() bool { return has("b.txt") })
	os.Remove(filepath.Join(dir, "a.txt"))
	waitFor("a.txt removed", func() bool { return !has("a.txt") })

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestFilePickerColumnWidths tests that the widths of the columns of the
// files that the user sets are saved in the [FilePickerSettings] file, for
// the file pickers opened after, also when another app changed them.
func TestFilePickerColumnWidths(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0644)
	t.Cleanup(func() { // the other tests have the automatic widths
		updateFilePickerSettings(func(s *FilePickerSettings) { *s = FilePickerSettings{} })
	})
	other := sharedfile.File[FilePickerSettings]{Path: filePickerSettingsPath()}
	column := func(tb *Table, name string) int {
		return slices.IndexFunc(tb.visibleFields, func(f reflect.StructField) bool { return f.Name == name })
	}
	picker := func(fun func(tb *Table)) {
		b := NewBody()
		fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
		RenderImage(b, func() {}, func() {
			b.AsyncLock() // (it is rendered meanwhile)
			defer b.AsyncUnlock()
			fun(fp.filesTable)
		})
	}

	// set by dragging the handle of the column (see Table.makeColumnHandle)
	picker(func(tb *Table) {
		assert.Empty(t, tb.ColumnWidths)
		tb.setColumnWidth(column(tb, "Name"), 300*tb.Styles.UnitContext.Dots(units.UnitDp))
		tb.SendChange()
	})
	assert.NoError(t, other.Reload())
	assert.Equal(t, map[string]float32{"Name": 300}, other.Data.ColumnWidths, "saved")
	picker(func(tb *Table) {
		assert.Equal(t, map[string]float32{"Name": 300}, tb.ColumnWidths, "in a new file picker")
	})

	// changed by another app
	assert.NoError(t, other.Update(func(s *FilePickerSettings) {
		s.ColumnWidths = map[string]float32{"Name": 200, "Size": 80}
	}))
	picker(func(tb *Table) {
		assert.Equal(t, map[string]float32{"Name": 200, "Size": 80}, tb.ColumnWidths, "read again")
		// the automatic width again, by double clicking on the handle
		delete(tb.ColumnWidths, "Size")
		tb.SendChange()
	})
	assert.NoError(t, other.Reload())
	assert.Equal(t, map[string]float32{"Name": 200}, other.Data.ColumnWidths)
}

func writeTestFile(t *testing.T, path, text string) {
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
}

func readTestFile(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// testFileDragger is a [FileDragger] drag source.
type testFileDragger struct {
	files []string
}

func (fd *testFileDragger) DragFiles() []string { return fd.files }

func TestDroppedFiles(t *testing.T) {
	skipOnWeb(t, "drops files of the operating system")
	dir := t.TempDir()
	f := filepath.Join(dir, "f.txt")
	writeTestFile(t, f, "f\n")
	d := filepath.Join(dir, "d")
	require.NoError(t, os.Mkdir(d, 0o755))
	md := mimedata.Mimes{
		mimedata.NewTextData(f),
		mimedata.NewTextData("file://" + d), // directories too
		mimedata.NewTextData(filepath.Join(dir, "missing.txt")),
		mimedata.NewTextData("relative.txt"),
		mimedata.NewTextData("some text"),
		{Type: "image/png", Data: []byte(f)},
	}
	assert.Equal(t, []string{f, d}, DroppedFiles(&events.DragDrop{Data: md}))

	fd := &testFileDragger{files: []string{d}}
	assert.Equal(t, []string{d}, DroppedFiles(&events.DragDrop{Data: md, Source: fd}), "files of the source")
}

func TestFilePickerDrop(t *testing.T) {
	skipOnWeb(t, "drops files of the operating system")
	dir := t.TempDir()
	other := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.txt"), "a\n")
	writeTestFile(t, filepath.Join(other, "a.txt"), "other a\n")
	writeTestFile(t, filepath.Join(other, "b.txt"), "b\n")
	writeTestFile(t, filepath.Join(other, "d", "c.txt"), "c\n")
	writeTestFile(t, filepath.Join(other, "m.txt"), "m\n")

	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	b.runAndShowNewWindow()
	drop := func(mod events.DropMods, paths ...string) {
		var md mimedata.Mimes
		for _, p := range paths {
			md = append(md, mimedata.NewTextData(p))
		}
		b.AsyncLock()
		defer b.AsyncUnlock()
		de := &events.DragDrop{DropMod: mod, Data: md}
		de.Typ = events.Drop
		fp.filesDrop(de)
	}

	// copy a file and a directory
	drop(events.DropCopy, filepath.Join(other, "b.txt"), filepath.Join(other, "d"))
	assert.Equal(t, "b\n", readTestFile(t, filepath.Join(dir, "b.txt")))
	assert.Equal(t, "c\n", readTestFile(t, filepath.Join(dir, "d", "c.txt")))
	assert.FileExists(t, filepath.Join(other, "b.txt"))

	// move
	drop(events.DropMove, filepath.Join(other, "m.txt"))
	assert.Equal(t, "m\n", readTestFile(t, filepath.Join(dir, "m.txt")))
	assert.NoFileExists(t, filepath.Join(other, "m.txt"))

	// an existing file is not overwritten without asking
	drop(events.DropCopy, filepath.Join(other, "a.txt"))
	assert.Equal(t, "a\n", readTestFile(t, filepath.Join(dir, "a.txt")))

	// a file in the directory itself is left alone
	drop(events.DropMove, filepath.Join(dir, "a.txt"))
	assert.Equal(t, "a\n", readTestFile(t, filepath.Join(dir, "a.txt")))

	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

func TestMovePath(t *testing.T) {
	skipOnWeb(t, "moves files of the operating system")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "d", "x.txt"), "x\n")
	require.NoError(t, movePath(filepath.Join(dir, "e"), filepath.Join(dir, "d")))
	assert.Equal(t, "x\n", readTestFile(t, filepath.Join(dir, "e", "x.txt")))
	assert.NoDirExists(t, filepath.Join(dir, "d"))
}

// TestFilePickerFavorites tests adding the current directory to the
// favorites, going to a favorite, the toolbar, the recent paths, and the
// dialog for editing them. (The settings of the offscreen app are saved in
// a temporary directory.)
func TestFilePickerFavorites(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	prevFavs := slices.Clone(SystemSettings.FavPaths)
	defer func() { SystemSettings.FavPaths = prevFavs }()
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(filepath.Join(dir, "a.go"))
	tb := NewToolbar(b)
	tb.Maker(fp.MakeToolbar)
	RenderImage(b, Locked(b, func() {
		assert.Len(t, tb.Children, 6, "up, favorite, update, new folder, show all, and the overflow menu")

		sub := filepath.Join(dir, "sub")
		fp.directory = sub
		fp.updateFilesEvent()
		n := len(SystemSettings.FavPaths)
		fp.addPathToFavorites()
		require.Len(t, SystemSettings.FavPaths, n+1)
		fav := SystemSettings.FavPaths[n]
		assert.Equal(t, "sub", fav.Name)
		fp.addPathToFavorites()
		assert.Len(t, SystemSettings.FavPaths, n+1, "not added twice")

		fp.directoryUp()
		assert.Equal(t, dir, fp.directory)
		fp.favoritesSelect(n)
		assert.Equal(t, sub, fp.directory, "went to the favorite")
		fp.favoritesSelect(-1)
		fp.favoritesSelect(n + 1)
		assert.Equal(t, sub, fp.directory)

		var items []ChooserItem
		fp.addRecentPathItems(&items)
		assert.Contains(t, slices.Collect(func(yield func(any) bool) {
			for _, it := range items {
				if !yield(it.Value) {
					return
				}
			}
		}), dir, "the recent paths")
		fp.editRecentPaths()
	}), Locked(b, func() {
		d := TopScene(b)
		require.NotNil(t, d)
		assert.Equal(t, "Recent file paths", d.Body.Title)
		ok := ButtonByText(d, "OK")
		require.NotNil(t, ok)
		ok.Send(events.Click)
	}))
}

// newPickerDir returns a temporary directory with a.go, b.txt, and sub/c.go.
func newPickerDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, f := range []string{"a.go", "b.txt", "sub/c.go"} {
		p := filepath.Join(dir, filepath.FromSlash(f))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, []byte("x"), 0o644))
	}
	return dir
}

// pickerNames returns the names of the files of the file picker.
func pickerNames(fp *FilePicker) []string {
	var names []string
	for _, f := range fp.files {
		names = append(names, f.Name)
	}
	return names
}

// TestFilePickerNavigate tests selecting files, opening a directory, going
// up, making a new folder, and the selected file.
func TestFilePickerNavigate(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(filepath.Join(dir, "a.go"))
	selects := 0
	fp.OnSelect(func(e events.Event) { selects++ })
	RenderImage(b, Locked(b, func() {
		assert.ElementsMatch(t, []string{"a.go", "b.txt", "sub"}, pickerNames(fp))
		assert.Equal(t, filepath.Join(dir, "a.go"), fp.SelectedFile())

		sub := -1
		for i, f := range fp.files {
			if f.Name == "sub" {
				sub = i
			}
		}
		fp.fileSelect(sub)
		assert.Equal(t, "sub", fp.SelectedFileInfo().Name)
		assert.False(t, fp.selectFile(), "a directory is opened, not selected")
		assert.Equal(t, filepath.Join(dir, "sub"), fp.directory)
		assert.Equal(t, []string{"c.go"}, pickerNames(fp))
		assert.Nil(t, fp.SelectedFileInfo())

		fp.fileSelect(0)
		assert.True(t, fp.selectFile(), "a file is selected")
		assert.Equal(t, filepath.Join(dir, "sub", "c.go"), fp.SelectedFile())
		fp.fileSelect(-1)

		fp.directoryUp()
		assert.Equal(t, dir, fp.directory)
		require.NoError(t, fp.newFolder("made"))
		assert.Contains(t, pickerNames(fp), "made")
		assert.Greater(t, selects, 1)
	}))
}

// TestFilePickerFilters tests the directory and extension filters, and
// setting the extensions.
func TestFilePickerFilters(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	RenderImage(b, Locked(b, func() {
		fp.Filterer = FilePickerDirOnlyFilter
		fp.updateFilesEvent()
		assert.Equal(t, []string{"sub"}, pickerNames(fp))

		fp.SetExtensions("go, TXT")
		assert.Equal(t, map[string]string{".go": ".go", ".txt": ".TXT"}, fp.extensionMap)
		fp.SetExtensions(".go")
		fp.Filterer = FilePickerExtensionOnlyFilter
		fp.updateFilesEvent()
		assert.ElementsMatch(t, []string{"a.go", "sub"}, pickerNames(fp), "files of the extension, and directories")

		fp.selectedFilename = "b.txt"
		fp.SetExtensions("")
		assert.Equal(t, ".txt", fp.extensions, "the extension of the selected file")
	}))
}

// TestFilePickerComplete tests completing file names, and selecting a
// file by name, which adds the extension if it is not found.
func TestFilePickerComplete(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator))
	RenderImage(b, Locked(b, func() {
		md := fp.fileComplete(nil, "a", 0, 1)
		require.Len(t, md.Matches, 1)
		assert.Equal(t, "a.go", md.Matches[0].Text)
		all := fp.fileComplete(nil, "", 0, 0)
		assert.Len(t, all.Matches, 3)
		ed := fp.fileCompleteEdit(nil, "a", 1, md.Matches[0], "a")
		assert.Equal(t, "a.go", ed.NewText)

		fp.setSelectedFile("b.txt")
		assert.Equal(t, "b.txt", fp.selectedFilename)
		assert.Equal(t, "b.txt", fp.SelectedFileInfo().Name)
		fp.extensionField.SetText(".go")
		fp.setSelectedFile("new")
		assert.Equal(t, "new.go", fp.selectedFilename, "the extension is added to a new file")

		info := fp.SelectedFileInfo()
		assert.True(t, info == nil || info.Name != "new.go")
	}))
}

// TestFilePickerExtensions tests that the extensions filter the files,
// and that hidden files are not shown, unless the Show all switch is on,
// and that the extension of the selected file filters them when none are
// set (#1312).
func TestFilePickerExtensions(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".hidden.go"), []byte("x"), 0o644))
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".git"), 0o755))
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator)).SetExtensions(".go")
	tb := NewToolbar(b)
	tb.Maker(fp.MakeToolbar)
	RenderImage(b, Locked(b, func() {
		assert.ElementsMatch(t, []string{"a.go", "sub"}, pickerNames(fp), "files of the extension, and directories, not hidden")
		var all *Switch
		tb.WalkDown(func(n tree.Node) bool {
			if sw, ok := n.(*Switch); ok && sw.Text == "Show all" {
				all = sw
			}
			return tree.Continue
		})
		require.NotNil(t, all, "the Show all switch")
		assert.Contains(t, all.Tooltip, ".go")
		all.Send(events.Click)
		assert.True(t, fp.ShowAllFiles)
		assert.ElementsMatch(t, []string{".git", ".hidden.go", "a.go", "b.txt", "sub"}, pickerNames(fp), "all files")

		fp.SetShowAllFiles(false)
		fp.extensionField.SetText(".txt").SendChange()
		assert.ElementsMatch(t, []string{"b.txt", "sub"}, pickerNames(fp), "the extension the user entered")
	}))

	b = NewBody()
	fp = NewFilePicker(b).SetFilename(filepath.Join(dir, "b.txt")).SetExtensions("")
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, ".txt", fp.extensions, "the extension of the selected file")
		assert.ElementsMatch(t, []string{"b.txt", "sub"}, pickerNames(fp), "filters too, as in the open dialog of Code")
	}))
}

// TestFilePickerSelectDirs tests selecting a directory: only directories
// are shown, and the selected file is the selected directory, or else
// the current one.
func TestFilePickerSelectDirs(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fp := NewFilePicker(b).SetFilename(dir + string(filepath.Separator)).SetSelectDirs(true)
	RenderImage(b, Locked(b, func() {
		assert.Equal(t, []string{"sub"}, pickerNames(fp))
		assert.Nil(t, fp.extensionField, "no extensions")
		assert.Equal(t, filepath.Clean(dir), filepath.Clean(fp.SelectedFile()), "the current directory")
		fp.selectField.SetText("sub").SendChange()
		assert.Equal(t, filepath.Join(dir, "sub"), fp.SelectedFile(), "the selected directory")
	}))
}

// TestFileButtonConfigFunc tests that the ConfigFunc of a file button
// configures the file picker of its dialog, with an item of the app
// in its toolbar (#1312).
func TestFileButtonConfigFunc(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fb := NewFileButton(b).SetFilename(dir + string(filepath.Separator))
	fb.SetConfigFunc(func(fp *FilePicker) {
		fp.SetSelectDirs(true).ToolbarMaker(func(p *tree.Plan) {
			tree.AddAt(p, "app-item", func(w *Button) {
				w.SetText("App item")
			})
		})
	})
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)
	b.AsyncLock()
	fb.Send(events.Click)
	b.AsyncUnlock()
	var fp *FilePicker
	var item *Button
	deadline := time.Now().Add(5 * time.Second)
	for (fp == nil || item == nil) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		for _, w := range AllRenderWindows.windows() {
			sc := w.mains.top().Scene
			sc.AsyncLock()
			sc.WalkDown(func(n tree.Node) bool {
				switch x := n.(type) {
				case *FilePicker:
					fp = x
				case *Button:
					if x.Text == "App item" {
						item = x
					}
				}
				return tree.Continue
			})
			sc.AsyncUnlock()
		}
	}
	require.NotNil(t, fp, "the file picker of the dialog")
	assert.NotNil(t, item, "the item of the app in the toolbar")
	fp.AsyncLock()
	assert.True(t, fp.SelectDirs)
	assert.Equal(t, []string{"sub"}, pickerNames(fp))
	assert.Equal(t, "Select folder", fp.Scene.Body.Title)
	dw := fp.Scene.RenderWindow()
	fp.AsyncUnlock()

	// close the dialog with Escape (Cancel), and the window, for the
	// other tests
	dw.SystemWindow.Events().KeyChord(0, key.CodeEscape, 0)
	for slices.Contains(AllRenderWindows.windows(), dw) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	assert.NotContains(t, AllRenderWindows.windows(), dw, "the dialog window is closed")
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// TestFileButtonTags tests the display struct tags of a file button for
// selecting a folder and saving a file.
func TestFileButtonTags(t *testing.T) {
	type files struct {
		Dir  Filename `filepicker:"folder"`
		Save Filename `filepicker:"save" extension:".txt"`
		All  Filename `filepicker:"all"`
	}
	b := NewBody()
	f := &files{}
	NewForm(b).SetStruct(f)
	var buttons []*FileButton
	RenderImage(b, Locked(b, func() {
		b.WalkDown(func(n tree.Node) bool {
			if fb, ok := n.(*FileButton); ok {
				buttons = append(buttons, fb)
			}
			return tree.Continue
		})
		require.Len(t, buttons, 3)
		assert.False(t, buttons[0].ShowAllFiles)
		assert.True(t, buttons[2].ShowAllFiles)
		assert.True(t, buttons[0].SelectDirs)
		assert.False(t, buttons[0].SaveMode)
		assert.True(t, buttons[1].SaveMode)
		assert.Equal(t, ".txt", buttons[1].Extensions)
	}))
}

// TestFileButtonShowAll tests that the dialog of a file button that shows
// all files shows those with another extension than the current one.
func TestFileButtonShowAll(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "other.toml"), []byte("a = 1"), 0o644))
	for _, all := range []bool{false, true} {
		b := NewBody()
		fb := NewFileButton(b).SetFilename(filepath.Join(dir, "b.txt")).SetShowAllFiles(all)
		RenderImage(b, func() {
			fb.AsyncLock()
			fb.Send(events.Click)
			fb.AsyncUnlock()
			time.Sleep(300 * time.Millisecond)
			fp := fb.picker // (in its own window)
			require.NotNil(t, fp)
			fp.AsyncLock()
			defer fp.AsyncUnlock()
			names := map[string]bool{}
			for _, fi := range fp.files {
				names[fi.Name] = true
			}
			assert.True(t, names["b.txt"])
			assert.Equal(t, all, names["other.toml"])
			fp.Scene.Body.Close()
		})
	}
}

// TestFileButtonSaveMode tests that the dialog of a file button in save
// mode asks whether to overwrite an existing file, and is only accepted
// if the user says so, and that a new file is accepted directly.
func TestFileButtonSaveMode(t *testing.T) {
	skipOnWeb(t, "uses temporary directories of the operating system")
	dir := newPickerDir(t)
	b := NewBody()
	fb := NewFileButton(b).SetFilename(filepath.Join(dir, "b.txt")).SetSaveMode(true)
	changes := 0
	fb.OnChange(func(e events.Event) { changes++ })
	b.runAndShowNewWindow()
	rw := b.Scene.RenderWindow()
	b.waitNoEvents(rw)

	// findButton returns the button with the given text in the top scene
	// of any window, waiting for it.
	findButton := func(text string) *Button {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			for _, w := range AllRenderWindows.windows() {
				var bt *Button
				for _, st := range w.mains.stack.Values {
					sc := st.Scene
					sc.AsyncLock()
					sc.WalkDown(func(n tree.Node) bool {
						if x := AsButton(n); x != nil && x.Text == text && x.IsVisible() {
							bt = x
						}
						return tree.Continue
					})
					sc.AsyncUnlock()
				}
				if bt != nil {
					return bt
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		return nil
	}
	click := func(bt *Button) {
		bt.AsyncLock()
		bt.Send(events.Click)
		bt.AsyncUnlock()
		time.Sleep(200 * time.Millisecond)
	}

	b.AsyncLock()
	fb.Send(events.Click)
	b.AsyncUnlock()
	ok := findButton("OK")
	require.NotNil(t, ok)
	assert.Equal(t, "Save file", ok.Scene.Body.Title)
	click(ok)
	over := findButton("Overwrite")
	require.NotNil(t, over, "asks whether to overwrite b.txt")
	assert.Zero(t, changes, "not accepted yet")
	click(over)
	b.AsyncLock()
	assert.Equal(t, 1, changes, "accepted")
	assert.Equal(t, filepath.Join(dir, "b.txt"), fb.Filename)
	b.AsyncUnlock()

	// a new file is accepted without asking
	b.AsyncLock()
	fb.SetFilename(filepath.Join(dir, "new.txt"))
	fb.Send(events.Click)
	b.AsyncUnlock()
	ok = findButton("OK")
	require.NotNil(t, ok)
	dw := ok.Scene.RenderWindow()
	click(ok)
	b.AsyncLock()
	assert.Equal(t, 2, changes, "a new file")
	assert.Equal(t, filepath.Join(dir, "new.txt"), fb.Filename)
	b.AsyncUnlock()

	deadline := time.Now().Add(5 * time.Second)
	for dw != rw && slices.Contains(AllRenderWindows.windows(), dw) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	rc := b.Scene.renderContext()
	rc.Lock()
	b.Close()
	rc.Unlock()
}

// SaveTestFile is a function whose name starts with Save, for
// [TestFuncButtonSaveTag].
func SaveTestFile(filename Filename, other Filename) {}

// OpenTestFile is a function whose name does not start with Save.
func OpenTestFile(filename Filename) {}

// TestFuncButtonSaveTag tests that the Filename arguments of functions
// whose names start with Save get the filepicker:"save" tag, unless they
// have a filepicker tag.
func TestFuncButtonSaveTag(t *testing.T) {
	b := NewBody()
	fb := NewFuncButton(b).SetFunc(SaveTestFile)
	fb.Args[0].SetTag(`extension:".txt"`)
	fb.Args[1].SetTag(`filepicker:"folder"`)
	args := fb.argsWithTags()
	assert.Equal(t, "save", args[0].Tag.Get("filepicker"))
	assert.Equal(t, ".txt", args[0].Tag.Get("extension"), "the other tags are kept")
	assert.Equal(t, "folder", args[1].Tag.Get("filepicker"), "not replaced")
	assert.Equal(t, reflect.StructTag(`extension:".txt"`), fb.Args[0].Tag, "the args are not changed")

	fb = NewFuncButton(b).SetFunc(OpenTestFile)
	assert.Empty(t, fb.argsWithTags()[0].Tag.Get("filepicker"))
}
