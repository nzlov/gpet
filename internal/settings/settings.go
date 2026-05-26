package settings

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	SchemaVersion = 1

	DefaultPetPackPath = "https://codex-pets.net/#/pets/bamboo-steward"
	DefaultHost        = "127.0.0.1"
	DefaultPort        = 47321

	minPort = 1024
	maxPort = 65535
)

var ErrInvalidSettings = errors.New("invalid settings")

type Settings struct {
	SchemaVersion int            `json:"schemaVersion"`
	PetPackPath   string         `json:"petPackPath"`
	Window        WindowSettings `json:"window"`
	HTTP          HTTPSettings   `json:"http"`
	UI            UISettings     `json:"ui"`
}

type WindowSettings struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type HTTPSettings struct {
	Host  string `json:"host"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

type UISettings struct {
	AlwaysOnTop bool `json:"alwaysOnTop"`
	ShowTray    bool `json:"showTray"`
}

func Defaults() Settings {
	return Settings{
		SchemaVersion: SchemaVersion,
		PetPackPath:   DefaultPetPackPath,
		Window: WindowSettings{
			X: 100,
			Y: 100,
		},
		HTTP: HTTPSettings{
			Host:  DefaultHost,
			Port:  DefaultPort,
			Token: "",
		},
		UI: UISettings{
			AlwaysOnTop: true,
			ShowTray:    true,
		},
	}
}

func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "gpet", "settings.json"), nil
}

func Load(path string) (Settings, error) {
	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			settings, tokenErr := defaultsWithToken()
			return settings, errors.Join(err, tokenErr)
		}
		path = defaultPath
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultsWithToken()
	}
	if err != nil {
		settings, tokenErr := defaultsWithToken()
		return settings, errors.Join(err, tokenErr)
	}

	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		settings, tokenErr := defaultsWithToken()
		return settings, errors.Join(fmt.Errorf("parse settings: %w", err), tokenErr)
	}

	if loaded.HTTP.Token == "" {
		if err := RegenerateToken(&loaded); err != nil {
			settings, tokenErr := defaultsWithToken()
			return settings, errors.Join(err, tokenErr)
		}
	}
	if err := Validate(loaded); err != nil {
		settings, tokenErr := defaultsWithToken()
		return settings, errors.Join(err, tokenErr)
	}

	return loaded, nil
}

func Save(path string, settings Settings) error {
	if path == "" {
		defaultPath, err := DefaultPath()
		if err != nil {
			return err
		}
		path = defaultPath
	}
	if err := Validate(settings); err != nil {
		return err
	}

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := file.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func Validate(settings Settings) error {
	switch {
	case settings.SchemaVersion != SchemaVersion:
		return fmt.Errorf("%w: schemaVersion must be %d", ErrInvalidSettings, SchemaVersion)
	case settings.HTTP.Host == "":
		return fmt.Errorf("%w: http.host is required", ErrInvalidSettings)
	case settings.HTTP.Port < minPort || settings.HTTP.Port > maxPort:
		return fmt.Errorf("%w: http.port must be between %d and %d", ErrInvalidSettings, minPort, maxPort)
	case settings.HTTP.Token == "":
		return fmt.Errorf("%w: http.token is required", ErrInvalidSettings)
	default:
		return nil
	}
}

func RegenerateToken(settings *Settings) error {
	token, err := GenerateToken()
	if err != nil {
		return err
	}
	settings.HTTP.Token = token
	return nil
}

func GenerateToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

func defaultsWithToken() (Settings, error) {
	settings := Defaults()
	err := RegenerateToken(&settings)
	return settings, err
}
