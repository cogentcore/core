// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

#import <Cocoa/Cocoa.h>

// isFullscreen returns whether the window is in the fullscreen of macOS
// (in its own space), including while it goes into it.
int isFullscreen(void* nswin) {
	NSWindow* win = (NSWindow*)nswin;
	return ([win styleMask] & NSWindowStyleMaskFullScreen) != 0;
}

// setFullscreen makes the window go into or out of the fullscreen of macOS,
// as with its green button, if it is not already in that state.
void setFullscreen(void* nswin, int on) {
	NSWindow* win = (NSWindow*)nswin;
	if ((isFullscreen(nswin) != 0) == (on != 0)) {
		return;
	}
	[win setCollectionBehavior:[win collectionBehavior] | NSWindowCollectionBehaviorFullScreenPrimary];
	[win toggleFullScreen:nil];
}
