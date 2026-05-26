package petpack

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gpet/internal/contracts"
)

const manifestName = "gpet.json"
const remoteManifestName = "pet.json"

var (
	idPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,62}[a-z0-9]$`)
	versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	httpClient     = &http.Client{Timeout: 10 * time.Second}
)

// Pack is a validated GPet/Codex pet pack.
type Pack struct {
	Root     string
	Manifest Manifest
	Assets   Assets
	source   packSource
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
	Sheet     string
}

// Load loads a pet pack from a directory or zip file path.
func Load(path string) (*Pack, error) {
	if isRemoteURL(path) {
		return LoadURL(path)
	}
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

func LoadURL(rawURL string) (*Pack, error) {
	trimmed := strings.TrimSpace(rawURL)
	if isPetdexURL(trimmed) {
		return loadPetdexURL(trimmed)
	}
	zipURL, err := resolveRemoteZipURL(trimmed)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Get(zipURL)
	if err != nil {
		return nil, fmt.Errorf("无法下载远程宠物包：%s", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("远程宠物包下载失败：%s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("无法读取远程宠物包：%s", err)
	}
	return LoadZipBytes(rawURL, data)
}

func loadPetdexURL(rawURL string) (*Pack, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("Petdex URL 无效：%s", err)
	}
	if strings.ToLower(u.Host) != "petdex.crafter.run" {
		return nil, fmt.Errorf("not a Petdex URL")
	}
	installURL, slug, err := petdexInstallURL(u)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Get(installURL)
	if err != nil {
		return nil, fmt.Errorf("无法读取 Petdex 安装脚本：%s", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Petdex 安装脚本读取失败：%s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("无法读取 Petdex 安装脚本：%s", err)
	}
	files, err := downloadPetdexInstallFiles(slug, data)
	if err != nil {
		return nil, err
	}
	return loadFromSource(rawURL, memorySource{files: files})
}

func isPetdexURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	return err == nil && strings.ToLower(u.Host) == "petdex.crafter.run"
}

func petdexInstallURL(u *url.URL) (string, string, error) {
	slug := petSlugFromPath(u.Path)
	if slug == "" {
		return "", "", fmt.Errorf("无法从 Petdex URL 解析宠物标识")
	}
	return u.ResolveReference(&url.URL{Path: "/install/" + slug}).String(), slug, nil
}

func LoadZipBytes(root string, data []byte) (*Pack, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无法读取远程宠物包 zip：%s", err)
	}
	source, err := newZipSource(reader.File)
	if err != nil {
		return nil, err
	}
	return loadFromSource(root, source)
}

func loadFromSource(root string, source packSource) (*Pack, error) {
	data, err := source.readFile(manifestName)
	if err == nil {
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
			source:   source,
		}, nil
	}
	data, err = source.readFile(remoteManifestName)
	if err != nil {
		return nil, fmt.Errorf("缺少宠物包清单 gpet.json")
	}
	return loadRemoteManifest(root, source, data)
}

type remoteManifest struct {
	ID              string `json:"id"`
	DisplayName     string `json:"displayName"`
	Description     string `json:"description"`
	SpritesheetPath string `json:"spritesheetPath"`
}

func loadRemoteManifest(root string, source packSource, data []byte) (*Pack, error) {
	var manifest remoteManifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&manifest); err != nil {
		return nil, fmt.Errorf("pet.json 解析失败：%s", err)
	}
	if !idPattern.MatchString(manifest.ID) {
		return nil, fmt.Errorf("pet.json id 必须匹配 [a-z0-9][a-z0-9._-]{1,62}[a-z0-9]")
	}
	if strings.TrimSpace(manifest.DisplayName) == "" {
		return nil, fmt.Errorf("pet.json displayName 不能为空")
	}
	sheet, err := validateSpriteSheet(source, manifest.SpritesheetPath)
	if err != nil {
		return nil, err
	}
	packManifest := Manifest{
		SchemaVersion: 1,
		ID:            manifest.ID,
		Name:          manifest.DisplayName,
		Author:        "",
		Version:       "1.0.0",
		Size:          Size{Width: 192, Height: 208},
		Sprites:       map[string]string{},
		Sounds:        map[string]string{},
	}
	return &Pack{
		Root:     root,
		Manifest: packManifest,
		Assets: Assets{
			Sprites: map[string]string{},
			Sounds:  map[string]string{},
			Sheet:   sheet,
		},
		source: source,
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

	for _, action := range contracts.SpriteActions {
		name := string(action)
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

func ResolveSprite(assets Assets, key string) string {
	if !contracts.IsSpriteAction(key) {
		return ""
	}
	return assets.Sprites[key]
}

func (p *Pack) ReadAsset(path string) ([]byte, error) {
	if p == nil || p.source == nil {
		return nil, fmt.Errorf("宠物包资源不可用")
	}
	return p.source.readFile(path)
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

func validateSpriteSheet(source packSource, path string) (string, error) {
	clean, err := cleanResourcePath(path)
	if err != nil {
		return "", err
	}
	switch strings.ToLower(filepath.Ext(clean)) {
	case ".png", ".webp":
	default:
		return "", fmt.Errorf("扩展名必须为 PNG 或 WEBP")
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

type memorySource struct {
	files map[string][]byte
}

func (s memorySource) readFile(path string) ([]byte, error) {
	data, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("资源不存在：%s", path)
	}
	return data, nil
}

func (s memorySource) existsFile(path string) error {
	if _, ok := s.files[path]; !ok {
		return fmt.Errorf("资源不存在：%s", path)
	}
	return nil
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

func isRemoteURL(path string) bool {
	u, err := url.Parse(strings.TrimSpace(path))
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func resolveRemoteZipURL(rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("宠物包 URL 无效：%s", err)
	}
	return resolveRemoteZipURLFromParsed(u)
}

func resolveRemoteZipURLFromParsed(u *url.URL) (string, error) {
	host := strings.ToLower(u.Host)
	switch host {
	case "petdex.crafter.run":
		return resolvePetdexZipURL(u.String())
	case "codex-pets.net":
		return resolveCodexPetsZipURL(u)
	default:
		if strings.Contains(u.Fragment, "/pets/") {
			return resolveCodexPetsZipURL(u)
		}
		return "", fmt.Errorf("暂不支持的远程宠物站点：%s", u.Host)
	}
}

func resolvePetdexZipURL(pageURL string) (string, error) {
	resp, err := httpClient.Get(pageURL)
	if err != nil {
		return "", fmt.Errorf("无法读取 Petdex 页面：%s", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Petdex 页面读取失败：%s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("无法读取 Petdex 页面：%s", err)
	}
	match := regexp.MustCompile(`"zipUrl":"([^"]+\.zip[^"]*)"`).FindSubmatch(data)
	if len(match) != 2 {
		return "", fmt.Errorf("Petdex 页面里没有找到宠物 zip 地址")
	}
	return string(match[1]), nil
}

func downloadPetdexInstallFiles(slug string, script []byte) (map[string][]byte, error) {
	urls := regexp.MustCompile(`curl\s+-fsSL\s+-o\s+"\$PET_DIR/([^"]+)"\s+'([^']+)'`).FindAllSubmatch(script, -1)
	if len(urls) == 0 {
		return nil, fmt.Errorf("Petdex 安装脚本里没有找到资源地址")
	}
	files := map[string][]byte{}
	for _, match := range urls {
		name := string(match[1])
		rawURL := string(match[2])
		if name != remoteManifestName && name != "spritesheet.png" && name != "spritesheet.webp" {
			continue
		}
		resp, err := httpClient.Get(rawURL)
		if err != nil {
			return nil, fmt.Errorf("无法下载 Petdex 资源 %s：%s", name, err)
		}
		data, readErr := readHTTPBody(resp)
		if readErr != nil {
			return nil, fmt.Errorf("无法下载 Petdex 资源 %s：%s", name, readErr)
		}
		files[name] = data
	}
	if _, ok := files[remoteManifestName]; !ok {
		return nil, fmt.Errorf("Petdex 安装脚本缺少 pet.json")
	}
	if slug != "" {
		data, err := normalizePetdexManifestID(slug, files[remoteManifestName])
		if err != nil {
			return nil, err
		}
		files[remoteManifestName] = data
	}
	return files, nil
}

func normalizePetdexManifestID(slug string, data []byte) ([]byte, error) {
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("pet.json 解析失败：%s", err)
	}
	manifest["id"] = strings.ToLower(slug)
	normalized, err := json.Marshal(manifest)
	if err != nil {
		return nil, fmt.Errorf("pet.json 规范化失败：%s", err)
	}
	return normalized, nil
}

func readHTTPBody(resp *http.Response) ([]byte, error) {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New(resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func resolveCodexPetsZipURL(u *url.URL) (string, error) {
	slug := codexPetsSlug(u)
	if slug == "" {
		return "", fmt.Errorf("无法从 Codex Pets URL 解析宠物标识")
	}
	apiURL := u.ResolveReference(&url.URL{Path: "/api/pets/" + slug}).String()
	resp, err := httpClient.Get(apiURL)
	if err != nil {
		return "", fmt.Errorf("无法读取 Codex Pets 宠物数据：%s", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("Codex Pets 宠物数据读取失败：%s", resp.Status)
	}
	var payload struct {
		Pet struct {
			DownloadURL string `json:"downloadUrl"`
		} `json:"pet"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("Codex Pets 宠物数据解析失败：%s", err)
	}
	if payload.Pet.DownloadURL == "" {
		return "", fmt.Errorf("Codex Pets 宠物数据缺少下载地址")
	}
	downloadURL, err := url.Parse(payload.Pet.DownloadURL)
	if err != nil {
		return "", fmt.Errorf("Codex Pets 下载地址无效：%s", err)
	}
	return u.ResolveReference(downloadURL).String(), nil
}

func codexPetsSlug(u *url.URL) string {
	fragment := strings.TrimPrefix(u.Fragment, "/")
	if slug := petSlugFromPath(fragment); slug != "" {
		return slug
	}
	return petSlugFromPath(u.Path)
}

func petSlugFromPath(path string) string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "/")
	for i := 0; i < len(parts)-1; i++ {
		if parts[i] == "pets" && parts[i+1] != "" {
			return parts[i+1]
		}
	}
	return ""
}
