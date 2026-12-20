//go:build desktop && windows

package desktop

/*
#include <windows.h>

static void guardian_focus_window(void *handle) {
	HWND hwnd = (HWND)handle;
	if (hwnd != NULL) {
		if (IsIconic(hwnd)) {
			ShowWindow(hwnd, SW_RESTORE);
		} else {
			ShowWindow(hwnd, SW_SHOW);
		}
		SetForegroundWindow(hwnd);
	}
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
