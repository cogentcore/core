// Copyright (c) 2024, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package content

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/fsx"
	"cogentcore.org/core/base/labels"
	"cogentcore.org/core/base/strcase"
	"cogentcore.org/core/base/translate"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/content/bcontent"
	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/htmlcore"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/styles/states"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/system"
	"cogentcore.org/core/text/csl"
	"cogentcore.org/core/text/htmltext"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/textcore"
	"cogentcore.org/core/tree"
	"github.com/yuin/goldmark/v2/ast"
	east "github.com/yuin/goldmark/v2/extension/ast"
)

// BindTextEditor is a function set to [cogentcore.org/core/mvmcore.BindTextEditor]
// when importing mvmcore, which provides interactive
// editing functionality for Go code blocks in text editors.
var BindTextEditor func(ed *textcore.Editor, parent *core.Frame, language string)

// handles the id attribute in htmlcore: needed for equation case
func (ct *Content) htmlIDAttributeHandler(ctx *htmlcore.Context, w io.Writer, node ast.Node, entering bool, tag, value string) bool {
	if ct.current.Page == nil {
		return false
	}
	lbl := ct.current.Page.SpecialLabel(value)
	if lbl == "" {
		return false
	}
	if _, ok := node.FirstChild().(*ast.Image); ok || node.Kind() == east.KindTable { // own label
		return false
	}
	if entering {
		cp := "\n<span id=\"" + value + "\""
		style := htmlcore.MDGetAttr(node, "style")
		if style != "" {
			cp += fmt.Sprintf(" style=%q", style)
		}
		cp += "><b>" + lbl + ":</b>"
		title := htmlcore.MDGetAttr(node, "title")
		if title != "" {
			cp += " " + title
		}
		cp += "</span>\n"
		w.Write([]byte(cp))
		// fmt.Println("id:", value, lbl)
		// fmt.Printf("%#v\n", node)
	}
	return false
}

func (ct *Content) htmlPreHandler(ctx *htmlcore.Context) bool {
	hasCode := ctx.Node().FirstChild != nil && ctx.Node().FirstChild.Data == "code"
	if !hasCode {
		return false
	}
	codeEl := ctx.Node().FirstChild
	collapsed := htmlcore.GetAttr(codeEl, "collapsed")
	lang := htmlcore.GetLanguage(htmlcore.GetAttr(codeEl, "class"))
	id := htmlcore.GetAttr(codeEl, "id")
	title := htmlcore.GetAttr(codeEl, "title")
	var ed *textcore.Editor
	parent := ctx.Parent().AsWidget()
	fr := core.NewFrame(parent.This)
	fr.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Direction = styles.Column
	})
	fr.SetProperty("paginate-block", true) // no split
	if id != "" {
		fr.SetProperty("id", id)
		fr.SetName(id)
		ttx := parent.Children[parent.NumChildren()-2].(core.Widget)
		ttx.AsWidget().SetProperty("id", id) // link target
		tree.MoveToParent(ttx, fr)           // get title text
	}
	if collapsed != "" {
		cl := core.NewCollapser(fr)
		core.NewText(cl.Summary).SetText("Code").SetText(title)
		ed = textcore.NewEditor(cl.Details)
		if collapsed == "false" || collapsed == "-" {
			cl.Open = true
		}
	} else {
		ed = textcore.NewEditor(fr)
	}
	ctx.SetNode(codeEl)
	if lang != "" {
		ed.Lines.SetFileExt(lang)
	}
	ed.Lines.SetString(htmlcore.ExtractText(ctx))
	if system.GenerateHTMLArg() { // just the code, without running it
		ed.SetProperty("html", codeHTML(ed.Lines.String(), lang))
		return true
	}
	if (lang == "Go" && len(CompiledCode) > 0) || (lang == "Goal" && len(CompiledGoal) > 0) || (BindTextEditor != nil && (lang == "Go" || lang == "Goal")) {
		ed.Lines.SpacesToTabs(0, ed.Lines.NumLines()) // Go uses tabs
		parFrame := core.NewFrame(fr)
		parFrame.Styler(func(s *styles.Style) {
			s.Direction = styles.Column
			s.Grow.Set(1, 0)
		})
		// we inherit our Grow.Y from our first child so that
		// elements that want to grow can do so
		parFrame.SetOnChildAdded(func(n tree.Node) {
			if _, ok := n.(*core.Body); ok { // Body should not grow
				return
			}
			wb := core.AsWidget(n)
			if wb.IndexInParent() != 0 {
				return
			}
			wb.FinalStyler(func(s *styles.Style) {
				parFrame.Styles.Grow.Y = s.Grow.Y
			})
		})
		BindCode(ed, parFrame, lang)
	} else {
		ed.SetReadOnly(true)
		ed.Lines.Settings.LineNumbers = false
		ed.Styler(func(s *styles.Style) {
			s.Border.Width.Zero()
			s.MaxBorder.Width.Zero()
			s.StateLayer = 0
			s.Background = colors.Scheme.SurfaceContainer
		})
	}
	return true
}

// widgetHandler is htmlcore widget handler for adding our own actions etc.
func (ct *Content) widgetHandler(w core.Widget) {
	tag := ""
	id := ""
	title := ""
	wb := w.AsWidget()
	if t, ok := wb.Properties["tag"]; ok {
		tag = t.(string)
	}
	if t, ok := wb.Properties["id"]; ok {
		id = t.(string)
	}
	if t, ok := wb.Properties["title"]; ok {
		title = t.(string)
	}
	hdr := len(tag) == 2 && tag[0] == 'h'
	// the layout is from the styles of the page (CSS), with the docs font size
	if tx, ok := w.(*core.Text); ok {
		pdf := ct.inPDFRender
		tx.Styler(func(s *styles.Style) {
			s.Font.Size.Value *= core.AppearanceSettings.DocsFontSize / 100
			if tag := htmlcore.TextTag(tx); pdf && tag != "td" && tag != "th" {
				// the blocks of PDFs are spaced by the margins of their texts
				// (which add), and not by the CSS margins of the page
				s.Margin.SetVertical(units.Em(core.ConstantSpacing(0.25)))
			}
		})
		indentParagraph(tx)
	}
	if hdr {
		wb.SetProperty("paginate-no-break-after", true)
	}
	switch x := w.(type) {
	case *core.Image:
		ct.widgetHandlerFigure(w, id)
		x.OnDoubleClick(func(e events.Event) {
			d := core.NewBody("Image")
			core.NewImage(d).SetImage(x.Image)
			d.RunWindowDialog(x)
		})
	case *core.SVG:
		ct.widgetHandlerFigure(w, id)
		x.OnDoubleClick(func(e events.Event) {
			d := core.NewBody("SVG")
			sv := core.NewSVG(d)
			sv.SVG = x.SVG
			d.RunWindowDialog(x)
		})
	case *core.Frame:
		switch tag {
		case "table":
			if id != "" {
				lbl := ct.current.Page.SpecialLabel(id)
				cp := "<b>" + lbl + ":</b>"
				if title != "" {
					cp += " " + title
				}
				ct.moveToBlockFrame(w, id, cp, true)
			}
			x.Styler(func(s *styles.Style) {
				s.Align.Self = styles.Center
			})
		}
	}
}

// moveToBlockFrame moves given widget into a block frame with given text
// widget either at the top or bottom of the new frame.
func (ct *Content) moveToBlockFrame(w core.Widget, id, txt string, top bool) {
	wb := w.AsWidget()
	fr := core.NewFrame(wb.Parent)
	fr.Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
		s.Direction = styles.Column
	})
	fr.SetProperty("paginate-block", true) // no split
	fr.SetProperty("id", id)
	fr.SetName(id)
	var tx *core.Text
	if top {
		tx = core.NewText(fr).SetText(txt)
		tx.SetProperty("id", id) // good link destination
	}
	tree.MoveToParent(w, fr)
	if !top {
		tx = core.NewText(fr).SetText(txt)
		wb.SetProperty("id", id) // link here
	}
	tx.Styler(func(s *styles.Style) {
		s.Max.X.In(8)
		s.Font.Size.Value *= core.AppearanceSettings.DocsFontSize / 100
	})
	// Links in the caption are opened in the content, like those of the page text.
	tx.HandleTextClick(func(tl *rich.Hyperlink, e events.Event) {
		ct.OpenEvent(tl.URL, e)
	})
}

func (ct *Content) widgetHandlerFigure(w core.Widget, id string) {
	wb := w.AsWidget()
	fig := false
	alt := ""
	if p, ok := wb.Properties["alt"]; ok {
		alt = p.(string)
	}
	if alt != "" && id != "" {
		fig = true
	}
	wb.Styler(func(s *styles.Style) {
		s.SetAbilities(true, abilities.Clickable, abilities.DoubleClickable)
		s.Overflow.Set(styles.OverflowAuto)
		if fig {
			s.Align.Self = styles.Center
		}
	})
	if alt == "" {
		return
	}
	// The alt text is markdown, rendered as the caption of a figure. The
	// tooltip (which htmlcore sets to the alt text, and which is also the
	// alt attribute of the pre-rendered HTML) is its plain text, with the
	// wikilinks (citations, page links) replaced by their text as in the
	// caption.
	altf := htmlcore.MDToHTML(ct.Context, []byte(alt))
	wb.SetTooltip(htmlPlainText(altf))
	if !fig {
		return
	}
	lbl := ct.current.Page.SpecialLabel(id)
	lbf := "<b>" + lbl + ":</b> " + string(altf) + " <br><br> "
	ct.moveToBlockFrame(w, id, lbf, false)
}

// htmlPlainText returns the text of the given HTML, without its markup, with
// whitespace collapsed to single spaces.
func htmlPlainText(htm []byte) string {
	tx, err := htmltext.HTMLToRich(htm, rich.NewStyle(), nil)
	if err != nil {
		return strings.TrimSpace(string(htm))
	}
	return strings.Join(strings.Fields(string(tx.Join())), " ")
}

// citeWikilink processes citation links, which start with @
func (ct *Content) citeWikilink(text string) (url string, label string) {
	if len(text) == 0 || text[0] != '@' { // @CiteKey reference citations
		return "", ""
	}
	ref := text[1:]
	cs := csl.Parenthetical
	if len(ref) > 1 && ref[0] == '^' {
		cs = csl.Narrative
		ref = ref[1:]
	}
	if ct.inPDFRender {
		url = "#" + ref
	} else {
		url = "ref://" + ref
	}
	if ct.References == nil {
		return url, ref
	}
	it, has := ct.References.AtTry(ref)
	if has {
		return url, csl.CiteDefault(cs, it)
	}
	return url, ref
}

// mainWikilink processes all other wikilinks.
// page -> Page, page
// page|label -> Page, label
// page#heading -> Page#heading, heading
// #heading -> ThisPage#heading, heading
// Page is the resolved page name.
// heading can be a special id, or id:element to find elements within a special,
// e.g., #sim_neuron:Run Cycles
func (ct *Content) mainWikilink(text string) (url string, label string) {
	name, label, _ := strings.Cut(text, "|")
	name, heading, _ := strings.Cut(name, "#")
	if name == "" { // A link with a blank page links to the current page
		name = ct.current.Page.Name
	} else if heading == "" {
		if pg := ct.pageByName(name); pg == ct.current.Page {
			// if just a link to current page, don't render link
			// this can happen for embedded pages that refer to embedder
			return "", ""
		}
	}
	pg := ct.pageByName(name)
	if pg == nil {
		return "", ""
	}
	if label == "" {
		if heading != "" {
			label = ct.wikilinkLabel(pg, heading)
		} else {
			label = name
		}
	}
	if ct.inPDFRender {
		if heading != "" {
			if pg == ct.current.Page {
				return "#" + heading, label
			}
			return ct.getPrintURL() + "/" + pg.URL + "#" + heading, label
		}
		return ct.getPrintURL() + "/" + pg.URL, label
	}

	if heading != "" {
		return pg.URL + "#" + heading, label
	}
	return pg.URL, label
}

// wikilinkLabel returns a label for given heading, for given page.
func (ct *Content) wikilinkLabel(pg *bcontent.Page, heading string) string {
	label := heading
	sl := pg.SpecialLabel(heading)
	if sl != "" {
		label = sl
	} else {
		colon := strings.Index(heading, ":")
		if colon > 0 {
			sl = pg.SpecialLabel(heading[:colon])
			if sl != "" {
				label = sl + ":" + heading[colon+1:]
			}
		}
	}
	return label
}

// parseURL parses the given local url into a page and heading.
func (ct *Content) parseURL(url string) (pgURL string, pg *bcontent.Page, heading string) {
	url = strings.ReplaceAll(url, "/#", "#")
	pgURL, heading, _ = strings.Cut(url, "#")
	pg = ct.pagesByURL[pgURL]
	if pg == nil {
		// We want only the URL after the last slash for automatic redirects
		// (old URLs could have nesting).
		last := pgURL
		if li := strings.LastIndex(last, "/"); li >= 0 {
			last = pgURL[li+1:]
		}
		pg = ct.similarPage(last)
		if pg == nil {
			core.ErrorSnackbar(ct, errors.New("no pages available"))
		} else {
			core.MessageSnackbar(ct, translate.Sprintf("Redirected from %s", pgURL))
		}
	}
	heading = bcontent.SpecialToKebab(heading)
	return
}

// isPageURL returns whether the given URL, with an optional #heading,
// is the URL of a page, which has slashes in it for a page in a mount
// of a [MountFS], as distinct from the URL of a resource file.
func (ct *Content) isPageURL(url string) bool {
	url = strings.ReplaceAll(url, "/#", "#")
	pgURL, _, _ := strings.Cut(url, "#")
	_, ok := ct.pagesByURL[pgURL]
	return ok
}

// open opens the page with the given URL and updates the display.
// It optionally adds the page to the history.
func (ct *Content) open(url string, history bool) {
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") {
		core.TheApp.OpenURL(url)
		return
	}
	if strings.HasPrefix(url, "ref://") {
		ct.saveUpdatedPos(ct.current)
		ct.openRef(url)
		return
	}
	sli := strings.Index(url, "/")
	if sli > 0 && len(url) > sli+1 && url[sli+1] != '#' && !ct.isPageURL(url) {
		fb, err := fs.ReadFile(ct.Source, url)
		if err != nil {
			core.MessageSnackbar(ct, translate.Sprintf("Resource at: %s not found", url))
			return
		}
		errors.Log(os.MkdirAll("resources", 0777))
		_, fn := path.Split(url)
		fn = filepath.Join("resources", fn)
		err = os.WriteFile(fn, fb, 0666)
		if err != nil {
			core.MessageSnackbar(ct, translate.Sprintf("Could not save resource at: %s", fn))
			return
		}
		core.TheApp.OpenURL(fsx.FileURL(errors.Log1(filepath.Abs(fn))))
		return
	}
	curPg := ct.current
	_, pg, heading := ct.parseURL(url)
	// fmt.Println("open:", url, heading, "pg:", pg.URL)
	if history {
		ct.saveUpdatedPos(curPg)
		ct.historyAdd(pg, heading, url)
	}
	ct.current.Heading = heading
	ct.current.URL = url
	if ct.current.Page == pg {
		ct.openHeading(heading)
		return
	}
	ct.current.Page = pg
	// The table of contents of the old page is remade by loadPage,
	// so it is deleted now instead of being updated first.
	ct.deleteTableOfContents()
	if !keepCategories && ct.categoriesTree != nil {
		ct.categoriesTree.Delete()
		ct.categoriesTree = nil
	}
	ct.updateScene() // need to update the whole scene to also update the toolbar
	// We can only scroll to the heading after the page layout has been updated, so we defer.
	ct.Defer(func() {
		ct.setStageTitle()
		ct.openHeading(heading)
		ct.openHeading(heading) // note: needs this on web!
	})
}

// openRef opens a ref:// reference url.
func (ct *Content) openRef(url string) {
	pg := ct.pagesByURL["references"]
	if pg == nil {
		core.MessageSnackbar(ct, "references page not generated, use mdcite in csl package")
		return
	}
	ref := strings.TrimPrefix(url, "ref://")
	ct.current.Page = pg
	// The reference is opened like a heading, so that a staged page is
	// built whole and has the reference to scroll to.
	ct.current.Heading = ref
	ct.historyAdd(pg, "", url)
	ct.deleteTableOfContents()
	ct.updateScene()
	ct.Defer(func() {
		ct.setStageTitle()
		ct.openID(ref, "")
	})
}

func (ct *Content) openHeading(heading string) {
	if heading == "" {
		ct.pageFrame().ScrollDimToContentStart(math32.Y)
		return
	}
	// fmt.Println("opening heading:", heading)
	idname := "" // in case of #id:element
	element := ""
	colon := strings.Index(heading, ":")
	if colon > 0 {
		idname = heading[:colon]
		element = heading[colon+1:]
	}
	tr := ct.tocNodes[strcase.ToKebab(heading)]
	if tr == nil {
		found := false
		if idname != "" && element != "" {
			found = ct.openID(idname, element)
			if !found {
				found = ct.openID(heading, "")
			}
		} else {
			found = ct.openID(heading, "")
		}
		if !found {
			errors.Log(fmt.Errorf("heading %q not found", heading))
		}
		return
	}
	tr.UnselectAll()
	tr.Select()
	tx := tr.Property("page-text").(core.Widget).AsWidget() // the heading
	tx.ScrollThisToTop()
	ct.Defer(func() {
		tx.ScrollThisToTop() // try try again -- without this, is somewhat unreliable..
	})
}

func (ct *Content) openID(id, element string) bool {
	if id == "" {
		ct.pageFrame().ScrollDimToContentStart(math32.Y)
		return true
	}
	var found *core.WidgetBase
	for _, cwb := range ct.pageFrame().AllWidgets() {
		if cwb.Name != id {
			continue
		}
		found = cwb
		break
	}
	if found == nil {
		return false
	}
	if element != "" {
		el := ct.elementInSpecial(found, element)
		if el != nil {
			found = el
		}
	}
	found.SetFocus()
	found.SetState(true, states.Active)
	found.Style()
	found.NeedsRender()
	return true
}

// elementInSpecial looks for given element within a special item.
func (ct *Content) elementInSpecial(sp *core.WidgetBase, element string) *core.WidgetBase {
	pathPrefix := ""
	hasPath := false
	if strings.Contains(element, "/") {
		pathPrefix, element, hasPath = strings.Cut(element, "/")
	}
	if cl, ok := sp.Parent.(*core.Collapser); ok { // for code
		nxt := tree.NextSibling(cl)
		if nxt != nil {
			sp = nxt.(core.Widget).AsWidget()
		} else {
			sp = cl.Parent.(core.Widget).AsWidget() // todo: not sure when this is good
		}
	}

	var found *core.WidgetBase
	for cw, cwb := range sp.AllWidgets() {
		if !cwb.IsDisplayable() {
			continue
		}
		if hasPath {
			pth := cw.AsTree().Path()
			if strings.Contains(pth, pathPrefix) {
				continue
			}
		}
		label := labels.ToLabel(cw)
		kb := bcontent.SpecialToKebab(label)
		if !strings.EqualFold(label, element) && kb != element {
			continue
		}
		if cwb.AbilityIs(abilities.Focusable) {
			found = cwb
			break
		}
		next := core.AsWidget(tree.Next(cwb))
		if next.AbilityIs(abilities.Focusable) {
			found = next
			break
		}
	}
	return found
}
