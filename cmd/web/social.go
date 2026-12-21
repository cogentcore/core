// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package web

import (
	"html"
	"image"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/cmd/rendericon"
	"cogentcore.org/core/colors"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/paint"
	_ "cogentcore.org/core/paint/renderers"
	"cogentcore.org/core/styles/units"
	"cogentcore.org/core/text/rich"
	"cogentcore.org/core/text/shaped"
	_ "cogentcore.org/core/text/shaped/shapers"
	"cogentcore.org/core/text/text"
	strip "github.com/grokify/html-strip-tags-go"
)

// Social networks and messaging apps show a preview card for links to the
// website, with the title, description and image of the page in its Open
// Graph meta tags (https://ogp.me), which they read from the HTML without
// running JavaScript. The image should be about 1200×630 for the large
// card, and its URL must be absolute, so it needs [config.Web.URL].

// cardWidth and cardHeight are the size of the generated preview cards
// ([renderCard]), as recommended for Open Graph images.
const (
	cardWidth  = 1200
	cardHeight = 630
)

// cardFile is the name of the generated preview card file of each page,
// in the directory of the page.
const cardFile = "card.png"

// iconImage is the path of the app icon in the website, which is the
// image of the pages if there is no other one.
const iconImage = "icons/512.png"

// socialData is the Open Graph data of a page for the templates.
type socialData struct {

	// OGImage is the URL of the image of the page.
	OGImage string

	// OGURL is the absolute URL of the page, if [config.Web.URL] is set.
	OGURL string

	// TwitterCard is the type of card on X: summary_large_image for an
	// image of the page, and summary (a small square image) for the icon.
	TwitterCard string
}

// imgSrcRe matches the src attribute of an img tag.
var imgSrcRe = regexp.MustCompile(`<img\b[^>]*?\ssrc="([^"]+)"`)

// pageImage returns the path in the website (relative to its root, or an
// absolute URL) of the image of the given page for social networks: the
// Image of its front matter, the first image in it, or [config.Web.Image].
// It returns "" if there is none. Social networks do not show SVG images,
// so those are skipped. The given files map content files to other paths
// in the website (see [rebaseURLs]).
func pageImage(c *config.Config, prp *pageImageSource, files map[string]string) string {
	img := prp.Image
	if img == "" {
		for _, sm := range imgSrcRe.FindAllStringSubmatch(prp.HTML, -1) {
			src := html.UnescapeString(sm[1])
			if strings.HasPrefix(src, "data:") || strings.EqualFold(path.Ext(src), ".svg") {
				continue
			}
			img = src
			break
		}
	}
	if img == "" {
		return c.Web.Image
	}
	if f, ok := files[img]; ok {
		return f
	}
	return strings.TrimPrefix(img, "/")
}

// pageImageSource is the data of a page used by [pageImage].
type pageImageSource struct {

	// Image is the image of the front matter of the page.
	Image string

	// HTML is the pre-rendered HTML of the page, with URLs relative to
	// the root of the content.
	HTML string
}

// makeSocial returns the Open Graph data of the page with the given URL
// (relative to the root of the website, "" for the root) and base path,
// with the given image path in the website from [pageImage]. If there is
// no image and [config.Web.URL] is set, it renders a preview card for the
// page with the given title and description to the given directory of the
// page in the output.
func makeSocial(c *config.Config, pageURL, base, img, title, desc, pdir string) (*socialData, error) {
	if img == "" && c.Web.URL != "" {
		err := imagex.Save(renderCard(c, title, desc), filepath.Join(pdir, cardFile))
		if err != nil {
			return nil, err
		}
		img = path.Join(pageURL, cardFile)
	}
	if img == "" {
		img = iconImage
	}
	sd := &socialData{TwitterCard: "summary_large_image"}
	if img == iconImage {
		sd.TwitterCard = "summary"
	}
	site := strings.TrimSuffix(c.Web.URL, "/")
	switch {
	case urlSchemeRe.MatchString(img):
		sd.OGImage = img
	case site != "":
		sd.OGImage = site + "/" + img
	default:
		sd.OGImage = base + img
	}
	if site != "" {
		sd.OGURL = site + "/"
		if pageURL != "" {
			sd.OGURL += pageURL + "/"
		}
	}
	return sd, nil
}

// renderCard renders the preview card of a page with the given title and
// description: the icon and name of the app at the top (just the icon if
// the title is the name), then the title,
// in large bold text, and the description, in the colors of the light
// color scheme, with a bar of its primary color at the bottom.
func renderCard(c *config.Config, title, desc string) image.Image {
	const pad = 72
	sz := math32.Vec2(cardWidth, cardHeight)
	sch := &colors.Schemes.Light
	pc := paint.NewPainter(sz)
	pc.FillBox(math32.Vector2{}, sz, sch.Surface)
	pc.FillBox(math32.Vec2(0, cardHeight-16), math32.Vec2(cardWidth, 16), sch.Primary.Base)

	const iconSize = 96
	if ic, err := rendericon.Render(iconSize); err == nil {
		pc.DrawImageScaled(ic, nil, pad, pad, iconSize, iconSize)
	}
	sh := shaped.NewShaper()
	width := float32(cardWidth - 2*pad)
	textLines := func(s string, size float32, bold bool, clr image.Image, clamp int, maxWidth float32) *shaped.Lines {
		fs := rich.NewStyle()
		if bold {
			fs.Weight = rich.Bold
		}
		fs.SetFillColor(colors.ToUniform(clr))
		ts := text.NewStyle()
		ts.FontSize = units.Dot(size)
		ts.LineClamp = clamp
		ts.Ellipsis = true
		ts.ToDots(&pc.UnitContext)
		tx := rich.NewText(fs, []rune(s))
		return sh.WrapLines(tx, fs, ts, math32.Vec2(maxWidth, 1000))
	}
	if title != c.Name { // (the root page has the name as its title)
		name := textLines(c.Name, 40, false, sch.OnSurfaceVariant, 1, width-iconSize-24)
		pc.DrawText(name, math32.Vec2(pad+iconSize+24, pad+(iconSize-name.Bounds.Size().Y)/2))
	}

	y := float32(pad + iconSize + 56)
	tl := textLines(title, 72, true, sch.OnSurface, 2, width)
	pc.DrawText(tl, math32.Vec2(pad, y))
	y += tl.Bounds.Size().Y + 24
	if desc != "" && desc != title {
		dl := textLines(desc, 34, false, sch.OnSurfaceVariant, 3, width)
		pc.DrawText(dl, math32.Vec2(pad, y))
	}
	return paint.RenderToImage(pc)
}

// appSocial returns the Open Graph data of the app as a whole, for the
// pages of an app that does not use the content package, with the given
// base path: [config.Web.Image], or a preview card of the name and
// description of the app in the root of the output.
func appSocial(c *config.Config, base string) (*socialData, error) {
	return makeSocial(c, "", base, c.Web.Image, c.Name, strip.StripTags(c.About), c.Build.Output)
}
