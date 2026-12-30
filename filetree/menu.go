// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package filetree

import (
	"image"
	"strings"

	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/base/vcs"
	"cogentcore.org/core/core"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/keymap"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/system"
)

// vcsLabelFunc gets the appropriate label for removing from version control
func vcsLabelFunc(fn *Node, label string) string {
	repo, _ := fn.Repo()
	if repo != nil {
		label = strings.Replace(label, "VCS", repo.Type().String(), 1)
	}
	return label
}

func (fn *Node) VCSContextMenu(m *core.Scene, pos image.Point) {
	if fn.FileRoot().FS != nil {
		return
	}
	core.NewFuncButton(m).SetFunc(fn.addToVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Add to VCS"))).SetIcon(icons.Add).
		SetTooltip("Add the selected files to the version control system").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS == vcs.Untracked)
		})
	core.NewFuncButton(m).SetFunc(fn.deleteFromVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Delete from VCS"))).SetIcon(icons.Delete).
		SetTooltip("Delete the selected files from the version control system").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
	core.NewFuncButton(m).SetFunc(fn.commitToVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Commit to VCS"))).SetIcon(icons.Star).
		SetTooltip("Commit the changes to the version control system of the last selected file").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
	core.NewFuncButton(m).SetFunc(fn.revertVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Revert from VCS"))).SetIcon(icons.Undo).
		SetTooltip("Revert the selected files to their last committed version").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
	core.NewSeparator(m)

	core.NewFuncButton(m).SetFunc(fn.diffVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Diff VCS"))).SetIcon(icons.Add).
		SetTooltip("Show the differences between versions of the selected files").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
	core.NewFuncButton(m).SetFunc(fn.logVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Log VCS"))).SetIcon(icons.List).
		SetTooltip("Show the log of the commits of the selected files").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
	core.NewFuncButton(m).SetFunc(fn.blameVCSSelected).SetText(vcsLabelFunc(fn, translate.Text("Blame VCS"))).SetIcon(icons.CreditScore).
		SetTooltip("Show the revision and author of the last change of each line of the selected files").
		Styler(func(s *styles.Style) {
			s.SetEnabled(fn.HasSelection() && fn.Info.VCS != vcs.Untracked)
		})
}

func (fn *Node) contextMenu(m *core.Scene, pos image.Point) {
	core.NewFuncButton(m).SetFunc(fn.showFileInfo).SetText("Info").
		SetIcon(icons.Info).SetEnabled(fn.HasSelection())

	open := core.NewFuncButton(m).SetFunc(fn.OpenFilesDefault).SetText("Open").
		SetIcon(icons.Open)
	open.SetEnabled(fn.HasSelection())

	if core.TheApp.Platform() == system.Web {
		open.SetText("Download").SetIcon(icons.Download).SetTooltip("Download this file to your device")
	}
	if fn.HasSelection() && !fn.IsDir() && !fn.isFS() {
		core.OpenWithMenuItems(m, string(fn.Filepath))
	}
	sel := fn.HasSelection()

	core.NewSeparator(m)

	core.NewFuncButton(m).SetFunc(fn.duplicateFiles).SetText("Duplicate").
		SetIcon(icons.Copy).SetKey(keymap.Duplicate).SetEnabled(sel && fn.canCopy())

	core.NewFuncButton(m).SetFunc(fn.This.(Filer).DeleteFiles).SetText("Delete").
		SetIcon(icons.Delete).SetKey(keymap.Delete).SetEnabled(sel && fn.canRemove())

	core.NewFuncButton(m).SetFunc(fn.This.(Filer).RenameFiles).SetText("Rename").
		SetIcon(icons.NewLabel).SetEnabled(sel && fn.canRename())

	core.NewSeparator(m)

	core.NewFuncButton(m).SetFunc(fn.openAll).SetText("Open all").
		SetIcon(icons.KeyboardArrowDown).SetEnabled(fn.HasSelection() && fn.IsDir())

	core.NewFuncButton(m).SetFunc(fn.CloseAll).SetIcon(icons.KeyboardArrowRight).
		SetEnabled(fn.HasSelection() && fn.IsDir())

	sb := core.NewFuncButton(m).SetFunc(fn.sortBys)
	sb.SetText("Sort by").SetIcon(icons.Sort).SetEnabled(fn.HasSelection() && fn.IsDir())
	if fn.IsDir() { // (the current sort order of the directory)
		s := fn.dirSort()
		sb.Args[0].SetValue(s.By)
		sb.Args[1].SetValue(s.Down)
	}

	core.NewSeparator(m)

	fb := core.NewFuncButton(m).SetFunc(fn.newFiles)
	fb.SetText("New file").SetIcon(icons.OpenInNew).SetEnabled(sel && fn.canCreate())
	fb.Args[1].SetValue(true) // todo: not working

	core.NewFuncButton(m).SetFunc(fn.newFolders).SetText("New folder").
		SetIcon(icons.CreateNewFolder).SetEnabled(sel && fn.canMkdir())

	core.NewSeparator(m)

	fn.VCSContextMenu(m, pos)
	core.NewSeparator(m)

	if !fn.isFS() {
		core.NewFuncButton(m).SetFunc(fn.removeFromExterns).
			SetIcon(icons.Delete).SetEnabled(fn.HasSelection())
		core.NewSeparator(m)
	}

	core.NewFuncButton(m).SetFunc(fn.Copy).SetIcon(icons.Copy).
		SetKey(keymap.Copy).SetEnabled(fn.HasSelection())

	core.NewFuncButton(m).SetFunc(fn.Cut).SetIcon(icons.Cut).
		SetKey(keymap.Cut).SetEnabled(sel && fn.canCopy())

	paste := core.NewFuncButton(m).SetFunc(fn.Paste).
		SetIcon(icons.Paste).SetKey(keymap.Paste).SetEnabled(sel && fn.canCopy())

	cb := fn.Events().Clipboard()
	if cb != nil && sel && fn.canCopy() {
		paste.SetEnabled(!cb.IsEmpty())
	}
}
