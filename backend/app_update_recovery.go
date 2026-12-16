package backend

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"lianxiang-browser/backend/internal/backup"
	"lianxiang-browser/backend/internal/syncset"
)

// One recovery point per local state root. The previous good snapshot stays
// intact until the replacement is completely sealed and synced to disk.
func (a *App) updateRecoveryPath() (string, error) {
	home, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "链享浏览器", "recovery", syncset.Hash([]byte(a.appStateRootAbs()))[:16]+".lxrestore"), nil
}
func (a *App) protectUpdateState() error {
	if a.db == nil || a.db.GetConn() == nil {
		return fmt.Errorf("数据库未就绪")
	}
	point, err := a.beginBackupImportRollback()
	if err != nil {
		return err
	}
	defer point.cleanup()
	if !point.configState.exists {
		return fmt.Errorf("无法保存主配置")
	}
	scope := backup.Scope{Format: backup.PackageFormat, ManifestVersion: backup.ManifestVersion}
	add := func(id, source, path string, cat backup.Category) {
		scope.Entries = append(scope.Entries, backup.ScopeEntry{ID: id, SourcePath: source, ArchivePath: "payload/" + path, Category: cat, EntryType: backup.EntryTypeFile, Required: true, Exists: true})
	}
	add("database_sqlite_main", point.dbSnapshotPath, "app/database/app.db", backup.CategoryAppData)
	for _, item := range []struct {
		id, name string
		state    backupImportFileState
	}{{"system_config_main", "config.yaml", point.configState}, {"system_config_proxies", "proxies.yaml", point.proxiesState}} {
		if !item.state.exists {
			continue
		}
		source := filepath.Join(point.tempDir, item.name)
		if err = os.WriteFile(source, item.state.data, 0600); err != nil {
			return err
		}
		add(item.id, source, "system/"+item.name, backup.CategorySystemConfig)
	}
	path, err := a.updateRecoveryPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	secret, err := syncset.NewKey()
	if err != nil {
		return err
	}
	wrapped, err := protectLocalSecret(secret, true, "update-rollback")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "point-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = binary.Write(f, binary.BigEndian, uint32(len(wrapped))); err != nil {
		return err
	}
	if _, err = io.WriteString(f, wrapped); err != nil {
		return err
	}
	if _, err = sealBackupStream(f, path, scope, backup.BuildManifest(scope, a.appName(), a.appVersion(), time.Now()), secret, func(string, int, string, *backupProgressMeta) {}); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func readRecoverySecret(src io.Reader) (string, error) {
	var n uint32
	if err := binary.Read(src, binary.BigEndian, &n); err != nil || n == 0 || n > 16384 {
		return "", fmt.Errorf("更新快照无效")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(src, b); err != nil {
		return "", err
	}
	return protectLocalSecret(string(b), false, "update-rollback")
}
