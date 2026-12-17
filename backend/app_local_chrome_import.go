package backend

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"lianxiang-browser/backend/internal/browser"
)

// Directory is an opaque choice from the scan, never a path supplied to the copier.
type LocalChromeProfile struct {
	Directory string `json:"directory"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}

func localChromeRoot() (string, error) {
	var root string
	switch runtime.GOOS {
	case "windows":
		root = filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "User Data")
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(home, "Library", "Application Support", "Google", "Chrome")
	case "linux":
		root = os.Getenv("CHROME_USER_DATA_DIR")
		if root == "" {
			base := os.Getenv("CHROME_CONFIG_HOME")
			if base == "" {
				var err error
				base, err = os.UserConfigDir()
				if err != nil {
					return "", err
				}
			}
			root = filepath.Join(base, "google-chrome")
		}
	}
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("无法定位本机 Google Chrome 数据目录")
	}
	return filepath.Clean(root), nil
}

var localChromeDirectory = regexp.MustCompile(`^(Default|Profile [0-9]+)$`)

func scanLocalChrome(root string, measure bool) ([]LocalChromeProfile, error) {
	profiles := []LocalChromeProfile{}
	statePath := filepath.Join(root, "Local State")
	info, err := os.Lstat(statePath)
	if os.IsNotExist(err) {
		return profiles, nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("无法读取本机 Chrome 的 Local State")
	}
	var state struct {
		Profile struct {
			Info map[string]struct {
				Name string `json:"name"`
			} `json:"info_cache"`
		} `json:"profile"`
	}
	// A missing display name must not hide a valid profile on disk.
	data, err := os.ReadFile(statePath)
	if err != nil {
		return nil, fmt.Errorf("读取本机 Chrome 用户配置失败: %w", err)
	}
	_ = json.Unmarshal(data, &state)
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("读取本机 Chrome 目录失败: %w", err)
	}
	for _, entry := range entries {
		dir := entry.Name()
		if !entry.IsDir() || entry.Type()&os.ModeIrregular != 0 || !localChromeDirectory.MatchString(dir) {
			continue
		}
		path := filepath.Join(root, dir)
		valid := false
		for _, marker := range chromeProfileMarkers {
			if info, err := os.Lstat(filepath.Join(path, marker)); err == nil && info.Mode().IsRegular() {
				valid = true
				break
			}
		}
		if !valid {
			continue
		}
		name := strings.TrimSpace(state.Profile.Info[dir].Name)
		if name == "" {
			name = dir
		}
		p := LocalChromeProfile{Directory: dir, Name: name}
		if measure {
			err := walkLocalChrome(path, nil, func(rel string, entry fs.DirEntry) error {
				info, err := entry.Info()
				if err == nil {
					p.SizeBytes += info.Size()
				}
				return err
			})
			if err != nil {
				p.SizeBytes = -1
			}
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

func (a *App) BrowserLocalChromeScan() ([]LocalChromeProfile, error) {
	root, err := localChromeRoot()
	if err != nil {
		return nil, err
	}
	return scanLocalChrome(root, true)
}

// Ordinary Chrome starts without --user-data-dir. Inspect its actual singleton
// markers (including dangling POSIX symlinks) without opening or removing them.
func checkLocalChromeClosed(root string) error {
	for _, marker := range []string{"lockfile", "SingletonLock"} {
		if _, err := os.Lstat(filepath.Join(root, marker)); !os.IsNotExist(err) {
			return fmt.Errorf("本机 Chrome 目录被占用或锁文件不可访问，请完全退出 Chrome（包括后台进程）后重试")
		}
	}
	return nil
}

type localChromeMode int

const (
	chromeSelective localChromeMode = iota
	chromeCloneProfiles
	chromeCloneRoot
)

func (a *App) BrowserLocalChromeImport(directories, categories []string) (int, error) {
	if len(categories) == 0 {
		return 0, fmt.Errorf("请选择迁移内容")
	}
	selected := map[string]bool{}
	for _, key := range categories {
		switch key {
		case "bookmarks", "history", "extensions", "settings", "storage":
			selected[key] = true
		default:
			return 0, fmt.Errorf("不支持的迁移内容：%s", key)
		}
	}
	return a.runLocalChromeImport(directories, chromeSelective, selected)
}

// Cloning is a separate explicit command. An empty category selection must
// never silently widen a selective import into a full copy.
func (a *App) BrowserLocalChromeClone(directories []string, whole bool) (int, error) {
	mode := chromeCloneProfiles
	if whole {
		mode = chromeCloneRoot
	}
	return a.runLocalChromeImport(directories, mode, nil)
}

func (a *App) runLocalChromeImport(directories []string, mode localChromeMode, selected map[string]bool) (int, error) {
	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	if a.browserMgr == nil || a.config == nil {
		return 0, fmt.Errorf("浏览器管理器未初始化")
	}
	if len(directories) == 0 {
		return 0, fmt.Errorf("请选择用户配置")
	}
	root, err := localChromeRoot()
	if err != nil {
		return 0, err
	}
	if err := checkLocalChromeClosed(root); err != nil {
		return 0, err
	}
	available, err := scanLocalChrome(root, false)
	if err != nil {
		return 0, err
	}
	if mode == chromeCloneRoot && len(directories) != len(available) {
		return 0, fmt.Errorf("整体克隆需要包含所有用户配置，请重新扫描")
	}
	byDir := map[string]LocalChromeProfile{}
	for _, item := range available {
		byDir[item.Directory] = item
	}
	profiles := make([]*browser.Profile, 0, len(directories))
	for _, dir := range directories {
		item, ok := byDir[dir]
		if !ok {
			return 0, fmt.Errorf("Chrome 用户配置已变更或重复，请重新扫描")
		}
		delete(byDir, dir)
		if mode == chromeCloneRoot && len(profiles) != 0 {
			continue
		}
		name := item.Name
		if mode == chromeCloneRoot {
			name = "本机 Chrome（完整克隆）"
		}
		profile, err := a.newChromeImportProfile(name)
		if err != nil {
			return 0, err
		}
		profiles = append(profiles, profile)
	}
	files := 0
	err = a.saveChromeImports(root, profiles, func(i int, stage string) error {
		if err := checkLocalChromeClosed(root); err != nil {
			return err
		}
		var last time.Time
		emit := func() {
			a.emitRuntimeEvent("chrome-local:progress", map[string]any{"index": i + 1, "name": profiles[i].ProfileName, "files": files})
			last = time.Now()
		}
		emit()
		before := files
		onFile := func() {
			files++
			if time.Since(last) >= 150*time.Millisecond {
				emit()
			}
		}
		src, dst := filepath.Join(root, directories[i]), filepath.Join(stage, "Default")
		switch mode {
		case chromeSelective:
			if err := copyLocalChromeSelection(src, dst, selected, onFile); err != nil {
				return err
			}
		case chromeCloneRoot:
			if _, err := copyChromeUserDataDir(root, stage, onFile); err != nil {
				return err
			}
		case chromeCloneProfiles:
			// Map each selected profile to Default. Never share another user's
			// directory, global profile list or last-used profile in split mode.
			if _, err := copyChromeUserDataDir(src, dst, onFile); err != nil {
				return err
			}
		}
		if files == before {
			return fmt.Errorf("没有找到所选内容，请更改选择后重试")
		}
		emit()
		return checkLocalChromeClosed(root)
	})
	if err != nil {
		return 0, err
	}
	return len(profiles), nil
}

func copyLocalChromeSelection(src, dst string, selected map[string]bool, onFile func()) error {
	if err := os.Mkdir(dst, 0o700); err != nil {
		return err
	}
	return walkLocalChrome(src, selected, func(rel string, _ fs.DirEntry) error {
		source, target := filepath.Join(src, rel), filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if rel == "Preferences" || rel == "Secure Preferences" {
			copied, err := copyLocalChromePreferences(source, target, selected)
			if err != nil || !copied {
				return err
			}
		} else if err := backupCopyFile(source, target); err != nil {
			return err
		}
		onFile()
		return nil
	})
}

// Allow only known profile data. In particular, never copy the global Local
// State, sign-in databases, cookies, sync data, caches or other profiles.
func localChromeIncludes(name string, isDir bool, selected map[string]bool) bool {
	has := func(key string) bool { return selected == nil || selected[key] }
	if isDir {
		switch name {
		case "Extensions", "Extension State", "Extension Rules", "Extension Scripts", "Local Extension Settings", "Sync Extension Settings", "Managed Extension Settings":
			return has("extensions")
		case "Local Storage", "IndexedDB":
			return has("storage")
		}
		return false
	}
	switch name {
	case "Bookmarks", "Bookmarks.bak", "AccountBookmarks", "AccountBookmarks.bak",
		"EncryptedBookmarks", "EncryptedBookmarks.bak", "EncryptedBookmarks2", "EncryptedBookmarks2.bak",
		"EncryptedAccountBookmarks", "EncryptedAccountBookmarks.bak", "EncryptedAccountBookmarks2", "EncryptedAccountBookmarks2.bak":
		return has("bookmarks")
	case "History", "History-wal", "History-shm", "History-journal", "Favicons", "Favicons-wal", "Favicons-shm", "Favicons-journal":
		return has("history")
	case "Preferences":
		return has("settings") || has("extensions")
	case "Secure Preferences":
		return has("extensions")
	}
	return false
}

func walkLocalChrome(root string, selected map[string]bool, visit func(string, fs.DirEntry) error) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			if !entry.IsDir() || entry.Type()&os.ModeIrregular != 0 {
				return fmt.Errorf("用户配置目录无效，请重新扫描")
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 || shouldSkipChromeImportPath(rel, entry.IsDir()) ||
			(filepath.Dir(rel) == "." && !localChromeIncludes(rel, entry.IsDir(), selected)) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		return visit(rel, entry)
	})
}

// Preferences mixes display settings with account and extension registration.
// Keep only the requested sections rather than cloning the signed-in identity.
func copyLocalChromePreferences(src, dst string, selected map[string]bool) (bool, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return false, err
	}
	var source map[string]json.RawMessage
	if err := json.Unmarshal(data, &source); err != nil {
		return false, fmt.Errorf("无法解析 %s: %w", filepath.Base(src), err)
	}
	out := map[string]json.RawMessage{}
	if selected["settings"] && filepath.Base(src) == "Preferences" {
		for _, key := range []string{"browser", "bookmark_bar", "download", "homepage", "homepage_is_newtabpage", "intl", "printing", "session", "translate", "webkit", "spellcheck", "accessibility", "default_search_provider_data", "partition"} {
			if value, ok := source[key]; ok {
				out[key] = value
			}
		}
	}
	if selected["extensions"] {
		if value, ok := source["extensions"]; ok {
			out["extensions"] = value
		}
	}
	if len(out) == 0 {
		return false, nil
	}
	data, err = json.Marshal(out)
	if err != nil {
		return false, err
	}
	return true, os.WriteFile(dst, data, 0o600)
}
