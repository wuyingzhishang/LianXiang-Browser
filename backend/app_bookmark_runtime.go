package backend

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/logger"
)

// bookmarkRuntimeCheck 描述 Chrome 实际加载书签树后需要补齐与移除的默认书签。
type bookmarkRuntimeCheck struct {
	enabled  []BrowserBookmark
	disabled []BrowserBookmark
}

func (check *bookmarkRuntimeCheck) empty() bool {
	return check == nil || (len(check.enabled) == 0 && len(check.disabled) == 0)
}

func (a *App) prepareLaunchBookmarks(profile *BrowserProfile, userDataDir string, expectedArgs []string, bookmarks []BrowserBookmark) *bookmarkRuntimeCheck {
	log := logger.New("Bookmark")
	runtimeBookmarks, fingerprintURL, err := a.runtimeBookmarksForProfileExpectedArgsAndProfile(profile.ProfileId, expectedArgs, profile, bookmarks)
	if err != nil {
		log.Error("指纹检测书签生成失败", logger.F("profile_id", profile.ProfileId), logger.F("error", err.Error()))
		runtimeBookmarks = bookmarks
	}
	if fingerprintURL != "" {
		if _, err := browser.ReplaceBookmarkURL(userDataDir, fingerprintCheckBookmarkURL, fingerprintURL); err != nil {
			log.Warn("旧指纹检测书签更新失败", logger.F("profile_id", profile.ProfileId), logger.F("error", err.Error()))
		}
	}
	enabled := bookmarksForProfile(runtimeBookmarks, profile.ProfileId)
	if err := browser.SyncDefaultBookmarks(userDataDir, runtimeBookmarks, enabled); err != nil {
		log.Error("默认书签写入失败", logger.F("profile_id", profile.ProfileId), logger.F("error", err.Error()))
	}
	return encryptedBookmarkCheck(userDataDir, runtimeBookmarks, profile.ProfileId)
}

// Chrome 可能优先加载加密副本，再用它覆盖离线写入的 Bookmarks。
// 即使本次启动前文件已经齐全（例如刚手动同步），也要核对浏览器实际加载的树。
func encryptedBookmarkCheck(userDataDir string, managed []BrowserBookmark, profileID string) *bookmarkRuntimeCheck {
	encrypted := false
	for _, name := range []string{"EncryptedBookmarks2", "EncryptedBookmarks", "EncryptedAccountBookmarks2", "EncryptedAccountBookmarks"} {
		if info, err := os.Stat(filepath.Join(userDataDir, "Default", name)); err == nil && info.Mode().IsRegular() {
			encrypted = true
			break
		}
	}
	if !encrypted {
		return nil
	}
	check := &bookmarkRuntimeCheck{}
	for _, bookmark := range managed {
		if strings.TrimSpace(bookmark.Name) == "" || strings.TrimSpace(bookmark.URL) == "" {
			continue
		}
		if bookmarkEnabledForProfile(bookmark, profileID) {
			check.enabled = append(check.enabled, bookmark)
		} else {
			check.disabled = append(check.disabled, bookmark)
		}
	}
	if check.empty() {
		return nil
	}
	return check
}

// checkBrowserBookmarksAsync 在后台核对浏览器实际加载的书签树，启动流程不等待。
func (a *App) checkBrowserBookmarksAsync(profileID string, debugPort int, monitor *browserProcessMonitor, check *bookmarkRuntimeCheck) {
	if a == nil || check.empty() {
		return
	}
	go func() {
		warning := checkBrowserBookmarks(profileID, debugPort, check)
		if warning == "" {
			return
		}
		snapshot, changed := a.applyBookmarkCheckWarningForMonitor(profileID, debugPort, monitor, warning)
		if changed && snapshot != nil && a.browserProcessMonitorIsCurrent(profileID, monitor) {
			a.emitBrowserInstanceUpdated(snapshot)
		}
	}()
}

func (a *App) applyBookmarkCheckWarningForMonitor(profileID string, debugPort int, monitor *browserProcessMonitor, warning string) (*BrowserProfile, bool) {
	if warning == "" || a == nil || a.browserMgr == nil {
		return nil, false
	}
	a.browserMgr.Mutex.Lock()
	defer a.browserMgr.Mutex.Unlock()
	if !a.browserProcessMonitorIsCurrentLocked(profileID, monitor) {
		return nil, false
	}
	profile, exists := a.browserMgr.Profiles[profileID]
	if !exists || profile == nil || !profile.Running || profile.DebugPort != debugPort {
		return nil, false
	}
	merged := joinBrowserStartWarnings(profile.RuntimeWarning, warning)
	if merged == profile.RuntimeWarning && profile.LastError == "" {
		return copyBrowserProfileSnapshot(profile), false
	}
	profile.RuntimeWarning = merged
	profile.LastError = ""
	return copyBrowserProfileSnapshot(profile), true
}

func checkBrowserBookmarks(profileID string, debugPort int, check *bookmarkRuntimeCheck) string {
	if check.empty() {
		return ""
	}
	counts, err := syncBrowserBookmarks(debugPort, check)
	log := logger.New("Bookmark")
	if err != nil {
		log.Warn("实例书签核对失败", logger.F("profile_id", profileID), logger.F("error", err.Error()))
		return "未能核对实例默认书签：" + err.Error()
	}
	if counts.added > 0 || counts.removed > 0 {
		log.Info("已核对实例默认书签",
			logger.F("profile_id", profileID),
			logger.F("added", counts.added),
			logger.F("removed", counts.removed),
		)
	}
	return ""
}

//go:embed bookmark_runtime.js
var bookmarkSyncScript string

const (
	bookmarkManagerURL     = "chrome://bookmarks/"
	bookmarkSyncTimeout    = 5 * time.Second
	bookmarkSyncRetryDelay = 50 * time.Millisecond
)

type bookmarkSyncCounts struct {
	added        int
	failed       int
	removed      int
	removeFailed int
}

var errBookmarkScriptFailed = errors.New("浏览器书签 API 调用失败")

// 只操作本次创建的后台书签管理页，不复用、导航或关闭用户的标签页。
func syncBrowserBookmarks(debugPort int, check *bookmarkRuntimeCheck) (bookmarkSyncCounts, error) {
	var zero bookmarkSyncCounts
	if check.empty() {
		return zero, nil
	}
	target, err := cdpBrowserCallResult(debugPort, "Target.createTarget", map[string]any{
		"url": bookmarkManagerURL, "background": true,
	})
	if err != nil {
		return zero, err
	}
	id, _ := target["targetId"].(string)
	if id == "" {
		return zero, fmt.Errorf("未找到书签管理页 ID")
	}
	defer cdpBrowserCallResult(debugPort, "Target.closeTarget", map[string]any{"targetId": id})

	type item struct {
		Name   string
		URL    string
		Folder string
	}
	items := make([]item, 0, len(check.enabled))
	for _, b := range check.enabled {
		items = append(items, item{b.Name, b.URL, b.Folder})
	}
	removals := make([]item, 0, len(check.disabled))
	for _, b := range check.disabled {
		removals = append(removals, item{b.Name, b.URL, b.Folder})
	}
	itemsData, err := json.Marshal(items)
	if err != nil {
		return zero, err
	}
	removalsData, err := json.Marshal(removals)
	if err != nil {
		return zero, err
	}
	params := map[string]any{
		"expression":   "(" + bookmarkSyncScript + ")(" + string(itemsData) + "," + string(removalsData) + ")",
		"awaitPromise": true, "returnByValue": true,
	}
	// 页面刚创建或正在导航时 Runtime.evaluate 可能暂时失败（尚无执行上下文），
	// 这类错误要在截止时间内重试，不能直接放弃本次核对。
	deadline := time.Now().Add(bookmarkSyncTimeout)
	var lastErr error
	for {
		counts, loading, attemptErr := evaluateBookmarkSync(debugPort, id, params)
		if attemptErr == nil && !loading {
			if counts.failed > 0 || counts.removeFailed > 0 {
				return counts, bookmarkSyncFailureError(counts)
			}
			return counts, nil
		}
		if errors.Is(attemptErr, errBookmarkScriptFailed) {
			return zero, attemptErr
		}
		lastErr = attemptErr
		if !time.Now().Before(deadline) {
			break
		}
		time.Sleep(bookmarkSyncRetryDelay)
	}
	if lastErr != nil {
		return zero, lastErr
	}
	return zero, fmt.Errorf("等待书签管理页就绪超时")
}

func evaluateBookmarkSync(debugPort int, targetID string, params map[string]any) (bookmarkSyncCounts, bool, error) {
	body, err := cdpGetEndpointBody(debugPort, "/json/list")
	if err != nil {
		return bookmarkSyncCounts{}, false, err
	}
	var pages []struct {
		ID, Type, URL, WebSocketDebuggerURL string
	}
	if err := json.Unmarshal(body, &pages); err != nil {
		return bookmarkSyncCounts{}, false, err
	}
	for _, page := range pages {
		if page.ID != targetID || page.Type != "page" || page.URL != bookmarkManagerURL || page.WebSocketDebuggerURL == "" {
			continue
		}
		result, err := cdpTargetCallResult(page.WebSocketDebuggerURL, "Runtime.evaluate", params)
		if err != nil {
			return bookmarkSyncCounts{}, false, err
		}
		if result["exceptionDetails"] != nil {
			return bookmarkSyncCounts{}, false, errBookmarkScriptFailed
		}
		remote, _ := result["result"].(map[string]any)
		if remote["value"] == "loading" {
			return bookmarkSyncCounts{}, true, nil
		}
		counts, ok := parseBookmarkSyncCounts(remote)
		if !ok {
			return bookmarkSyncCounts{}, false, fmt.Errorf("浏览器未返回书签同步结果")
		}
		return counts, false, nil
	}
	return bookmarkSyncCounts{}, true, nil
}

func parseBookmarkSyncCounts(remote map[string]any) (bookmarkSyncCounts, bool) {
	value, _ := remote["value"].(map[string]any)
	added, addedOK := value["added"].(float64)
	failed, failedOK := value["failed"].(float64)
	if !addedOK || !failedOK {
		return bookmarkSyncCounts{}, false
	}
	removed, _ := value["removed"].(float64)
	removeFailed, _ := value["removeFailed"].(float64)
	return bookmarkSyncCounts{
		added:        int(added),
		failed:       int(failed),
		removed:      int(removed),
		removeFailed: int(removeFailed),
	}, true
}

func bookmarkSyncFailureError(counts bookmarkSyncCounts) error {
	parts := make([]string, 0, 2)
	if counts.failed > 0 {
		parts = append(parts, fmt.Sprintf("已补齐 %d 条，%d 条写入失败", counts.added, counts.failed))
	}
	if counts.removeFailed > 0 {
		parts = append(parts, fmt.Sprintf("已移除 %d 条，%d 条移除失败", counts.removed, counts.removeFailed))
	}
	return fmt.Errorf("%s", strings.Join(parts, "；"))
}
