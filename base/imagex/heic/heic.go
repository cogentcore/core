// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package heic decodes HEIC (HEIF) images, as those of iPhones, and
// registers them with the image package, for [image.Decode] and so for the
// images of Cogent Core: import it for its side effect, as
//
//	import _ "cogentcore.org/core/base/imagex/heic"
//
// The images are decoded as stored, before their EXIF orientation, which
// [cogentcore.org/core/base/imagex.Read] applies, as for JPEG images.
//
// On the Mac, the images are decoded with sips, which uses the decoder of the
// system, and on Linux and Windows with goheif (with its C decoder,
// libde265, so with cgo), which registers itself. Elsewhere, as on the web,
// iOS, and Android, they are not decoded here: on the web, the browser
// decodes the images that it can.
package heic

import (
	"path/filepath"
	"strings"
)

// IsFile returns whether the given file is a HEIC (HEIF) file, by its
// extension.
func IsFile(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	return ext == ".heic" || ext == ".heif"
}
