package backend

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ProfileStorageUsage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Total   int64  `json:"total"`
	Cache   int64  `json:"cache"`
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
}

func scanProfileStorage(root string, clear bool, usage *ProfileStorageUsage) (int64, error) {
	if !filepath.IsAbs(root) || filepath.Dir(root) == root {
		return 0, fmt.Errorf("实例目录无效")
	}
	// Windows may spell the same directory using an 8.3 alias. Inspect each
	// component itself so aliases work while symlinks and junctions stay excluded.
	for dir := filepath.Clean(root); ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
		if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return 0, fmt.Errorf("跳过非普通目录 %s", dir)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	var removed int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		usage.Total += info.Size()
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) < 3 || !isChromeProfileDirName(parts[0]) {
			return nil
		}
		switch parts[1] {
		case "Cache", "Code Cache", "GPUCache":
		default:
			return nil
		}
		usage.Cache += info.Size()
		if clear {
			if err := os.Remove(path); err != nil {
				return err
			}
			removed += info.Size()
		}
		return nil
	})
	return removed, err
}

func (a *App) ProfileStorageList() ([]ProfileStorageUsage, error) {
	if a.browserMgr == nil {
		return nil, fmt.Errorf("实例管理尚未就绪")
	}
	mgr := a.browserMgr
	type source struct {
		row  ProfileStorageUsage
		root string
	}
	sources := []source{}
	mgr.InitData()
	mgr.Mutex.Lock()
	for _, p := range mgr.Profiles {
		if p.DeletedAt == "" {
			sources = append(sources, source{ProfileStorageUsage{ID: p.ProfileId, Name: p.ProfileName, Running: p.Running}, mgr.ResolveUserDataDir(p)})
		}
	}
	mgr.Mutex.Unlock()
	rows := make([]ProfileStorageUsage, 0, len(sources))
	for _, s := range sources {
		if _, err := scanProfileStorage(s.root, false, &s.row); err != nil {
			s.row.Error = err.Error()
		}
		rows = append(rows, s.row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Total == rows[j].Total {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Total > rows[j].Total
	})
	return rows, nil
}

func (a *App) ProfileStorageClear(id string) (int64, error) {
	a.maintenanceMu.Lock()
	defer a.maintenanceMu.Unlock()
	mgr := a.browserMgr
	if mgr == nil {
		return 0, fmt.Errorf("实例管理尚未就绪")
	}
	mgr.Mutex.Lock()
	defer mgr.Mutex.Unlock()
	p := mgr.Profiles[id]
	if p == nil || p.DeletedAt != "" {
		return 0, fmt.Errorf("实例不存在")
	}
	root := mgr.ResolveUserDataDir(p)
	processes, err := findBrowserUserDataProcesses(root)
	if err != nil {
		return 0, fmt.Errorf("检查实例目录占用失败：%w", err)
	}
	if p.Running || len(processes) > 0 || isBrowserProfileLive(p, mgr.BrowserProcesses[id]) {
		return 0, fmt.Errorf("请先停止实例")
	}
	removed, err := scanProfileStorage(root, true, &ProfileStorageUsage{})
	if err != nil {
		return removed, fmt.Errorf("已清理 %d 字节，随后遇到错误：%w", removed, err)
	}
	return removed, nil
}
