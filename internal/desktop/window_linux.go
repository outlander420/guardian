//go:build desktop && linux

package desktop

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

static gboolean guardian_hide_on_delete(GtkWidget *widget, GdkEvent *event, gpointer data) {
	(void)event;
	(void)data;
	gtk_widget_hide(widget);
	return TRUE;
}

static int guardian_install_close_to_tray(void *handle) {
	GtkWidget *win = GTK_WIDGET(handle);
	if (win == NULL) {
		return 0;
	}
	g_signal_connect(win, "delete-event", G_CALLBACK(guardian_hide_on_delete), NULL);
	return 1;
}

static void guardian_focus_window(void *handle) {
	GtkWindow *win = GTK_WINDOW(handle);
	if (win != NULL) {
		gtk_widget_show(GTK_WIDGET(win));
		gtk_window_deiconify(win);
		gtk_window_present(win);
	}
}
static void guardian_hide_window(void *handle) {
	GtkWidget *win = GTK_WIDGET(handle);
	if (win != NULL) {
		gtk_widget_hide(win);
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

// installCloseToTray hides the GTK window when the user closes it instead of
// letting GTK destroy it, so the webview and tray keep running.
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
