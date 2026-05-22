package petpack

import (
	"archive/zip"
	"encoding/json"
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
	if err := os.Remove(filepath.Join(root, "sprites", "working.png")); err != nil {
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

func TestLoadDirRejectsInvalidExtension(t *testing.T) {
	manifest := validManifest()
	manifest.Sprites["happy"] = "sprites/happy.gif"
	root := writePack(t, manifest)
	writeFile(t, filepath.Join(root, "sprites", "happy.gif"), []byte("gif"))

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

func TestLoadDefault(t *testing.T) {
	pack, err := LoadDefault()
	if err != nil {
		t.Fatalf("LoadDefault returned error: %v", err)
	}
	if pack.Manifest.ID != "codex-default" {
		t.Fatalf("ID = %q, want codex-default", pack.Manifest.ID)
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
			"idle":    "sprites/idle.png",
			"happy":   "sprites/happy.png",
			"working": "sprites/working.png",
			"error":   "sprites/error.png",
		},
		Sounds: map[string]string{},
	}
}

func writePack(t *testing.T, manifest Manifest) string {
	t.Helper()

	root := t.TempDir()
	for _, path := range []string{
		"sprites/idle.png",
		"sprites/happy.png",
		"sprites/working.png",
		"sprites/error.png",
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
