// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build darwin

#import <Cocoa/Cocoa.h>

// setActivationPolicy makes the app a regular app, with an icon in the
// dock and a menu bar, or an accessory app, without them, which keeps its
// windows in front, as it is no longer activated otherwise.
void setActivationPolicy(int regular) {
	if (regular) {
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		return;
	}
	[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	[NSApp activateIgnoringOtherApps:YES];
}
