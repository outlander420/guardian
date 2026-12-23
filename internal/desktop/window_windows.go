//go:build desktop && windows

package desktop

/*
#include <windows.h>

static WNDPROC guardian_prev_wndproc = NULL;
static HWND guardian_hwnd = NULL;

static LRESULT CALLBACK guardian_window_proc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
	if (msg == WM_CLOSE) {
		ShowWindow(hwnd, SW_HIDE);
		return 0;
	}
	return CallWindowProcW(guardian_prev_wndproc, hwnd, msg, wp, lp);
}

static int guardian_install_close_to_tray(void *handle) {
	HWND hwnd = (HWND)handle;
	if (hwnd == NULL) {
		return 0;
	}
	if (guardian_hwnd == hwnd && guardian_prev_wndproc != NULL) {
		return 1;
	}
	WNDPROC prev = (WNDPROC)SetWindowLongPtrW(hwnd, GWLP_WNDPROC, (LONG_PTR)guardian_window_proc);
	if (prev == NULL) {
		return 0;
	}
	guardian_prev_wndproc = prev;
	guardian_hwnd = hwnd;
	return 1;
}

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
static void guardian_hide_window(void *handle) {
	HWND hwnd = (HWND)handle;
	if (hwnd != NULL) {
		ShowWindow(hwnd, SW_HIDE);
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

// installCloseToTray subclasses the native window procedure so WM_CLOSE hides
// the window instead of destroying it, keeping the webview and tray alive.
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
