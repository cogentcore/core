// Copyright (c) 2018, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lines

import (
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fileinfo"
	"cogentcore.org/core/text/highlighting"
	"cogentcore.org/core/text/parse"
)

//////// exported file api

// todo: cleanup and simplify the logic about language support!

// Filename returns the current filename
func (ls *Lines) Filename() string {
	ls.Lock()
	defer ls.Unlock()
	return ls.filename
}

// FileInfo returns the current fileinfo
func (ls *Lines) FileInfo() *fileinfo.FileInfo {
	ls.Lock()
	defer ls.Unlock()
	return &ls.fileInfo
}

// ParseState returns the current language properties and ParseState
// if it is a parse-supported known language, nil otherwise.
// Note: this API will change when LSP is implemented, and current
// use is likely to create race conditions / conflicts with markup.
func (ls *Lines) ParseState() (*parse.LanguageProperties, *parse.FileStates) {
	ls.Lock()
	defer ls.Unlock()
	if lp := highlighting.ParseLanguage(ls.parseState.Known); lp != nil {
		return lp, &ls.parseState
	}
	return nil, nil
}

// ParseFileState returns the parsed file state if this is a
// parse-supported known language, nil otherwise.
// Note: this API will change when LSP is implemented, and current
// use is likely to create race conditions / conflicts with markup.
func (ls *Lines) ParseFileState() *parse.FileState {
	ls.Lock()
	defer ls.Unlock()
	if highlighting.ParseLanguage(ls.parseState.Known) != nil {
		return ls.parseState.Done()
	}
	return nil
}

// SetFilename sets the filename associated with the buffer and updates
// the code highlighting information accordingly.
func (ls *Lines) SetFilename(fn string) *Lines {
	ls.Lock()
	defer ls.Unlock()
	return ls.setFilename(fn)
}

// Stat gets info about the file, including the highlighting language.
func (ls *Lines) Stat() error {
	ls.Lock()
	defer ls.Unlock()
	return ls.stat()
}

// ConfigKnown configures options based on the supported language info in parse.
// Returns true if supported.
func (ls *Lines) ConfigKnown() bool {
	ls.Lock()
	defer ls.Unlock()
	return ls.configKnown()
}

// SetFileInfo sets the syntax highlighting and other parameters
// based on the type of file specified by given [fileinfo.FileInfo].
func (ls *Lines) SetFileInfo(info *fileinfo.FileInfo) *Lines {
	ls.Lock()
	defer ls.Unlock()
	ls.setFileInfo(info)
	return ls
}

// SetFileType sets the syntax highlighting and other parameters
// based on the given fileinfo.Known file type
func (ls *Lines) SetLanguage(ftyp fileinfo.Known) *Lines {
	return ls.SetFileInfo(fileinfo.NewFileInfoType(ftyp))
}

// SetFileExt sets syntax highlighting and other parameters
// based on the given file extension (without the . prefix),
// for cases where an actual file with [fileinfo.FileInfo] is not
// available.
func (ls *Lines) SetFileExt(ext string) *Lines {
	if len(ext) == 0 {
		return ls
	}
	if ext[0] == '.' {
		ext = ext[1:]
	}
	fn := "_fake." + strings.ToLower(ext)
	fi, _ := fileinfo.NewFileInfo(fn)
	return ls.SetFileInfo(fi)
}

// Open loads the given file into the buffer.
func (ls *Lines) Open(filename string) error { //types:add
	ls.Lock()
	err := ls.openFile(filename)
	ls.Unlock()
	ls.sendChange()
	return err
}

// OpenFS loads the given file in the given filesystem into the buffer.
func (ls *Lines) OpenFS(fsys fs.FS, filename string) error {
	ls.Lock()
	err := ls.openFileFS(fsys, filename)
	ls.Unlock()
	ls.sendChange()
	return err
}

// SaveFile writes current buffer to file, with no prompting, etc
func (ls *Lines) SaveFile(filename string) error {
	ls.Lock()
	err := ls.saveFile(filename)
	if err == nil {
		ls.autosaveDelete()
	}
	ls.Unlock()
	return err
}

// Revert re-opens text from the current file,
// if the filename is set; returns false if not.
// It uses an optimized diff-based update to preserve
// existing formatting, making it very fast if not very different.
func (ls *Lines) Revert() bool { //types:add
	ls.Lock()
	did := ls.revert()
	ls.Unlock()
	ls.sendChange()
	return did
}

// IsNotSaved returns true if buffer was changed (edited) since last Save.
func (ls *Lines) IsNotSaved() bool {
	ls.Lock()
	defer ls.Unlock()
	return ls.notSaved
}

// ClearNotSaved sets Changed and NotSaved to false.
func (ls *Lines) ClearNotSaved() {
	ls.Lock()
	defer ls.Unlock()
	ls.clearNotSaved()
}

// SetFileModOK sets the flag indicating that it is OK to edit even though
// the underlying file on disk has been edited.
func (ls *Lines) SetFileModOK(ok bool) {
	ls.Lock()
	defer ls.Unlock()
	ls.fileModOK = ok
}

// EditDone is called externally (e.g., by Editor widget) when the user
// has indicated that editing is done, and the results are to be consumed.
// It sends a Change event only if the text was edited since the last
// EditDone, so that, for example, an editor losing focus without any
// edits does not send one (#1088).
func (ls *Lines) EditDone() {
	ls.Lock()
	ls.changed = false
	pending := ls.editPending
	ls.editPending = false
	ls.Unlock()
	if pending {
		ls.sendChange()
	}
}

// SetReadOnly sets whether the buffer is read-only.
func (ls *Lines) SetReadOnly(readonly bool) *Lines {
	ls.Lock()
	defer ls.Unlock()
	return ls.setReadOnly(readonly)
}

// AutosaveFilename returns the autosave filename.
func (ls *Lines) AutosaveFilename() string {
	ls.Lock()
	defer ls.Unlock()
	return ls.autosaveFilename()
}

// AutosaveDelete deletes any existing autosave file.
func (ls *Lines) AutosaveDelete() {
	ls.Lock()
	defer ls.Unlock()
	ls.autosaveDelete()
}

// AutosaveCheck checks if an autosave file exists; logic for dealing with
// it is left to larger app; call this before opening a file.
func (ls *Lines) AutosaveCheck() bool {
	ls.Lock()
	defer ls.Unlock()
	return ls.autosaveCheck()
}

// FileModCheck checks if the underlying file has been modified since last
// Stat (open, save); if haven't yet prompted, user is prompted to ensure
// that this is OK. It returns true if the file was modified.
func (ls *Lines) FileModCheck() bool {
	ls.Lock()
	defer ls.Unlock()
	return ls.fileModCheck()
}

////////  Unexported implementation

// setChanged sets the changed and notSaved flags
func (ls *Lines) setChanged() {
	ls.changed = true
	ls.notSaved = true
	ls.editPending = true
}

// clearNotSaved sets Changed and NotSaved to false,
// as when the text is saved, recording its state as saved.
func (ls *Lines) clearNotSaved() {
	ls.changed = false
	ls.notSaved = false
	ls.savedState = ls.undos.CurrentState()
}

// updateSaved makes the text not changed if it is in the state in which
// it was last saved, after undoing or redoing edits, as back to it, while
// the undo history before that is kept, so that edits before the save
// can still be undone. This works in both undo modes: in the emacs mode,
// undoing the undos past the save reaches the saved state again
// (see [Undo.State]).
func (ls *Lines) updateSaved() {
	if ls.undos.CurrentState() != ls.savedState {
		return
	}
	ls.changed = false
	ls.notSaved = false
	ls.autosaveDelete()
}

// setReadOnly sets whether the buffer is read-only.
// read-only buffers also do not record undo events.
func (ls *Lines) setReadOnly(readonly bool) *Lines {
	ls.readOnly = readonly
	ls.undos.Off = readonly
	return ls
}

// setFilename sets the filename associated with the buffer and updates
// the code highlighting information accordingly.
func (ls *Lines) setFilename(fn string) *Lines {
	ls.filename = fn
	ls.stat()
	ls.setFileInfo(&ls.fileInfo)
	return ls
}

// stat gets info about the file, including the highlighting language.
func (ls *Lines) stat() error {
	ls.fileModOK = false
	err := ls.fileInfo.InitFile(string(ls.filename))
	ls.diskModTime = time.Time{}
	if info, serr := os.Stat(ls.fileInfo.Path); serr == nil {
		ls.diskModTime = info.ModTime()
	}
	ls.configKnown() // may have gotten file type info even if not existing
	return err
}

// configKnown configures options based on the supported language info in parse.
// Returns true if supported.
func (ls *Lines) configKnown() bool {
	if ls.fileInfo.Known != fileinfo.Unknown {
		return ls.Settings.ConfigKnown(ls.fileInfo.Known)
	}
	return false
}

// openFile just loads the given file into the buffer, without doing
// any markup or signaling. It is typically used in other functions or
// for temporary buffers.
func (ls *Lines) openFile(filename string) error {
	txt, err := os.ReadFile(string(filename))
	if err != nil {
		return err
	}
	ls.setFilename(filename)
	ls.setText(txt)
	return nil
}

// openFileOnly just loads the given file into the buffer, without doing
// any markup or signaling. It is typically used in other functions or
// for temporary buffers.
func (ls *Lines) openFileOnly(filename string) error {
	txt, err := os.ReadFile(string(filename))
	if err != nil {
		return err
	}
	ls.setFilename(filename)
	ls.bytesToLines(txt) // not setText!
	return nil
}

// openFileFS loads the given file in the given filesystem into the buffer.
func (ls *Lines) openFileFS(fsys fs.FS, filename string) error {
	txt, err := fs.ReadFile(fsys, filename)
	if err != nil {
		return err
	}
	ls.setFilename(filename)
	ls.setText(txt)
	return nil
}

// revert re-opens text from the current file,
// if the filename is set; returns false if not.
// It uses an optimized diff-based update to preserve
// existing formatting, making it very fast if not very different.
func (ls *Lines) revert() bool {
	if ls.filename == "" {
		return false
	}

	ls.stopDelayedReMarkup()
	ls.autosaveDelete() // justin case

	didDiff := false
	if ls.numLines() < diffRevertLines {
		ob := NewLines()
		err := ob.openFileOnly(ls.filename)
		if errors.Log(err) != nil {
			// sc := tb.sceneFromEditor() // todo:
			// if sc != nil { // only if viewing
			// 	core.ErrorSnackbar(sc, err, "Error reopening file")
			// }
			return false
		}
		ls.stat() // "own" the new file..
		if ob.NumLines() < diffRevertLines {
			diffs := ls.diffs(ob)
			if len(diffs) < diffRevertDiffs {
				ls.patchFrom(ob, diffs)
				didDiff = true
			}
		}
	}
	if !didDiff {
		ls.openFile(ls.filename)
	}
	ls.clearNotSaved()
	ls.autosaveDelete()
	return true
}

// saveFile writes current buffer to file, with no prompting, etc
func (ls *Lines) saveFile(filename string) error {
	err := os.WriteFile(string(filename), ls.bytes(0), 0644)
	if err != nil {
		// core.ErrorSnackbar(tb.sceneFromEditor(), err) // todo:
		slog.Error(err.Error())
	} else {
		ls.clearNotSaved()
		ls.filename = filename
		ls.stat()
	}
	return err
}

// ChangedOnDisk returns whether the file has been modified on disk
// since it was last opened or saved.
func (ls *Lines) ChangedOnDisk() bool {
	ls.Lock()
	defer ls.Unlock()
	return ls.changedOnDisk()
}

func (ls *Lines) changedOnDisk() bool {
	if ls.filename == "" {
		return false
	}
	info, err := os.Stat(string(ls.filename))
	return err == nil && !info.ModTime().Equal(ls.diskModTime)
}

// fileModCheck checks if the underlying file has been modified since last
// Stat (open, save); if haven't yet prompted, user is prompted to ensure
// that this is OK. It returns true if the file was modified.
func (ls *Lines) fileModCheck() bool {
	if ls.filename == "" || ls.fileModOK {
		return false
	}
	if ls.changedOnDisk() {
		if !ls.notSaved { // we haven't edited: just revert
			ls.revert()
			return true
		}
		if ls.FileModPromptFunc != nil {
			ls.Unlock() // note: we assume anything getting here will be under lock
			ls.FileModPromptFunc()
			ls.Lock()
		}
		return true
	}
	return false
}

//////// Autosave

// autoSaveOff turns off autosave and returns the
// prior state of Autosave flag.
// Call AutosaveRestore with rval when done.
// See BatchUpdate methods for auto-use of this.
func (ls *Lines) autoSaveOff() bool {
	asv := ls.Autosave
	ls.Autosave = false
	return asv
}

// autoSaveRestore restores prior Autosave setting,
// from AutosaveOff
func (ls *Lines) autoSaveRestore(asv bool) {
	ls.Autosave = asv
}

// autosaveFilename returns the autosave filename.
func (ls *Lines) autosaveFilename() string {
	path, fn := filepath.Split(ls.filename)
	if fn == "" {
		fn = "new_file"
	}
	asfn := filepath.Join(path, "#"+fn+"#")
	return asfn
}

// autoSave does the autosave. It is called in a separate goroutine
// after edits, which hold the lock, so it gets the lock to read the
// text, which further edits could otherwise change while it is read.
func (ls *Lines) autoSave() error {
	ls.Lock()
	if ls.autoSaving {
		ls.Unlock()
		return nil
	}
	ls.autoSaving = true
	asfn := ls.autosaveFilename()
	b := ls.bytes(0)
	ls.Unlock()
	err := os.WriteFile(asfn, b, 0644)
	if err != nil {
		log.Printf("Lines: Could not Autosave file: %v, error: %v\n", asfn, err)
	}
	ls.Lock()
	ls.autoSaving = false
	ls.Unlock()
	return err
}

// autosaveDelete deletes any existing autosave file
func (ls *Lines) autosaveDelete() {
	asfn := ls.autosaveFilename()
	err := os.Remove(asfn)
	// the file may not exist, which is fine
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		errors.Log(err)
	}
}

// autosaveCheck checks if an autosave file exists; logic for dealing with
// it is left to larger app; call this before opening a file.
func (ls *Lines) autosaveCheck() bool {
	asfn := ls.autosaveFilename()
	if _, err := os.Stat(asfn); os.IsNotExist(err) {
		return false // does not exist
	}
	return true
}
