// Copyright (c) 2023, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"image"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cogentcore.org/core/htmlcore/css"
	"cogentcore.org/core/styles"
	svgpkg "cogentcore.org/core/svg"

	"cogentcore.org/core/base/errors"
	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles/units"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// handleSVG handles an svg element, which is rendered by an SVG widget.
func handleSVG(ctx *Context) {
	var b strings.Builder
	if err := html.Render(&b, ctx.svgForRender(ctx.Node)); err != nil {
		return
	}
	sv := New[core.SVG](ctx)
	errors.Log(sv.ReadString(b.String()))
	ctx.handleWidget(ctx.Node, sv)
}

// svgProperties are the CSS properties of SVG elements that the SVG
// reader gets from their style attribute, which are given to it from the
// cascade of the page (as the rules of its style sheets for SVG icons).
var svgProperties = map[string]bool{
	"fill": true, "fill-opacity": true, "fill-rule": true, "stroke": true, "stroke-width": true,
	"stroke-opacity": true, "stroke-linecap": true, "stroke-linejoin": true, "stroke-dasharray": true,
	"stroke-dashoffset": true, "stroke-miterlimit": true, "opacity": true, "display": true,
	"color": true, "clip-path": true, "clip-rule": true, "mask": true, "font-size": true,
	"font-family": true, "font-weight": true, "font-style": true, "text-anchor": true,
	"stop-color": true, "stop-opacity": true, "vector-effect": true, "transform": true,
	"visibility": true,
}

// svgRootSkip are the svgProperties that are not given for the svg element
// itself, which are those of its widget.
var svgRootSkip = map[string]bool{"display": true, "visibility": true, "opacity": true, "transform": true}

// svgForRender returns the given svg element as it is to be rendered: a
// copy of it whose elements have the values of the SVG properties of the
// cascade of the page (as of its style sheets, which the SVG reader does
// not know) in their style attribute, with the var() functions in their
// attributes (as in fill, as in themed icons) replaced by the
// values of the custom properties of their elements, and the attributes
// whose var() functions are invalid removed.
func (c *Context) svgForRender(n *html.Node) *html.Node {
	dark := darkState{mode: darkKeep}
	if c.DarkMode {
		dark = c.darkNode(n).darkState
	}
	var clone func(n *html.Node) *html.Node
	clone = func(n *html.Node) *html.Node {
		cn := &html.Node{Type: n.Type, Data: n.Data, DataAtom: n.DataAtom, Namespace: n.Namespace}
		style := c.svgStyle(n, n == c.Node || n.Data == "svg" && n.Parent != nil && n.Parent.Namespace != "svg")
		for _, a := range n.Attr {
			if a.Key == "style" && n.Type == html.ElementNode {
				continue // in style
			}
			if _, ok := style[a.Key]; ok {
				continue // the style has precedence over presentation attributes
			}
			if strings.Contains(a.Val, "var(") {
				v, ok := c.substituteVars(n, a.Val, nil)
				if !ok {
					continue
				}
				a.Val = v
			}
			a.Val = darkSVG(dark, a.Key, a.Val)
			cn.Attr = append(cn.Attr, a)
		}
		for p, v := range style {
			style[p] = darkSVG(dark, p, v)
		}
		if n == c.Node && dark.mode != darkKeep && style["fill"] == "" && GetAttr(n, "fill") == "" {
			if style == nil {
				style = map[string]string{}
			}
			style["fill"] = darkSVG(dark, "fill", "black") // the default
		}
		if len(style) > 0 {
			props := make([]string, 0, len(style))
			for p := range style {
				props = append(props, p)
			}
			sort.Strings(props)
			var sb strings.Builder
			for i, p := range props {
				if i > 0 {
					sb.WriteString("; ")
				}
				sb.WriteString(p)
				sb.WriteString(": ")
				sb.WriteString(style[p])
			}
			cn.Attr = append(cn.Attr, html.Attribute{Key: "style", Val: sb.String()})
		}
		for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
			cn.AppendChild(clone(ch))
		}
		return cn
	}
	cn := clone(n)
	hoistSVG(cn)
	return cn
}

// hoistSVG gives the given svg element without a view box the one of the svg
// that is all that is in it, which fills it (as for the icons in the HTML
// made by tohtml): the size of the outer one is only known in the layout.
func hoistSVG(n *html.Node) {
	if foldedAttr(n, "viewBox") != "" {
		return
	}
	var in *html.Node
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if ch.Type != html.ElementNode {
			continue
		}
		if in != nil || ch.Data != "svg" {
			return
		}
		in = ch
	}
	if in == nil || foldedAttr(in, "viewBox") == "" {
		return
	}
	for _, a := range []string{"x", "y", "width", "height"} {
		if v := GetAttr(in, a); v != "" && v != "100%" && v != "0" {
			return
		}
	}
	var attrs []html.Attribute
	for _, a := range in.Attr {
		switch strings.ToLower(a.Key) {
		case "viewbox", "preserveaspectratio":
			n.Attr = append(n.Attr, a)
		case "x", "y", "width", "height", "xmlns", "version":
		default:
			attrs = append(attrs, a) // (as its fill)
		}
	}
	in.Data, in.DataAtom, in.Attr = "g", 0, attrs
}

// svgStyle returns the values of the SVG properties of the given element
// in the cascade of the page (its style sheets and style attribute, with
// var() resolved, not the defaults of the browser), as the SVG reader
// understands them; for the root svg element, without those of its widget.
func (c *Context) svgStyle(n *html.Node, root bool) map[string]string {
	if n.Type != html.ElementNode {
		return nil
	}
	var style map[string]string
	for _, d := range c.declarations(n) { // in the order of the cascade: the last one wins
		if d.origin == css.OriginUserAgent || !svgProperties[d.Property] || (root && svgRootSkip[d.Property]) {
			continue
		}
		if style == nil {
			style = map[string]string{}
		}
		v := strings.TrimSpace(d.Value)
		if d.invalid || v == "" || strings.Contains(v, "var(") {
			delete(style, d.Property)
			continue
		}
		switch d.Property {
		case "visibility": // hidden as not displayed (the SVG reader has no visibility)
			if strings.EqualFold(v, "hidden") || strings.EqualFold(v, "collapse") {
				style["display"] = "none"
			}
			continue
		case "transform": // CSS units, which SVG transforms do not have
			t, ok := svgTransform(c.readEnv(), v)
			if !ok {
				delete(style, d.Property) // (as an invalid declaration)
				continue
			}
			v = t
		}
		style[d.Property] = v
	}
	return style
}

// cssTransformUnits matches the units of the numbers of CSS transforms that
// are the user units of SVG transforms (px, and deg for angles).
// svgTransform returns the given CSS transform as an SVG transform, of
// numbers in user units (px) and degrees, with the given lengths, or false
// if it cannot be one (as for percentages, which are of the box of the
// element, or calc): the SVG reader logged errors for the units of CSS (as
// translate(-.5em, 0), whose e it read as an exponent).
func svgTransform(env *css.LengthEnv, v string) (string, bool) {
	v = strings.TrimSpace(v)
	if strings.EqualFold(v, "none") {
		return v, true
	}
	var out []string
	for rest := v; rest != ""; {
		p, e := strings.IndexByte(rest, '('), strings.IndexByte(rest, ')')
		if p <= 0 || e < p {
			return "", false
		}
		name := strings.ToLower(strings.TrimSpace(rest[:p]))
		args := strings.FieldsFunc(rest[p+1:e], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		rest = strings.TrimSpace(rest[e+1:])
		nums := make([]string, len(args))
		for i, a := range args {
			var f float32
			switch name {
			case "rotate", "skew", "skewx", "skewy":
				if _, err := strconv.ParseFloat(strings.TrimRight(a, "degratun"), 32); err != nil {
					return "", false
				}
				f = css.Angle(a)
			case "scale", "scalex", "scaley", "matrix":
				n, err := strconv.ParseFloat(a, 32)
				if err != nil {
					return "", false
				}
				f = float32(n)
			case "translate", "translatex", "translatey":
				px, ok := env.LengthPx(a)
				if !ok {
					if n, err := strconv.ParseFloat(a, 32); err == nil && n == 0 {
						px, ok = 0, true
					}
				}
				if !ok {
					return "", false
				}
				f = px
			default:
				return "", false // (as translate3d, which SVG has not)
			}
			nums[i] = strconv.FormatFloat(float64(f), 'g', -1, 32)
		}
		out = append(out, name+"("+strings.Join(nums, ",")+")")
	}
	return strings.Join(out, " "), len(out) > 0
}

func handleImage(ctx *Context, _ string) core.Widget {
	n := ctx.Node
	dark := ctx.darkNode(n).darkState  // (now, as images can be gotten in the background)
	src, density := ctx.imageSource(n) // of its srcset or picture, or its src
	if src == "" {
		if n.DataAtom != atom.Img {
			return nil // an image without a source is not shown
		}
		// an img without a source (as a lazy image, whose source its
		// scripts set as it is shown) has an image widget without an
		// image, which shows nothing, in which its image is set when its
		// source is (see Context.imageChange)
		img := New[core.Image](ctx)
		img.Styler(func(s *styles.Style) { s.ObjectFit = styles.FitFill })
		img.NaturalDp = true
		img.SetTooltip(GetAttr(n, "alt"))
		if fsrc, fdensity := ctx.noscriptImage(n); fsrc != "" {
			// the image of its noscript, until its scripts set its source
			// (as the many lazy images of large pages, which were gray
			// boxes until their scripts set them, 20-50s later), gotten in
			// the background if it can be (see Context.AsyncImages), as it
			// is gotten before the page is read (see Context.PrefetchURLs)
			img.Density = fdensity
			img.SetProperty("src", fsrc)
			if ctx.AsyncImages == nil {
				if im, err := readImage(ctx, fsrc); err == nil {
					img.SetImage(ctx.darkImage(dark, im))
				}
				return img
			}
			ctx.loadAsync(img, fsrc, dark)
		}
		return img
	}
	if ctx.lazyImage(n) && !ctx.imageCached(src) && css.ParseFilter(ctx.declaration(n, "filter")) == nil {
		// (a filter is applied to the pixels of the image as it is read)
		img := New[core.Image](ctx)
		img.Styler(func(s *styles.Style) { s.ObjectFit = styles.FitFill })
		img.NaturalDp = true
		img.Density = density
		img.SetTooltip(GetAttr(n, "alt"))
		img.SetProperty("src", src)
		img.LazyLoad = func() { ctx.loadAsync(img, src, dark) }
		return img
	}
	alt := GetAttr(n, "alt")
	isSVG := strings.HasSuffix(src, ".svg") || strings.HasPrefix(src, "data:image/svg")
	var newWidget core.Widget
	var resp *http.Response
	var err error
	// imageError handles an error getting the image, which is only logged
	// at the debug level, as browsers just do not show images that are
	// missing or not supported.
	imageError := func(err error) bool {
		if err == nil {
			return false
		}
		slog.Debug("error loading image", "url", src, "err", err)
		return true
	}
	var svgData []byte
	if !ctx.DelayedImageLoad && isSVG {
		resp, err = getImage(ctx, src)
		if imageError(err) {
			return nil
		}
		defer resp.Body.Close()
	}
	var im image.Image
	if !ctx.DelayedImageLoad && !isSVG && ctx.ImageCache == nil {
		// An image is an svg by its type (not only the extension of its URL).
		resp, err = getImage(ctx, src)
		if imageError(err) {
			return nil
		}
		data, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if imageError(err) {
			return nil
		}
		if strings.Contains(resp.Header.Get("Content-Type"), "svg") || looksLikeSVG(data) {
			isSVG, svgData = true, data
		} else if im, err = decodeImage(bytes.NewReader(data)); imageError(err) {
			return nil
		}
	} else if !ctx.DelayedImageLoad && !isSVG {
		im, err = readImage(ctx, src)
		if imageError(err) {
			return nil
		}
	}

	// A filter (as for white icons made by inverting grey ones) is
	// applied to the pixels of the image, and to those of an svg rendered
	// at twice its size (shown as an image of its size).
	var filteredSize math32.Vector2
	if filter := css.ParseFilter(ctx.declaration(n, "filter")); filter != nil && !ctx.DelayedImageLoad {
		if isSVG {
			data := svgData
			if data == nil && resp != nil {
				data, _ = io.ReadAll(resp.Body)
				svgData = data
			}
			w, h, ok := svgSize(data)
			if !ok {
				w, h = 24, 24
			}
			sv := svgpkg.NewSVG(math32.Vec2(math32.Ceil(2*w), math32.Ceil(2*h)))
			if sv.ReadXML(bytes.NewReader(data)) == nil {
				im, isSVG = filter.Apply(sv.RenderImage()), false
				filteredSize = math32.Vec2(w, h)
			}
		} else if im != nil {
			im = filter.Apply(im)
		}
	}

	// Can be either image or svg.
	var img *core.Image
	var svg *core.SVG
	if isSVG {
		svg = New[core.SVG](ctx)
		svg.SetTooltip(alt)
		if !ctx.DelayedImageLoad {
			data, err := svgData, error(nil)
			if data == nil {
				data, err = io.ReadAll(resp.Body)
			}
			if errors.Log(err) == nil {
				errors.Log(svg.Read(bytes.NewReader(data)))
				if w, h, ok := svgSize(data); ok { // its intrinsic size
					svg.SetProperty("svg-size", math32.Vec2(w, h))
				}
			}
		}
		newWidget = svg
	} else {
		img = New[core.Image](ctx)
		// stretched to its box, as for object-fit: fill, the default of
		// CSS (it kept its aspect ratio, as image tiles cut from one image of
		// all of them, which showed the wrong parts of it); before the styler of its CSS (object-fit)
		img.Styler(func(s *styles.Style) { s.ObjectFit = styles.FitFill })
		img.NaturalDp = true  // in CSS px (see core.Image.NaturalDp)
		img.Density = density // of its srcset candidate
		img.SetTooltip(alt)
		img.SetProperty("src", src) // for generatehtml
		img.SetImage(ctx.darkImage(dark, im))
		if filteredSize != (math32.Vector2{}) {
			img.SetProperty("svg-size", filteredSize) // its intrinsic size
		}
		newWidget = img
	}

	if !ctx.DelayedImageLoad {
		return newWidget
	}
	go func() {
		if svg == nil {
			im, err := readImage(ctx, src)
			if logGetError(err) != nil {
				return
			}
			img.AsyncLock()
			img.SetImage(ctx.darkImage(dark, im))
			img.Update()
			img.AsyncUnlock()
			return
		}
		resp, err := getImage(ctx, src)
		if logGetError(err) != nil {
			return
		}
		defer resp.Body.Close()
		svg.AsyncLock()
		errors.Log(svg.Read(resp.Body))
		svg.Update()
		svg.AsyncUnlock()
	}()
	return newWidget
}

// loadAsync gets the image at the given source in the background, and sets
// it in the given widget with [Context.AsyncImages], unless the scripts of
// the page have set its image or source meanwhile.
func (c *Context) loadAsync(img *core.Image, src string, dark darkState) {
	async := c.AsyncImages
	go func() {
		im, err := readImage(c, src)
		if err != nil || im == nil {
			return
		}
		async(func() {
			if img.Scene == nil || img.Parent == nil || img.Image != nil {
				return // (not in the page, or its scripts set its image)
			}
			if s, _ := img.Property("src").(string); s != src {
				return // (its scripts set its source)
			}
			img.SetImage(c.darkImage(dark, im))
			img.NeedsLayout()
		})
	}()
}

// lazyImage returns whether the image of the given img element is gotten
// when it is near to being shown (see [core.Image.LazyLoad]), not as the page
// is read: one with loading="lazy", if [Context.AsyncImages] is set (as
// the 600 images of the list of examples of threejs.org, which was blank
// until all of them were gotten). It is not for an svg, which has another
// widget.
func (c *Context) lazyImage(n *html.Node) bool {
	if c.AsyncImages == nil || c.DelayedImageLoad || n.DataAtom != atom.Img || !strings.EqualFold(strings.TrimSpace(GetAttr(n, "loading")), "lazy") {
		return false
	}
	src, _ := c.imageSource(n)
	if src == "" || strings.HasPrefix(src, "data:") || strings.HasPrefix(src, "blob:") {
		return false
	}
	if u, err := parseRelativeURL(src, c.PageURL); err != nil || strings.HasSuffix(strings.ToLower(u.Path), ".svg") {
		return false
	}
	return true
}

// imageCached returns whether the image at the given source is in
// [Context.ImageCache], or known to not be an image.
func (c *Context) imageCached(src string) bool {
	if c.ImageCache == nil {
		return false
	}
	u, err := parseRelativeURL(src, c.PageURL)
	if err != nil {
		return false
	}
	return c.ImageCache.Get(u.String()) != nil || c.ImageCache.Failed(u.String())
}

// readImage returns the decoded image at the given URL, using
// [Context.ImageCache] if it is set. A decoding error is logged
// and gives a nil image without an error, as the image widget is
// still made then.
func readImage(ctx *Context, src string) (image.Image, error) {
	cache := ctx.ImageCache
	key := ""
	if cache != nil {
		u, err := parseRelativeURL(src, ctx.PageURL)
		if err != nil {
			return nil, err
		}
		key = u.String()
		cache.waitDecoding(key) // (as it is gotten before the page is read)
		if im := cache.Get(key); im != nil {
			return im, nil
		}
		if cache.Failed(key) {
			return nil, nil // (not tried again)
		}
	}
	resp, err := getImage(ctx, src)
	if err != nil {
		if cache != nil {
			cache.AddFailed(key)
		}
		return nil, err
	}
	defer resp.Body.Close()
	im, err := decodeImage(resp.Body)
	if err != nil {
		// browsers just do not show images that are not supported
		slog.Debug("error loading image", "url", src, "err", err)
		if cache != nil {
			cache.AddFailed(key)
		}
		return nil, nil
	}
	if cache != nil {
		cache.Add(key, im)
	}
	return im, nil
}

// getImage returns the response for the image at the given URL, also
// for an error status if it has an image (as a default icon that a
// favicon server sends with a status of 404, which browsers show).
func getImage(ctx *Context, src string) (*http.Response, error) {
	resp, err := Get(ctx, src)
	if err == nil || resp == nil || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return resp, err
	}
	u, perr := parseRelativeURL(src, ctx.PageURL)
	if perr != nil {
		return resp, err
	}
	again, gerr := ctx.GetURL(u.String()) // with its body, which Get closed
	if gerr != nil {
		return resp, err
	}
	return again, nil
}

// decodeImage decodes the image in the given reader, of any format that
// is registered, as ICO (see ico.go). An animated GIF is an
// [imagex.Animated], which plays when its play wedge is clicked (see
// [core.Image]).
func decodeImage(r io.Reader) (image.Image, error) {
	im, _, err := imagex.ReadAnimated(r)
	return im, err
}

// looksLikeSVG returns whether the given image data is an SVG document.
func looksLikeSVG(data []byte) bool {
	head := data[:min(len(data), 512)]
	return bytes.Contains(head, []byte("<svg")) || (bytes.HasPrefix(bytes.TrimSpace(head), []byte("<?xml")) && bytes.Contains(data[:min(len(data), 4096)], []byte("<svg")))
}

// svgRootTag matches the start tag of the root svg element.
var svgRootTag = regexp.MustCompile(`(?is)<svg\b[^>]*>`)

// svgAttr matches an attribute of a start tag.
var svgAttr = regexp.MustCompile(`(?is)\s(width|height|viewBox)\s*=\s*["']([^"']*)["']`)

// svgSize returns the intrinsic size of the given SVG document, in px,
// from the width and height of its root element, or the size of its view
// box for those that are not set, as for the size of an img of it.
func svgSize(data []byte) (w, h float32, ok bool) {
	env := css.DefaultLengthEnv() // only absolute lengths are used
	tag := svgRootTag.Find(data)
	if tag == nil {
		return 0, 0, false
	}
	var vw, vh float32
	for _, m := range svgAttr.FindAllSubmatch(tag, -1) {
		v := string(m[2])
		switch strings.ToLower(string(m[1])) {
		case "width":
			if l, lok := env.Length(v, units.UnitPw); lok && l.Unit == units.UnitDp {
				w = l.Value
			}
		case "height":
			if l, lok := env.Length(v, units.UnitPh); lok && l.Unit == units.UnitDp {
				h = l.Value
			}
		case "viewbox":
			vb := strings.Fields(strings.ReplaceAll(v, ",", " "))
			if len(vb) == 4 {
				x, _ := strconv.ParseFloat(vb[2], 32)
				y, _ := strconv.ParseFloat(vb[3], 32)
				vw, vh = float32(x), float32(y)
			}
		}
	}
	switch {
	case w > 0 && h == 0 && vw > 0:
		h = w * vh / vw
	case h > 0 && w == 0 && vh > 0:
		w = h * vw / vh
	case w == 0 && h == 0:
		w, h = vw, vh
	}
	return w, h, w > 0 && h > 0
}
