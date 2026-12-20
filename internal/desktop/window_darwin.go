//go:build desktop && darwin

package desktop

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void guardian_focus_window(void *handle) {
	NSWindow *win = (NSWindow *)handle;
	if (win != nil) {
		[win makeKeyAndOrderFront:nil];
	}
	[NSApp activateIgnoringOtherApps:YES];
}
*/
import "C"
import "unsafe"

func focusWindow(handle unsafe.Pointer) {
	if handle == nil {
		return
	}
	C.guardian_focus_window(handle)
}
