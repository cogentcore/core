// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin && cgo && !ios

// Package mactrash moves files to the trash on macOS with NSFileManager.
// It is its own package because its cgo import of "C" would clash with
// the C (language) constant of package fileinfo.
package mactrash

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

// trashPath moves the file at the given path to the trash, returning
// NULL, or the description of the error, which must be freed.
static char* trashPath(const char* path) {
	@autoreleasepool {
		NSURL* url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
		NSError* err = nil;
		if ([[NSFileManager defaultManager] trashItemAtURL:url resultingItemURL:nil error:&err]) {
			return NULL;
		}
		return strdup([[err localizedDescription] UTF8String]);
	}
}
*/
import "C"

import (
	"errors"
	"path/filepath"
	"unsafe"
)

// Trash moves the file or directory at the given path to the trash, with
// NSFileManager, which is faster than asking the Finder to, and does not
// make .DS_Store files (#1499).
func Trash(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	cpath := C.CString(abs)
	defer C.free(unsafe.Pointer(cpath))
	if cerr := C.trashPath(cpath); cerr != nil {
		defer C.free(unsafe.Pointer(cerr))
		return errors.New("move to trash: " + C.GoString(cerr))
	}
	return nil
}
