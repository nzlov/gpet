package gtk4app

/*
#cgo pkg-config: gtk4 x11 gtk4-layer-shell-0
#include <gtk/gtk.h>
#include <gtk4-layer-shell.h>
#include <gdk-pixbuf/gdk-pixbuf.h>
#include <gdk/x11/gdkx.h>
#include <X11/Xlib.h>
#include <stdint.h>

extern void gpetDraw(GtkDrawingArea *area, cairo_t *cr, int width, int height, gpointer user_data);
extern gboolean gpetTick(gpointer user_data);
extern gboolean gpetMainThreadWake(gpointer user_data);
extern void gpetPrimaryPressed(GtkGestureClick *gesture, int n_press, double x, double y, gpointer user_data);
extern void gpetPrimaryReleased(GtkGestureClick *gesture, int n_press, double x, double y, gpointer user_data);
extern void gpetSecondaryPressed(GtkGestureClick *gesture, int n_press, double x, double y, gpointer user_data);
extern void gpetDragBegin(GtkGestureDrag *gesture, double start_x, double start_y, gpointer user_data);
extern void gpetDragUpdate(GtkGestureDrag *gesture, double offset_x, double offset_y, gpointer user_data);
extern void gpetDragEnd(GtkGestureDrag *gesture, double offset_x, double offset_y, gpointer user_data);
extern gboolean gpetHostShutdown(GtkWindow *window, gpointer user_data);
extern gboolean gpetSettingsClose(GtkWindow *window, gpointer user_data);
extern void gpetButtonClicked(GtkButton *button, gpointer user_data);

static void gpet_install_css() {
	const char *css =
		".gpet-transparent, .gpet-transparent * {"
		"  background: transparent;"
		"  box-shadow: none;"
		"  border: none;"
		"}"
		".gpet-settings {"
		"  background: #f6f8f5;"
		"}"
		".gpet-menu {"
		"  background: rgba(250, 252, 249, 0.98);"
		"  border: 1px solid rgba(36, 48, 43, 0.18);"
		"  border-radius: 8px;"
		"  padding: 6px;"
		"}"
		".gpet-card {"
		"  background: #ffffff;"
		"  border-radius: 10px;"
		"  padding: 14px;"
		"}"
		".gpet-bubble-popover {"
		"  background: transparent;"
		"  box-shadow: none;"
		"  border: none;"
		"  padding: 0;"
		"}"
		".gpet-bubble {"
		"  background: rgba(255, 255, 255, 0.92);"
		"  border: 1px solid rgba(36, 48, 43, 0.12);"
		"  border-radius: 16px;"
		"  padding: 14px 18px;"
		"}"
		".gpet-bubble-label {"
		"  color: #243447;"
		"  font-weight: 700;"
		"}";

	GtkCssProvider *provider = gtk_css_provider_new();
	gtk_css_provider_load_from_string(provider, css);
	gtk_style_context_add_provider_for_display(
		gdk_display_get_default(),
		GTK_STYLE_PROVIDER(provider),
		GTK_STYLE_PROVIDER_PRIORITY_APPLICATION
	);
	g_object_unref(provider);
}

static GtkWidget* gpet_window_new(GtkApplication *app, const char *title, int width, int height) {
	GtkWidget *window = gtk_application_window_new(app);
	gtk_window_set_title(GTK_WINDOW(window), title);
	gtk_window_set_default_size(GTK_WINDOW(window), width, height);
	gtk_window_set_decorated(GTK_WINDOW(window), FALSE);
	gtk_window_set_resizable(GTK_WINDOW(window), FALSE);
	gtk_widget_add_css_class(window, "gpet-transparent");
	return window;
}

static gboolean gpet_layer_init_overlay(GtkWidget *window) {
	if (!gtk_layer_is_supported()) {
		return FALSE;
	}
	gtk_layer_init_for_window(GTK_WINDOW(window));
	gtk_layer_set_namespace(GTK_WINDOW(window), "gpet");
	gtk_layer_set_layer(GTK_WINDOW(window), GTK_LAYER_SHELL_LAYER_OVERLAY);
	gtk_layer_set_keyboard_mode(GTK_WINDOW(window), GTK_LAYER_SHELL_KEYBOARD_MODE_NONE);
	gtk_layer_set_exclusive_zone(GTK_WINDOW(window), -1);
	gtk_layer_set_anchor(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_LEFT, TRUE);
	gtk_layer_set_anchor(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_TOP, TRUE);
	gtk_layer_set_anchor(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_RIGHT, FALSE);
	gtk_layer_set_anchor(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_BOTTOM, FALSE);
	return TRUE;
}

static void gpet_layer_set_overlay_position(GtkWidget *window, int x, int y) {
	gtk_layer_set_margin(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_LEFT, x);
	gtk_layer_set_margin(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_TOP, y);
	gtk_layer_set_margin(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_RIGHT, 0);
	gtk_layer_set_margin(GTK_WINDOW(window), GTK_LAYER_SHELL_EDGE_BOTTOM, 0);
}

static GtkWidget* gpet_settings_window_new(GtkApplication *app) {
	GtkWidget *window = gtk_application_window_new(app);
	gtk_window_set_title(GTK_WINDOW(window), "gpet 设置");
	gtk_window_set_default_size(GTK_WINDOW(window), 520, 560);
	gtk_window_set_resizable(GTK_WINDOW(window), TRUE);
	gtk_widget_add_css_class(window, "gpet-settings");
	return window;
}

static GtkWidget* gpet_drawing_area_new(int width, int height) {
	GtkWidget *area = gtk_drawing_area_new();
	if (width > 0 && height > 0) {
		gtk_widget_set_size_request(area, width, height);
	}
	gtk_widget_set_hexpand(area, TRUE);
	gtk_widget_set_vexpand(area, TRUE);
	gtk_widget_add_css_class(area, "gpet-transparent");
	return area;
}

static GtkWidget* gpet_bubble_popover_new() {
	GtkWidget *popover = gtk_popover_new();
	gtk_widget_add_css_class(popover, "gpet-bubble-popover");
	gtk_popover_set_has_arrow(GTK_POPOVER(popover), FALSE);
	gtk_popover_set_autohide(GTK_POPOVER(popover), FALSE);
	gtk_popover_set_position(GTK_POPOVER(popover), GTK_POS_TOP);
	return popover;
}

static GtkWidget* gpet_bubble_label_new() {
	GtkWidget *label = gtk_label_new(NULL);
	gtk_widget_add_css_class(label, "gpet-bubble-label");
	gtk_label_set_wrap(GTK_LABEL(label), TRUE);
	gtk_label_set_wrap_mode(GTK_LABEL(label), PANGO_WRAP_WORD_CHAR);
	gtk_label_set_max_width_chars(GTK_LABEL(label), 14);
	gtk_label_set_xalign(GTK_LABEL(label), 0.0f);
	return label;
}

static void gpet_popover_set_offset(GtkPopover *popover, int x, int y) {
	gtk_popover_set_offset(popover, x, y);
}

static GdkPixbuf* gpet_load_pixbuf(const char *path) {
	GError *error = NULL;
	GdkPixbuf *pixbuf = gdk_pixbuf_new_from_file(path, &error);
	if (pixbuf == NULL) {
		if (error != NULL) {
			g_error_free(error);
		}
		return NULL;
	}
	return pixbuf;
}

static GdkPixbuf* gpet_load_pixbuf_bytes(const unsigned char *data, gsize len) {
	GInputStream *stream = g_memory_input_stream_new_from_data(data, len, NULL);
	GError *error = NULL;
	GdkPixbuf *pixbuf = gdk_pixbuf_new_from_stream(stream, NULL, &error);
	g_object_unref(stream);
	if (pixbuf == NULL) {
		if (error != NULL) {
			g_error_free(error);
		}
		return NULL;
	}
	return pixbuf;
}

static GdkPixbuf* gpet_pixbuf_sub_frame(GdkPixbuf *pixbuf, int src_x, int src_y, int src_w, int src_h) {
	if (pixbuf == NULL ||
		src_x < 0 || src_y < 0 || src_w <= 0 || src_h <= 0 ||
		src_x + src_w > gdk_pixbuf_get_width(pixbuf) ||
		src_y + src_h > gdk_pixbuf_get_height(pixbuf)) {
		return NULL;
	}
	return gdk_pixbuf_new_subpixbuf(pixbuf, src_x, src_y, src_w, src_h);
}

static gboolean gpet_draw_cached_pixbuf(cairo_t *cr, GdkPixbuf *pixbuf, double x, double y, double width, double height) {
	if (pixbuf == NULL) {
		return FALSE;
	}

	GdkPixbuf *scaled = gdk_pixbuf_scale_simple(
		pixbuf,
		(int)width,
		(int)height,
		GDK_INTERP_BILINEAR
	);
	if (scaled == NULL) {
		return FALSE;
	}

	gdk_cairo_set_source_pixbuf(cr, scaled, x, y);
	cairo_paint(cr);
	g_object_unref(scaled);
	return TRUE;
}

static void gpet_unref_pixbuf(GdkPixbuf *pixbuf) {
	if (pixbuf != NULL) {
		g_object_unref(pixbuf);
	}
}

static void gpet_show_popover(GtkPopover *popover) {
	gtk_popover_popup(popover);
}

static void gpet_popover_point_to(GtkPopover *popover, int x, int y) {
	GdkRectangle rect = {
		.x = x,
		.y = y,
		.width = 1,
		.height = 1,
	};
	gtk_popover_set_has_arrow(popover, FALSE);
	gtk_popover_set_position(popover, GTK_POS_TOP);
	gtk_popover_set_pointing_to(popover, &rect);
}

static void gpet_hide_popover(GtkPopover *popover) {
	gtk_popover_popdown(popover);
}

static gboolean gpet_diag_quit(gpointer app) {
	g_application_quit(G_APPLICATION(app));
	return G_SOURCE_REMOVE;
}

static void gpet_set_draw_func(GtkWidget *area, uintptr_t data) {
	gtk_drawing_area_set_draw_func(
		GTK_DRAWING_AREA(area),
		(GtkDrawingAreaDrawFunc)gpetDraw,
		(gpointer)data,
		NULL
	);
}

static void gpet_connect_signal(gpointer instance, const char *signal, GCallback callback, uintptr_t data) {
	g_signal_connect_data(instance, signal, callback, (gpointer)data, NULL, 0);
}

static guint gpet_timeout_add_ms(guint interval, GSourceFunc callback, uintptr_t data) {
	return g_timeout_add(interval, callback, (gpointer)data);
}

static guint gpet_idle_add(GSourceFunc callback, uintptr_t data) {
	return g_idle_add(callback, (gpointer)data);
}

static gboolean gpet_source_remove(guint source_id) {
	return g_source_remove(source_id);
}

static guint gpet_timeout_add_seconds_quit(guint interval, GtkApplication *app) {
	return g_timeout_add_seconds(interval, (GSourceFunc)gpet_diag_quit, app);
}

static void gpet_quit_application(GtkApplication *app) {
	if (app != NULL) {
		g_application_quit(G_APPLICATION(app));
	}
}

static void gpet_unparent_widget(GtkWidget *widget) {
	if (widget != NULL) {
		gtk_widget_unparent(widget);
	}
}

static void gpet_window_begin_move(GtkWidget *window, GtkGestureDrag *gesture, double start_x, double start_y) {
	GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(window));
	if (surface == NULL || !GDK_IS_TOPLEVEL(surface)) {
		return;
	}
	GdkDevice *device = gtk_event_controller_get_current_event_device(GTK_EVENT_CONTROLLER(gesture));
	guint32 timestamp = gtk_event_controller_get_current_event_time(GTK_EVENT_CONTROLLER(gesture));
	gdk_toplevel_begin_move(
		GDK_TOPLEVEL(surface),
		device,
		1,
		start_x,
		start_y,
		timestamp
	);
}

static gboolean gpet_window_get_x11_position(GtkWidget *window, int *x, int *y) {
	GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(window));
	if (surface == NULL || !GDK_IS_X11_SURFACE(surface)) {
		return FALSE;
	}
	Display *display = GDK_SURFACE_XDISPLAY(surface);
	Window xid = gdk_x11_surface_get_xid(surface);
	Window child = 0;
	int root_x = 0;
	int root_y = 0;
	if (!XTranslateCoordinates(display, xid, DefaultRootWindow(display), 0, 0, &root_x, &root_y, &child)) {
		return FALSE;
	}
	*x = root_x;
	*y = root_y;
	return TRUE;
}

static gboolean gpet_window_restore_x11_position(GtkWidget *window, int x, int y) {
	GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(window));
	if (surface == NULL || !GDK_IS_X11_SURFACE(surface)) {
		return FALSE;
	}
	Display *display = GDK_SURFACE_XDISPLAY(surface);
	Window xid = gdk_x11_surface_get_xid(surface);
	XMoveWindow(display, xid, x, y);
	XFlush(display);
	return TRUE;
}

static void gpet_window_set_input_rect(GtkWidget *window, int x, int y, int width, int height) {
	GdkSurface *surface = gtk_native_get_surface(GTK_NATIVE(window));
	if (surface == NULL) {
		return;
	}
	cairo_rectangle_int_t rect = {
		.x = x,
		.y = y,
		.width = width,
		.height = height
	};
	cairo_region_t *region = cairo_region_create_rectangle(&rect);
	gdk_surface_set_input_region(surface, region);
	cairo_region_destroy(region);
}

*/
import "C"

import (
	"context"
	"errors"
	"log"
	"math"
	"os"
	"runtime/cgo"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"gpet/internal/contracts"
)

const dragSpriteMinDX = 8
const maxPetDrawSize = 208
const dragFrameInterval = 33 * time.Millisecond
const overlayWindowWidth = 208
const overlayWindowHeight = 224

type HostConfig struct {
	Title         string
	Width         int
	Height        int
	FrameInterval uint
}

func DefaultHostConfig() HostConfig {
	return HostConfig{
		Title:         "gpet GTK4 Host",
		Width:         200,
		Height:        210,
		FrameInterval: 16,
	}
}

type DesktopHost struct {
	config         HostConfig
	app            *RuntimeApp
	gtkApp         *C.GtkApplication
	window         *C.GtkWidget
	area           *C.GtkWidget
	menuPopover    *C.GtkWidget
	bubblePopover  *C.GtkWidget
	bubbleLabel    *C.GtkWidget
	settingsWindow *C.GtkWidget
	tray           *trayHandle

	hostEntry    *C.GtkWidget
	portEntry    *C.GtkWidget
	tokenEntry   *C.GtkWidget
	packEntry    *C.GtkWidget
	statusLabel  *C.GtkWidget
	summaryLabel *C.GtkWidget
	stateLabel   *C.GtkWidget
	alwaysOnTop  *C.GtkWidget

	snapshot               contracts.RuntimeSnapshot
	lastTick               time.Time
	phase                  float64
	animationElapsed       float64
	animationFrame         int
	currentSprite          contracts.SpriteAction
	press                  float64
	pressX                 float64
	pressY                 float64
	dragged                bool
	dragActionSent         bool
	clickHandled           bool
	skipNextClick          bool
	lastDragDirection      string
	dragStartWindowX       int
	dragStartWindowY       int
	dragStartKnown         bool
	dragMoveStarted        bool
	dragGesture            *C.GtkGestureDrag
	dragStartX             float64
	dragStartY             float64
	lastDragOffsetX        float64
	lastDragOffsetY        float64
	layerOverlay           bool
	petSize                float64
	overlayX               int
	overlayY               int
	pendingOverlayX        int
	pendingOverlayY        int
	overlayPositionPending bool
	menuX                  float64
	menuY                  float64
	handle                 cgo.Handle
	tickSource             C.guint
	tickDue                time.Time
	mainThreadWakeMu       sync.Mutex
	mainThreadWakeID       C.guint
	mainThreadWake         bool
	redrawPending          bool
	inputRegionReady       bool
	inputRegionX           int
	inputRegionY           int
	inputRegionW           int
	inputRegionH           int
	closed                 bool
	mainThread             chan func()
	spriteMu               sync.Mutex
	spriteCache            map[string]*C.GdkPixbuf
	sheetFrames            map[string][]*C.GdkPixbuf
}

func hostFromUserData(userData C.gpointer) *DesktopHost {
	handle := cgo.Handle(uintptr(userData))
	return handle.Value().(*DesktopHost)
}

func NewDesktopHost(config HostConfig, app *RuntimeApp) *DesktopHost {
	return &DesktopHost{
		config:     config,
		app:        app,
		lastTick:   time.Now(),
		mainThread: make(chan func(), 16),
	}
}

func (h *DesktopHost) Activate(app *C.GtkApplication) {
	h.gtkApp = app
	h.handle = cgo.NewHandle(h)
	h.snapshot = h.app.Ready()
	h.app.SetSnapshotSink(h.onSnapshot)

	C.gpet_install_css()

	title := C.CString(h.config.Title)
	defer C.free(unsafe.Pointer(title))

	h.window = C.gpet_window_new(app, title, C.int(h.config.Width), C.int(h.config.Height))
	h.layerOverlay = C.gpet_layer_init_overlay(h.window) == C.TRUE
	log.Printf("gpet layer-shell overlay enabled=%t", h.layerOverlay)
	areaWidth := h.config.Width
	areaHeight := h.config.Height
	if h.layerOverlay {
		areaWidth = overlayWindowWidth
		areaHeight = overlayWindowHeight
		h.overlayX = h.app.settings.Window.X
		h.overlayY = h.app.settings.Window.Y
		C.gtk_window_set_default_size((*C.GtkWindow)(unsafe.Pointer(h.window)), C.int(areaWidth), C.int(areaHeight))
		C.gpet_layer_set_overlay_position(h.window, C.int(h.overlayX), C.int(h.overlayY))
		log.Printf("gpet layer-shell overlay size=%dx%d position=%d,%d", areaWidth, areaHeight, h.overlayX, h.overlayY)
	}
	h.area = C.gpet_drawing_area_new(C.int(areaWidth), C.int(areaHeight))
	h.menuPopover = h.buildMenuPopover()
	h.bubblePopover = h.buildBubblePopover()
	h.settingsWindow = h.buildSettingsWindow()
	if err := h.prepareSpriteFrames(); err != nil {
		log.Printf("sprite cache warning: %v", err)
	}
	if h.app.settings.UI.ShowTray {
		h.startTray()
	}

	C.gpet_set_draw_func(h.area, h.cHandle())

	click := C.gtk_gesture_click_new()
	C.gtk_gesture_single_set_button((*C.GtkGestureSingle)(unsafe.Pointer(click)), C.guint(1))
	signalPrimaryPressed := cString("pressed")
	defer freeCString(signalPrimaryPressed)
	C.gpet_connect_signal(C.gpointer(click), signalPrimaryPressed, C.GCallback(C.gpetPrimaryPressed), h.cHandle())
	signalReleased := cString("released")
	defer freeCString(signalReleased)
	C.gpet_connect_signal(C.gpointer(click), signalReleased, C.GCallback(C.gpetPrimaryReleased), h.cHandle())
	C.gtk_widget_add_controller(h.area, (*C.GtkEventController)(unsafe.Pointer(click)))

	rclick := C.gtk_gesture_click_new()
	C.gtk_gesture_single_set_button((*C.GtkGestureSingle)(unsafe.Pointer(rclick)), C.guint(3))
	signalPressed := cString("pressed")
	defer freeCString(signalPressed)
	C.gpet_connect_signal(C.gpointer(rclick), signalPressed, C.GCallback(C.gpetSecondaryPressed), h.cHandle())
	C.gtk_widget_add_controller(h.area, (*C.GtkEventController)(unsafe.Pointer(rclick)))

	drag := C.gtk_gesture_drag_new()
	signalDragBegin := cString("drag-begin")
	defer freeCString(signalDragBegin)
	C.gpet_connect_signal(C.gpointer(drag), signalDragBegin, C.GCallback(C.gpetDragBegin), h.cHandle())
	signalDragUpdate := cString("drag-update")
	defer freeCString(signalDragUpdate)
	C.gpet_connect_signal(C.gpointer(drag), signalDragUpdate, C.GCallback(C.gpetDragUpdate), h.cHandle())
	signalDragEnd := cString("drag-end")
	defer freeCString(signalDragEnd)
	C.gpet_connect_signal(C.gpointer(drag), signalDragEnd, C.GCallback(C.gpetDragEnd), h.cHandle())
	C.gtk_widget_add_controller(h.area, (*C.GtkEventController)(unsafe.Pointer(drag)))

	signalClose := cString("close-request")
	defer freeCString(signalClose)
	C.gpet_connect_signal(C.gpointer(h.window), signalClose, C.GCallback(C.gpetHostShutdown), h.cHandle())
	C.gpet_connect_signal(C.gpointer(h.settingsWindow), signalClose, C.GCallback(C.gpetSettingsClose), h.cHandle())

	C.gtk_widget_set_parent(h.menuPopover, h.area)
	C.gtk_widget_set_parent(h.bubblePopover, h.area)
	C.gtk_window_set_child((*C.GtkWindow)(unsafe.Pointer(h.window)), h.area)
	C.gtk_window_present((*C.GtkWindow)(unsafe.Pointer(h.window)))
	if !h.layerOverlay {
		C.gpet_window_restore_x11_position(h.window, C.int(h.app.settings.Window.X), C.int(h.app.settings.Window.Y))
	}
	h.queueDraw()
	h.scheduleNextTick()
	if os.Getenv("GPET_DIAG") == "1" {
		log.Printf("gpet diag: window presented tray=%t session=%q wayland=%q",
			h.tray != nil,
			os.Getenv("XDG_SESSION_TYPE"),
			os.Getenv("WAYLAND_DISPLAY"),
		)
		C.gpet_timeout_add_seconds_quit(2, app)
	}

	h.applySettingsSummary(h.app.SettingsSummary())
	log.Printf("gpet GTK4 host ready, MCP HTTP listening on %s", h.app.MCPAddress())
}

func (h *DesktopHost) Tick() bool {
	h.clearTickSource()
	if h.closed || h.area == nil {
		return false
	}
	now := time.Now()
	elapsed := now.Sub(h.lastTick).Seconds()
	h.lastTick = now
	h.drainMainThread()
	h.flushOverlayPosition(false)

	previous := h.snapshot
	h.phase += elapsed * 3.2
	if h.press > 0 {
		h.press -= elapsed / 0.42
		if h.press < 0 {
			h.press = 0
		}
	}

	h.snapshot = h.app.Step()
	runtimeChanged := runtimeSummaryChanged(previous, h.snapshot)
	animationFrame := h.animationFrame
	h.advanceAnimation(elapsed)
	h.syncBubblePopover()
	if runtimeChanged && h.settingsVisible() {
		h.updateRuntimeSummary()
	}
	if h.shouldRedraw(previous, animationFrame) {
		h.queueDraw()
	}
	h.scheduleNextTick()
	return true
}

func (h *DesktopHost) cHandle() C.uintptr_t {
	return C.uintptr_t(h.handle)
}

func (h *DesktopHost) scheduleTick(delay time.Duration) {
	if h.closed {
		return
	}
	if h.tickSource != 0 {
		if !h.tickDue.IsZero() && time.Until(h.tickDue) <= delay {
			return
		}
		C.gpet_source_remove(h.tickSource)
		h.tickSource = 0
	}
	h.tickDue = time.Now().Add(delay)
	interval := uint(delay / time.Millisecond)
	if interval == 0 && delay > 0 {
		interval = 1
	}
	if interval == 0 {
		h.tickSource = C.gpet_idle_add((C.GSourceFunc)(C.gpetTick), h.cHandle())
	} else {
		h.tickSource = C.gpet_timeout_add_ms(C.guint(interval), (C.GSourceFunc)(C.gpetTick), h.cHandle())
	}
}

func (h *DesktopHost) scheduleMainThreadWake() {
	h.mainThreadWakeMu.Lock()
	if h.mainThreadWake {
		h.mainThreadWakeMu.Unlock()
		return
	}
	h.mainThreadWake = true
	h.mainThreadWakeID = C.gpet_idle_add((C.GSourceFunc)(C.gpetMainThreadWake), h.cHandle())
	h.mainThreadWakeMu.Unlock()
}

func (h *DesktopHost) clearMainThreadWake() {
	h.mainThreadWakeMu.Lock()
	h.mainThreadWake = false
	h.mainThreadWakeID = 0
	h.mainThreadWakeMu.Unlock()
}

func (h *DesktopHost) clearTickSource() {
	h.tickSource = 0
	h.tickDue = time.Time{}
}

func (h *DesktopHost) scheduleNextTick() {
	if spriteFrameCount(h.snapshot.Sprite) > 1 {
		delay := time.Duration(spriteFrameDuration(h.snapshot.Sprite) * float64(time.Second))
		h.scheduleTick(delay)
		return
	}
	if h.press > 0 {
		h.scheduleTick(time.Duration(h.config.FrameInterval) * time.Millisecond)
		return
	}
	if h.snapshot.Bubble.Visible {
		if delay, ok := delayUntil(h.snapshot.Bubble.ExpiresAt); ok {
			h.scheduleTick(delay)
		}
	}
}

func (h *DesktopHost) shouldRedraw(previous contracts.RuntimeSnapshot, previousAnimationFrame int) bool {
	return h.redrawPending ||
		previous.Sprite != h.snapshot.Sprite ||
		previous.State != h.snapshot.State ||
		previous.Emotion != h.snapshot.Emotion ||
		previous.Bubble != h.snapshot.Bubble ||
		previousAnimationFrame != h.animationFrame ||
		h.press > 0
}

func runtimeSummaryChanged(previous, next contracts.RuntimeSnapshot) bool {
	return previous.State != next.State ||
		previous.Emotion != next.Emotion ||
		previous.QueueDepth != next.QueueDepth ||
		previous.Task != next.Task
}

func delayUntil(expiresAt string) (time.Duration, bool) {
	t, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		return 0, false
	}
	delay := time.Until(t)
	if delay < 0 {
		delay = 0
	}
	return delay, true
}

func (h *DesktopHost) queueDraw() {
	if h.closed || h.area == nil {
		return
	}
	if h.redrawPending {
		return
	}
	h.redrawPending = true
	C.gtk_widget_queue_draw(h.area)
}

func traceInput(format string, args ...any) {
	if os.Getenv("GPET_TRACE_INPUT") == "1" {
		log.Printf("input: "+format, args...)
	}
}

func (h *DesktopHost) OnPrimaryPress(x, y float64) {
	traceInput("primary-press x=%.1f y=%.1f skip=%t dragged=%t action=%t", x, y, h.skipNextClick, h.dragged, h.dragActionSent)
	wasDragged := h.dragged
	h.previewClick(x, y)
	h.dragged = wasDragged
}

func (h *DesktopHost) OnPrimaryRelease(x, y float64) {
	traceInput("primary-release x=%.1f y=%.1f skip=%t dragged=%t action=%t handled=%t", x, y, h.skipNextClick, h.dragged, h.dragActionSent, h.clickHandled)
	if h.skipNextClick {
		h.skipNextClick = false
		h.clickHandled = false
		return
	}
	if h.clickHandled {
		h.clickHandled = false
		h.dragged = false
		return
	}
	h.previewClick(x, y)
}

func (h *DesktopHost) previewClick(x, y float64) {
	h.clickHandled = true
	h.dragged = false
	h.pressX = x
	h.pressY = y
	h.press = 1
	duration := 2 * time.Second
	if _, err := h.app.PreviewSprite(contracts.SpriteWaving, duration); err != nil {
		log.Printf("ui click failed: %v", err)
	} else {
		h.scheduleTick(duration)
	}
}

func (h *DesktopHost) OnDragBegin(startX, startY float64, gesture *C.GtkGestureDrag) {
	traceInput("drag-begin x=%.1f y=%.1f", startX, startY)
	h.dragged = true
	h.dragActionSent = false
	h.lastDragDirection = ""
	h.dragStartKnown = false
	h.dragMoveStarted = false
	h.dragGesture = gesture
	h.dragStartX = startX
	h.dragStartY = startY
	h.lastDragOffsetX = 0
	h.lastDragOffsetY = 0
	if !h.clickHandled {
		h.previewClick(startX, startY)
		h.dragged = true
	}
	if h.layerOverlay {
		h.dragStartWindowX = h.overlayX
		h.dragStartWindowY = h.overlayY
		h.dragStartKnown = true
	} else {
		var x C.int
		var y C.int
		if C.gpet_window_get_x11_position(h.window, &x, &y) == C.TRUE {
			h.dragStartWindowX = int(x)
			h.dragStartWindowY = int(y)
			h.dragStartKnown = true
		}
	}
}

func (h *DesktopHost) OnDragUpdate(offsetX, offsetY float64) {
	traceInput("drag-update dx=%.1f dy=%.1f dragged=%t startKnown=%t", offsetX, offsetY, h.dragged, h.dragStartKnown)
	if !h.dragged {
		return
	}
	h.applyDragOffset(offsetX, offsetY)
	h.moveWindowByDragOffset(offsetX, offsetY)
}

func (h *DesktopHost) applyDragOffset(offsetX, offsetY float64) {
	deltaX := offsetX - h.lastDragOffsetX
	deltaY := offsetY - h.lastDragOffsetY
	absX := math.Abs(deltaX)
	absY := math.Abs(deltaY)
	if absY >= dragSpriteMinDX && absY > absX {
		h.lastDragOffsetX = offsetX
		h.lastDragOffsetY = offsetY
		if h.lastDragDirection == "vertical" {
			return
		}
		h.lastDragDirection = "vertical"
		h.dragActionSent = true
		traceInput("drag-action direction=vertical dx=%.1f dy=%.1f step_dx=%.1f step_dy=%.1f", offsetX, offsetY, deltaX, deltaY)
		duration := 2 * time.Second
		if _, err := h.app.PreviewSprite(contracts.SpriteJumping, duration); err != nil {
			log.Printf("ui vertical drag failed: %v", err)
		} else {
			h.scheduleTick(duration)
		}
		return
	}
	if absX < dragSpriteMinDX || absX < absY {
		return
	}
	direction := "right"
	if deltaX < 0 {
		direction = "left"
	}
	h.lastDragOffsetX = offsetX
	h.lastDragOffsetY = offsetY
	sameDirection := direction == h.lastDragDirection
	h.lastDragDirection = direction
	h.dragActionSent = true
	traceInput("drag-action direction=%s dx=%.1f dy=%.1f step_dx=%.1f step_dy=%.1f", direction, offsetX, offsetY, deltaX, deltaY)
	if _, err := h.app.Drag(direction); err != nil {
		log.Printf("ui drag failed: %v", err)
	}
	if sameDirection {
		return
	}
	if !h.layerOverlay && !h.dragStartKnown {
		h.beginNativeDragMove()
	}
}

func (h *DesktopHost) updateInputRegion() {
	if !h.layerOverlay || h.window == nil || h.petSize <= 0 {
		return
	}
	size := h.petSize
	width := petInputWidth(size)
	height := size * 0.78
	x := int(math.Round((float64(overlayWindowWidth) - width) * 0.5))
	y := int(math.Round((float64(overlayWindowHeight) - height) * 0.5))
	w := int(math.Ceil(width))
	hgt := int(math.Ceil(height))
	if h.inputRegionReady && x == h.inputRegionX && y == h.inputRegionY && w == h.inputRegionW && hgt == h.inputRegionH {
		return
	}
	h.inputRegionReady = true
	h.inputRegionX = x
	h.inputRegionY = y
	h.inputRegionW = w
	h.inputRegionH = hgt
	traceInput("input-region x=%d y=%d w=%d h=%d", x, y, w, hgt)
	C.gpet_window_set_input_rect(h.window, C.int(x), C.int(y), C.int(w), C.int(hgt))
}

func petInputWidth(size float64) float64 {
	return size * 0.62
}

func clampFloat(v, min, max float64) float64 {
	if max < min {
		return min
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func (h *DesktopHost) moveWindowByDragOffset(offsetX, offsetY float64) {
	if !h.dragStartKnown {
		return
	}
	nextX := h.dragStartWindowX + int(math.Round(offsetX))
	nextY := h.dragStartWindowY + int(math.Round(offsetY))
	if h.layerOverlay {
		h.recordOverlayPosition(nextX, nextY)
		h.scheduleTick(dragFrameInterval)
		return
	}
	C.gpet_window_restore_x11_position(h.window, C.int(nextX), C.int(nextY))
}

func (h *DesktopHost) recordOverlayPosition(x, y int) {
	h.pendingOverlayX = x
	h.pendingOverlayY = y
	h.overlayPositionPending = true
}

func (h *DesktopHost) flushOverlayPosition(force bool) {
	if !h.layerOverlay || h.window == nil {
		return
	}
	if !force && !h.overlayPositionPending {
		return
	}
	x := h.overlayX
	y := h.overlayY
	if h.overlayPositionPending {
		x = h.pendingOverlayX
		y = h.pendingOverlayY
	}
	if force || x != h.overlayX || y != h.overlayY {
		C.gpet_layer_set_overlay_position(h.window, C.int(x), C.int(y))
	}
	h.overlayX = x
	h.overlayY = y
	h.overlayPositionPending = false
}

func (h *DesktopHost) beginNativeDragMove() {
	if h.dragMoveStarted || h.dragGesture == nil {
		return
	}
	h.dragMoveStarted = true
	traceInput("native-drag-move start x=%.1f y=%.1f", h.dragStartX, h.dragStartY)
	C.gpet_window_begin_move(h.window, h.dragGesture, C.double(h.dragStartX), C.double(h.dragStartY))
}

func (h *DesktopHost) OnDragEnd(offsetX, offsetY float64) {
	traceInput("drag-end dx=%.1f dy=%.1f action=%t clickHandled=%t", offsetX, offsetY, h.dragActionSent, h.clickHandled)
	if h.layerOverlay {
		if h.dragStartKnown {
			h.recordOverlayPosition(
				h.dragStartWindowX+int(math.Round(offsetX)),
				h.dragStartWindowY+int(math.Round(offsetY)),
			)
			h.flushOverlayPosition(true)
		}
		if err := h.app.SaveWindowPosition(h.overlayX, h.overlayY); err != nil {
			log.Printf("save overlay window position failed: %v", err)
			setLabelText(h.statusLabel, "窗口位置保存失败")
		} else {
			setLabelText(h.statusLabel, "窗口位置已保存")
		}
	} else {
		var x C.int
		var y C.int
		if C.gpet_window_get_x11_position(h.window, &x, &y) == C.TRUE {
			if err := h.app.SaveWindowPosition(int(x), int(y)); err != nil {
				log.Printf("save window position failed: %v", err)
				setLabelText(h.statusLabel, "窗口位置保存失败")
			} else {
				setLabelText(h.statusLabel, "窗口位置已保存")
			}
		} else {
			setLabelText(h.statusLabel, "当前后端不支持读取绝对窗口坐标，位置未持久化")
		}
	}
	h.dragged = false
	h.dragStartKnown = false
	h.lastDragDirection = ""
	h.dragMoveStarted = false
	h.dragGesture = nil
	if h.dragActionSent {
		h.skipNextClick = true
		h.stopDragPreview()
	}
	wasDragAction := h.dragActionSent
	h.dragActionSent = false
	if !wasDragAction && !h.clickHandled && math.Abs(offsetX) < dragSpriteMinDX && math.Abs(offsetY) < dragSpriteMinDX {
		h.previewClick(0, 0)
	}
}

func (h *DesktopHost) stopDragPreview() {
	sprite := h.snapshot.State
	if sprite == "" {
		sprite = contracts.SpriteIdle
	}
	duration := time.Millisecond
	if _, err := h.app.PreviewSprite(sprite, duration); err != nil {
		log.Printf("ui drag stop preview failed: %v", err)
	} else {
		h.scheduleTick(duration)
	}
}

func (h *DesktopHost) OnSecondaryPress(x, y float64) {
	h.menuX = x
	h.menuY = y
	C.gpet_popover_point_to((*C.GtkPopover)(unsafe.Pointer(h.menuPopover)), C.int(x), C.int(y))
	C.gpet_show_popover((*C.GtkPopover)(unsafe.Pointer(h.menuPopover)))
}

func (h *DesktopHost) Shutdown() bool {
	if h.closed {
		return false
	}
	h.closed = true
	h.app.SetSnapshotSink(nil)
	if h.tickSource != 0 {
		C.gpet_source_remove(h.tickSource)
		h.tickSource = 0
	}
	h.mainThreadWakeMu.Lock()
	if h.mainThreadWakeID != 0 {
		C.gpet_source_remove(h.mainThreadWakeID)
		h.mainThreadWakeID = 0
	}
	h.mainThreadWake = false
	h.mainThreadWakeMu.Unlock()
	if h.handle != 0 {
		h.handle.Delete()
		h.handle = 0
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := h.app.ShutdownMCPServer(ctx); err != nil {
		log.Printf("mcp shutdown warning: %v", err)
	}
	h.clearSpriteCache()
	if h.tray != nil {
		h.tray.Close()
		h.tray = nil
	}
	if h.menuPopover != nil {
		C.gpet_hide_popover((*C.GtkPopover)(unsafe.Pointer(h.menuPopover)))
		C.gpet_unparent_widget(h.menuPopover)
		h.menuPopover = nil
	}
	if h.bubblePopover != nil {
		C.gpet_hide_popover((*C.GtkPopover)(unsafe.Pointer(h.bubblePopover)))
		C.gpet_unparent_widget(h.bubblePopover)
		h.bubblePopover = nil
		h.bubbleLabel = nil
	}
	if h.settingsWindow != nil {
		C.gtk_widget_set_visible(h.settingsWindow, C.FALSE)
	}
	h.area = nil
	h.window = nil
	h.settingsWindow = nil
	h.app.Close()
	C.gpet_quit_application(h.gtkApp)
	return false
}

func (h *DesktopHost) onSnapshot(snapshot contracts.RuntimeSnapshot) {
	h.enqueueMainThread(func() {
		if snapshot.Sprite != h.snapshot.Sprite {
			traceInput("snapshot sprite=%s state=%s emotion=%s", snapshot.Sprite, snapshot.State, snapshot.Emotion)
		}
		previous := h.snapshot
		h.snapshot = snapshot
		if !h.closed && h.area != nil {
			runtimeChanged := runtimeSummaryChanged(previous, h.snapshot)
			redrawNeeded := previous.Sprite != h.snapshot.Sprite ||
				previous.State != h.snapshot.State ||
				previous.Emotion != h.snapshot.Emotion ||
				previous.Bubble != h.snapshot.Bubble
			if runtimeChanged && h.settingsVisible() {
				h.updateRuntimeSummary()
			}
			if redrawNeeded {
				h.queueDraw()
				h.scheduleNextTick()
			}
		}
	})
}

func (h *DesktopHost) Draw(cr *C.cairo_t, width, height int) {
	h.redrawPending = false
	w := float64(width)
	ht := float64(height)
	size := math.Min(math.Min(w, ht), maxPetDrawSize)
	cx := w * 0.5
	topPadding := math.Max(8, (ht-size)*0.5)
	cy := topPadding + size*0.54
	if h.layerOverlay {
		h.petSize = size
		h.updateInputRegion()
	}
	bodyRadius := size * 0.35

	C.cairo_set_operator(cr, C.CAIRO_OPERATOR_CLEAR)
	C.cairo_paint(cr)
	C.cairo_set_operator(cr, C.CAIRO_OPERATOR_OVER)

	squash := h.press
	if h.drawSprite(cr, cx, cy, w, ht, bodyRadius, size) {
		if h.press > 0 {
			drawPressFeedback(cr, h.pressX, h.pressY, h.press)
		}
		return
	}
	drawShadow(cr, cx, ht*0.82, bodyRadius*(1.0+squash*0.08), size*0.045)
	drawTail(cr, cx+bodyRadius*0.82, cy-bodyRadius*0.08, size*0.075, h.phase)
	drawEar(cr, cx-bodyRadius*0.43, cy-bodyRadius*0.86, size*0.085, h.phase)
	drawEar(cr, cx+bodyRadius*0.43, cy-bodyRadius*0.86, size*0.085, -h.phase)
	drawBody(cr, cx, cy, bodyRadius, squash, paletteForSnapshot(h.snapshot))
	drawFace(cr, cx, cy-bodyRadius*0.06, bodyRadius, squash)
	if h.press > 0 {
		drawPressFeedback(cr, h.pressX, h.pressY, h.press)
	}
}

func (h *DesktopHost) advanceAnimation(elapsed float64) {
	sprite := h.snapshot.Sprite
	if sprite != h.currentSprite {
		h.currentSprite = sprite
		h.animationElapsed = 0
		h.animationFrame = 0
		return
	}
	frames := spriteFrameCount(sprite)
	if frames <= 1 {
		h.animationFrame = 0
		h.animationElapsed = 0
		return
	}
	h.animationElapsed += elapsed
	frameDuration := spriteFrameDuration(sprite)
	for h.animationElapsed >= frameDuration {
		h.animationElapsed -= frameDuration
		h.animationFrame = (h.animationFrame + 1) % frames
	}
}

func (h *DesktopHost) drawSprite(cr *C.cairo_t, cx, cy, width, height, bodyRadius, size float64) bool {
	if h.drawSpriteSheet(cr, cx, cy, size) {
		return true
	}
	pixbuf := h.cachedSprite(string(h.snapshot.Sprite))
	if pixbuf == nil {
		return false
	}
	spriteSize := bodyRadius * 2.35
	left := cx - spriteSize*0.5
	top := cy - spriteSize*0.60
	return C.gpet_draw_cached_pixbuf(cr, pixbuf, C.double(left), C.double(top), C.double(spriteSize), C.double(spriteSize)) == C.TRUE
}

func (h *DesktopHost) drawSpriteSheet(cr *C.cairo_t, cx, cy, size float64) bool {
	h.spriteMu.Lock()
	frames := h.sheetFrames[string(h.snapshot.Sprite)]
	h.spriteMu.Unlock()
	if len(frames) == 0 {
		return false
	}
	spriteW := 192
	spriteH := 208
	frame := h.animationFrame % len(frames)
	scale := size / math.Max(float64(spriteW), float64(spriteH))
	drawW := float64(spriteW) * scale
	drawH := float64(spriteH) * scale
	left := cx - drawW*0.5
	top := cy - drawH*0.5
	return C.gpet_draw_cached_pixbuf(cr, frames[frame], C.double(left), C.double(top), C.double(drawW), C.double(drawH)) == C.TRUE
}

func (h *DesktopHost) cachedSprite(name string) *C.GdkPixbuf {
	h.spriteMu.Lock()
	defer h.spriteMu.Unlock()
	return h.spriteCache[name]
}

func (h *DesktopHost) prepareSpriteFrames() error {
	sheetFrames := h.loadSpriteSheetFrames()
	spriteCache := h.loadSpriteCache()

	h.spriteMu.Lock()
	oldSpriteCache := h.spriteCache
	oldSheetFrames := h.sheetFrames
	h.spriteCache = spriteCache
	h.sheetFrames = sheetFrames
	h.spriteMu.Unlock()

	unrefSpriteCache(oldSpriteCache)
	unrefSheetFrames(oldSheetFrames)
	return nil
}

func (h *DesktopHost) loadSpriteSheetFrames() map[string][]*C.GdkPixbuf {
	data, err := h.app.SpriteSheet()
	if err != nil || len(data) == 0 {
		return nil
	}
	pixbuf := C.gpet_load_pixbuf_bytes((*C.uchar)(unsafe.Pointer(&data[0])), C.gsize(len(data)))
	if pixbuf == nil {
		return nil
	}
	defer C.gpet_unref_pixbuf(pixbuf)

	frames := make(map[string][]*C.GdkPixbuf)
	for _, name := range spriteNames() {
		row, ok := spriteSheetRow(name)
		if !ok {
			continue
		}
		rowFrames := spriteFrameCount(contracts.SpriteAction(name))
		for frame := 0; frame < rowFrames; frame++ {
			sub := C.gpet_pixbuf_sub_frame(
				pixbuf,
				C.int(frame*192),
				C.int(row*208),
				C.int(192),
				C.int(208),
			)
			if sub != nil {
				frames[name] = append(frames[name], sub)
			}
		}
	}
	if len(frames) == 0 {
		return nil
	}
	return frames
}

func (h *DesktopHost) loadSpriteCache() map[string]*C.GdkPixbuf {
	sprites := make(map[string]*C.GdkPixbuf)
	for _, name := range spriteNames() {
		path := h.app.SpritePath(name)
		if path == "" {
			continue
		}
		cPath := cString(path)
		pixbuf := C.gpet_load_pixbuf(cPath)
		freeCString(cPath)
		if pixbuf != nil {
			sprites[name] = pixbuf
		}
	}
	if len(sprites) == 0 {
		return nil
	}
	return sprites
}

func (h *DesktopHost) clearSpriteCache() {
	h.spriteMu.Lock()
	spriteCache := h.spriteCache
	sheetFrames := h.sheetFrames
	h.spriteCache = nil
	h.sheetFrames = nil
	h.spriteMu.Unlock()
	unrefSpriteCache(spriteCache)
	unrefSheetFrames(sheetFrames)
}

func unrefSpriteCache(cache map[string]*C.GdkPixbuf) {
	for _, pixbuf := range cache {
		C.gpet_unref_pixbuf(pixbuf)
	}
}

func unrefSheetFrames(frames map[string][]*C.GdkPixbuf) {
	for _, row := range frames {
		for _, pixbuf := range row {
			C.gpet_unref_pixbuf(pixbuf)
		}
	}
}

func spriteNames() []string {
	return []string{
		"idle",
		"run_right",
		"run_left",
		"waving",
		"jumping",
		"failed",
		"waiting",
		"running",
		"review",
	}
}

func spriteFrameCount(name contracts.SpriteAction) int {
	switch name {
	case contracts.SpriteIdle:
		return 6
	case contracts.SpriteRunRight, contracts.SpriteRunLeft, contracts.SpriteFailed:
		return 8
	case contracts.SpriteWaving:
		return 4
	case contracts.SpriteJumping:
		return 5
	case contracts.SpriteWaiting, contracts.SpriteRunning, contracts.SpriteReview:
		return 6
	default:
		return 1
	}
}

func spriteFrameDuration(name contracts.SpriteAction) float64 {
	switch name {
	case contracts.SpriteIdle:
		return 0.5
	case contracts.SpriteWaiting, contracts.SpriteReview:
		return 1.0 / 3.0
	default:
		return 1.0 / 5.0
	}
}

func spriteSheetRow(name string) (int, bool) {
	switch name {
	case "idle":
		return 0, true
	case "run_right":
		return 1, true
	case "run_left":
		return 2, true
	case "waving":
		return 3, true
	case "jumping":
		return 4, true
	case "failed":
		return 5, true
	case "waiting":
		return 6, true
	case "running":
		return 7, true
	case "review":
		return 8, true
	default:
		return 0, false
	}
}

func (h *DesktopHost) buildMenuPopover() *C.GtkWidget {
	popover := C.gtk_popover_new()
	C.gtk_widget_add_css_class(popover, cString("gpet-menu"))
	box := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 6)
	openBtn := newButton("打开设置")
	reloadBtn := newButton("重新加载宠物包")
	quitBtn := newButton("退出")

	connectClicked(openBtn, h.openSettingsClicked)
	connectClicked(reloadBtn, h.reloadPackClicked)
	connectClicked(quitBtn, h.quitClicked)

	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(box)), openBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(box)), reloadBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(box)), quitBtn)
	C.gtk_popover_set_child((*C.GtkPopover)(unsafe.Pointer(popover)), box)
	return popover
}

func (h *DesktopHost) buildBubblePopover() *C.GtkWidget {
	popover := C.gpet_bubble_popover_new()
	card := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 0)
	C.gtk_widget_add_css_class(card, cString("gpet-bubble"))
	h.bubbleLabel = C.gpet_bubble_label_new()
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(card)), h.bubbleLabel)
	C.gtk_popover_set_child((*C.GtkPopover)(unsafe.Pointer(popover)), card)
	return popover
}

func (h *DesktopHost) syncBubblePopover() {
	if h.closed || h.bubblePopover == nil || h.area == nil {
		return
	}
	if !h.snapshot.Bubble.Visible || h.snapshot.Bubble.Text == "" {
		C.gpet_hide_popover((*C.GtkPopover)(unsafe.Pointer(h.bubblePopover)))
		return
	}

	setLabelText(h.bubbleLabel, trimBubbleText(h.snapshot.Bubble.Text))
	rect := C.GdkRectangle{
		x:      C.int(h.config.Width/2 - 1),
		y:      16,
		width:  2,
		height: 2,
	}
	if h.layerOverlay && h.petSize > 0 {
		rect.x = C.int(overlayWindowWidth/2 - 1)
		rect.y = C.int(math.Round((float64(overlayWindowHeight)-h.petSize)*0.5 + h.petSize*0.05))
	}
	C.gtk_popover_set_pointing_to((*C.GtkPopover)(unsafe.Pointer(h.bubblePopover)), &rect)
	C.gpet_popover_set_offset((*C.GtkPopover)(unsafe.Pointer(h.bubblePopover)), 0, -8)
	C.gpet_show_popover((*C.GtkPopover)(unsafe.Pointer(h.bubblePopover)))
}

func (h *DesktopHost) buildSettingsWindow() *C.GtkWidget {
	window := C.gpet_settings_window_new(h.gtkApp)

	root := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 12)
	C.gtk_widget_set_margin_top(root, 18)
	C.gtk_widget_set_margin_bottom(root, 18)
	C.gtk_widget_set_margin_start(root, 18)
	C.gtk_widget_set_margin_end(root, 18)

	card := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 10)
	C.gtk_widget_add_css_class(card, cString("gpet-card"))

	h.hostEntry = newEntry()
	h.portEntry = newEntry()
	h.tokenEntry = newEntry()
	h.packEntry = newEntry()
	h.alwaysOnTop = C.gtk_check_button_new_with_label(cString("宠物窗口置顶"))
	h.summaryLabel = C.gtk_label_new(nil)
	h.stateLabel = C.gtk_label_new(nil)
	h.statusLabel = C.gtk_label_new(nil)

	appendLabeledField(card, "MCP 监听地址", h.hostEntry)
	appendLabeledField(card, "端口", h.portEntry)
	appendLabeledField(card, "Token", h.tokenEntry)
	appendLabeledField(card, "宠物包路径", h.packEntry)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(card)), h.alwaysOnTop)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(card)), h.summaryLabel)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(card)), h.stateLabel)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(card)), h.statusLabel)

	actions := C.gtk_box_new(C.GTK_ORIENTATION_HORIZONTAL, 8)
	saveBtn := newButton("保存设置")
	reloadBtn := newButton("重新加载宠物包")
	copyBtn := newButton("复制 Token")
	regenBtn := newButton("重新生成 Token")
	closeBtn := newButton("关闭")
	connectClicked(saveBtn, h.saveSettingsClicked)
	connectClicked(reloadBtn, h.reloadPackClicked)
	connectClicked(copyBtn, h.copyTokenClicked)
	connectClicked(regenBtn, h.regenerateTokenClicked)
	connectClicked(closeBtn, h.closeSettingsClicked)

	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(actions)), copyBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(actions)), regenBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(actions)), reloadBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(actions)), saveBtn)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(actions)), closeBtn)

	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(root)), card)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(root)), actions)
	C.gtk_window_set_child((*C.GtkWindow)(unsafe.Pointer(window)), root)
	return window
}

func (h *DesktopHost) openSettings() {
	if h.closed || h.settingsWindow == nil {
		return
	}
	C.gtk_window_present((*C.GtkWindow)(unsafe.Pointer(h.settingsWindow)))
	h.applySettingsSummary(h.app.SettingsSummary())
}

func (h *DesktopHost) applySettingsSummary(summary SettingsSummary) {
	if h.closed || h.summaryLabel == nil || h.stateLabel == nil || h.statusLabel == nil {
		return
	}
	setEntryText(h.hostEntry, summary.MCPHost)
	setEntryText(h.portEntry, strconv.Itoa(summary.MCPPort))
	setEntryText(h.tokenEntry, summary.MCPToken)
	if summary.PetPackPath == "内置默认宠物包" {
		setEntryText(h.packEntry, "")
	} else {
		setEntryText(h.packEntry, summary.PetPackPath)
	}
	C.gtk_check_button_set_active((*C.GtkCheckButton)(unsafe.Pointer(h.alwaysOnTop)), cBool(summary.AlwaysOnTop))
	setLabelText(h.summaryLabel, "当前宠物包: "+summary.PetPackPath+"\nMCP: "+summary.MCPHost+":"+strconv.Itoa(summary.MCPPort))
	h.updateRuntimeSummary()
}

func (h *DesktopHost) settingsVisible() bool {
	return h.settingsWindow != nil && C.gtk_widget_get_visible(h.settingsWindow) == C.TRUE
}

func (h *DesktopHost) saveSettings() error {
	host := entryText(h.hostEntry)
	if host == "" {
		return errors.New("MCP 监听地址不能为空")
	}
	port, err := strconv.Atoi(entryText(h.portEntry))
	if err != nil || port < 1024 || port > 65535 {
		return errors.New("端口必须在 1024 到 65535 之间")
	}
	summary, err := h.app.SaveSettings(SaveSettingsRequest{
		PetPackPath: entryText(h.packEntry),
		MCPHost:     host,
		MCPPort:     port,
		MCPToken:    entryText(h.tokenEntry),
		AlwaysOnTop: goBool(C.gtk_check_button_get_active((*C.GtkCheckButton)(unsafe.Pointer(h.alwaysOnTop)))),
	})
	if err != nil {
		return err
	}
	h.applySettingsSummary(summary)
	setLabelText(h.statusLabel, "设置已保存，MCP 服务已按新配置重启")
	return nil
}

func (h *DesktopHost) regenerateToken() error {
	summary, err := h.app.SaveSettings(SaveSettingsRequest{
		PetPackPath: entryText(h.packEntry),
		MCPHost:     entryText(h.hostEntry),
		MCPPort:     mustAtoi(entryText(h.portEntry)),
		AlwaysOnTop: goBool(C.gtk_check_button_get_active((*C.GtkCheckButton)(unsafe.Pointer(h.alwaysOnTop)))),
		Regenerate:  true,
	})
	if err != nil {
		return err
	}
	h.applySettingsSummary(summary)
	setLabelText(h.statusLabel, "Token 已重新生成，旧 Token 已失效")
	return nil
}

func (h *DesktopHost) reloadPetPack() error {
	summary, err := h.app.ReloadPetPack()
	if err != nil {
		return err
	}
	if err := h.prepareSpriteFrames(); err != nil {
		log.Printf("sprite cache warning: %v", err)
	}
	h.applySettingsSummary(summary)
	setLabelText(h.statusLabel, "宠物包已重新加载")
	return nil
}

func (h *DesktopHost) copyToken() {
	display := C.gdk_display_get_default()
	if display == nil {
		setLabelText(h.statusLabel, "剪贴板不可用")
		return
	}
	clipboard := C.gdk_display_get_clipboard(display)
	token := cString(h.app.Token())
	defer freeCString(token)
	C.gdk_clipboard_set_text(clipboard, token)
	setLabelText(h.statusLabel, "Token 已复制")
}

func (h *DesktopHost) updateRuntimeSummary() {
	snapshot := h.app.Snapshot()
	stateText := "当前状态: " + string(snapshot.State) +
		"\n情绪: " + string(snapshot.Emotion) +
		"\n队列深度: " + strconv.Itoa(snapshot.QueueDepth)
	if h.tray != nil {
		stateText += "\n托盘: 已启用"
	} else {
		stateText += "\n托盘: 未启用，使用右键菜单"
	}
	if snapshot.Task.Status != contracts.TaskStatusNone {
		stateText += "\n任务: " + string(snapshot.Task.Status) + " / " + snapshot.Task.Label
	}
	setLabelText(h.stateLabel, stateText)
}

func (h *DesktopHost) openSettingsClicked() {
	h.openSettings()
}

func (h *DesktopHost) reloadPackClicked() {
	if err := h.reloadPetPack(); err != nil {
		setLabelText(h.statusLabel, err.Error())
	}
}

func (h *DesktopHost) saveSettingsClicked() {
	if err := h.saveSettings(); err != nil {
		setLabelText(h.statusLabel, err.Error())
	}
}

func (h *DesktopHost) copyTokenClicked() {
	h.copyToken()
}

func (h *DesktopHost) regenerateTokenClicked() {
	if err := h.regenerateToken(); err != nil {
		setLabelText(h.statusLabel, err.Error())
	}
}

func (h *DesktopHost) closeSettingsClicked() {
	h.hideSettings()
}

func (h *DesktopHost) quitClicked() {
	C.gtk_window_close((*C.GtkWindow)(unsafe.Pointer(h.window)))
}

func (h *DesktopHost) hideSettings() {
	if h.closed || h.settingsWindow == nil {
		return
	}
	C.gtk_widget_set_visible(h.settingsWindow, C.FALSE)
}

func (h *DesktopHost) enqueueMainThread(fn func()) {
	if fn == nil || h.closed {
		return
	}
	select {
	case h.mainThread <- fn:
		h.scheduleMainThreadWake()
	default:
		log.Printf("drop main-thread task: queue full")
	}
}

func (h *DesktopHost) drainMainThread() {
	h.clearMainThreadWake()
	for {
		select {
		case fn := <-h.mainThread:
			if fn != nil {
				fn()
			}
		default:
			return
		}
	}
}

func newButton(label string) *C.GtkWidget {
	cLabel := cString(label)
	defer freeCString(cLabel)
	return C.gtk_button_new_with_label(cLabel)
}

func newEntry() *C.GtkWidget {
	return C.gtk_entry_new()
}

func appendLabeledField(parent *C.GtkWidget, label string, field *C.GtkWidget) {
	cLabel := cString(label)
	defer freeCString(cLabel)
	box := C.gtk_box_new(C.GTK_ORIENTATION_VERTICAL, 4)
	lbl := C.gtk_label_new(cLabel)
	C.gtk_label_set_xalign((*C.GtkLabel)(unsafe.Pointer(lbl)), 0)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(box)), lbl)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(box)), field)
	C.gtk_box_append((*C.GtkBox)(unsafe.Pointer(parent)), box)
}

func connectClicked(button *C.GtkWidget, fn func()) {
	clickHandlers = append(clickHandlers, fn)
	index := len(clickHandlers) - 1
	C.g_signal_connect_data(
		C.gpointer(button),
		cString("clicked"),
		C.GCallback(C.gpetButtonClicked),
		C.gpointer(uintptr(index)),
		nil,
		0,
	)
}

func mustAtoi(text string) int {
	value, err := strconv.Atoi(text)
	if err != nil {
		return 0
	}
	return value
}

var clickHandlers []func()

func cString(s string) *C.char {
	return C.CString(s)
}

func freeCString(s *C.char) {
	C.free(unsafe.Pointer(s))
}

func setEntryText(entry *C.GtkWidget, value string) {
	cValue := cString(value)
	defer freeCString(cValue)
	C.gtk_editable_set_text((*C.GtkEditable)(unsafe.Pointer(entry)), cValue)
}

func entryText(entry *C.GtkWidget) string {
	return C.GoString(C.gtk_editable_get_text((*C.GtkEditable)(unsafe.Pointer(entry))))
}

func setLabelText(label *C.GtkWidget, value string) {
	if label == nil {
		return
	}
	cValue := cString(value)
	defer freeCString(cValue)
	C.gtk_label_set_text((*C.GtkLabel)(unsafe.Pointer(label)), cValue)
}

func cBool(v bool) C.gboolean {
	if v {
		return C.TRUE
	}
	return C.FALSE
}

func goBool(v C.gboolean) bool {
	return v != C.FALSE
}

func paletteForSnapshot(snapshot contracts.RuntimeSnapshot) [3][4]float64 {
	switch snapshot.Sprite {
	case contracts.SpriteJumping:
		return [3][4]float64{{0.96, 0.79, 0.36, 1}, {0.91, 0.52, 0.31, 1}, {0.85, 0.35, 0.31, 1}}
	case contracts.SpriteRunning:
		return [3][4]float64{{0.82, 0.70, 0.36, 1}, {0.66, 0.51, 0.32, 1}, {0.38, 0.41, 0.36, 1}}
	case contracts.SpriteFailed:
		return [3][4]float64{{0.87, 0.40, 0.36, 1}, {0.74, 0.24, 0.20, 1}, {0.43, 0.20, 0.19, 1}}
	default:
		return [3][4]float64{{0.96, 0.74, 0.48, 1}, {0.95, 0.71, 0.45, 1}, {0.70, 0.38, 0.26, 1}}
	}
}

func bubbleColorForSnapshot(snapshot contracts.RuntimeSnapshot) [4]float64 {
	switch snapshot.State {
	case contracts.SpriteFailed:
		return [4]float64{0.96, 0.91, 0.90, 0.95}
	case contracts.SpriteRunning:
		return [4]float64{0.97, 0.95, 0.88, 0.95}
	default:
		return [4]float64{1, 1, 1, 0.92}
	}
}

func trimBubbleText(text string) string {
	return text
}

//export gpetActivate
func gpetActivate(app *C.GtkApplication, userData C.gpointer) {
	host := hostFromUserData(userData)
	host.Activate(app)
}

//export gpetButtonClicked
func gpetButtonClicked(_ *C.GtkButton, userData C.gpointer) {
	index := int(uintptr(userData))
	if index >= 0 && index < len(clickHandlers) {
		clickHandlers[index]()
	}
}

//export gpetDraw
func gpetDraw(area *C.GtkDrawingArea, cr *C.cairo_t, width, height C.int, userData C.gpointer) {
	_ = area
	host := hostFromUserData(userData)
	host.Draw(cr, int(width), int(height))
}

//export gpetTick
func gpetTick(userData C.gpointer) C.gboolean {
	host := hostFromUserData(userData)
	host.Tick()
	return C.G_SOURCE_REMOVE
}

//export gpetMainThreadWake
func gpetMainThreadWake(userData C.gpointer) C.gboolean {
	host := hostFromUserData(userData)
	if host.closed {
		host.clearMainThreadWake()
		return C.G_SOURCE_REMOVE
	}
	host.drainMainThread()
	return C.G_SOURCE_REMOVE
}

//export gpetPrimaryPressed
func gpetPrimaryPressed(gesture *C.GtkGestureClick, nPress C.int, x, y C.double, userData C.gpointer) {
	_ = gesture
	_ = nPress
	host := hostFromUserData(userData)
	host.OnPrimaryPress(float64(x), float64(y))
}

//export gpetPrimaryReleased
func gpetPrimaryReleased(gesture *C.GtkGestureClick, nPress C.int, x, y C.double, userData C.gpointer) {
	_ = gesture
	_ = nPress
	host := hostFromUserData(userData)
	host.OnPrimaryRelease(float64(x), float64(y))
}

//export gpetSecondaryPressed
func gpetSecondaryPressed(gesture *C.GtkGestureClick, nPress C.int, x, y C.double, userData C.gpointer) {
	_ = gesture
	_ = nPress
	_ = x
	_ = y
	host := hostFromUserData(userData)
	host.OnSecondaryPress(float64(x), float64(y))
}

//export gpetDragBegin
func gpetDragBegin(gesture *C.GtkGestureDrag, startX, startY C.double, userData C.gpointer) {
	host := hostFromUserData(userData)
	host.OnDragBegin(float64(startX), float64(startY), gesture)
}

//export gpetDragUpdate
func gpetDragUpdate(gesture *C.GtkGestureDrag, offsetX, offsetY C.double, userData C.gpointer) {
	_ = gesture
	host := hostFromUserData(userData)
	host.OnDragUpdate(float64(offsetX), float64(offsetY))
}

//export gpetDragEnd
func gpetDragEnd(gesture *C.GtkGestureDrag, offsetX, offsetY C.double, userData C.gpointer) {
	_ = gesture
	host := hostFromUserData(userData)
	host.OnDragEnd(float64(offsetX), float64(offsetY))
}

//export gpetHostShutdown
func gpetHostShutdown(window *C.GtkWindow, userData C.gpointer) C.gboolean {
	_ = window
	host := hostFromUserData(userData)
	if host.Shutdown() {
		return C.TRUE
	}
	return C.FALSE
}

//export gpetSettingsClose
func gpetSettingsClose(window *C.GtkWindow, userData C.gpointer) C.gboolean {
	_ = window
	host := hostFromUserData(userData)
	host.hideSettings()
	return C.TRUE
}
