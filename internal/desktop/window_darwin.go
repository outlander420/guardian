//go:build desktop && darwin

package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>

static NSWindow *guardian_main_window = nil;

static BOOL guardian_application_reopen(id self, SEL _cmd, NSApplication *sender, BOOL hasVisibleWindows) {
	if (guardian_main_window != nil) {
		[guardian_main_window makeKeyAndOrderFront:nil];
	}
	[NSApp activateIgnoringOtherApps:YES];
	return YES;
}

@interface GuardianWindowDelegate : NSObject <NSWindowDelegate>
@end

@implementation GuardianWindowDelegate
- (BOOL)windowShouldClose:(NSWindow *)sender {
	[sender orderOut:nil];
	return NO;
}
@end

static id guardian_window_delegate = nil;

static int guardian_install_close_to_tray(void *handle) {
	NSWindow *win = (NSWindow *)handle;
	if (win == nil) {
		return 0;
	}
	guardian_main_window = win;
	id appDelegate = [NSApp delegate];
	// webview's app delegate has no reopen handler, so clicking the Dock
	// icon after orderOut would otherwise do nothing. BOOL on macOS is
	// signed char ("c"), hence encoding "c@:@c".
	if (appDelegate != nil) {
		Class cls = object_getClass(appDelegate);
		if (cls != Nil && !class_respondsToSelector(cls, @selector(applicationShouldHandleReopen:hasVisibleWindows:))) {
			class_addMethod(cls, @selector(applicationShouldHandleReopen:hasVisibleWindows:), (IMP)guardian_application_reopen, "c@:@c");
		}
	}
	if (guardian_window_delegate == nil) {
		guardian_window_delegate = [[GuardianWindowDelegate alloc] init];
	}
	[win setDelegate:guardian_window_delegate];
	return 1;
}

static void guardian_focus_window(void *handle) {
	NSWindow *win = (NSWindow *)handle;
	if (win != nil) {
		[win makeKeyAndOrderFront:nil];
	}
	[NSApp activateIgnoringOtherApps:YES];
}
static void guardian_hide_window(void *handle) {
	NSWindow *win = (NSWindow *)handle;
	if (win != nil) {
		[win orderOut:nil];
	}
}
*/
import "C"
import "unsafe"

func hideWindow(handle unsafe.Pointer) {
	if handle == nil {
		return
	}
	C.guardian_hide_window(handle)
}

// installCloseToTray gives the window a delegate that hides it on close
// instead of closing it, so the menu-bar item and webview keep running.
func installCloseToTray(handle unsafe.Pointer) bool {
	if handle == nil {
		return false
	}
	return C.guardian_install_close_to_tray(handle) != 0
}

func focusWindow(handle unsafe.Pointer) {
	if handle == nil {
		return
	}
	C.guardian_focus_window(handle)
}
