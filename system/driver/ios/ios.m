// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Based on https://github.com/golang/mobile
// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ios

#include "_cgo_export.h"
#include <pthread.h>
#include <stdio.h>
#include <sys/utsname.h>

#import <UIKit/UIKit.h>
#import <MobileCoreServices/MobileCoreServices.h>
#import <UserNotifications/UserNotifications.h>

struct utsname sysInfo;

@interface GoAppAppController : UIViewController<UIContentContainer, UIGestureRecognizerDelegate>
@end

// windowScene returns the window scene of the app, preferring the one in
// the foreground, or nil if there is none yet.
static UIWindowScene* windowScene(void) {
	UIWindowScene* found = nil;
	for (UIScene* scene in [UIApplication sharedApplication].connectedScenes) {
		if (![scene isKindOfClass:[UIWindowScene class]]) {
			continue;
		}
		if (scene.activationState == UISceneActivationStateForegroundActive) {
			return (UIWindowScene*)scene;
		}
		if (found == nil) {
			found = (UIWindowScene*)scene;
		}
	}
	return found;
}

// currentOrientation returns the interface orientation of the window
// scene of the app, or portrait if there is none yet.
static UIInterfaceOrientation currentOrientation(void) {
	UIWindowScene* scene = windowScene();
	if (scene == nil) {
		return UIInterfaceOrientationPortrait;
	}
	return scene.interfaceOrientation;
}

// keyWindow returns the key window of the window scene of the app,
// or else its first window, or nil if there is none.
static UIWindow* keyWindow(void) {
	UIWindowScene* scene = windowScene();
	if (scene == nil) {
		return nil;
	}
	for (UIWindow* w in scene.windows) {
		if (w.isKeyWindow) {
			return w;
		}
	}
	return scene.windows.firstObject;
}

@interface GoAppView : UIView
@end

@interface GoInputView : UITextField<UITextFieldDelegate>
// committed is the text outside of the marked (composing) text of the
// input method, as last sent, and composition is the marked text.
@property (copy, nonatomic) NSString *committed;
@property (copy, nonatomic) NSString *composition;
- (void)resetText;
@end

// GoAppAppDelegate is the delegate of the app, which has the scene life
// cycle, as required for apps built with the iOS 27 SDK: the window and
// the controller are made by the delegate of the window scene
// (GoAppSceneDelegate), which UIKit sends the foreground and background
// events. There is one scene (UIApplicationSupportsMultipleScenes is false
// in the Info.plist made by the core tool; see cmd/mobile/build_apple.go).
@interface GoAppAppDelegate : UIResponder<UIApplicationDelegate, UNUserNotificationCenterDelegate>
@property (strong, nonatomic) GoAppAppController *controller;
@end

@interface GoAppSceneDelegate : UIResponder<UIWindowSceneDelegate>
@property (strong, nonatomic) UIWindow *window;
@end

@implementation GoAppAppDelegate
- (BOOL)application:(UIApplication *)application didFinishLaunchingWithOptions:(NSDictionary *)launchOptions {
	lifecycleAlive();

	// set at launch, so that a tap on a notification that starts the app
	// is sent to it (see didReceiveNotificationResponse)
	UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
	center.delegate = self;

	return YES;
}

// the window scene is configured with GoAppSceneDelegate, as in the
// scene manifest of the Info.plist, for an Info.plist without one
- (UISceneConfiguration *)application:(UIApplication *)application
configurationForConnectingSceneSession:(UISceneSession *)connectingSceneSession
                               options:(UISceneConnectionOptions *)options {
	UISceneConfiguration *config = [UISceneConfiguration configurationWithName:@"Default Configuration"
		sessionRole:connectingSceneSession.role];
	config.delegateClass = [GoAppSceneDelegate class];
	return config;
}

- (void)applicationWillTerminate:(UIApplication *)application {
	lifecycleDead();
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions options))completionHandler {
	if (@available(iOS 14.0, *)) {
		completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList | UNNotificationPresentationOptionSound);
	} else {
		completionHandler(UNNotificationPresentationOptionAlert | UNNotificationPresentationOptionSound);
	}
}

// a tap on a notification is sent to Go with its ID (see notify.go),
// including one that starts the app, as the delegate is set at launch
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
didReceiveNotificationResponse:(UNNotificationResponse *)response
         withCompletionHandler:(void (^)(void))completionHandler {
	if ([response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier]) {
		NSString* nid = response.notification.request.content.userInfo[@"id"];
		if (nid != nil) {
			iosNotifyClicked((char*)[nid UTF8String]);
		}
	}
	completionHandler();
}
@end

@implementation GoAppSceneDelegate
- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session
	options:(UISceneConnectionOptions *)connectionOptions {
	if (![scene isKindOfClass:[UIWindowScene class]]) {
		return;
	}
	UIWindowScene *windowScene = (UIWindowScene *)scene;
	UIScreen *screen = windowScene.screen;
	int scale = (int)screen.scale; // either 1.0, 2.0, or 3.0.
	CGSize size = screen.nativeBounds.size;
	setDisplayMetrics((int)size.width, (int)size.height, scale);

	GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
	self.window = [[UIWindow alloc] initWithWindowScene:windowScene];
	appDelegate.controller = [[GoAppAppController alloc] initWithNibName:nil bundle:nil];
	self.window.rootViewController = appDelegate.controller;
	[self.window makeKeyAndVisible];

	// update insets once key window is set
	updateConfig((int)size.width, (int)size.height, windowScene.interfaceOrientation);
}

- (void)sceneDidBecomeActive:(UIScene *)scene {
	lifecycleFocused();
}

- (void)sceneWillResignActive:(UIScene *)scene {
	lifecycleVisible();
}

- (void)sceneDidEnterBackground:(UIScene *)scene {
	lifecycleAlive();
	// a while for the app to complete the edits that were in progress,
	// and to start any work on them, such as saving and syncing data,
	// which ends it (see lifecycleBackground)
	lifecycleBackground(beginBackgroundTask("background"));
}
@end

@interface GoAppAppController ()
@property (strong, nonatomic) GoInputView *inputView;
@end

@implementation GoAppAppController
// TODO(kai): figure out what to do with this
// - (void)viewWillAppear:(BOOL)animated
// {
//	// TODO: replace by swapping out GLKViewController for a UIVIewController.
//	[super viewWillAppear:animated];
//	self.paused = YES;
//}

- (void) loadView {
	self.view = [[GoAppView alloc] initWithFrame:CGRectMake(0, 0, 400, 400)];
}

- (void)viewDidLoad {
	[super viewDidLoad];
	
	self.inputView = [[GoInputView alloc] initWithFrame:CGRectMake(0, 0, 0, 0)];
	self.inputView.delegate = self.inputView;
	[self.inputView addTarget:self.inputView action:@selector(textChanged) forControlEvents:UIControlEventEditingChanged];
	[self.inputView resetText];
	self.inputView.autocapitalizationType = UITextAutocapitalizationTypeNone;
	self.inputView.autocorrectionType = UITextAutocorrectionTypeNo;
	[self.view addSubview:self.inputView];

	self.view.contentScaleFactor = UIScreen.mainScreen.nativeScale;
	self.view.multipleTouchEnabled = true;
	self.view.userInteractionEnabled = YES;
	
	// TODO(kai): figure out to what to do with this
	// self.paused = YES;
	// self.resumeOnDidBecomeActive = NO;
	// self.preferredFramesPerSecond = 0;

	int scale = 1;
	if ([[UIScreen mainScreen] respondsToSelector:@selector(displayLinkWithTarget:selector:)]) {
		scale = (int)[UIScreen mainScreen].scale; // either 1.0, 2.0, or 3.0.
	}
	setScreen(scale);

	CGSize size = [UIScreen mainScreen].nativeBounds.size;
	UIInterfaceOrientation orientation = currentOrientation();
	updateConfig((int)size.width, (int)size.height, orientation);

    // The colors drawn are sRGB: without a color space, they are shown as
    // those of the display, which are too saturated on a wide gamut one.
    CGColorSpaceRef srgb = CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    ((CAMetalLayer*)[self.view layer]).colorspace = srgb;
    CGColorSpaceRelease(srgb);
    setWindowPtr([self.view layer]);
	
    CADisplayLink* displayLink = [CADisplayLink displayLinkWithTarget:self selector:@selector(render:)];
    [displayLink addToRunLoop:[NSRunLoop currentRunLoop] forMode:NSDefaultRunLoopMode];

	// the keyboard is shown, hidden, or changes size (as for its predictions)
	[[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(keyboardFrameChanged:)
		name:UIKeyboardWillChangeFrameNotification object:nil];

	UIPinchGestureRecognizer* pinchGesture = [[UIPinchGestureRecognizer alloc] init];
	pinchGesture.delegate = self;
	[pinchGesture addTarget:self action: @selector(onPinch:)];
	[self.view addGestureRecognizer:pinchGesture];
}

// keyboardFrameChanged sends the height of the part of the view that the
// keyboard covers, in points, as it is shown, hidden, or changes size, so
// that the app can be laid out above it, as with the safe area insets.
- (void)keyboardFrameChanged:(NSNotification *)note {
	CGRect end = [note.userInfo[UIKeyboardFrameEndUserInfoKey] CGRectValue];
	CGRect kb = [self.view convertRect:end fromView:nil];
	CGFloat covered = self.view.bounds.origin.y + self.view.bounds.size.height - kb.origin.y;
	if (kb.size.width <= 0 || kb.size.height <= 0 || covered < 0) {
		covered = 0;
	}
	keyboardHeightChanged((int)covered);
}

- (void)viewWillTransitionToSize:(CGSize)ptSize withTransitionCoordinator:(id<UIViewControllerTransitionCoordinator>)coordinator {
	[coordinator animateAlongsideTransition:^(id<UIViewControllerTransitionCoordinatorContext> context) {
		// TODO(crawshaw): come up with a plan to handle animations.
	} completion:^(id<UIViewControllerTransitionCoordinatorContext> context) {
		UIInterfaceOrientation orientation = currentOrientation();
		CGSize size = [UIScreen mainScreen].nativeBounds.size;
		updateConfig((int)size.width, (int)size.height, orientation);
	}];
}

- (void) render:(CADisplayLink*)displayLink {
   // [self.view display]; // todo: seems unnecessary?
}

#define TOUCH_TYPE_BEGIN 0 // system.TouchStart
#define TOUCH_TYPE_MOVE  1 // touch.TouchMove
#define TOUCH_TYPE_END   2 // touch.TouchEnd

static void sendTouches(int change, NSSet* touches) {
	CGFloat scale = [UIScreen mainScreen].nativeScale;
	for (UITouch* touch in touches) {
		CGPoint p = [touch locationInView:touch.view];
		sendTouch((GoUintptr)touch, (GoUintptr)change, p.x*scale, p.y*scale);
	}
}

- (void)touchesBegan:(NSSet*)touches withEvent:(UIEvent*)event {
	sendTouches(TOUCH_TYPE_BEGIN, touches);
}

- (void)touchesMoved:(NSSet*)touches withEvent:(UIEvent*)event {
	sendTouches(TOUCH_TYPE_MOVE, touches);
}

- (void)touchesEnded:(NSSet*)touches withEvent:(UIEvent*)event {
	sendTouches(TOUCH_TYPE_END, touches);
}

- (void)touchesCanceled:(NSSet*)touches withEvent:(UIEvent*)event {
    sendTouches(TOUCH_TYPE_END, touches);
}

- (void) traitCollectionDidChange: (UITraitCollection *) previousTraitCollection {
    [super traitCollectionDidChange: previousTraitCollection];

	UIInterfaceOrientation orientation = currentOrientation();
	CGSize size = [UIScreen mainScreen].nativeBounds.size;
	updateConfig((int)size.width, (int)size.height, orientation);
}

- (void) onPinch: (UIPinchGestureRecognizer *)pinchRecognizer {
	// if (gestureRecognizer.state == .began) {
		[self becomeFirstResponder];
		// self.viewForReset = gestureRecognizer.view;
		CGFloat scale = pinchRecognizer.scale;
		CGPoint location = [pinchRecognizer locationInView:pinchRecognizer.view];
		scaled(scale, location.x, location.y);
	// }
}

@end

#pragma mark -
#pragma mark GoAppView

@implementation GoAppView

/** Returns a Metal-compatible layer. */
+(Class) layerClass { return [CAMetalLayer class]; }

@end

// keyboardSent counts the changes of the text that the keyboard has sent as
// key events, after sending them, on the main thread.
static long keyboardSent;

static void keyboardSentAdd(void) {
    __atomic_add_fetch(&keyboardSent, 1, __ATOMIC_SEQ_CST);
}

long keyboardSentCount(void) {
    return __atomic_load_n(&keyboardSent, __ATOMIC_SEQ_CST);
}

@implementation GoInputView

- (BOOL)canBecomeFirstResponder {
    return YES;
}

// textFieldShouldReturn sends the return key (Done on single-line
// keyboards), which the text field does not insert, as the Enter key.
- (BOOL)textFieldShouldReturn:(UITextField *)textField {
    keyboardTyped((char *)"\n");
    keyboardSentAdd();
    return NO;
}

// The keyboard edits the text of this hidden text field, which is read
// after each change: its marked text, which the input method is composing
// (such as Chinese or Japanese text being converted), is sent as a
// composition, and the changes to the rest of the text as typed text and
// backspaces, at the cursor.

// resetText resets the text to one placeholder character, so that
// keyboards can always send backspace, ending any composition. It is a
// space, as keyboards do not compose after other characters, such as digits.
- (void)resetText {
    self.text = @" ";
    self.committed = @" ";
    if (self.composition.length > 0) {
        self.composition = @"";
        compositionChanged("", 0, 0);
    }
}

// runeCount returns the number of runes (Unicode code points) in s.
static int runeCount(NSString *s) {
    return (int)([s lengthOfBytesUsingEncoding:NSUTF32LittleEndianStringEncoding] / 4);
}

- (void)textChanged {
    NSString *text = self.text ?: @"";
    NSString *comp = @"";
    NSString *com = text;
    UITextRange *marked = self.markedTextRange;
    if (marked != nil && !marked.isEmpty) {
        NSInteger st = [self offsetFromPosition:self.beginningOfDocument toPosition:marked.start];
        NSInteger ed = [self offsetFromPosition:self.beginningOfDocument toPosition:marked.end];
        if (st >= 0 && ed > st && ed <= (NSInteger)text.length) {
            comp = [text substringWithRange:NSMakeRange(st, ed - st)];
            com = [[text substringToIndex:st] stringByAppendingString:[text substringFromIndex:ed]];
        }
    }
    if (comp.length == 0 && self.composition.length > 0) { // ended before the committed text
        self.composition = @"";
        compositionChanged("", 0, 0);
    }
    NSString *old = self.committed ?: @"";
    NSUInteger n = MIN(old.length, com.length);
    NSUInteger pre = 0;
    while (pre < n && [old characterAtIndex:pre] == [com characterAtIndex:pre]) {
        pre++;
    }
    NSUInteger suf = 0;
    while (suf < n - pre && [old characterAtIndex:old.length - 1 - suf] == [com characterAtIndex:com.length - 1 - suf]) {
        suf++;
    }
    NSString *deleted = [old substringWithRange:NSMakeRange(pre, old.length - suf - pre)];
    for (int i = 0; i < runeCount(deleted); i++) {
        keyboardDelete();
    }
    NSString *inserted = [com substringWithRange:NSMakeRange(pre, com.length - suf - pre)];
    if (inserted.length > 0) {
        keyboardTyped((char *)[inserted UTF8String]);
    }
    if (deleted.length > 0 || inserted.length > 0) {
        keyboardSentAdd();
    }
    self.committed = com;
    if (comp.length > 0 && ![comp isEqualToString:self.composition]) {
        self.composition = comp;
        int cur = runeCount(comp);
        compositionChanged((char *)[comp UTF8String], cur, cur);
    }
    if (text.length == 0) {
        [self resetText];
    }
}

@end

void runApp(void) {
	char * argv[] = {};
	@autoreleasepool {
		UIApplicationMain(0, argv, nil, NSStringFromClass([GoAppAppDelegate class]));
	}
}

uint64_t threadID() {
	uint64_t id;
	if (pthread_threadid_np(pthread_self(), &id)) {
		abort();
	}
	return id;
}

UIEdgeInsets getDevicePadding() {
    if (@available(iOS 11.0, *)) {
        UIWindow *window = keyWindow();

        return window.safeAreaInsets;
    }

    return UIEdgeInsetsZero;
}

bool isDark() {
    GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
    return appDelegate.controller.traitCollection.userInterfaceStyle == UIUserInterfaceStyleDark;
}

// setTextBefore sets the text of the input view to the given text before
// the cursor in the focused text widget (after the placeholder space; see
// resetText), as the context of the predictions and corrections of the
// keyboard, if it differs, as after the cursor moves or the text changes
// other than by the keyboard. The keyboard otherwise replaces words of the
// text it typed, not those around the cursor: accepting a prediction then
// garbled the text. It does nothing while text is being composed.
// It is also the text that showKeyboard starts with, which can run after it.
// It is only set if the keyboard has not changed the text since the given
// count of the changes that it sent (see keyboardSentCount), which the
// text before the cursor includes: it is otherwise out of date, and setting
// it would undo the keys typed since then.
static NSString *textBefore; // (on the main thread)

// The text before the cursor is the end of a longer text if truncated is
// true: it is then the same if the text of the input view ends with it.
void setTextBefore(char *before, long sent, int truncated) {
    GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
    GoInputView *view = appDelegate.controller.inputView;
    NSString *text = [@" " stringByAppendingString:[NSString stringWithUTF8String:before] ?: @""];
    dispatch_async(dispatch_get_main_queue(), ^{
        if (keyboardSentCount() != sent) {
            return;
        }
        [textBefore release];
        textBefore = [text copy];
        UITextRange *marked = view.markedTextRange;
        if ((marked != nil && !marked.isEmpty) || view.composition.length > 0) {
            return;
        }
        if ([view.text isEqualToString:view.committed] && ([view.committed isEqualToString:text] ||
            (truncated && [view.committed hasSuffix:[text substringFromIndex:1]]))) {
            return;
        }
        // It is replaced as the keyboard edits it, so that the keyboard
        // keeps typing into it, which it does not after setting its text.
        // It is committed first, so that its change sends no keys.
        // The keyboard is told that the text changes, so that it reads it
        // again for its predictions, which otherwise continue from the
        // word it last typed.
        view.committed = text;
        [view.inputDelegate selectionWillChange:view];
        [view.inputDelegate textWillChange:view];
        UITextRange *all = [view textRangeFromPosition:view.beginningOfDocument toPosition:view.endOfDocument];
        [view replaceRange:all withText:text]; // (the cursor is at its end)
        [view.inputDelegate textDidChange:view];
        [view.inputDelegate selectionDidChange:view];
    });
}

void showKeyboard(int keyboardType) {
    GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
    GoInputView *view = appDelegate.controller.inputView;

    dispatch_async(dispatch_get_main_queue(), ^{
        switch (keyboardType)
        {
			case 1:
                [view setKeyboardType:UIKeyboardTypeDefault];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
            case 2:
                [view setKeyboardType:UIKeyboardTypeDefault];
                [view setReturnKeyType:UIReturnKeyDefault];
                break;
            case 3:
                [view setKeyboardType:UIKeyboardTypeDecimalPad];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
			case 4:
                [view setKeyboardType:UIKeyboardTypeDefault];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
			case 5:
                [view setKeyboardType:UIKeyboardTypeEmailAddress];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
			case 6:
                [view setKeyboardType:UIKeyboardTypePhonePad];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
			case 7:
                [view setKeyboardType:UIKeyboardTypeURL];
                [view setReturnKeyType:UIReturnKeyDone];
                break;
            default:
                NSLog(@"unknown keyboard type, use default");
                [view setKeyboardType:UIKeyboardTypeDefault];
                [view setReturnKeyType:UIReturnKeyDefault];
                break;
        }
        // refresh settings if keyboard is already open
        [view reloadInputViews];
        [view resetText];
        if (textBefore != nil) { // the text before the cursor, if already set
            view.text = textBefore;
            view.committed = textBefore;
        }

        BOOL ret = [view becomeFirstResponder];
    });
}

// activeBackgroundTasks has the background tasks that have not ended,
// which end once: when their work is done, or when their time is up.
static NSMutableSet<NSNumber *> *activeBackgroundTasks;

// endTask ends the given background task, if it has not ended.
static void endTask(UIBackgroundTaskIdentifier tid) {
    @synchronized ([UIApplication class]) {
        if (tid == UIBackgroundTaskInvalid || ![activeBackgroundTasks containsObject:@(tid)]) {
            return;
        }
        [activeBackgroundTasks removeObject:@(tid)];
    }
    [[UIApplication sharedApplication] endBackgroundTask:tid];
}

uintptr_t beginBackgroundTask(char *name) {
    NSString *nm = [NSString stringWithUTF8String:name];
    __block UIBackgroundTaskIdentifier tid = UIBackgroundTaskInvalid;
    @synchronized ([UIApplication class]) {
        if (activeBackgroundTasks == nil) { // (kept: not autoreleased)
            activeBackgroundTasks = [[NSMutableSet alloc] init];
        }
        tid = [[UIApplication sharedApplication] beginBackgroundTaskWithName:nm expirationHandler:^{
            endTask(tid); // (the time is up)
        }];
        if (tid != UIBackgroundTaskInvalid) {
            [activeBackgroundTasks addObject:@(tid)];
        }
    }
    return (uintptr_t)tid;
}

void endBackgroundTask(uintptr_t tid) {
    endTask((UIBackgroundTaskIdentifier)tid);
}

void hideKeyboard() {
    GoAppAppDelegate *appDelegate = (GoAppAppDelegate *)[[UIApplication sharedApplication] delegate];
    GoInputView *view = appDelegate.controller.inputView;

    dispatch_async(dispatch_get_main_queue(), ^{
        [view resignFirstResponder];
    });
}

void setClipboardContent(char *content) {
    NSString *value = [NSString stringWithUTF8String:content];
    [[UIPasteboard generalPasteboard] setString:value];
}

char *getClipboardContent() {
    NSString *str = [[UIPasteboard generalPasteboard] string];

    return (char*)[str UTF8String];
}
