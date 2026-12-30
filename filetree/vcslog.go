// Copyright (c) 2020, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package filetree

import (
	"image"

	"cogentcore.org/core/base/fileinfo/mimedata"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/base/vcs"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/icons"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/text/diffbrowser"
	"cogentcore.org/core/text/lines"
	"cogentcore.org/core/text/textcore"
	"cogentcore.org/core/tree"
)

// VCSLog is a widget that represents VCS log data.
type VCSLog struct {
	core.Frame

	// current log
	Log vcs.Log

	// file that this is a log of -- if blank then it is entire repository
	File string

	// date expression for how long ago to include log entries from
	Since string

	// version control system repository
	Repo vcs.Repo `json:"-" xml:"-" copier:"-"`

	// revision A -- defaults to HEAD
	revisionA string

	// revision B -- blank means current working copy
	revisionB string

	// double-click will set the A revision -- else B
	setA bool

	arev, brev *core.Switch
	atf, btf   *core.TextField
}

func (lv *VCSLog) Init() {
	lv.Frame.Init()
	lv.revisionA = "HEAD"
	lv.revisionB = ""
	lv.setA = true
	lv.Styler(func(s *styles.Style) {
		s.Direction = styles.Column
		s.Grow.Set(1, 1)
	})
	tree.AddChildAt(lv, "toolbar", func(w *core.Toolbar) {
		w.Maker(lv.makeToolbar)
	})
	tree.AddChildAt(lv, "log", func(w *core.Table) {
		w.SetReadOnly(true)
		w.SetSlice(&lv.Log)
		w.AddContextMenu(func(m *core.Scene, pos image.Point) {
			core.NewButton(m).SetText("Set Revision A").
				SetTooltip("Set Buffer A's revision to this").
				OnClick(func(e events.Event) {
					cmt := lv.Log[w.SelectedIndex()]
					lv.setRevisionA(cmt.Rev)
				})
			core.NewButton(m).SetText("Set Revision B").
				SetTooltip("Set Buffer B's revision to this").
				OnClick(func(e events.Event) {
					cmt := lv.Log[w.SelectedIndex()]
					lv.setRevisionB(cmt.Rev)
				})
			core.NewButton(m).SetText("Copy Revision ID").
				SetTooltip("Copies the revision number / hash for this").
				OnClick(func(e events.Event) {
					cmt := lv.Log[w.SelectedIndex()]
					w.Clipboard().Write(mimedata.NewText(cmt.Rev))
				})
			core.NewButton(m).SetText("View Revision").
				SetTooltip("Views the file at this revision").
				OnClick(func(e events.Event) {
					cmt := lv.Log[w.SelectedIndex()]
					fileAtRevisionDialog(lv, lv.Repo, lv.File, cmt.Rev)
				})
			core.NewButton(m).SetText("Checkout Revision").
				SetTooltip("Checks out this revision").
				OnClick(func(e events.Event) {
					cmt := lv.Log[w.SelectedIndex()]
					if err := lv.Repo.UpdateVersion(cmt.Rev); err != nil {
						core.ErrorSnackbar(lv, err, "Error checking out revision")
						return
					}
					core.MessageSnackbar(lv, translate.Sprintf("Checked out revision %s", cmt.Rev))
				})
		})
		w.OnSelect(func(e events.Event) {
			idx := w.SelectedIndex()
			if idx < 0 || idx >= len(lv.Log) {
				return
			}
			cmt := lv.Log[idx]
			if lv.setA {
				lv.setRevisionA(cmt.Rev)
			} else {
				lv.setRevisionB(cmt.Rev)
			}
			lv.toggleRevision()
		})
		w.OnDoubleClick(func(e events.Event) {
			idx := w.SelectedIndex()
			if idx < 0 || idx >= len(lv.Log) {
				return
			}
			cmt := lv.Log[idx]
			if lv.File != "" {
				if lv.setA {
					lv.setRevisionA(cmt.Rev)
				} else {
					lv.setRevisionB(cmt.Rev)
				}
				lv.toggleRevision()
			}
			cinfo, err := lv.Repo.CommitDoc(cmt.Rev, false)
			if err != nil {
				core.ErrorSnackbar(lv, err, "Error getting commit info")
				return
			}
			d := core.NewBody(translate.Sprintf("Commit Info: %s", cmt.Rev))
			buf := lines.NewLines()
			buf.SetFilename(lv.File)
			buf.Settings.LineNumbers = true
			buf.Stat()
			textcore.NewEditor(d).SetLines(buf).Styler(func(s *styles.Style) {
				s.Grow.Set(1, 1)
			})
			buf.SetText(cinfo)
			d.AddBottomBar(func(bar *core.Frame) {
				core.NewButton(bar).SetText("Copy to clipboard").SetIcon(icons.ContentCopy).
					OnClick(func(e events.Event) {
						d.Clipboard().Write(mimedata.NewTextBytes(cinfo))
					})
				d.AddOK(bar)
			})
			d.RunFullDialog(lv)
		})
	})
}

// setRevisionA sets the revision to use for buffer A
func (lv *VCSLog) setRevisionA(rev string) {
	lv.revisionA = rev
	lv.atf.Update()
}

// setRevisionB sets the revision to use for buffer B
func (lv *VCSLog) setRevisionB(rev string) {
	lv.revisionB = rev
	lv.btf.Update()
}

// toggleRevision switches the active revision to set
func (lv *VCSLog) toggleRevision() {
	lv.setA = !lv.setA
	lv.arev.UpdateRender()
	lv.brev.UpdateRender()
}

func (lv *VCSLog) makeToolbar(p *tree.Plan) {
	tree.Add(p, func(w *core.Text) {
		w.Updater(func() {
			w.SetText(translate.Sprintf("File: %s", fsx.DirAndFile(lv.File)))
		})
	})

	tree.AddAt(p, "a-rev", func(w *core.Switch) {
		lv.arev = w
		core.Bind(&lv.setA, w)
		w.SetText("A Rev: ")
		w.SetTooltip("If selected, clicking in log will set this A Revision to use for Diff")
		w.OnChange(func(e events.Event) {
			lv.brev.UpdateRender()
		})
	})
	tree.AddAt(p, "a-tf", func(w *core.TextField) {
		lv.atf = w
		core.Bind(&lv.revisionA, w)
		w.SetTooltip("A revision: typically this is the older, base revision to compare")
	})
	tree.Add(p, func(w *core.Button) {
		w.SetText("View A").SetIcon(icons.Document).
			SetTooltip("View file at revision A").
			OnClick(func(e events.Event) {
				fileAtRevisionDialog(lv, lv.Repo, lv.File, lv.revisionA)
			})
	})

	tree.Add(p, func(w *core.Separator) {})

	tree.AddAt(p, "b-rev", func(w *core.Switch) {
		lv.brev = w
		w.SetText("B Rev: ")
		w.SetTooltip("If selected, clicking in log will set this B Revision to use for Diff")
		w.Updater(func() {
			w.SetChecked(!lv.setA)
		})
		w.OnChange(func(e events.Event) {
			lv.setA = !w.IsChecked()
			lv.arev.UpdateRender()
		})
	})

	tree.AddAt(p, "b-tf", func(w *core.TextField) {
		lv.btf = w
		core.Bind(&lv.revisionB, w)
		w.SetTooltip("B revision: typically this is the newer revision to compare.  Leave blank for the current working directory.")
	})
	tree.Add(p, func(w *core.Button) {
		w.SetText("View B").SetIcon(icons.Document).
			SetTooltip("View file at revision B").
			OnClick(func(e events.Event) {
				fileAtRevisionDialog(lv, lv.Repo, lv.File, lv.revisionB)
			})
	})

	tree.Add(p, func(w *core.Separator) {})

	tree.Add(p, func(w *core.Button) {
		w.SetText("Diff").SetIcon(icons.Difference).
			SetTooltip("Show the diffs between two revisions; if blank, A is current HEAD, and B is current working copy").
			OnClick(func(e events.Event) {
				if lv.File == "" {
					diffbrowser.NewDiffBrowserVCS(lv.Repo, lv.revisionA, lv.revisionB)
				} else {
					textcore.DiffEditorDialogFromRevs(lv, lv.Repo, lv.File, nil, lv.revisionA, lv.revisionB)
				}
			})
	})
}

// vcsLogDialog returns a VCS Log View for given repo, log and file (file could be empty)
func vcsLogDialog(ctx core.Widget, repo vcs.Repo, lg vcs.Log, file, since string) *core.Body {
	title := "VCS Log: "
	if file == "" {
		title += "All files"
	} else {
		title += fsx.DirAndFile(file)
	}
	if since != "" {
		title += " since: " + since
	}
	d := core.NewBody(title)
	lv := NewVCSLog(d)
	lv.SetRepo(repo).SetLog(lg).SetFile(file).SetSince(since)
	d.RunWindowDialog(ctx)
	return d
}

// fileAtRevisionDialog shows a file at a given revision in a new dialog window
func fileAtRevisionDialog(ctx core.Widget, repo vcs.Repo, file, rev string) *core.Body {
	if rev == "" { // FileContents returns the working copy for ""
		rev = "HEAD"
	}
	fb, err := repo.FileContents(file, rev)
	if err != nil {
		core.ErrorDialog(ctx, err)
		return nil
	}
	title := "File at VCS Revision: " + fsx.DirAndFile(file) + "@" + rev
	d := core.NewBody(title)

	tb := lines.NewLines().SetText(fb).SetFilename(file) // file is key for getting lang
	textcore.NewEditor(d).SetLines(tb).SetReadOnly(true).Styler(func(s *styles.Style) {
		s.Grow.Set(1, 1)
	})
	d.RunWindowDialog(ctx)
	tb.ReMarkup() // update markup
	return d
}
