package petpack

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const manifestName = "gpet.json"

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,62}[a-z0-9]$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

// Pack is a validated GPet/Codex pet pack.
type Pack struct {
	Root     string
	Manifest Manifest
	Assets   Assets
}

// Manifest is the normalized gpet.json contract.
type Manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Author        string            `json:"author"`
	Version       string            `json:"version"`
	Size          Size              `json:"size"`
	Sprites       map[string]string `json:"sprites"`
	Sounds        map[string]string `json:"sounds"`
	Thumbnail     string            `json:"thumbnail"`
}

// Size is the pet render size declared by a manifest.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Assets contains resolved paths for validated pack resources.
type Assets struct {
	Sprites   map[string]string
	Sounds    map[string]string
	Thumbnail string
}

// Load loads a pet pack from a directory or zip file path.
func Load(path string) (*Pack, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("宠物包不存在：%s", path)
	}
	if info.IsDir() {
		return LoadDir(path)
	}
	if strings.EqualFold(filepath.Ext(path), ".zip") {
		return LoadZip(path)
	}
	return nil, fmt.Errorf("宠物包格式不支持：%s", path)
}

// LoadDefault loads the built-in default pet pack from assets/pets/default.
func LoadDefault() (*Pack, error) {
	root, err := findDefaultRoot()
	if err != nil {
		return nil, err
	}
	return LoadDir(root)
}

// LoadDir loads a pet pack from a directory.
func LoadDir(root string) (*Pack, error) {
	source := dirSource{root: root}
	return loadFromSource(root, source)
}

// LoadZip loads a pet pack from a zip file.
func LoadZip(path string) (*Pack, error) {
	reader, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取宠物包 zip：%s", err)
	}
	defer reader.Close()

	source, err := newZipSource(reader.File)
	if err != nil {
		return nil, err
	}
	return loadFromSource(path, source)
}

func loadFromSource(root string, source packSource) (*Pack, error) {
	data, err := source.readFile(manifestName)
	if err != nil {
		return nil, fmt.Errorf("缺少宠物包清单 gpet.json")
	}

	var manifest Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("gpet.json 解析失败：%s", err)
	}

	if manifest.Author == "" {
		manifest.Author = ""
	}
	if manifest.Sounds == nil {
		manifest.Sounds = map[string]string{}
	}

	assets, err := validateManifest(manifest, source)
	if err != nil {
		return nil, err
	}

	return &Pack{
		Root:     root,
		Manifest: manifest,
		Assets:   assets,
	}, nil
}

func validateManifest(manifest Manifest, source packSource) (Assets, error) {
	if manifest.SchemaVersion != 1 {
		return Assets{}, fmt.Errorf("schemaVersion 必须为 1")
	}
	if !idPattern.MatchString(manifest.ID) {
		return Assets{}, fmt.Errorf("id 必须匹配 [a-z0-9][a-z0-9._-]{1,62}[a-z0-9]")
	}
	if manifest.Name == "" || len([]rune(manifest.Name)) > 64 {
		return Assets{}, fmt.Errorf("name 必须为 1 到 64 个字符")
	}
	if len([]rune(manifest.Author)) > 64 {
		return Assets{}, fmt.Errorf("author 不能超过 64 个字符")
	}
	if !versionPattern.MatchString(manifest.Version) {
		return Assets{}, fmt.Errorf("version 必须为 MAJOR.MINOR.PATCH 格式")
	}
	if manifest.Size.Width < 64 || manifest.Size.Width > 512 {
		return Assets{}, fmt.Errorf("size.width 必须在 64 到 512 之间")
	}
	if manifest.Size.Height < 64 || manifest.Size.Height > 512 {
		return Assets{}, fmt.Errorf("size.height 必须在 64 到 512 之间")
	}
	if manifest.Sprites == nil {
		return Assets{}, fmt.Errorf("sprites 必须为对象")
	}

	assets := Assets{
		Sprites: map[string]string{},
		Sounds:  map[string]string{},
	}

	for _, name := range []string{"idle", "happy", "working", "error"} {
		path, ok := manifest.Sprites[name]
		if !ok || path == "" {
			return Assets{}, fmt.Errorf("缺少必需贴图 sprites.%s", name)
		}
		validPath, err := validateResource(source, path, ".png")
		if err != nil {
			return Assets{}, fmt.Errorf("sprites.%s %w", name, err)
		}
		assets.Sprites[name] = validPath
	}

	if path := manifest.Sprites["sleeping"]; path != "" {
		validPath, err := validateResource(source, path, ".png")
		if err != nil {
			return Assets{}, fmt.Errorf("sprites.sleeping %w", err)
		}
		assets.Sprites["sleeping"] = validPath
	}

	if path := manifest.Sounds["click"]; path != "" {
		validPath, err := validateResource(source, path, ".wav")
		if err != nil {
			return Assets{}, fmt.Errorf("sounds.click %w", err)
		}
		assets.Sounds["click"] = validPath
	}

	if manifest.Thumbnail != "" {
		validPath, err := validateResource(source, manifest.Thumbnail, ".png")
		if err != nil {
			return Assets{}, fmt.Errorf("thumbnail %w", err)
		}
		assets.Thumbnail = validPath
	}

	return assets, nil
}

func validateResource(source packSource, path string, wantExt string) (string, error) {
	clean, err := cleanResourcePath(path)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(clean), wantExt) {
		return "", fmt.Errorf("扩展名必须为 %s", strings.ToUpper(strings.TrimPrefix(wantExt, ".")))
	}
	if err := source.existsFile(clean); err != nil {
		return "", err
	}
	return clean, nil
}

func cleanResourcePath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("路径不能为空")
	}
	if filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) {
		return "", fmt.Errorf("路径必须是相对路径")
	}
	slashPath := filepath.ToSlash(path)
	for _, part := range strings.Split(slashPath, "/") {
		if part == ".." {
			return "", fmt.Errorf("路径不能越界")
		}
	}
	clean := filepath.Clean(slashPath)
	if clean == "." || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", fmt.Errorf("路径不能越界")
	}
	if strings.Contains(clean, `\`) {
		return "", fmt.Errorf("路径必须使用普通相对路径")
	}
	return clean, nil
}

func findDefaultRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("无法定位默认宠物包：%s", err)
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "assets", "pets", "default")
		if info, err := os.Stat(filepath.Join(candidate, manifestName)); err == nil && !info.IsDir() {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", fmt.Errorf("默认宠物包不存在")
}

type packSource interface {
	readFile(path string) ([]byte, error)
	existsFile(path string) error
}

type dirSource struct {
	root string
}

func (s dirSource) readFile(path string) ([]byte, error) {
	return os.ReadFile(filepath.Join(s.root, filepath.FromSlash(path)))
}

func (s dirSource) existsFile(path string) error {
	info, err := os.Stat(filepath.Join(s.root, filepath.FromSlash(path)))
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("资源不存在：%s", path)
		}
		return fmt.Errorf("无法读取资源：%s", path)
	}
	if info.IsDir() {
		return fmt.Errorf("资源不能是目录：%s", path)
	}
	return nil
}

type zipSource struct {
	files map[string]*zip.File
	root  string
}

func newZipSource(files []*zip.File) (zipSource, error) {
	source := zipSource{files: map[string]*zip.File{}}
	source.root = zipRoot(files)
	for _, file := range files {
		name := strings.TrimPrefix(filepath.ToSlash(file.Name), "./")
		if name == "" {
			continue
		}
		if source.root != "" {
			if name == source.root || name == source.root+"/" {
				continue
			}
			if !strings.HasPrefix(name, source.root+"/") {
				continue
			}
			name = strings.TrimPrefix(name, source.root+"/")
		}
		name = strings.TrimSuffix(name, "/")
		if name == "" {
			continue
		}
		source.files[name] = file
	}
	return source, nil
}

func zipRoot(files []*zip.File) string {
	var root string
	for _, file := range files {
		name := strings.TrimPrefix(filepath.ToSlash(file.Name), "./")
		if name == "" {
			continue
		}
		parts := strings.SplitN(strings.TrimSuffix(name, "/"), "/", 2)
		if len(parts) == 1 {
			return ""
		}
		if root == "" {
			root = parts[0]
			continue
		}
		if root != parts[0] {
			return ""
		}
	}
	return root
}

func (s zipSource) readFile(path string) ([]byte, error) {
	file, ok := s.files[path]
	if !ok || file.FileInfo().IsDir() {
		return nil, fs.ErrNotExist
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func (s zipSource) existsFile(path string) error {
	file, ok := s.files[path]
	if !ok {
		return fmt.Errorf("资源不存在：%s", path)
	}
	if file.FileInfo().IsDir() {
		return fmt.Errorf("资源不能是目录：%s", path)
	}
	return nil
}
