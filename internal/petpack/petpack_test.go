package petpack

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDirValidManifest(t *testing.T) {
	root := writePack(t, validManifest())

	pack, err := LoadDir(root)
	if err != nil {
		t.Fatalf("LoadDir returned error: %v", err)
	}
	if pack.Manifest.ID != "codex-default" {
		t.Fatalf("ID = %q, want codex-default", pack.Manifest.ID)
	}
	if pack.Assets.Sprites["idle"] != "sprites/idle.png" {
		t.Fatalf("idle sprite = %q", pack.Assets.Sprites["idle"])
	}
	if got := ResolveSprite(pack.Assets, "waving"); got != "sprites/wave.png" {
		t.Fatalf("waving sprite = %q", got)
	}
	if got := ResolveSprite(pack.Assets, "wave"); got != "" {
		t.Fatalf("legacy wave sprite = %q, want empty", got)
	}
}

func TestLoadDirRequiredFieldErrors(t *testing.T) {
	manifest := validManifest()
	manifest.ID = ""
	root := writePack(t, manifest)

	_, err := LoadDir(root)
	if err == nil {
		t.Fatal("LoadDir succeeded, want required field error")
	}
	if !strings.Contains(err.Error(), "id 必须匹配") {
		t.Fatalf("error = %q, want id validation", err.Error())
	}
}

func TestLoadDirRejectsPathTraversal(t *testing.T) {
	manifest := validManifest()
	manifest.Sprites["idle"] = "../idle.png"
	root := writePack(t, manifest)

	_, err := LoadDir(root)
	if err == nil {
		t.Fatal("LoadDir succeeded, want path traversal error")
	}
	if !strings.Contains(err.Error(), "路径不能越界") {
		t.Fatalf("error = %q, want traversal validation", err.Error())
	}
}

func TestLoadDirRejectsMissingRequiredResource(t *testing.T) {
	manifest := validManifest()
	root := writePack(t, manifest)
	if err := os.Remove(filepath.Join(root, "sprites", "sprint.png")); err != nil {
		t.Fatal(err)
	}

	_, err := LoadDir(root)
	if err == nil {
		t.Fatal("LoadDir succeeded, want missing resource error")
	}
	if !strings.Contains(err.Error(), "资源不存在") {
		t.Fatalf("error = %q, want missing resource validation", err.Error())
	}
}

func TestLoadDirRejectsMissingRequiredNineStateSprite(t *testing.T) {
	manifest := validManifest()
	delete(manifest.Sprites, "run_left")
	root := writePack(t, manifest)

	_, err := LoadDir(root)
	if err == nil {
		t.Fatal("LoadDir succeeded, want missing nine-state sprite error")
	}
	if !strings.Contains(err.Error(), "缺少必需贴图 sprites.run_left") {
		t.Fatalf("error = %q, want missing run_left validation", err.Error())
	}
}

func TestLoadDirRejectsInvalidExtension(t *testing.T) {
	manifest := validManifest()
	manifest.Sprites["running"] = "sprites/running.gif"
	root := writePack(t, manifest)
	writeFile(t, filepath.Join(root, "sprites", "running.gif"), []byte("gif"))

	_, err := LoadDir(root)
	if err == nil {
		t.Fatal("LoadDir succeeded, want extension error")
	}
	if !strings.Contains(err.Error(), "扩展名必须为 PNG") {
		t.Fatalf("error = %q, want extension validation", err.Error())
	}
}

func TestLoadZipWithSingleTopLevelDirectory(t *testing.T) {
	root := writePack(t, validManifest())
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	writeZip(t, zipPath, root, "pet-pack")

	pack, err := LoadZip(zipPath)
	if err != nil {
		t.Fatalf("LoadZip returned error: %v", err)
	}
	if pack.Manifest.Name != "Codex Default" {
		t.Fatalf("Name = %q, want Codex Default", pack.Manifest.Name)
	}
}

func TestResolvePetdexZipURL(t *testing.T) {
	zipBytes := buildZipBytes(t, map[string][]byte{
		"pet.json":         []byte(`{"id":"boba","displayName":"Boba","spritesheetPath":"spritesheet.webp"}`),
		"spritesheet.webp": []byte("webp"),
	})
	var baseURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pets/boba":
			_, _ = w.Write([]byte(`<!doctype html><script>var x={"zipUrl":"` + baseURL + `/curated/boba/boba.zip"}</script>`))
		case "/curated/boba/boba.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	baseURL = server.URL

	got, err := resolvePetdexZipURL(server.URL + "/pets/boba")
	if err != nil {
		t.Fatalf("resolvePetdexZipURL returned error: %v", err)
	}
	if got != baseURL+"/curated/boba/boba.zip" {
		t.Fatalf("zip URL = %q", got)
	}
}

func TestPetdexInstallURLSupportsLocalizedPetPages(t *testing.T) {
	u, err := url.Parse("https://petdex.crafter.run/zh/pets/kirby")
	if err != nil {
		t.Fatal(err)
	}
	got, slug, err := petdexInstallURL(u)
	if err != nil {
		t.Fatalf("petdexInstallURL returned error: %v", err)
	}
	if got != "https://petdex.crafter.run/install/kirby" {
		t.Fatalf("install URL = %q", got)
	}
	if slug != "kirby" {
		t.Fatalf("slug = %q, want kirby", slug)
	}
}

func TestDownloadPetdexInstallFiles(t *testing.T) {
	var baseURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pets/kirby/pet.json":
			_, _ = w.Write([]byte(`{"id":"kirby","displayName":"Kirby","spritesheetPath":"spritesheet.png"}`))
		case "/pets/kirby/spritesheet.png":
			_, _ = w.Write([]byte("png"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	baseURL = server.URL

	files, err := downloadPetdexInstallFiles("kirby", []byte(`#!/bin/sh
curl -fsSL -o "$PET_DIR/pet.json" '` + baseURL + `/pets/kirby/pet.json'
curl -fsSL -o "$PET_DIR/spritesheet.png" '` + baseURL + `/pets/kirby/spritesheet.png'
`))
	if err != nil {
		t.Fatalf("downloadPetdexInstallFiles returned error: %v", err)
	}
	pack, err := loadFromSource("petdex", memorySource{files: files})
	if err != nil {
		t.Fatalf("loadFromSource returned error: %v", err)
	}
	if pack.Manifest.ID != "kirby" || pack.Manifest.Name != "Kirby" {
		t.Fatalf("manifest = %+v, want kirby/Kirby", pack.Manifest)
	}
	if pack.Assets.Sheet != "spritesheet.png" {
		t.Fatalf("sheet = %q, want spritesheet.png", pack.Assets.Sheet)
	}
}

func TestManualPetdexKirbyLoad(t *testing.T) {
	if os.Getenv("GPET_TEST_REAL_PETDEX") != "1" {
		t.Skip("set GPET_TEST_REAL_PETDEX=1 to load the live Petdex Kirby page")
	}
	pack, err := Load("https://petdex.crafter.run/zh/pets/kirby")
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if pack.Manifest.ID != "kirby" || pack.Assets.Sheet == "" {
		t.Fatalf("pack = %+v assets = %+v, want kirby with sheet", pack.Manifest, pack.Assets)
	}
}

func TestResolveCodexPetsZipURL(t *testing.T) {
	zipBytes := buildZipBytes(t, map[string][]byte{
		"pet.json":         []byte(`{"id":"bamboo-steward","displayName":"Bamboo Steward","spritesheetPath":"spritesheet.webp"}`),
		"spritesheet.webp": []byte("webp"),
	})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/pets/bamboo-steward":
			_, _ = w.Write([]byte(`{"pet":{"downloadUrl":"/api/pets/bamboo-steward/download?v=1"}}`))
		case "/api/pets/bamboo-steward/download":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	oldTransport := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = oldTransport }()

	u := server.URL + "/#/pets/bamboo-steward"
	parsed, err := url.Parse(u)
	if err != nil {
		t.Fatal(err)
	}
	got, err := resolveCodexPetsZipURL(parsed)
	if err != nil {
		t.Fatalf("resolveCodexPetsZipURL returned error: %v", err)
	}
	if got != server.URL+"/api/pets/bamboo-steward/download?v=1" {
		t.Fatalf("zip URL = %q", got)
	}
}

func validManifest() Manifest {
	return Manifest{
		SchemaVersion: 1,
		ID:            "codex-default",
		Name:          "Codex Default",
		Author:        "gpet",
		Version:       "1.0.0",
		Size: Size{
			Width:  160,
			Height: 160,
		},
		Sprites: map[string]string{
			"idle":      "sprites/idle.png",
			"run_right": "sprites/run_right.png",
			"run_left":  "sprites/run_left.png",
			"waving":    "sprites/wave.png",
			"jumping":   "sprites/jump.png",
			"failed":    "sprites/fail.png",
			"waiting":   "sprites/wait.png",
			"running":   "sprites/sprint.png",
			"review":    "sprites/inspect.png",
		},
		Sounds: map[string]string{},
	}
}

func writePack(t *testing.T, manifest Manifest) string {
	t.Helper()

	root := t.TempDir()
	for _, path := range []string{
		"sprites/idle.png",
		"sprites/run_right.png",
		"sprites/run_left.png",
		"sprites/wave.png",
		"sprites/jump.png",
		"sprites/fail.png",
		"sprites/wait.png",
		"sprites/sprint.png",
		"sprites/inspect.png",
	} {
		writeFile(t, filepath.Join(root, filepath.FromSlash(path)), []byte("png"))
	}

	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, manifestName), data)
	return root
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func writeZip(t *testing.T, zipPath string, root string, prefix string) {
	t.Helper()

	out, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	writer := zip.NewWriter(out)
	defer writer.Close()

	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		headerPath := filepath.ToSlash(filepath.Join(prefix, rel))
		fileWriter, err := writer.Create(headerPath)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = fileWriter.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func buildZipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	temp := filepath.Join(t.TempDir(), "pack.zip")
	f, err := os.Create(temp)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(f)
	for name, data := range files {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(temp)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
