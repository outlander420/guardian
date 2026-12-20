//go:build desktop && linux

package desktop

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

static void guardian_focus_window(void *handle) {
	GtkWindow *win = GTK_WINDOW(handle);
	if (win != NULL) {
		gtk_window_deiconify(win);
		gtk_window_present(win);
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
