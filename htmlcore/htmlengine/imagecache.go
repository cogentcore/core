// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package htmlengine

import (
	"bytes"
	"container/list"
	"image"
	"sync"

	"cogentcore.org/core/base/imagex"
)

// ImageCache is a cache of decoded images, keyed by their resolved URL,
// so that rebuilding a page does not decode the same images again.
// It keeps the most recently used images up to a total size in bytes,
// and it is safe for concurrent use.
//
// The images of the current read of a page (see [ImageCache.NewRead]) are
// not removed for others: when they do not all fit, the rest are not
// cached, so that the next read finds most of them, not none (a plain
// LRU, read in the same order each time, removes each image before the
// next read gets to it, as the photos of a large news page, which were
// decoded again in each of the reads of the page that its scripts make,
// in 4-7s).
// The URLs of images that could not be gotten or decoded are kept too,
// so that they are not tried again.
//
// The cached images are shared by all of the widgets that show them,
// so they must not be modified. Images are only read when they are
// rendered: [core.Image] and the resizing and cropping functions of
// imagex make new images.
type ImageCache struct {

	// MaxBytes is the maximum total size of the cached images, in bytes
	// of decoded pixels. The least recently used images are removed
	// to keep the total size within it, and an image larger than it
	// is not cached.
	MaxBytes int

	// mu protects the fields below.
	mu sync.Mutex

	// images has the element of lru for each cached URL.
	images map[string]*list.Element

	// lru has the cached images, most recently used first.
	lru list.List

	// bytes is the total size of the cached images.
	bytes int

	// read is the number of the current read (see [ImageCache.NewRead]).
	read uint64

	// failed has the URLs of the images that could not be gotten or
	// decoded.
	failed map[string]bool

	// decoding has the URLs of the images that are being decoded (see
	// [ImageCache.Decode]), with a channel that is closed when they have
	// been.
	decoding map[string]chan struct{}
}

// imageCacheEntry is an entry of [ImageCache.lru].
type imageCacheEntry struct {
	url   string
	image image.Image
	bytes int
	read  uint64 // the read that last used it
}

// NewImageCache returns a new [ImageCache] that keeps images up to
// the given total size in bytes.
func NewImageCache(maxBytes int) *ImageCache {
	return &ImageCache{MaxBytes: maxBytes, images: map[string]*list.Element{}}
}

// Get returns the cached image for the given resolved URL, or nil.
func (ic *ImageCache) Get(url string) image.Image {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	e := ic.images[url]
	if e == nil {
		return nil
	}
	ic.lru.MoveToFront(e)
	ent := e.Value.(*imageCacheEntry)
	ent.read = ic.read
	return ent.image
}

// NewRead starts a new read of a page, whose images are then kept over
// those of the reads before it (see [ImageCache]).
func (ic *ImageCache) NewRead() {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	ic.read++
}

// Failed returns whether the image of the given resolved URL could not be
// gotten or decoded before (see [ImageCache.AddFailed]).
func (ic *ImageCache) Failed(url string) bool {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return ic.failed[url]
}

// AddFailed records that the image of the given resolved URL could not be
// gotten or decoded, so that it is not tried again.
func (ic *ImageCache) AddFailed(url string) {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if ic.failed == nil {
		ic.failed = map[string]bool{}
	}
	ic.failed[url] = true
}

// Add adds the given image for the given resolved URL to the cache,
// removing the least recently used images as needed to stay within
// [ImageCache.MaxBytes].
func (ic *ImageCache) Add(url string, img image.Image) {
	n := imageBytes(img)
	ic.mu.Lock()
	defer ic.mu.Unlock()
	if e := ic.images[url]; e != nil {
		ic.remove(e)
	}
	if n > ic.MaxBytes {
		return
	}
	// the least recently used images that are not of the current read
	for ic.bytes+n > ic.MaxBytes {
		back := ic.lru.Back()
		if back == nil || ic.read != 0 && back.Value.(*imageCacheEntry).read == ic.read {
			return // (no room: the images of this read are kept)
		}
		ic.remove(back)
	}
	ic.images[url] = ic.lru.PushFront(&imageCacheEntry{url: url, image: img, bytes: n, read: ic.read})
	ic.bytes += n
}

// Reset removes all of the images from the cache.
func (ic *ImageCache) Reset() {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	clear(ic.images)
	clear(ic.failed)
	ic.lru.Init()
	ic.bytes = 0
}

// remove removes the given element of lru from the cache.
func (ic *ImageCache) remove(e *list.Element) {
	ent := ic.lru.Remove(e).(*imageCacheEntry)
	delete(ic.images, ent.url)
	ic.bytes -= ent.bytes
}

// imageBytes returns the size of the decoded pixels of the given image.
func imageBytes(img image.Image) int {
	sz := img.Bounds().Size()
	if a, ok := img.(*imagex.Animated); ok { // its frames, and its first frame
		n := 4 * sz.X * sz.Y
		for _, f := range a.GIF.Image {
			n += len(f.Pix)
		}
		return n
	}
	bpp := 4
	switch img.(type) {
	case *image.Gray, *image.Alpha, *image.Paletted:
		bpp = 1
	case *image.Gray16, *image.Alpha16:
		bpp = 2
	case *image.RGBA64, *image.NRGBA64:
		bpp = 8
	}
	return sz.X * sz.Y * bpp
}

// Decode decodes the given data of the image at the given (absolute) URL
// and adds it to the cache, or records that it failed, unless it is
// cached or being decoded already, as for the images of a page that are
// gotten before it is read, in parallel (as browsers do), so that reading
// the page, which decodes its images one at a time, finds them decoded
// (the large photos of a news page can take most of its first read). A
// page that reads it meanwhile waits for it (see [ImageCache.waitDecoding]).
// SVG images are not decoded (they are rendered as they are read).
func (ic *ImageCache) Decode(url string, data []byte) {
	if looksLikeSVG(data) {
		return
	}
	ic.mu.Lock()
	if ic.images[url] != nil || ic.failed[url] || ic.decoding[url] != nil {
		ic.mu.Unlock()
		return
	}
	if ic.decoding == nil {
		ic.decoding = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	ic.decoding[url] = done
	ic.mu.Unlock()
	defer func() {
		ic.mu.Lock()
		delete(ic.decoding, url)
		ic.mu.Unlock()
		close(done)
	}()
	im, err := decodeImage(bytes.NewReader(data))
	if err != nil || im == nil {
		ic.AddFailed(url)
		return
	}
	ic.Add(url, im)
}

// waitDecoding waits for the image at the given URL to be decoded, if it
// is being decoded (see [ImageCache.Decode]).
func (ic *ImageCache) waitDecoding(url string) {
	ic.mu.Lock()
	done := ic.decoding[url]
	ic.mu.Unlock()
	if done != nil {
		<-done
	}
}
