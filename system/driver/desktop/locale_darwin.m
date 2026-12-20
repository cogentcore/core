// Copyright (c) 2026, Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

// localeFormat returns the format of the given date and time styles of the
// current locale, with the settings of the user, as a C string to free.
static char* localeFormat(NSDateFormatterStyle date, NSDateFormatterStyle time) {
	char* res = NULL;
	@autoreleasepool {
		NSDateFormatter* f = [[NSDateFormatter alloc] init];
		f.locale = [NSLocale autoupdatingCurrentLocale];
		f.dateStyle = date;
		f.timeStyle = time;
		NSString* s = f.dateFormat;
		if (s != nil) {
			res = strdup([s UTF8String]);
		}
		[f release];
	}
	return res;
}

char* localeDateFormat() {
	return localeFormat(NSDateFormatterShortStyle, NSDateFormatterNoStyle);
}

char* localeTimeFormat() {
	return localeFormat(NSDateFormatterNoStyle, NSDateFormatterShortStyle);
}
