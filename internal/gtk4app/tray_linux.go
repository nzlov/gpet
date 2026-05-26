//go:build linux && cgo

package gtk4app

import (
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	trayItemPath = dbus.ObjectPath("/StatusNotifierItem")
	trayMenuPath = dbus.ObjectPath("/StatusNotifierMenu")
)

type trayMenuLayout struct {
	V0 int32
	V1 map[string]dbus.Variant
	V2 []dbus.Variant
}

type trayHandle struct {
	host *DesktopHost

	conn      *dbus.Conn
	props     *prop.Properties
	menuProps *prop.Properties
	quit      chan struct{}

	menuVersion atomic.Uint32

	mu    sync.RWMutex
	items map[int32]*trayMenuLayout
}

func newTrayHandle(host *DesktopHost) *trayHandle {
	return &trayHandle{
		host:  host,
		quit:  make(chan struct{}),
		items: map[int32]*trayMenuLayout{},
	}
}

func (t *trayHandle) Start() error {
	conn, err := dbus.SessionBus()
	if err != nil {
		return err
	}
	t.conn = conn
	t.menuVersion.Store(1)
	t.rebuildMenu()

	if err := conn.Export(t, trayItemPath, "org.kde.StatusNotifierItem"); err != nil {
		return err
	}
	if err := conn.Export(t, trayMenuPath, "com.canonical.dbusmenu"); err != nil {
		return err
	}

	props, err := prop.Export(conn, trayItemPath, t.createItemProps())
	if err != nil {
		return err
	}
	menuProps, err := prop.Export(conn, trayMenuPath, t.createMenuProps())
	if err != nil {
		return err
	}
	t.props = props
	t.menuProps = menuProps

	itemNode := introspect.Node{
		Name: string(trayItemPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name: "org.kde.StatusNotifierItem",
				Methods: []introspect.Method{
					{Name: "ContextMenu", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "Activate", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "SecondaryActivate", Args: []introspect.Arg{{Name: "x", Type: "i", Direction: "in"}, {Name: "y", Type: "i", Direction: "in"}}},
					{Name: "Scroll", Args: []introspect.Arg{{Name: "delta", Type: "i", Direction: "in"}, {Name: "orientation", Type: "s", Direction: "in"}}},
				},
				Signals: []introspect.Signal{
					{Name: "NewTitle"},
					{Name: "NewMenu"},
				},
				Properties: []introspect.Property{
					{Name: "Category", Type: "s", Access: "read"},
					{Name: "Id", Type: "s", Access: "read"},
					{Name: "Title", Type: "s", Access: "read"},
					{Name: "Status", Type: "s", Access: "read"},
					{Name: "WindowId", Type: "i", Access: "read"},
					{Name: "IconThemePath", Type: "s", Access: "read"},
					{Name: "Menu", Type: "o", Access: "read"},
					{Name: "ItemIsMenu", Type: "b", Access: "read"},
					{Name: "IconName", Type: "s", Access: "read"},
					{Name: "ToolTip", Type: "(sa(iiay)ss)", Access: "read"},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(&itemNode), trayItemPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}

	menuNode := introspect.Node{
		Name: string(trayMenuPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{
				Name: "com.canonical.dbusmenu",
				Methods: []introspect.Method{
					{Name: "GetLayout", Args: []introspect.Arg{{Name: "parentId", Type: "i", Direction: "in"}, {Name: "recursionDepth", Type: "i", Direction: "in"}, {Name: "propertyNames", Type: "as", Direction: "in"}, {Name: "revision", Type: "u", Direction: "out"}, {Name: "layout", Type: "(ia{sv}av)", Direction: "out"}}},
					{Name: "GetGroupProperties", Args: []introspect.Arg{{Name: "ids", Type: "ai", Direction: "in"}, {Name: "propertyNames", Type: "as", Direction: "in"}, {Name: "properties", Type: "a(ia{sv})", Direction: "out"}}},
					{Name: "GetProperty", Args: []introspect.Arg{{Name: "id", Type: "i", Direction: "in"}, {Name: "name", Type: "s", Direction: "in"}, {Name: "value", Type: "v", Direction: "out"}}},
					{Name: "Event", Args: []introspect.Arg{{Name: "id", Type: "i", Direction: "in"}, {Name: "eventId", Type: "s", Direction: "in"}, {Name: "data", Type: "v", Direction: "in"}, {Name: "timestamp", Type: "u", Direction: "in"}}},
					{Name: "EventGroup", Args: []introspect.Arg{{Name: "events", Type: "a(isvu)", Direction: "in"}, {Name: "idErrors", Type: "ai", Direction: "out"}}},
					{Name: "AboutToShow", Args: []introspect.Arg{{Name: "id", Type: "i", Direction: "in"}, {Name: "needUpdate", Type: "b", Direction: "out"}}},
					{Name: "AboutToShowGroup", Args: []introspect.Arg{{Name: "ids", Type: "ai", Direction: "in"}, {Name: "updatesNeeded", Type: "ai", Direction: "out"}, {Name: "idErrors", Type: "ai", Direction: "out"}}},
				},
				Signals: []introspect.Signal{
					{Name: "LayoutUpdated", Args: []introspect.Arg{{Name: "revision", Type: "u", Direction: "out"}, {Name: "parent", Type: "i", Direction: "out"}}},
				},
				Properties: []introspect.Property{
					{Name: "Version", Type: "u", Access: "read"},
					{Name: "TextDirection", Type: "s", Access: "read"},
					{Name: "Status", Type: "s", Access: "read"},
					{Name: "IconThemePath", Type: "as", Access: "read"},
				},
			},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(&menuNode), trayMenuPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}

	name := fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid())
	if _, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		return err
	}
	if err := t.register(name); err != nil {
		return err
	}
	return nil
}

func (t *trayHandle) register(name string) error {
	obj := t.conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher")
	if call := obj.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, name); call.Err == nil {
		return nil
	}
	if call := obj.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, string(trayItemPath)); call.Err == nil {
		return nil
	}
	if call := obj.Call("org.kde.StatusNotifierWatcher.RegisterStatusNotifierItem", 0, trayItemPath); call.Err != nil {
		return call.Err
	}
	return nil
}

func (t *trayHandle) Close() {
	if t == nil {
		return
	}
	select {
	case <-t.quit:
	default:
		close(t.quit)
	}
	if t.conn != nil {
		_ = t.conn.Export(nil, trayItemPath, "org.kde.StatusNotifierItem")
		_ = t.conn.Export(nil, trayMenuPath, "com.canonical.dbusmenu")
		t.conn.Close()
		t.conn = nil
	}
}

func (t *trayHandle) ContextMenu(x int32, y int32) *dbus.Error { return nil }

func (t *trayHandle) Activate(x int32, y int32) *dbus.Error {
	t.host.enqueueMainThread(func() {
		t.host.openSettings()
	})
	return nil
}

func (t *trayHandle) SecondaryActivate(x int32, y int32) *dbus.Error {
	t.host.enqueueMainThread(func() {
		t.host.openSettings()
	})
	return nil
}

func (t *trayHandle) Scroll(delta int32, orientation string) *dbus.Error { return nil }

func (t *trayHandle) GetLayout(parentID int32, recursionDepth int32, propertyNames []string) (uint32, trayMenuLayout, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	item, ok := t.items[parentID]
	if !ok {
		return t.menuVersion.Load(), trayMenuLayout{}, nil
	}
	return t.menuVersion.Load(), cloneTrayLayout(item), nil
}

func (t *trayHandle) GetGroupProperties(ids []int32, propertyNames []string) ([]struct {
	V0 int32
	V1 map[string]dbus.Variant
}, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var properties []struct {
		V0 int32
		V1 map[string]dbus.Variant
	}
	for _, id := range ids {
		if item, ok := t.items[id]; ok {
			properties = append(properties, struct {
				V0 int32
				V1 map[string]dbus.Variant
			}{
				V0: item.V0,
				V1: cloneTrayProps(item.V1),
			})
		}
	}
	return properties, nil
}

func (t *trayHandle) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if item, ok := t.items[id]; ok {
		if value, ok := item.V1[name]; ok {
			return value, nil
		}
	}
	return dbus.MakeVariant(""), nil
}

func (t *trayHandle) Event(id int32, eventID string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if eventID != "clicked" {
		return nil
	}
	switch id {
	case 1:
		t.host.enqueueMainThread(func() { t.host.openSettings() })
	case 2:
		t.host.enqueueMainThread(func() { t.host.quitClicked() })
	}
	return nil
}

func (t *trayHandle) EventGroup(events []struct {
	V0 int32
	V1 string
	V2 dbus.Variant
	V3 uint32
}) ([]int32, *dbus.Error) {
	for _, event := range events {
		_ = t.Event(event.V0, event.V1, event.V2, event.V3)
	}
	return nil, nil
}

func (t *trayHandle) AboutToShow(id int32) (bool, *dbus.Error) { return false, nil }

func (t *trayHandle) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	return nil, nil, nil
}

func (t *trayHandle) createItemProps() map[string]map[string]*prop.Prop {
	return map[string]map[string]*prop.Prop{
		"org.kde.StatusNotifierItem": {
			"Category":      {Value: "ApplicationStatus", Emit: prop.EmitTrue},
			"Id":            {Value: "gpet", Emit: prop.EmitTrue},
			"Title":         {Value: "gpet", Emit: prop.EmitTrue},
			"Status":        {Value: "Active", Emit: prop.EmitTrue},
			"WindowId":      {Value: int32(0), Emit: prop.EmitTrue},
			"IconThemePath": {Value: "", Emit: prop.EmitTrue},
			"Menu":          {Value: trayMenuPath, Emit: prop.EmitTrue},
			"ItemIsMenu":    {Value: false, Emit: prop.EmitTrue},
			"IconName":      {Value: "face-smile", Emit: prop.EmitTrue},
			"ToolTip":       {Value: struct {
				V0 string
				V1 []struct {
					V0 int32
					V1 int32
					V2 []byte
				}
				V2 string
				V3 string
			}{V0: "", V1: nil, V2: "gpet", V3: "gpet"}, Emit: prop.EmitTrue},
		},
	}
}

func (t *trayHandle) createMenuProps() map[string]map[string]*prop.Prop {
	return map[string]map[string]*prop.Prop{
		"com.canonical.dbusmenu": {
			"Version":       {Value: t.menuVersion.Load(), Emit: prop.EmitTrue},
			"TextDirection": {Value: "ltr", Emit: prop.EmitTrue},
			"Status":        {Value: "normal", Emit: prop.EmitTrue},
			"IconThemePath": {Value: []string{}, Emit: prop.EmitTrue},
		},
	}
}

func (t *trayHandle) rebuildMenu() {
	t.mu.Lock()
	defer t.mu.Unlock()
	root := &trayMenuLayout{
		V0: 0,
		V1: map[string]dbus.Variant{},
	}
	openItem := &trayMenuLayout{
		V0: 1,
		V1: map[string]dbus.Variant{
			"label":   dbus.MakeVariant("打开设置"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
	}
	quitItem := &trayMenuLayout{
		V0: 2,
		V1: map[string]dbus.Variant{
			"label":   dbus.MakeVariant("退出"),
			"enabled": dbus.MakeVariant(true),
			"visible": dbus.MakeVariant(true),
		},
	}
	root.V2 = []dbus.Variant{
		dbus.MakeVariant(openItem),
		dbus.MakeVariant(quitItem),
	}
	t.items = map[int32]*trayMenuLayout{
		0: root,
		1: openItem,
		2: quitItem,
	}
}

func cloneTrayLayout(src *trayMenuLayout) trayMenuLayout {
	out := trayMenuLayout{
		V0: src.V0,
		V1: cloneTrayProps(src.V1),
		V2: make([]dbus.Variant, 0, len(src.V2)),
	}
	for _, child := range src.V2 {
		if nested, ok := child.Value().(*trayMenuLayout); ok {
			copyChild := cloneTrayLayout(nested)
			out.V2 = append(out.V2, dbus.MakeVariant(&copyChild))
			continue
		}
		out.V2 = append(out.V2, child)
	}
	return out
}

func cloneTrayProps(src map[string]dbus.Variant) map[string]dbus.Variant {
	out := make(map[string]dbus.Variant, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func (h *DesktopHost) startTray() {
	tray := newTrayHandle(h)
	if err := tray.Start(); err != nil {
		log.Printf("start tray failed: %v", err)
		setLabelText(h.statusLabel, "托盘启动失败，使用右键菜单")
		return
	}
	h.tray = tray
}
