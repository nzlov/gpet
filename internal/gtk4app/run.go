package gtk4app

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>
#include <stdlib.h>
#include <stdint.h>

extern void gpetActivate(GtkApplication *app, gpointer user_data);

static void gpet_connect_activate(GtkApplication *app, const char *signal, uintptr_t data) {
	g_signal_connect_data(
		app,
		signal,
		G_CALLBACK(gpetActivate),
		(gpointer)data,
		NULL,
		0
	);
}
*/
import "C"

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"runtime"
	"runtime/cgo"
	"unsafe"
)

func Run() error {
	runtime.LockOSThread()

	runtimeApp, err := loadRuntimeApp()
	if err != nil {
		return err
	}
	runtimeApp.StartMCPServer()
	if os.Getenv("GPET_DIAG") == "1" {
		summary := runtimeApp.SettingsSummary()
		log.Printf("gpet diag: petPack=%q mcp=%s:%d tokenConfigured=%t alwaysOnTop=%t",
			summary.PetPackName,
			summary.MCPHost,
			summary.MCPPort,
			summary.TokenConfigured,
			summary.AlwaysOnTop,
		)
	}

	host := NewDesktopHost(DefaultHostConfig(), runtimeApp)
	hostHandle := cgo.NewHandle(host)
	defer hostHandle.Delete()

	if _, err := os.Stat("/tmp/gpet-tray-helper"); err != nil {
		cmd := exec.Command("go", "build", "-o", "/tmp/gpet-tray-helper", "./cmd/gpet-tray-helper")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Printf("build tray helper failed: %v", err)
		}
	}

	appID := C.CString("dev.gpet.gtk4")
	defer C.free(unsafe.Pointer(appID))
	app := C.gtk_application_new(appID, C.G_APPLICATION_DEFAULT_FLAGS)
	if app == nil {
		return fmt.Errorf("create gtk application: nil application")
	}

	signal := C.CString("activate")
	defer C.free(unsafe.Pointer(signal))
	C.gpet_connect_activate(app, signal, C.uintptr_t(hostHandle))

	status := C.g_application_run((*C.GApplication)(unsafe.Pointer(app)), 0, nil)
	C.g_object_unref(C.gpointer(app))
	if status != 0 {
		return fmt.Errorf("gtk application exited with status %d", int(status))
	}
	return nil
}
