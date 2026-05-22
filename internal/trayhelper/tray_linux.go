//go:build linux

package trayhelper

/*
#cgo pkg-config: ayatana-appindicator3-0.1
#include <gtk/gtk.h>
#include <libayatana-appindicator/app-indicator.h>
#include <stdlib.h>

extern void traySignalOpen(GtkWidget *item, gpointer user_data);
extern void traySignalQuit(GtkWidget *item, gpointer user_data);
extern gboolean trayCheckParent(gpointer user_data);

typedef struct {
	AppIndicator *indicator;
	GtkWidget *menu;
} GPetTray;

static int gpet_pointer_to_int(gpointer value) {
	return GPOINTER_TO_INT(value);
}

static void gpet_tray_init() {
	int argc = 0;
	char **argv = NULL;
	gtk_init(&argc, &argv);
}

static GPetTray* gpet_tray_new(int pid) {
	GPetTray *tray = g_new0(GPetTray, 1);
	tray->indicator = app_indicator_new(
		"gpet-tray",
		"face-smile",
		APP_INDICATOR_CATEGORY_APPLICATION_STATUS
	);
	app_indicator_set_status(tray->indicator, APP_INDICATOR_STATUS_ACTIVE);
	app_indicator_set_title(tray->indicator, "gpet");

	tray->menu = gtk_menu_new();
	GtkWidget *open_item = gtk_menu_item_new_with_label("打开设置");
	GtkWidget *quit_item = gtk_menu_item_new_with_label("退出");
	g_signal_connect(open_item, "activate", G_CALLBACK(traySignalOpen), GINT_TO_POINTER(pid));
	g_signal_connect(quit_item, "activate", G_CALLBACK(traySignalQuit), GINT_TO_POINTER(pid));
	gtk_menu_shell_append(GTK_MENU_SHELL(tray->menu), open_item);
	gtk_menu_shell_append(GTK_MENU_SHELL(tray->menu), quit_item);
	gtk_widget_show_all(tray->menu);
	app_indicator_set_menu(tray->indicator, GTK_MENU(tray->menu));
	return tray;
}

static void gpet_tray_free(GPetTray *tray) {
	if (tray == NULL) {
		return;
	}
	if (tray->indicator != NULL) {
		app_indicator_set_status(tray->indicator, APP_INDICATOR_STATUS_PASSIVE);
		g_object_unref(tray->indicator);
	}
	if (tray->menu != NULL) {
		gtk_widget_destroy(tray->menu);
	}
	g_free(tray);
}

static void gpet_tray_schedule_parent_check(int pid) {
	g_timeout_add_seconds(2, trayCheckParent, GINT_TO_POINTER(pid));
}

static void gpet_tray_run() {
	gtk_main();
}

static void gpet_tray_quit() {
	gtk_main_quit();
}
*/
import "C"

import (
	"os"
	"syscall"
)

type Handle struct {
	ptr *C.GPetTray
}

func New(pid int) *Handle {
	C.gpet_tray_init()
	return &Handle{ptr: C.gpet_tray_new(C.int(pid))}
}

func (h *Handle) Close() {
	if h == nil || h.ptr == nil {
		return
	}
	C.gpet_tray_free(h.ptr)
	h.ptr = nil
}

func (h *Handle) Run(pid int) {
	C.gpet_tray_schedule_parent_check(C.int(pid))
	C.gpet_tray_run()
}

//export traySignalOpen
func traySignalOpen(_ *C.GtkWidget, userData C.gpointer) {
	pid := int(C.gpet_pointer_to_int(userData))
	process, err := os.FindProcess(pid)
	if err == nil {
		_ = process.Signal(syscall.SIGUSR1)
	}
}

//export traySignalQuit
func traySignalQuit(_ *C.GtkWidget, userData C.gpointer) {
	pid := int(C.gpet_pointer_to_int(userData))
	process, err := os.FindProcess(pid)
	if err == nil {
		_ = process.Signal(syscall.SIGTERM)
	}
	C.gpet_tray_quit()
}

//export trayCheckParent
func trayCheckParent(userData C.gpointer) C.gboolean {
	pid := int(C.gpet_pointer_to_int(userData))
	process, err := os.FindProcess(pid)
	if err != nil {
		C.gpet_tray_quit()
		return C.FALSE
	}
	if err := process.Signal(syscall.Signal(0)); err != nil {
		C.gpet_tray_quit()
		return C.FALSE
	}
	return C.TRUE
}
