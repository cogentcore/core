// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

#import <Cocoa/Cocoa.h>

// setFullSizeContent makes the content of the given titled window fill all
// of it, under a transparent title bar that is hidden with its buttons, so
// that the app draws its own title bar, while the window keeps the rounded
// corners, shadow, and resizing of a titled window.
void setFullSizeContent(void *nswin) {
	NSWindow *win = (__bridge NSWindow *)nswin;
	win.styleMask |= NSWindowStyleMaskFullSizeContentView;
	win.titlebarAppearsTransparent = YES;
	win.titleVisibility = NSWindowTitleHidden;
	win.movable = NO; // moved by the app (WindowDrag)
	NSButton *close = [win standardWindowButton:NSWindowCloseButton];
	// the title bar container, which would get the mouse events over it
	NSView *bar = close.superview.superview;
	if (bar != nil) {
		bar.hidden = YES;
	}
	for (NSWindowButton b = NSWindowCloseButton; b <= NSWindowZoomButton; b++) {
		[[win standardWindowButton:b] setHidden:YES];
	}
}
