// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cogentcore.org/core/base/imagex"
	"cogentcore.org/core/cmd/config"
	"cogentcore.org/core/content/bcontent"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPageImage tests the choice of the image of a page.
func TestPageImage(t *testing.T) {
	c := &config.Config{}
	img := func(fm, h string) string {
		return pageImage(c, &pageImageSource{Image: fm, HTML: h}, map[string]string{"media/moved.png": "files/moved.png"})
	}
	assert.Equal(t, "", img("", "<p>no images</p>"))
	assert.Equal(t, "media/a.png", img("", `<p><img alt="a" src="media/a.png"><img src="media/b.png"></p>`))
	assert.Equal(t, "media/b.jpg", img("", `<img src="icon.svg"><img src="data:image/png;base64,AA"><img src="media/b.jpg">`), "SVG and data images are skipped")
	assert.Equal(t, "media/card.png", img("media/card.png", `<img src="media/a.png">`), "front matter first")
	assert.Equal(t, "https://example.com/x.png", img("", `<img src="https://example.com/x.png">`))
	assert.Equal(t, "files/moved.png", img("media/moved.png", ""))
	c.Web.Image = "social.png"
	assert.Equal(t, "social.png", img("", ""), "Web.Image is the default")
}

// TestMakeSocial tests the Open Graph data of pages, with and without
// [config.Web.URL], including the generated preview cards.
func TestMakeSocial(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir) // the card renders the default icon.svg there
	c := &config.Config{Name: "Test App"}

	// without a URL: relative URLs, and the icon without a card
	sd, err := makeSocial(c, "buttons", "../", "", "Buttons", "About buttons", dir)
	require.NoError(t, err)
	assert.Equal(t, &socialData{OGImage: "../icons/512.png", TwitterCard: "summary"}, sd)
	assert.NoFileExists(t, filepath.Join(dir, cardFile))
	sd, err = makeSocial(c, "buttons", "../", "media/b.png", "Buttons", "", dir)
	require.NoError(t, err)
	assert.Equal(t, &socialData{OGImage: "../media/b.png", TwitterCard: "summary_large_image"}, sd)

	// with a URL: absolute URLs, and a card for a page without an image
	c.Web.URL = "https://example.com/app/"
	sd, err = makeSocial(c, "basics/buttons", "../../", "", "Buttons", "Buttons are widgets that can be clicked.", dir)
	require.NoError(t, err)
	assert.Equal(t, &socialData{
		OGImage:     "https://example.com/app/basics/buttons/card.png",
		OGURL:       "https://example.com/app/basics/buttons/",
		TwitterCard: "summary_large_image",
	}, sd)
	card, _, err := imagex.Open(filepath.Join(dir, cardFile))
	require.NoError(t, err)
	assert.Equal(t, cardWidth, card.Bounds().Dx())
	assert.Equal(t, cardHeight, card.Bounds().Dy())

	sd, err = makeSocial(c, "", "", "https://cdn.example.com/x.png", "Test App", "", dir)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example.com/x.png", sd.OGImage)
	assert.Equal(t, "https://example.com/app/", sd.OGURL)
}

// TestContentPageSocial tests the Open Graph meta tags of a content page.
func TestContentPageSocial(t *testing.T) {
	c := &config.Config{Name: "Test App", About: "A test app"}
	c.Web.URL = "https://example.com"
	prp := &bcontent.PreRenderPage{HTML: "<p>Hi</p>"}
	prp.Name = "Buttons"
	prp.URL = "buttons"
	site := &bcontent.Site{Pages: []*bcontent.PreRenderPage{prp}}
	sd := &socialData{OGImage: "https://example.com/buttons/card.png", OGURL: "https://example.com/buttons/", TwitterCard: "summary_large_image"}
	b, err := makeContentPage(c, site, prp, "../", false, nil, sd)
	require.NoError(t, err)
	h := string(b)
	for _, tag := range []string{
		`<meta property="og:title" content="Buttons">`,
		`<meta property="og:image" content="https://example.com/buttons/card.png">`,
		`<meta property="og:url" content="https://example.com/buttons/">`,
		`<meta name="twitter:card" content="summary_large_image">`,
	} {
		assert.Contains(t, h, tag)
	}
}

// TestRenderCard renders a preview card with a long title and description,
// which are clamped to two and three lines, for a look at it.
func TestRenderCard(t *testing.T) {
	if os.Getenv("CARD_OUT") == "" {
		t.Skip("set CARD_OUT to a file to render a card to it")
	}
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(filepath.Join("..", "..", "docs")) // for its icon.svg
	c := &config.Config{Name: "Cogent Core Docs"}
	img := renderCard(c, "Buttons", "Buttons are widgets that can be clicked to perform an action. "+strings.Repeat("They can have text, an icon, or both. ", 6))
	require.NoError(t, imagex.Save(img, os.Getenv("CARD_OUT")))
}
