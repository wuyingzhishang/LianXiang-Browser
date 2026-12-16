package backend

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"lianxiang-browser/backend/internal/backup"
	"lianxiang-browser/backend/internal/backup/channels"
	"lianxiang-browser/backend/internal/vault"
)

type encryptedChannel interface {
	channels.Client
	ListEncrypted(context.Context) ([]channels.File, error)
	ListSync(context.Context) ([]channels.File, error)
}

func (a *App) secureChannel(channel string) (encryptedChannel, error) {
	switch channel {
	case "s3":
		return a.backupS3Client(nil)
	case "openlist":
		c, err := a.backupOpenListClient(nil)
		if err != nil {
			return nil, err
		}
		if client, ok := c.(encryptedChannel); ok {
			return client, nil
		}
	}
	return nil, fmt.Errorf("请选择已配置的 OpenList 或 S3 渠道")
}
func (a *App) ListEncryptedBackups(channel string) ([]channels.File, error) {
	client, err := a.secureChannel(channel)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	return client.ListEncrypted(ctx)
}

func sealBackupStream(dst io.Writer, path string, scope backup.Scope, manifest backup.Manifest, password string, emit func(string, int, string, *backupProgressMeta)) (string, error) {
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		_, _, _, err := writeBackupStream(w, path, scope, manifest, emit)
		w.CloseWithError(err)
		done <- err
	}()
	key, err := vault.Seal(dst, r, password)
	r.CloseWithError(err)
	if writeErr := <-done; err == nil && writeErr != nil {
		return "", writeErr
	}
	return key, err
}

func (a *App) ExportEncryptedBackup(channel, password string) (result map[string]string, err error) {
	if err = vault.ValidatePassword(password); err != nil {
		return nil, err
	}
	if !a.maintenanceMu.TryLock() {
		return nil, fmt.Errorf("其他维护任务进行中")
	}
	defer a.maintenanceMu.Unlock()
	return a.exportEncryptedLocked(channel, password)
}
func (a *App) exportEncryptedLocked(channel, password string) (result map[string]string, err error) {
	if len(a.backupRunningProfileNames()) != 0 {
		return nil, fmt.Errorf("请先关闭正在运行的实例")
	}
	name := "LX-" + time.Now().Format("20060102-150405") + "-" + uuid.NewString() + ".lxbak"
	var client encryptedChannel
	var dir string
	if channel == "local" {
		dir, err = wr.OpenDirectoryDialog(a.ctx, wr.OpenDialogOptions{Title: "选择加密备份保存目录", DefaultDirectory: a.BackupGetLocalSettings().LocalDirectory})
		if err != nil || dir == "" {
			return nil, err
		}
	} else {
		client, err = a.secureChannel(channel)
		if err != nil {
			return nil, err
		}
		dir, err = os.MkdirTemp("", "lx-encrypted-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
	}
	if len(a.backupRunningProfileNames()) != 0 {
		return nil, fmt.Errorf("有实例启动，已取消备份")
	}
	if err = a.backupCheckpointSQLiteWAL(); err != nil {
		return nil, err
	}
	scope, err := a.backupBuildScope()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, name)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp)
	defer func() {
		if err != nil {
			a.backupEmitExportProgress("error", 100, "加密备份失败")
		}
	}()
	key, err := sealBackupStream(f, path, scope, backup.BuildManifest(scope, a.appName(), a.appVersion(), time.Now()), password, a.backupEmitExportProgressMeta)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err = os.Rename(tmp, path); err != nil {
		return nil, err
	}
	if client != nil {
		a.backupEmitExportProgress("uploading", 96, "正在上传加密文件…")
		ctx, cancel := context.WithTimeout(a.ctx, 2*time.Hour)
		defer cancel()
		if _, err = client.Upload(ctx, path, name); err != nil {
			return nil, err
		}
		path = name
	}
	a.backupEmitExportProgress("done", 100, "加密备份已完成")
	return map[string]string{"name": path, "recovery": key}, nil
}

func (a *App) RestoreEncryptedBackup(channel, name, secret string) (string, error) {
	if !a.maintenanceMu.TryLock() {
		return "", fmt.Errorf("其他维护任务进行中")
	}
	defer a.maintenanceMu.Unlock()
	if len(a.backupRunningProfileNames()) != 0 {
		return "", fmt.Errorf("请先关闭正在运行的实例")
	}
	dir, err := os.MkdirTemp("", "lx-restore-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	var path string
	if channel == "recovery" {
		path, err = a.updateRecoveryPath()
		if err != nil {
			return "", err
		}
	} else if channel == "local" {
		path, err = wr.OpenFileDialog(a.ctx, wr.OpenDialogOptions{Title: "选择加密备份", Filters: []wr.FileFilter{{DisplayName: "链享加密备份", Pattern: "*.lxbak"}}})
		if err != nil || path == "" {
			return "", err
		}
	} else {
		if !strings.EqualFold(filepath.Ext(name), ".lxbak") || !filepath.IsLocal(name) || filepath.Base(name) != name || strings.ContainsAny(name, "/\\:") {
			return "", fmt.Errorf("无效的备份名称")
		}
		client, err := a.secureChannel(channel)
		if err != nil {
			return "", err
		}
		ctx, cancel := context.WithTimeout(a.ctx, 2*time.Hour)
		defer cancel()
		path = filepath.Join(dir, "archive.lxbak")
		if err = client.Download(ctx, name, path); err != nil {
			return "", err
		}
	}
	src, err := os.Open(path)
	if channel == "recovery" && os.IsNotExist(err) {
		return "", fmt.Errorf("本机尚无更新前恢复点")
	}
	if err != nil {
		return "", err
	}
	defer src.Close()
	if channel == "recovery" {
		secret, err = readRecoverySecret(src)
		if err != nil {
			return "", err
		}
	}
	zipPath := filepath.Join(dir, "verified.zip")
	dst, err := os.OpenFile(zipPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	err = vault.Open(dst, src, secret, int64(backupImportUnzipLimits.MaxCompressedBytes))
	closeErr := dst.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	root, manifest, err := backupExtractAndValidate(zipPath)
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(root)
	var count int
	for _, e := range manifest.Entries {
		count += e.FileCount
	}
	choice, err := wr.MessageDialog(a.ctx, wr.MessageDialogOptions{Type: wr.QuestionDialog, Title: "确认恢复已验证的加密备份", Message: fmt.Sprintf("创建时间：%s\n共 %d 个文件。将合并数据并应用备份中的配置。仅恢复可信来源的备份，是否继续？", manifest.CreatedAt, count), Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
	if err != nil || choice != "Yes" {
		return "", err
	}
	if len(a.backupRunningProfileNames()) != 0 {
		return "", fmt.Errorf("有实例启动，已取消恢复")
	}
	result, err := a.applyVerifiedBackup(zipPath, root, manifest)
	if err != nil {
		a.backupEmitImportProgress("error", 100, "加密备份恢复失败")
		return "", err
	}
	if result["rolledBack"] == true {
		return "", fmt.Errorf("%v", result["message"])
	}
	return fmt.Sprint(result["message"]), nil
}
