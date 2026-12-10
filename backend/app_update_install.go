package backend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var installerLock sync.Mutex

// DownloadAndInstallUpdate accepts a version only. URLs and hashes come from the release service.
func (a *App) DownloadAndInstallUpdate(version string) error {
	if !installerLock.TryLock() {
		return fmt.Errorf("更新正在进行中")
	}
	defer installerLock.Unlock()
	if a.isQuitRequested() {
		return fmt.Errorf("应用正在退出")
	}
	exe, err := installedUpdateExecutable()
	if err != nil {
		return err
	}
	ctx := a.ctx
	if ctx == nil {
		return fmt.Errorf("应用尚未就绪")
	}
	client, _, err := a.unifiedProxyCoreHTTPClient(15*time.Minute, "")
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	checkCtx, cancel := context.WithTimeout(ctx, updateCheckTimeout)
	result := releaseChecks.check(checkCtx, a.appVersion(), latestReleaseAPIURL, client)
	cancel()
	if !result.OK {
		if result.RetryAtMs > 0 {
			a.emitRuntimeEvent("app:update:rate-limit", result.RetryAtMs, result.Error)
		}
		return fmt.Errorf("无法确认最新版本：%s", result.Error)
	}
	if !result.UpdateAvailable || result.LatestVersion != version || result.InstallerURL == "" {
		return fmt.Errorf("所选版本已变更或没有可校验的安装包，请重新检查更新")
	}
	dir, err := os.MkdirTemp("", "lianxiang-update-")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "setup.exe")
	if err := downloadVerifiedUpdate(ctx, client, result.InstallerURL, result.InstallerSHA256, result.InstallerSize, path); err != nil {
		os.RemoveAll(dir)
		return err
	}
	if err := startUpdateHelper(exe, path, result.InstallerSHA256); err != nil {
		os.RemoveAll(dir)
		return err
	}
	a.ForceQuit()
	return nil
}

func downloadVerifiedUpdate(ctx context.Context, client *http.Client, url, digest string, size int64, path string) error {
	if len(digest) != 64 || size <= 0 || size > 1<<30 {
		return fmt.Errorf("安装包缺少有效校验信息")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载安装包失败：HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, size+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n != size || !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), digest) {
		return fmt.Errorf("安装包大小或 SHA-256 校验失败")
	}
	return nil
}
