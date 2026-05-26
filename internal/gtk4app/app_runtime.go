package gtk4app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gpet/internal/contracts"
	"gpet/internal/mcphttp"
	"gpet/internal/petpack"
	gpetruntime "gpet/internal/runtime"
	"gpet/internal/settings"
)

type RuntimeApp struct {
	settingsPath string
	settings     settings.Settings
	petPack      *petpack.Pack

	runtimeMu sync.Mutex
	runtime   *gpetruntime.Runtime

	httpMu     sync.Mutex
	httpServer *http.Server

	onSnapshot func(contracts.RuntimeSnapshot)
}

type SettingsSummary struct {
	PetPackPath     string
	PetPackName     string
	MCPHost         string
	MCPPort         int
	MCPToken        string
	TokenConfigured bool
	AlwaysOnTop     bool
}

type SaveSettingsRequest struct {
	PetPackPath string
	MCPHost     string
	MCPPort     int
	MCPToken    string
	AlwaysOnTop bool
	Regenerate  bool
}

func NewRuntimeApp(settingsPath string, appSettings settings.Settings, pack *petpack.Pack, rt *gpetruntime.Runtime) *RuntimeApp {
	return &RuntimeApp{
		settingsPath: settingsPath,
		settings:     appSettings,
		petPack:      pack,
		runtime:      rt,
	}
}

func (a *RuntimeApp) SetSnapshotSink(fn func(contracts.RuntimeSnapshot)) {
	a.onSnapshot = fn
	if fn != nil {
		fn(a.Snapshot())
	}
}

func (a *RuntimeApp) Ready() contracts.RuntimeSnapshot {
	a.runtimeMu.Lock()
	snapshot := a.runtime.Ready()
	a.runtimeMu.Unlock()

	a.emitSnapshot(snapshot)
	return snapshot
}

func (a *RuntimeApp) Step() contracts.RuntimeSnapshot {
	a.runtimeMu.Lock()
	snapshot := a.runtime.Step()
	a.runtimeMu.Unlock()

	a.emitSnapshot(snapshot)
	return snapshot
}

func (a *RuntimeApp) Snapshot() contracts.RuntimeSnapshot {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()
	return a.runtime.Snapshot()
}

func (a *RuntimeApp) Click() (contracts.RuntimeSnapshot, error) {
	return a.enqueueUI(gpetruntime.ActionUIClick, nil)
}

func (a *RuntimeApp) Drag(direction string) (contracts.RuntimeSnapshot, error) {
	return a.enqueueUI(gpetruntime.ActionUIDrag, map[string]any{"direction": direction})
}

func (a *RuntimeApp) PreviewSprite(sprite contracts.SpriteAction, duration time.Duration) (contracts.RuntimeSnapshot, error) {
	return a.enqueueUI(gpetruntime.ActionStatePreview, map[string]any{
		"sprite":     string(sprite),
		"durationMs": int(duration / time.Millisecond),
	})
}

func (a *RuntimeApp) SettingsSummary() SettingsSummary {
	petPackPath := a.settings.PetPackPath
	if petPackPath == "" {
		petPackPath = settings.DefaultPetPackPath
	}

	summary := SettingsSummary{
		PetPackPath:     petPackPath,
		MCPHost:         a.settings.HTTP.Host,
		MCPPort:         a.settings.HTTP.Port,
		MCPToken:        a.settings.HTTP.Token,
		TokenConfigured: a.settings.HTTP.Token != "",
		AlwaysOnTop:     a.settings.UI.AlwaysOnTop,
	}
	if a.petPack != nil {
		summary.PetPackName = a.petPack.Manifest.Name
	}
	return summary
}

func (a *RuntimeApp) Token() string {
	return a.settings.HTTP.Token
}

func (a *RuntimeApp) SaveWindowPosition(x, y int) error {
	a.settings.Window.X = x
	a.settings.Window.Y = y
	if a.settingsPath == "" {
		return nil
	}
	return settings.Save(a.settingsPath, a.settings)
}

func (a *RuntimeApp) ReloadPetPack() (SettingsSummary, error) {
	pack, err := loadConfiguredPetPack(a.settings.PetPackPath)
	if pack != nil {
		a.petPack = pack
	}
	if err != nil {
		return a.SettingsSummary(), err
	}
	return a.SettingsSummary(), nil
}

func (a *RuntimeApp) SaveSettings(request SaveSettingsRequest) (SettingsSummary, error) {
	nextSettings := a.settings
	nextSettings.PetPackPath = strings.TrimSpace(request.PetPackPath)
	if nextSettings.PetPackPath == "" {
		nextSettings.PetPackPath = settings.DefaultPetPackPath
	}
	if strings.TrimSpace(request.MCPHost) != "" {
		nextSettings.HTTP.Host = strings.TrimSpace(request.MCPHost)
	}
	nextSettings.HTTP.Port = request.MCPPort
	if strings.TrimSpace(request.MCPToken) != "" {
		nextSettings.HTTP.Token = strings.TrimSpace(request.MCPToken)
	}
	if request.Regenerate {
		if err := settings.RegenerateToken(&nextSettings); err != nil {
			return a.SettingsSummary(), err
		}
	}
	nextSettings.UI.AlwaysOnTop = request.AlwaysOnTop

	pack, err := petpack.Load(nextSettings.PetPackPath)
	if err != nil {
		return a.SettingsSummary(), err
	}
	a.petPack = pack

	oldHTTP := a.settings.HTTP
	a.settings = nextSettings
	if a.settingsPath != "" {
		if err := settings.Save(a.settingsPath, a.settings); err != nil {
			return a.SettingsSummary(), err
		}
	}
	if oldHTTP != a.settings.HTTP {
		if err := a.restartMCPServer(); err != nil {
			return a.SettingsSummary(), err
		}
	}
	return a.SettingsSummary(), nil
}

func (a *RuntimeApp) Enqueue(message contracts.QueueMessage) error {
	a.runtimeMu.Lock()

	if err := a.runtime.Enqueue(message); err != nil {
		a.runtimeMu.Unlock()
		return err
	}
	if err := a.runtime.ProcessAll(); err != nil {
		a.runtimeMu.Unlock()
		return err
	}
	a.runtimeMu.Unlock()
	return nil
}

func (a *RuntimeApp) Close() {
	a.runtimeMu.Lock()
	a.runtime.Close()
	a.runtimeMu.Unlock()
}

func (a *RuntimeApp) ShutdownMCPServer(ctx context.Context) error {
	a.httpMu.Lock()
	server := a.httpServer
	a.httpServer = nil
	a.httpMu.Unlock()

	if server == nil {
		return nil
	}
	if err := server.Shutdown(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (a *RuntimeApp) StartMCPServer() {
	server := a.newMCPServer()

	a.httpMu.Lock()
	a.httpServer = server
	a.httpMu.Unlock()

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			_, _ = a.enqueueUI(gpetruntime.ActionTaskError, map[string]any{
				"text": fmt.Sprintf("MCP HTTP 启动失败：%s", err),
			})
		}
	}()
}

func (a *RuntimeApp) restartMCPServer() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := a.ShutdownMCPServer(ctx); err != nil {
		return err
	}
	a.StartMCPServer()
	return nil
}

func (a *RuntimeApp) MCPAddress() string {
	return fmt.Sprintf("%s:%d", a.settings.HTTP.Host, a.settings.HTTP.Port)
}

func (a *RuntimeApp) PetPackName() string {
	if a.petPack == nil {
		return ""
	}
	return strings.TrimSpace(a.petPack.Manifest.Name)
}

func (a *RuntimeApp) SpritePath(key string) string {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()

	if a.petPack == nil {
		return ""
	}
	relative := petpack.ResolveSprite(a.petPack.Assets, key)
	if relative == "" {
		return ""
	}
	if filepath.IsAbs(relative) {
		return relative
	}
	return filepath.Join(a.petPack.Root, filepath.FromSlash(relative))
}

func (a *RuntimeApp) SpriteSheet() ([]byte, error) {
	a.runtimeMu.Lock()
	defer a.runtimeMu.Unlock()

	if a.petPack == nil || a.petPack.Assets.Sheet == "" {
		return nil, nil
	}
	return a.petPack.ReadAsset(a.petPack.Assets.Sheet)
}

func (a *RuntimeApp) enqueueUI(action string, payload map[string]any) (contracts.RuntimeSnapshot, error) {
	a.runtimeMu.Lock()

	now := time.Now().UTC()
	message := contracts.QueueMessage{
		ID:         fmt.Sprintf("ui-%d", now.UnixNano()),
		RequestID:  fmt.Sprintf("ui-%d", now.UnixNano()),
		Source:     "desktop",
		Kind:       "ui",
		Action:     action,
		Payload:    payload,
		ReceivedAt: now,
	}
	if err := a.runtime.Enqueue(message); err != nil {
		snapshot := a.runtime.Snapshot()
		a.runtimeMu.Unlock()
		return snapshot, err
	}
	if err := a.runtime.ProcessAll(); err != nil {
		snapshot := a.runtime.Snapshot()
		a.runtimeMu.Unlock()
		return snapshot, err
	}
	snapshot := a.runtime.Snapshot()
	a.runtimeMu.Unlock()

	a.emitSnapshot(snapshot)
	return snapshot, nil
}

func (a *RuntimeApp) newMCPServer() *http.Server {
	server := mcphttp.New(a.settings.HTTP, a)
	return &http.Server{
		Addr:              server.Addr(),
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
}

func (a *RuntimeApp) emitSnapshot(snapshot contracts.RuntimeSnapshot) {
	if a.onSnapshot != nil {
		a.onSnapshot(snapshot)
	}
}
