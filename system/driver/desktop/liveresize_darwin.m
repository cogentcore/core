// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

#import <Cocoa/Cocoa.h>

extern void serveMainQueue(void);

static NSTimer *liveResizeTimer;

// watchLiveResize serves the main queue of the app (see serveMainQueue)
// while a window is resized by the user, as macOS then runs its own event
// loop until the mouse is released, in which only the timers of the common
// modes of the run loop run.
void watchLiveResize(void) {
	NSNotificationCenter *nc = [NSNotificationCenter defaultCenter];
	[nc addObserverForName:NSWindowWillStartLiveResizeNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		if (liveResizeTimer != nil) {
			return;
		}
		liveResizeTimer = [NSTimer timerWithTimeInterval:1.0/240 repeats:YES block:^(NSTimer *t) {
			serveMainQueue();
		}];
		[[NSRunLoop currentRunLoop] addTimer:liveResizeTimer forMode:NSRunLoopCommonModes];
	}];
	[nc addObserverForName:NSWindowDidEndLiveResizeNotification object:nil queue:nil usingBlock:^(NSNotification *n) {
		[liveResizeTimer invalidate];
		liveResizeTimer = nil;
	}];
}
