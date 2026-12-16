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
	return a.fetchUpdate(version, true)
}
func (a *App) CacheVerifiedUpdate(version string) error { return a.fetchUpdate(version, false) }
func (a *App) fetchUpdate(version string, install bool) error {
	if !installerLock.TryLock() {
		return fmt.Errorf("更新正在进行中")
	}
	defer installerLock.Unlock()
	if a.isQuitRequested() {
		return fmt.Errorf("应用正在退出")
	}

	ctx := a.ctx
	if ctx == nil {
		return fmt.Errorf("应用尚未就绪")
	}
	client, err := updateClient(a, 15*time.Minute)
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	result := a.latestUpdate(ctx, client)
	if !result.OK {
		if result.RetryAtMs > 0 {
			a.emitRuntimeEvent("app:update:rate-limit", result.RetryAtMs, result.Error)
		}
		return fmt.Errorf("无法确认最新版本：%s", result.Error)
	}
	if !result.Verified {
		return fmt.Errorf("%s", result.SignatureError)
	}
	if !result.UpdateAvailable || result.LatestVersion != version || result.InstallerURL == "" {
		return fmt.Errorf("所选版本已变更或没有可校验的安装包，请重新检查更新")
	}
	exe, err := installedUpdateExecutable()
	if result.Portable {
		exe, err = portableUpdateExecutable()
	}
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(cache, "LianXiangBrowser", "updates", result.InstallerSHA256)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := filepath.Join(dir, "setup.exe")
	if err = downloadVerifiedUpdate(ctx, client, result.InstallerURL, result.InstallerSHA256, result.InstallerSize, path, func(p int64) { a.emitRuntimeEvent("app:update:progress", p) }); err != nil {
		return err
	}
	if !install {
		return nil
	}
	if !a.maintenanceMu.TryLock() {
		return fmt.Errorf("备份或同步中，稍后重试安装")
	}
	defer a.maintenanceMu.Unlock()
	if a.isQuitRequested() {
		return fmt.Errorf("应用正在退出")
	}
	if err = a.protectUpdateState(); err != nil {
		return fmt.Errorf("无法创建更新前恢复点，已取消安装：%w", err)
	}
	if err = startUpdateHelper(exe, path, result.InstallerSHA256, result.Portable); err != nil {
		return err
	}
	a.ForceQuit()
	return nil
}

func downloadVerifiedUpdate(ctx context.Context, client *http.Client, url, digest string, size int64, path string, progress func(int64)) error {
	if len(digest) != 64 || size <= 0 || size > 1<<30 {
		return fmt.Errorf("安装包缺少有效校验信息")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return fmt.Errorf("无效校验摘要")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	offset := st.Size()
	h := sha256.New()
	reset := func() error {
		offset = 0
		h.Reset()
		if err := f.Truncate(0); err != nil {
			return err
		}
		_, err := f.Seek(0, 0)
		return err
	}
	if offset > size {
		if err = reset(); err != nil {
			return err
		}
	}
	if _, err = io.CopyN(h, f, offset); err != nil {
		return err
	}
	valid := func() bool { return strings.EqualFold(hex.EncodeToString(h.Sum(nil)), digest) }
	if offset == size && !valid() {
		if err = reset(); err != nil {
			return err
		}
	}
	if offset < size {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept-Encoding", "identity")
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusOK:
			if err = reset(); err != nil {
				return err
			}
		case http.StatusPartialContent:
			if offset == 0 || resp.Header.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", offset, size-1, size) {
				_ = reset()
				return fmt.Errorf("服务器返回了不匹配的续传范围")
			}
		default:
			if resp.StatusCode == 416 {
				_ = reset()
			}
			return fmt.Errorf("下载安装包失败：HTTP %d", resp.StatusCode)
		}
		writer := &updateProgressWriter{Writer: io.MultiWriter(f, h), size: size, written: offset, report: progress}
		n, err := io.Copy(writer, io.LimitReader(resp.Body, size-offset+1))
		if err != nil {
			return err
		}
		if n+offset < size {
			return fmt.Errorf("下载未完成，下次将尝试续传")
		}
		if n+offset != size || !valid() {
			_ = reset()
			return fmt.Errorf("安装包大小或 SHA-256 校验失败")
		}
		if err = f.Sync(); err != nil {
			return err
		}
	}
	if progress != nil {
		progress(100)
	}
	return nil
}

// Reserve 100 for a verified file, and avoid flooding the desktop event loop.
type updateProgressWriter struct {
	io.Writer
	size, written, last int64
	report              func(int64)
}

func (w *updateProgressWriter) Write(data []byte) (int, error) {
	n, err := w.Writer.Write(data)
	w.written += int64(n)
	if percent := w.written * 100 / w.size; w.report != nil && percent > w.last && percent < 100 {
		w.last = percent
		w.report(percent)
	}
	return n, err
}
