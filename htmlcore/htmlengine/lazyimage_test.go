// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"cogentcore.org/core/core"
	"cogentcore.org/core/math32"
	"cogentcore.org/core/styles"
	"cogentcore.org/core/tree"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// coverList is a list of links with images over boxes that are only padding,
// of their aspect ratio, as the examples of threejs.org.
func coverList(n int) string {
	var sb strings.Builder
	sb.WriteString(`<html><body><div id="list" style="width: 300px; height: 400px; overflow-y: auto; overflow-x: hidden">`)
	for i := range n {
		fmt.Fprintf(&sb, `<div style="overflow: hidden; margin-bottom: 16px"><a href="x%d.html"><div class="cover" style="position: relative; padding-bottom: 50%%; overflow: hidden">
<img src="%d.png" loading="lazy" width="40" style="position: absolute; width: 100%%; top: 50%%; left: 50%%; transform: translate(-50%%, -50%%)"></div><div>title %d</div></a></div>`, i, i, i)
	}
	sb.WriteString(`</div></body></html>`)
	return sb.String()
}

// TestLazyImages tests that the images of loading="lazy" are gotten in the
// background with [Context.AsyncImages], only when they are near to being
// shown, and that they are shown over boxes that are only padding.
func TestLazyImages(t *testing.T) {
	const n = 60
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 30))))
	var mu sync.Mutex
	gotten := map[string]bool{}
	ngotten := func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(gotten)
	}

	ctx := NewContext()
	ctx.PageURL = "https://example.com/"
	ctx.ImageCache = NewImageCache(16 << 20)
	ctx.GetURL = func(u string) (*http.Response, error) {
		mu.Lock()
		gotten[u] = true
		mu.Unlock()
		pu, _ := url.Parse(u)
		return &http.Response{StatusCode: 200, Status: "200 OK", Request: &http.Request{URL: pu},
			Header: http.Header{"Content-Type": {"image/png"}}, Body: io.NopCloser(bytes.NewReader(buf.Bytes()))}, nil
	}
	doc, err := ParseHTML(ctx, strings.NewReader(coverList(n)))
	require.NoError(t, err)
	assert.Len(t, ctx.PrefetchURLs(doc), n) // (gotten as the page is read)

	bd := core.NewBody()
	bd.Styler(func(s *styles.Style) { s.Min.X.Dp(500); s.Min.Y.Dp(600) })
	ctx.AsyncImages = func(f func()) {
		bd.AsyncLock()
		defer bd.AsyncUnlock()
		f()
	}
	assert.Empty(t, ctx.PrefetchURLs(doc))
	require.NoError(t, ReadDocument(ctx, bd, doc))
	assert.Equal(t, 0, ngotten()) // the page is read without them

	var ims []*core.Image
	var list *core.Frame
	bd.WidgetWalkDown(func(cw core.Widget, cwb *core.WidgetBase) bool {
		if im, ok := cw.(*core.Image); ok {
			ims = append(ims, im)
		}
		if fr, ok := cw.(*core.Frame); ok && cwb.Property("id") == "list" {
			list = fr
		}
		return tree.Continue
	})
	require.Len(t, ims, n)
	require.NotNil(t, list)
	loaded := func(i int) bool {
		bd.AsyncLock()
		defer bd.AsyncUnlock()
		return ims[i].Image != nil
	}
	core.RenderImage(bd, func() {
		assert.Eventually(t, func() bool { return loaded(0) && loaded(1) }, 5*time.Second, 10*time.Millisecond)
	}, func() {
		bd.AsyncLock()
		im := ims[0]
		cover := im.Parent.(core.Widget).AsWidget()
		assert.InDelta(t, 0.5*cover.Geom.Size.Actual.Total.X, cover.Geom.Size.Actual.Total.Y, 2)
		assert.Equal(t, cover.Geom.TotalBBox, im.Geom.TotalBBox) // all of the box shows it
		mid := cover.Geom.Pos.Total.Add(cover.Geom.Size.Actual.Total.MulScalar(0.5))
		imid := im.Geom.Pos.Total.Add(im.Geom.Size.Actual.Total.MulScalar(0.5))
		assert.InDelta(t, mid.Y, imid.Y, 1.5)
		bd.AsyncUnlock()

		assert.Less(t, ngotten(), 15)
		assert.False(t, loaded(n/2))
		assert.False(t, loaded(n-1))

		// scrolled to the end: the last ones, not those between
		bd.AsyncLock()
		list.ScrollDimToContentEnd(math32.Y)
		list.NeedsRender()
		bd.AsyncUnlock()
		assert.Eventually(t, func() bool { return loaded(n - 1) }, 5*time.Second, 10*time.Millisecond)
		assert.False(t, loaded(n/2))
		assert.Less(t, ngotten(), 25)
	})
}
