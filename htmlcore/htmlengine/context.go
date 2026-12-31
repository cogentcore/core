// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andybalholm/cascadia"

	"cogentcore.org/core/core"
	"cogentcore.org/core/events"
	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/styles/abilities"
	"cogentcore.org/core/system"
	"cogentcore.org/core/tree"
	"github.com/yuin/goldmark/v2/ast"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Context contains context information about the current state of a htmlcore
// reader and its surrounding context. It should be created with [NewContext].
type Context struct {

	// Node is the node that is currently being read.
	Node *html.Node

	// RefreshURL is the URL of the first meta element with an http-equiv
	// of refresh in the HTML read, if any, which an app that shows web pages
	// can open next, as browsers do (as for a page that redirects browsers
	// without JavaScript to another one). It must be reset before each read.
	RefreshURL string

	// Style is CSS that is added to the style sheets of each page that is
	// read, before those of the page (as a user
	// style sheet of a browser), as for the margins of an app's pages.
	Style string

	// Title is the text of the first title element in the HTML read,
	// if any, as for the title of a window or tab that shows the page.
	Title string

	// MediaWidth, if positive, is the width of the viewport in CSS px (dp)
	// that the @media rules of style sheets are for; otherwise, it is the
	// width of the screen.
	MediaWidth float32

	// MediaHeight, if positive, is the height of the viewport in CSS px (dp)
	// that vh lengths (and percentage heights of the viewport) are
	// relative to; otherwise, they are relative to the height of the scene.
	// Whether the page used it is [Context.ViewportHeightUsed].
	MediaHeight float32

	// ScriptMotion is whether [Context.MediaMatches], for the scripts of a
	// page, returns that reduced motion is not preferred, as for scripts
	// that animate. The style sheets of pages always get that it is, as
	// the animations of CSS are not run.
	ScriptMotion bool

	// motion is whether media queries are matched for ScriptMotion.
	motion bool

	// viewportHeightUsed is whether the page has used the height of the
	// viewport (see [Context.ViewportHeightUsed]).
	viewportHeightUsed atomic.Bool

	// Zoom, if positive, is the zoom factor of the page, as in browsers:
	// all of its sizes are multiplied by it (see
	// [styles.Style.Zoom]). MediaWidth and MediaHeight are then the size of
	// the viewport divided by it, as its CSS px are larger (or smaller).
	Zoom float32

	// DarkMode is whether the page is shown on a dark background, as for an
	// app with a dark theme: its dark styles (of prefers-color-scheme: dark)
	// are used, and plain light backgrounds are inverted, with the text on
	// them, while colored ones and images are kept (see darkmode.go). The
	// page must be read again for a change of it to apply.
	DarkMode bool

	// darkCanvas is whether the page supports a dark color scheme, in dark
	// mode, and darkNodes are the colors of elements (see Context.darkNode).
	darkCanvas bool
	darkNodes  map[*html.Node]darkBlock

	// WebFonts is whether the web fonts of the @font-face rules of the
	// style sheets of pages are loaded (once for each URL, for all pages),
	// and used for the font families that they are for (see
	// [fonts.AddWebFont]). Fonts in the WOFF2 format need a [FontDecoder].
	WebFonts bool

	// Scripting is whether the scripts of the pages are run (by the app
	// that reads them, as htmlcore does not run them): the HTML is then
	// parsed with scripting enabled (see [ParseHTML]), and noscript
	// elements are not displayed, as in browsers with JavaScript.
	Scripting bool

	// Checked, if set, returns whether the given checkbox or radio input
	// element is checked, for the :checked selector of CSS, as for a control
	// that the user or a script has checked (as CSS-only menus,
	// which show when their hidden checkbox is checked). By default, it is
	// the checked attribute (the initial state).
	Checked func(n *html.Node) bool

	// Unrendered, if set, returns whether the given element is not rendered
	// for a reason outside of its styles, as a child of an element with a
	// shadow root (made by a script) that it is not assigned to a slot of,
	// as the closed dropdown panels of menus in web components, which their
	// shadow root shows (in a slot) only when they are open.
	Unrendered func(n *html.Node) bool

	// ShadowScope, if set, returns the host of the shadow root whose tree
	// the given node is in, or nil if it is in the document, for a page that
	// is read as its composed tree, with the content of the shadow roots of
	// elements in their place (see shadow.go). The rules of the style sheets
	// of a shadow tree apply only to it, and those of the document not to it.
	ShadowScope func(n *html.Node) *html.Node

	// ComposedParent, if set, returns the parent of the given node in the
	// composed tree of the page (see ShadowScope), as it was read, which is
	// not its parent in the document for the content of shadow roots and
	// the nodes in slots.
	ComposedParent func(n *html.Node) *html.Node

	// ToggleDetails, if set, toggles the given details element open or
	// closed in the document that the page is read from (its open
	// attribute), on a click of its summary, as for an app that runs
	// scripts, which reads the page again then: its [open] selectors
	// apply (as the rotated chevrons of a sidebar of details), and it stays
	// open when the page is read again. It returns whether it toggled them:
	// otherwise (or if it is not set), the details of the page that is read
	// are shown or hidden in place (as when the scripts were stopped).
	ToggleDetails func(n *html.Node) bool

	// Hovered, if set, returns whether the mouse is over the given element
	// (in it, or in an element in it), for the :hover selectors of CSS (as
	// submenus shown on the :hover of their menu items),
	// as for an app that reads the page again when that changes for the
	// elements for which [Context.HoverAffects] is true. Otherwise, :hover
	// selects nothing.
	Hovered func(n *html.Node) bool

	// hoverTriggers are the parts of the selectors of the style sheets with
	// :hover that are followed by others (as .menuItem of
	// .menuItem:hover > .submenu), without :hover (see [Context.HoverAffects]).
	hoverTriggers []cascadia.Sel

	// NewParent is the current parent widget that children of
	// the previously read element should be added to, if any.
	NewParent core.Widget

	// BlockParent is the current parent widget that non-inline elements
	// should be added to.
	BlockParent core.Widget

	// TableParent is the current table being generated.
	TableParent *core.Frame

	// inlineParent is the current parent widget that inline
	// elements should be added to; it must be got through
	// [Context.InlineParent], as it may need to be constructed
	// on the fly. However, it can be set directly.
	inlineParent core.Widget

	// PageURL, if not "", is the URL of the current page.
	// Otherwise, there is no current page.
	PageURL string

	// OpenURL is the function used to open URLs,
	// which defaults to [system.App.OpenURL].
	OpenURL func(url string, e events.Event)

	// OpenLink, if set, is used in place of OpenURL for the clicks on the
	// frames of links (and the widgets in them), with the link element
	// (as for a page with scripts, which get the click of the element
	// that is clicked, not of another link to the same URL).
	OpenLink func(link *html.Node, url string, e events.Event)

	// GetURL is the function used to get resources from URLs,
	// which defaults to [http.Get].
	GetURL func(url string) (*http.Response, error)

	// PostURL, if not nil, is the function used to open URLs with a POST
	// request with the given body of the given content type, as for
	// submitting forms with the POST method. If it is nil, those forms
	// can not be submitted.
	PostURL func(url, contentType string, body []byte, e events.Event)

	// ElementHandlers is a map of handler functions for each HTML element
	// type (eg: "button", "input", "p"). It is empty by default, but can be
	// used by anyone in need of behavior different than the default behavior
	// defined in [handleElement] (for example, for custom elements).
	// If the handler for an element returns false, then the default behavior
	// for an element is used.
	ElementHandlers map[string]func(ctx *Context) bool

	// WikilinkHandlers is a list of handlers to use for wikilinks.
	// If one returns "", "", the next ones will be tried instead.
	// The functions are tried in sequential ascending order.
	// See [Context.AddWikilinkHandler] to add a new handler.
	WikilinkHandlers []WikilinkHandler

	// AttributeHandlers is a map of markdown render handler functions
	// for custom attribute values that are specified in {tag: value}
	// attributes prior to markdown elements in the markdown source.
	// The map key is the tag in the attribute, which is then passed
	// to the function, along with the markdown node being rendered.
	// Alternative or additional HTML output can be written to the given writer.
	// If the handler function returns true, then the default HTML code
	// will not be generated.
	AttributeHandlers map[string]func(ctx *Context, w io.Writer, node ast.Node, entering bool, tag, value string) bool

	// markdown is the goldmark converter of markdown for this context,
	// made once on first use by [MDToHTML].
	markdown     *Markdown
	markdownOnce sync.Once

	// OnTransition, if set, is called with the transitions of the
	// properties of elements that a restyle (as for a change of a class by
	// a script) starts, for the app to dispatch their transitionend events
	// when they end (as multi-step forms wait for, to show their next step).
	OnTransition func(ts []css.Transition)

	// WidgetHandlers is a list of handler functions for each Widget,
	// called in sequential order for each widget that is created,
	// after it has been configured by the existing handlers etc.
	// This allows for additional styling to be applied based on the
	// type of widget, for example.
	WidgetHandlers []func(w core.Widget)

	// DelayedImageLoad causes images to be loaded at a delay.
	// if not set, then they are loaded immediately.
	DelayedImageLoad bool

	// ImageCache, if non-nil, caches the decoded images of img elements
	// by their resolved URL, so that rebuilding a page does not decode
	// them again. It must only be set when [Context.GetURL] returns the
	// same content for the same URL until the cache is reset. It is nil
	// by default; see [NewImageCache].
	ImageCache *ImageCache

	// AsyncImages, if set, is how the images of the noscripts of lazy
	// images (see Context.noscriptImage), and those of loading="lazy" (which
	// are gotten when they are near to being shown; see Context.lazyImage),
	// are set as they are gotten in the background: it calls the given
	// function, which sets them, with the lock of the widgets of the page
	// held (or not, if the page is gone). If it is nil, they are gotten as the
	// page is read.
	AsyncImages func(f func())

	// StageSize, if positive, is the size of the content of the body (in
	// runes of text, with estimates for other elements) after which
	// [ReadHTML] stops adding the widgets of its top-level elements,
	// leaving the rest for [Context.ReadRest]. This allows the first part
	// of a long page to be shown sooner.
	StageSize int

	// pageState is the state of the pages read with the context: their
	// style sheets and the state of their widgets.
	pageState

	// readState is the state of the current read of HTML.
	readState

	// reading is whether HTML is being read, so that HTML read by an
	// element handler meanwhile is read within that read (see [ReadHTML]).
	reading bool

	// keepRead has the elements that are kept as they are, with their old
	// widgets, as elements are read again (see [Context.keptElements]).
	keepRead map[*html.Node]core.Widget

	// matchKept has the elements that may be kept as they are as elements
	// are read again, whose declarations are found again only for
	// themselves, not those in them (see [Context.shallowKept]).
	matchKept map[*html.Node]bool

	// matchAll is whether all of the elements in those whose declarations
	// are found again are matched again (see [Context.invalidation]), as
	// for rules added to the style sheets.
	matchAll bool

	// addRoot, if set (as elements are read again; see Context.Reread),
	// adds the element that the given element is in that is read again
	// for a change of it that its widgets can not be styled again for (as
	// of its display or pseudo-elements), returning whether it can be.
	addRoot func(n *html.Node) bool
}

// pageState is the state of the pages read with a [Context], which
// [Context.NewPage] starts anew: the style sheets and declarations of
// their elements, and the state of their widgets for styling them.
type pageState struct {
	// selIndex is the index of the nodes of the document for selecting
	// the nodes of style rules (see [Context.selectNodes]).
	selIndex *css.SelectorIndex

	// styles are the CSS declarations for each node, which are
	// sorted in the order of the cascade by [Context.declarations].
	styles map[*html.Node][]*cssDecl

	// pseudoStyles are the declarations of the ::before and ::after
	// pseudo-elements of the elements (see pseudo.go).
	pseudoStyles map[pseudoKey][]*cssDecl

	// sorted records the nodes whose declarations are sorted,
	// and hinted those whose attributes have been added.
	sorted, hinted map[*html.Node]bool

	// customIndexes are the indexes of the custom properties of the
	// elements with many declarations (see [Context.customDecl]).
	customIndexes map[*html.Node]*customIndex

	// fallback is why the last Reread or Restyle could not make its
	// changes (see [Context.Fallback]).
	fallback string

	// varMemo has the values of the custom properties of elements, as
	// they are inherited, for var() (see [Context.customProperty]). It is
	// cleared when the declarations of any element change.
	varMemo map[varKey]varValue

	// cssOrder is the order of the last declaration added.
	cssOrder int

	// cssBase is the URL of the style sheet being added, if it is from a
	// URL, which the URLs in it are relative to, and cssImports has the
	// URLs of the style sheets that have been added (for cycles of @import).
	cssBase    string
	cssImports map[string]bool

	// tableRowState has the state of the rows of the tables being read
	// (see [Context.endTableRow]).
	tableRowState map[*html.Node]*tableRows

	// hoverTargets are the elements after checkboxes and radio buttons,
	// which show their hover when they are transparent (see
	// [Context.handleHoverTarget]).
	hoverTargets map[*html.Node]*core.Switch

	// iconNodes are the elements that are the icons of text fields (see
	// [Context.inputIcons]), which are not rendered themselves.
	iconNodes map[*html.Node]bool

	// curContainer is the condition of the @container rule whose rules
	// are being added, containerQueried has the elements with declarations
	// in such rules, and containers has the frames of the containers by
	// their elements (see [Context.containerMatches]); keptContainers has
	// the sizes that they start with (see [Context.KeepContainerSizes]),
	// and containerMu guards the sizes of the containers in containers.
	curContainer     *css.ContainerCond
	containerQueried map[*html.Node]bool

	// curScope is the host of the shadow root of the style sheet whose
	// rules are being added, if it is in a shadow tree (see shadowScope).
	curScope     *html.Node
	curScopeKind css.ScopeKind
	curScopeHost *css.CompiledSelector // (see [Context.inScope])

	containers     map[*html.Node]*containerFrame
	keptContainers map[*html.Node]containerSizes
	containerMu    sync.Mutex

	// styleMu guards the styles of the elements (their declarations and
	// the state of reading them), which the stylers of the widgets of the
	// context read (see [core.StyleLockProperty]) while they are found
	// again without the lock of the widgets (see [Context.PrepareReread]).
	styleMu sync.Mutex

	// containerQueries are the matches of the queries of @container rules
	// for the widths of their containers (see
	// [Context.containerQueryMatches]), guarded by containerQueryMu.
	containerQueries map[containerQueryKey]bool

	// varsUsed are the custom properties that the declarations of the
	// page use (with var()), for [Context.unusedCustomProps].
	varsUsed map[string]bool

	// attrsSelected are whether the style rules select elements by the
	// attributes (see Context.inertAttr), for attrsRules rules.
	attrsSelected    map[string]bool
	attrsRules       int
	containerQueryMu sync.Mutex

	// queried are the declarations of the elements with @container rules
	// that apply to them, for containerGen, the generation of the
	// containers and the declarations (see [Context.containerDecls]),
	// guarded by containerQueryMu.
	queried      map[*html.Node]queriedDecls
	containerGen int

	// sheets has the style and link elements whose style sheets have
	// been added, and rereads is the number of times that elements have
	// been read again (see [Context.Reread]).
	sheets  map[*html.Node]bool
	rereads int

	// sheetTexts are the texts of the style elements whose style sheets
	// have been added, so that the rules added to them can be added (see
	// [Context.addedStyle]), and recordOnly is set while they are, for
	// their rules to be recorded but not applied to the elements, as
	// [Context.Restyle] finds the declarations of the elements again.
	sheetTexts map[*html.Node]string
	recordOnly bool

	// reuseFrom is the context whose matches of the style rules are
	// reused, deferMatch is set while the rules are recorded but not yet
	// matched for that, reused is how they were (see
	// [Context.ReuseStyles]), and snaps has the states of the elements
	// with which their declarations were found.
	reuseFrom  *Context
	deferMatch bool
	reused     string
	snaps      map[*html.Node]nodeSnap
	snapRoot   *html.Node

	// matchedRules is the number of the rules that the declarations of
	// all of the elements are from (not those recorded since, as those
	// added to style sheets, whose elements were not matched again).
	matchedRules int

	// matchedPseudo is the number of the rules of pseudo-elements that the
	// declarations of the elements have been matched with, as matchedRules.
	matchedPseudo int

	// ancestorMasks are the masks of the keys of the ancestors of the
	// elements, while they are kept (see [Context.keepAncestorMasks]).
	ancestorMasks map[*html.Node]css.KeyMask

	// addedShallow and addedDeep are the elements that the rules added to
	// the style sheets select (see [Context.addedRuleTargets]), whose
	// declarations are found again, with those in the deep ones (for the
	// custom properties of the rules, which they inherit).
	addedShallow, addedDeep []*html.Node

	// rules are the style rules that have been added, in order, by which
	// the declarations of elements are found again when they change (see
	// [Context.Restyle]), with ruleIndex, and pseudoRules those of the
	// pseudo-elements; curRule is the index of the rule being added plus
	// one. relational is whether a rule has a :has() selector, which
	// selects elements by those after and in them.
	rules       []*styleRule
	ruleIndex   *ruleIndex
	pseudoRules []*pseudoRule
	curRule     int
	relational  bool

	// elementWidgets has the widgets that are styled by the declarations
	// of each element (see [Context.Restyle]).
	elementWidgets map[*html.Node][]core.Widget

	// nodeWidgets has the widgets of the controls of forms.
	nodeWidgets map[*html.Node]core.Widget

	// floatSiblings has whether the unstyled blocks in each element
	// have floats in them, for flattensBlock.
	floatSiblings map[*html.Node]bool

	// linkFrames has the URLs of the links that are frames (blocks), by
	// their nodes, for the widgets in them (see linkFrame).
	linkFrames map[*html.Node]string

	// flattened has the blocks that are flattened (see flattensBlock).
	flattened map[*html.Node]bool

	// rootFont is the font size of the html element in px, once it is known
	// (see rootFontSize).
	rootFont float32

	// blocks has the margin collapsing state of the block widgets.
	blocks map[core.Widget]*blockState

	// mediaUses has the media query lists evaluated in reading the pages,
	// with their results, and columnUses the numbers of columns estimated
	// from the width of the viewport, for [Context.MediaChanged], while
	// checkingMedia is whether it is evaluating them for another width.
	mediaUses     map[string]bool
	columnUses    map[*html.Node]int
	checkingMedia bool
}

// readState is the state of a read of HTML by [ReadHTML].
type readState struct {

	// tables has the widget of each table element.
	tables map[*html.Node]*core.Frame

	// stageSize is the size of the content of the body read so far.
	stageSize int

	// rest is the first top-level element of the body that has not been read,
	// and restParent the widget that its widgets are added to.
	rest       *html.Node
	restParent core.Widget
}

// HasRest returns whether [ReadHTML] has left elements to read with
// [Context.ReadRest] (see [Context.StageSize]).
func (c *Context) HasRest() bool {
	return c.rest != nil
}

// ReadRest adds the widgets of the elements that [ReadHTML] left (see
// [Context.StageSize]), and returns the widget that they are added to
// and the index of the first child added, which need to be updated.
// The context must not have been used to read other HTML since.
func (c *Context) ReadRest() (core.Widget, int, error) {
	if c.rest == nil {
		return nil, 0, nil
	}
	n, parent := c.rest, c.restParent
	c.rest, c.restParent = nil, nil
	c.StageSize = 0
	start := parent.AsTree().NumChildren()
	c.reading = true
	defer func() { c.reading = false }()
	err := readHTMLNode(c, parent, n)
	for _, k := range parent.AsTree().Children[start:] {
		if w, ok := k.(core.Widget); ok {
			c.lockStylesOf(w)
		}
	}
	return parent, start, err
}

// stageAt returns whether the given node is a top-level element of the body
// that starts the rest of a staged body (see [Context.StageSize]), adding
// its size to the size of the body read so far otherwise. The rest starts at
// a block element, whose widgets are new children of the body.
func (c *Context) stageAt(n *html.Node) bool {
	if c.StageSize <= 0 || n.Parent == nil || n.Parent.DataAtom != atom.Body {
		return false
	}
	if c.stageSize >= c.StageSize && n.Type == html.ElementNode && stageBlocks[n.DataAtom] {
		return true
	}
	c.stageSize += nodeSize(n)
	return false
}

// stageBlocks are the block elements that the rest of a staged body can start at.
var stageBlocks = map[atom.Atom]bool{
	atom.P: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Pre: true, atom.Table: true, atom.Div: true, atom.Blockquote: true,
	atom.Hr: true, atom.Section: true, atom.Figure: true, atom.Details: true, atom.Dl: true,
}

// nodeSize returns an estimate of the size of the content of the node, in
// runes of text, with fixed sizes for elements, larger for media.
func nodeSize(n *html.Node) int {
	size := 0
	switch n.Type {
	case html.TextNode:
		size = len(strings.TrimSpace(n.Data))
	case html.ElementNode:
		size = 40
		switch n.DataAtom {
		case atom.Img, atom.Video, atom.Iframe, atom.Svg, atom.Embed, atom.Object, atom.Canvas:
			size = 2000
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		size += nodeSize(c)
	}
	return size
}

// NewContext returns a new [Context] with basic defaults.
func NewContext() *Context {
	return &Context{
		styles:            map[*html.Node][]*cssDecl{},
		OpenURL:           func(url string, e events.Event) { system.TheApp.OpenURL(url) },
		GetURL:            getURL,
		ElementHandlers:   map[string]func(ctx *Context) bool{},
		AttributeHandlers: map[string]func(ctx *Context, w io.Writer, node ast.Node, entering bool, tag, value string) bool{},
	}
}

// Parent returns the current parent widget that a widget
// associated with the current node should be added to.
// It may make changes to the widget tree, so the widget
// must be added to the resulting parent immediately.
func (c *Context) Parent() core.Widget {
	display := c.displayOf(c.Node)
	var parent core.Widget
	switch display {
	case "inline", "inline-block", "":
		parent = c.InlineParent()
	default:
		parent = c.BlockParent
		c.inlineParent = nil
	}
	return parent
}

// config configures the given widget. It needs to be called
// on all widgets that are not configured through the [New]
// pathway.
func (c *Context) config(w core.Widget) {
	wb := w.AsWidget()
	wb.Styles.SetAbilities(false, abilities.Translate) // the text of pages is not that of the app
	for _, attr := range c.Node.Attr {
		switch attr.Key {
		case "id":
			wb.SetName(attr.Val)
			uniqueName(wb)
			wb.SetProperty("id", attr.Val)
		case "style": // in the cascade
		default:
			wb.SetProperty(attr.Key, attr.Val)
		}
	}
	wb.SetProperty("tag", c.Node.Data) // this is needed by handleWidget in general
	wb.SetProperty("node", c.Node)     // for the grid-area of a grid item
}

// InlineParent returns the current parent widget that inline
// elements should be added to.
func (c *Context) InlineParent() core.Widget {
	if c.inlineParent != nil {
		return c.inlineParent
	}
	c.inlineParent = core.NewFrame(c.BlockParent)
	c.inlineParent.AsTree().SetName("inline-container")
	tree.SetUniqueName(c.inlineParent)
	c.inlineParent.AsWidget().Styler(func(s *styles.Style) {
		s.Grow.Set(1, 0)
	})
	return c.inlineParent
}

// addStyleOrigin adds the given CSS style string with the given origin.
func (c *Context) addStyleOrigin(style string, origin css.Origin) {
	root := rootNode(c.Node)
	if c.curScope != nil { // (of a style sheet of a shadow tree, see shadow.go)
		root = c.curScope
	}
	c.addRules(root, css.Parse(style), origin)
}

// LinkButton is a helper function that makes the given button
// open the given link when clicked on, using [Context.OpenURL].
// The advantage of using this is that it does [tree.NodeBase.SetProperty]
// of "href" to the given url, allowing generatehtml to create an <a> element
// for HTML preview and SEO purposes. It also sets the tooltip to the URL.
//
// See also [Context.LinkButtonUpdating] for a dynamic version.
func (c *Context) LinkButton(bt *core.Button, url string) *core.Button {
	bt.SetProperty("tag", "a")
	bt.SetProperty("href", url)
	linkInfo(bt, url)
	bt.OnClick(func(e events.Event) {
		c.OpenURL(url, e)
	})
	return bt
}

// LinkButtonUpdating is a version of [Context.LinkButton] that is robust to a changing/dynamic
// URL, using an Updater and a URL function instead of a variable.
func (c *Context) LinkButtonUpdating(bt *core.Button, url func() string) *core.Button {
	bt.SetProperty("tag", "a")
	bt.Updater(func() {
		u := url()
		bt.SetProperty("href", u)
		bt.SetTooltip(u)
	})
	bt.OnClick(func(e events.Event) {
		c.OpenURL(url(), e)
	})
	return bt
}

// AddWidgetHandler adds given widget handler function
func (c *Context) AddWidgetHandler(f func(w core.Widget)) {
	c.WidgetHandlers = append(c.WidgetHandlers, f)
}

func (c *Context) applyStyleRules(node *html.Node, w core.Widget) {
	if node == nil || node.Type != html.ElementNode {
		node = nil // text nodes only inherit
	}
	wb := w.AsWidget()
	if node != nil {
		if c.elementWidgets == nil {
			c.elementWidgets = map[*html.Node][]core.Widget{}
		}
		c.elementWidgets[node] = append(c.elementWidgets[node], w)
	}
	decls := c.declarations(node)
	for _, d := range decls {
		if strings.HasPrefix(d.Property, "paginate-") {
			wb.SetProperty(d.Property, d.Value)
		}
	}
	c.browserStyler(node, w, decls)
}

// handleWidget applies accumulated style rules,
// and calls WidgetHandlers functions on given widget,
// in order added so last one has override priority.
func (c *Context) handleWidget(node *html.Node, w core.Widget) {
	c.applyStyleRules(node, w)
	c.handleFormWidget(node, w)
	c.handleHoverTarget(node, w)
	c.handleInLink(node, w)
	for _, f := range c.WidgetHandlers {
		f(w)
	}
}

// NewPage returns a new context for reading a new page, with the settings
// of this context (as for media, styles, URLs, and handlers), but none of
// the state from reading a page (as its style sheets). A context that is
// used to read pages one after another (as in a browser) should get a new
// one for each page with this, so that nothing of one page affects the next.
func (c *Context) NewPage() *Context {
	n := NewContext()
	n.MediaWidth, n.MediaHeight, n.Zoom = c.MediaWidth, c.MediaHeight, c.Zoom
	n.Scripting, n.WebFonts, n.Checked, n.Unrendered = c.Scripting, c.WebFonts, c.Checked, c.Unrendered
	n.ToggleDetails, n.Hovered = c.ToggleDetails, c.Hovered
	n.PageURL = c.PageURL
	n.OpenURL, n.GetURL, n.PostURL = c.OpenURL, c.GetURL, c.PostURL
	n.OpenLink = c.OpenLink
	n.ElementHandlers = c.ElementHandlers
	n.WikilinkHandlers = c.WikilinkHandlers
	n.AttributeHandlers = c.AttributeHandlers
	n.WidgetHandlers = c.WidgetHandlers
	n.DelayedImageLoad = c.DelayedImageLoad
	n.ImageCache = c.ImageCache
	n.AsyncImages = c.AsyncImages
	n.StageSize = c.StageSize
	n.Style = c.Style
	n.DarkMode = c.DarkMode
	return n
}

// ViewportHeightUsed returns whether the page that the context has read
// used the height of the viewport ([Context.MediaHeight]): in vh lengths,
// percentage heights of the viewport (as html and body of height: 100%),
// or media queries of height, so that it is read again for another
// height of its viewport (as a footer at the bottom of a page as high
// as the window, which would otherwise be below the bottom of the viewport).
func (c *Context) ViewportHeightUsed() bool {
	return c.viewportHeightUsed.Load()
}

// UserAgent is the User-Agent header of the requests of the default
// [Context.GetURL] (see [SetRequestHeaders]). It has the form of the user
// agents of browsers, for the platform that the app runs on, naming
// Cogent Core: sites treat the "compatible; ...; +url" form of crawlers
// (and the default of the Go HTTP client) as bots. Scripts should report
// the same value (navigator.userAgent), since sites check that they match.
var UserAgent = "Mozilla/5.0 (" + userAgentPlatform() + ") AppleWebKit/537.36 (KHTML, like Gecko) CogentCore/1.0 Safari/537.36"

// userAgentPlatform returns the platform part of the [UserAgent], as
// browsers report it for the platform that the app runs on.
func userAgentPlatform() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows NT 10.0; Win64; x64"
	case "linux", "freebsd", "netbsd", "openbsd": // the BSDs as Linux, which sites know
		return "X11; Linux x86_64"
	case "android":
		return "Linux; Android 10; K"
	case "ios":
		return "iPhone; CPU iPhone OS 17_0 like Mac OS X"
	default:
		return "Macintosh; Intel Mac OS X 10_15_7"
	}
}

// AcceptLanguage is the Accept-Language header of the requests of the
// default [Context.GetURL] (see [SetRequestHeaders]), from the locale of
// the system (the LC_ALL, LC_MESSAGES, or LANG environment variable) or
// US English. Some sites send reduced pages to requests without it.
var AcceptLanguage = acceptLanguage(firstEnv("LC_ALL", "LC_MESSAGES", "LANG"))

// firstEnv returns the value of the first of the given environment
// variables that is set.
func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

// acceptLanguage returns the Accept-Language header for the given POSIX
// locale (as "fr_CA.UTF-8"): "fr-CA,fr;q=0.9,en;q=0.8". It is US English
// for the C and POSIX locales and for an empty one.
func acceptLanguage(locale string) string {
	loc, _, _ := strings.Cut(locale, ".")
	loc, _, _ = strings.Cut(loc, "@")
	if loc == "" || loc == "C" || loc == "POSIX" {
		return "en-US,en;q=0.9"
	}
	tag := strings.ReplaceAll(loc, "_", "-")
	lang, _, _ := strings.Cut(tag, "-")
	h := tag
	if lang != tag {
		h += "," + lang + ";q=0.9"
	}
	if lang != "en" {
		h += ",en;q=0.8"
	}
	return h
}

// acceptHeader is the Accept header of requests, as browsers send it for
// pages (and accepted for their resources), without image/avif, which
// images cannot be decoded from (and which image servers send to those
// who accept it, whose images would be blank).
const acceptHeader = "text/html,application/xhtml+xml,application/xml;q=0.9,image/webp,image/apng,*/*;q=0.8"

// SetRequestHeaders sets the headers of the given request that browsers
// send: the [UserAgent], [AcceptLanguage], and Accept. (Accept-Encoding is
// set by the Go HTTP client, which decompresses the gzip responses.)
func SetRequestHeaders(req *http.Request) {
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", acceptFor(req.URL))
	req.Header.Set("Accept-Language", AcceptLanguage)
}

// acceptFor returns the Accept header of a request of the given URL: that
// of browsers for an image, style sheet or script (by the extension of its
// path), as some image servers send pages that show images to requests
// that accept pages (whose images would not be shown), or else that
// of pages ([acceptHeader]).
func acceptFor(u *neturl.URL) string {
	if u == nil {
		return acceptHeader
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".avif", ".apng":
		return imageAcceptHeader
	case ".css":
		return "text/css,*/*;q=0.1"
	case ".js", ".mjs":
		return "*/*"
	}
	return acceptHeader
}

// imageAcceptHeader is the Accept header of the requests of images, as
// browsers send it, without image/avif (see [acceptHeader]).
const imageAcceptHeader = "image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8"

// httpClient is the client of the default [Context.GetURL], with a timeout
// so that a server that does not respond does not stop the reading of a
// page (as a style sheet or image of the page).
var httpClient = &http.Client{Timeout: 15 * time.Second}

// getURL gets the given URL with an HTTP GET request, with the headers of
// [SetRequestHeaders].
func getURL(url string) (*http.Response, error) {
	if strings.HasPrefix(url, "file:") {
		return getFileURL(url)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	SetRequestHeaders(req)
	return httpClient.Do(req)
}

// getFileURL gets the local file at the given file: URL, as a response
// with the status of a server: 404 Not Found if it does not exist.
func getFileURL(rawURL string) (*http.Response, error) {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	path := u.Path
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/") // file:///C:/dir
	}
	f, err := os.Open(path)
	if err != nil {
		return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found",
			Body: io.NopCloser(strings.NewReader("")), Request: &http.Request{URL: u}}, nil
	}
	if fi, err := f.Stat(); err == nil && fi.IsDir() { // its index.html, as servers do
		f.Close()
		if f, err = os.Open(filepath.Join(path, "index.html")); err != nil {
			return &http.Response{StatusCode: http.StatusNotFound, Status: "404 Not Found",
				Body: io.NopCloser(strings.NewReader("")), Request: &http.Request{URL: u}}, nil
		}
	}
	return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: f, Request: &http.Request{URL: u}}, nil
}

// TextElement returns the widget of the HTML element that the given text
// is the text of: the text itself if it has a "tag" property, or else the
// widget with a tag that it is in (possibly in an inline container of it),
// as the text of a paragraph or heading is in the frame of its element.
func TextElement(tx *core.Text) *core.WidgetBase {
	if _, ok := tx.Property("tag").(string); ok {
		return tx.AsWidget()
	}
	pw := core.AsWidget(tx.Parent)
	if pw != nil && strings.HasPrefix(pw.Name, "inline-container") {
		pw = core.AsWidget(pw.Parent)
	}
	if pw != nil {
		if _, ok := pw.Property("tag").(string); ok {
			return pw
		}
	}
	return tx.AsWidget()
}

// TextTag returns the name of the HTML element that the given text is the
// text of (see [TextElement]), such as "h2" for the text of a heading,
// or "" if there is none.
func TextTag(tx *core.Text) string {
	// note: checking ok, as a failed assertion of a nil value to a
	// string is null instead of "" under goscript (js)
	if tag, ok := TextElement(tx).Property("tag").(string); ok {
		return tag
	}
	return ""
}

// TagTexts gives each text in the given widget the "tag" and "id"
// properties of the HTML element that it is the text of (see
// [TextElement]), if it does not have its own, as for printing it apart
// from the widget of its element (as in a PDF, which styles headings by
// their tags, and links to their ids).
func TagTexts(w core.Widget) {
	for cw, cwb := range w.AsWidget().AllWidgets() {
		tx, ok := cw.(*core.Text)
		if !ok {
			continue
		}
		if el := TextElement(tx); el != cwb {
			for _, k := range []string{"tag", "id"} {
				if v, ok := el.Property(k).(string); ok {
					cwb.SetProperty(k, v)
				}
			}
		}
	}
}

// NodeOf returns the HTML node of the element that the given widget is
// for, or that of the nearest widget that it is in that has one (as for
// the text of an element), or nil if there is none. The nodes are those
// of the document that was read (see [ReadDocument]).
func NodeOf(w core.Widget) *html.Node {
	for wb := w.AsWidget(); wb != nil; wb = core.AsWidget(wb.Parent) {
		if n, ok := wb.Property("node").(*html.Node); ok && n != nil {
			return n
		}
	}
	return nil
}

// uniqueName makes the name of the given widget unique among its siblings
// (as for an id that is on more than one element of a page), as tree
// updates require (as of the inspector).
func uniqueName(wb *core.WidgetBase) {
	p := wb.Parent
	if p == nil {
		return
	}
	for _, k := range p.AsTree().Children {
		if k != wb.This && k.AsTree().Name == wb.Name {
			tree.SetUniqueName(wb)
			return
		}
	}
}

// openLink opens the URL of the given link element, with OpenLink if it
// is set, or else OpenURL.
func (c *Context) openLink(link *html.Node, url string, e events.Event) {
	if c.OpenLink != nil && link != nil {
		c.OpenLink(link, url, e)
		return
	}
	c.OpenURL(url, e)
}

// LockStyles locks the styles of the elements of the context (see
// [Context.PrepareReread]), as for reading them without the lock of the
// widgets of the page, as the stylers of its widgets do (see
// [core.StyleLockProperty]); they must not be locked while the lock of the
// widgets is taken.
func (c *Context) LockStyles() { c.styleMu.Lock() }

// UnlockStyles unlocks the styles of the elements (see [Context.LockStyles]).
func (c *Context) UnlockStyles() { c.styleMu.Unlock() }

// lockStylesOf makes the given widget and those in it hold the lock of the
// styles of the context as they are styled (see [core.StyleLockProperty]).
func (c *Context) lockStylesOf(root core.Widget) {
	for _, cwb := range root.AsWidget().AllWidgets() {
		cwb.SetProperty(core.StyleLockProperty, &c.styleMu)
	}
}
