package settings

import (
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileReturnsDefaultsWithGeneratedToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if loaded.SchemaVersion != SchemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", loaded.SchemaVersion, SchemaVersion)
	}
	if loaded.HTTP.Host != DefaultHost {
		t.Fatalf("host = %q, want %q", loaded.HTTP.Host, DefaultHost)
	}
	if loaded.HTTP.Port != DefaultPort {
		t.Fatalf("port = %d, want %d", loaded.HTTP.Port, DefaultPort)
	}
	if loaded.PetPackPath != DefaultPetPackPath {
		t.Fatalf("petPackPath = %q, want %q", loaded.PetPackPath, DefaultPetPackPath)
	}
	if loaded.Window.X != 100 || loaded.Window.Y != 100 {
		t.Fatalf("window = %#v, want x=100 y=100", loaded.Window)
	}
	if !loaded.UI.AlwaysOnTop || !loaded.UI.ShowTray {
		t.Fatalf("ui = %#v, want alwaysOnTop and showTray", loaded.UI)
	}
	requireToken(t, loaded.HTTP.Token)
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gpet", "settings.json")
	settings := Defaults()
	settings.PetPackPath = "/pets/default"
	settings.Window.X = 321
	settings.Window.Y = 654
	settings.HTTP.Host = "localhost"
	settings.HTTP.Port = 5555
	settings.UI.ShowTray = false
	if err := RegenerateToken(&settings); err != nil {
		t.Fatalf("RegenerateToken() error = %v", err)
	}

	if err := Save(path, settings); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if loaded != settings {
		t.Fatalf("loaded = %#v, want %#v", loaded, settings)
	}
}

func TestLoadParseFailurePreservesFileAndReturnsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	original := []byte(`{"schemaVersion":`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	loaded, err := Load(path)
	if err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
	if loaded.SchemaVersion != SchemaVersion || loaded.HTTP.Host != DefaultHost || loaded.HTTP.Port != DefaultPort || loaded.PetPackPath != DefaultPetPackPath {
		t.Fatalf("loaded defaults = %#v", loaded)
	}
	requireToken(t, loaded.HTTP.Token)

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(after) != string(original) {
		t.Fatalf("file changed to %q, want %q", string(after), string(original))
	}
}

func TestValidatePortRange(t *testing.T) {
	for _, port := range []int{1023, 65536} {
		settings := Defaults()
		settings.HTTP.Port = port
		settings.HTTP.Token = "token"

		err := Validate(settings)
		if !errors.Is(err, ErrInvalidSettings) {
			t.Fatalf("Validate(port=%d) error = %v, want ErrInvalidSettings", port, err)
		}
	}
}

func TestValidateHost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "localhost", "::1", "0.0.0.0", "192.168.1.20"} {
		settings := Defaults()
		settings.HTTP.Host = host
		settings.HTTP.Token = "token"

		if err := Validate(settings); err != nil {
			t.Fatalf("Validate(host=%q) error = %v", host, err)
		}
	}

	settings := Defaults()
	settings.HTTP.Host = ""
	settings.HTTP.Token = "token"
	if err := Validate(settings); !errors.Is(err, ErrInvalidSettings) {
		t.Fatalf("Validate(host empty) error = %v, want ErrInvalidSettings", err)
	}
}

func TestRegenerateTokenReplacesToken(t *testing.T) {
	settings := Defaults()
	settings.HTTP.Token = "old"

	if err := RegenerateToken(&settings); err != nil {
		t.Fatalf("RegenerateToken() error = %v", err)
	}
	if settings.HTTP.Token == "old" {
		t.Fatal("RegenerateToken() did not replace token")
	}
	requireToken(t, settings.HTTP.Token)
}

func requireToken(t *testing.T, token string) {
	t.Helper()

	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not raw URL-safe base64: %v", err)
	}
	if len(decoded) != 32 {
		t.Fatalf("decoded token length = %d, want 32", len(decoded))
	}
}
