package backend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	updateRepository    = "wuyingzhishang/LianXiang-Browser"
	updateReleasesURL   = "https://github.com/" + updateRepository + "/releases"
	latestManifestURL   = updateReleasesURL + "/latest/download/latest.json"
	latestReleaseAPIURL = "https://api.github.com/repos/" + updateRepository + "/releases/latest"
	updateCheckTimeout  = 12 * time.Second
)

var stableUpdateTag = regexp.MustCompile(`^[vV]?[0-9]+\.[0-9]+\.[0-9]+(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

// Both the settings page and installer revalidate against the same GitHub quota.
var releaseChecks updateCheckBackoff

type updateCheckBackoff struct {
	mu        sync.Mutex
	retryAtMs int64
}

func (b *updateCheckBackoff) check(ctx context.Context, version, endpoint string, client *http.Client) updateCheckResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	if time.Now().UnixMilli() < b.retryAtMs {
		return limitedUpdateCheck(version, b.retryAtMs)
	}
	result := checkReleaseAPI(ctx, version, endpoint, client)
	b.retryAtMs = result.RetryAtMs
	return result
}

// GitHub release metadata can locate the signed manifest, but cannot authorize installation.
func (b *updateCheckBackoff) latest(ctx context.Context, version, manifest, api string, client *http.Client) updateCheckResult {
	ctx, cancel := context.WithTimeout(ctx, updateCheckTimeout)
	defer cancel()
	probe, stop := context.WithTimeout(ctx, 5*time.Second)
	result := checkForUpdates(probe, version, manifest, client)
	stop()
	if result.OK && result.Verified && (!result.UpdateAvailable || result.InstallerURL != "") {
		return result
	}
	return b.check(ctx, version, api, client)
}

func checkReleaseAPI(ctx context.Context, version, endpoint string, client *http.Client) updateCheckResult {
	release, result := fetchUpdateRelease(ctx, version, endpoint, client, "application/vnd.github+json")
	if result.Error != "" {
		return result
	}
	result = release.evaluate(result)
	if !result.OK || !result.UpdateAvailable {
		return result
	}
	for _, asset := range release.Assets {
		if asset.Name != "latest.json" || asset.State != "uploaded" || asset.ID <= 0 {
			continue
		}
		// Use the API asset endpoint so a failed /latest/download redirect isn't retried.
		assetURL := fmt.Sprintf("%s/assets/%d", strings.TrimSuffix(endpoint, "/latest"), asset.ID)
		manifest := checkForUpdates(ctx, version, assetURL, client)
		switch {
		case manifest.RetryAtMs > 0:
			return manifest
		case manifest.SignatureError != "":
			result.SignatureError = manifest.SignatureError
		case !manifest.OK || !manifest.Verified:
			result.SignatureError = "无法获取有效的更新清单，请稍后重试或查看发布页"
		case manifest.ReleaseURL != result.ReleaseURL:
			result.SignatureError = "更新清单与发布版本不一致，请重新检查更新"
		default:
			return manifest
		}
		return result
	}
	result.SignatureError = "此版本未提供更新清单，请从发布页手动更新"
	return result
}

type updateCheckResult struct {
	Verified, Portable                               bool
	Notes, SignatureError, PortableURL, PortableHash string
	PortableSize                                     int64
	OK                                               bool
	CurrentVersion                                   string
	LatestVersion                                    string
	UpdateAvailable                                  bool
	ReleaseURL                                       string
	InstallerURL                                     string
	InstallerSHA256                                  string
	InstallerSize                                    int64
	RetryAtMs                                        int64
	Error                                            string
}

type githubLatestRelease struct {
	Signed     string              `json:"signed"`
	Signature  string              `json:"signature"`
	Notes      string              `json:"body"`
	TagName    string              `json:"tag_name"`
	Draft      bool                `json:"draft"`
	Prerelease bool                `json:"prerelease"`
	Assets     []githubUpdateAsset `json:"assets"`
}

type githubUpdateAsset struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	State       string `json:"state"`
	Size        int64  `json:"size"`
	Digest      string `json:"digest"`
	DownloadURL string `json:"browser_download_url"`
}

// CheckForUpdates 检查 GitHub Releases 中的最新稳定版本。
func (a *App) CheckForUpdates() map[string]interface{} {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	client, err := updateClient(a, updateCheckTimeout)
	if err != nil {
		return map[string]interface{}{"ok": false, "error": err.Error()}
	}
	defer client.CloseIdleConnections()
	result := a.latestUpdate(ctx, client)
	reason := ""
	if result.UpdateAvailable {
		if !result.Verified {
			reason = result.SignatureError
		} else if result.InstallerURL == "" {
			reason = "此版本尚未发布可校验的 Windows 安装包"
		} else if _, err := installedUpdateExecutable(); err != nil && !result.Portable {
			reason = err.Error()
		}
	}
	return map[string]interface{}{
		"ok":                       result.OK,
		"currentVersion":           result.CurrentVersion,
		"latestVersion":            result.LatestVersion,
		"updateAvailable":          result.UpdateAvailable,
		"notes":                    result.Notes,
		"verified":                 result.Verified,
		"portable":                 result.Portable,
		"installerSize":            result.InstallerSize,
		"releaseUrl":               result.ReleaseURL,
		"canInstall":               result.UpdateAvailable && reason == "",
		"installUnavailableReason": reason,
		"retryAtMs":                result.RetryAtMs,
		"error":                    result.Error,
	}
}

func checkForUpdates(ctx context.Context, currentVersion string, endpoint string, client *http.Client) updateCheckResult {
	release, result := fetchUpdateRelease(ctx, currentVersion, endpoint, client, "application/octet-stream")
	if result.Error != "" {
		return result
	}
	signed, err := verifiedRelease(release, updatePublicKey)
	if err != nil {
		result.SignatureError = err.Error()
		return result
	}
	result.Verified = true
	return signed.evaluate(result)
}

func fetchUpdateRelease(ctx context.Context, currentVersion, endpoint string, client *http.Client, accept string) (githubLatestRelease, updateCheckResult) {
	var release githubLatestRelease
	result := updateCheckResult{CurrentVersion: normalizeUpdateVersion(currentVersion)}
	if result.CurrentVersion == "" || strings.EqualFold(result.CurrentVersion, "unknown") {
		result.Error = "当前应用版本未知"
		return release, result
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		result.Error = fmt.Sprintf("创建更新请求失败: %v", err)
		return release, result
	}
	request.Header.Set("Accept", accept)
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	request.Header.Set("User-Agent", "LianXiangBrowser/"+result.CurrentVersion)

	if client == nil {
		client = &http.Client{Timeout: updateCheckTimeout}
	}
	response, err := client.Do(request)
	if err != nil {
		result.Error = fmt.Sprintf("更新检查请求失败: %v", err)
		return release, result
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		if retryAt := githubUpdateRetryAt(response, time.Now()); !retryAt.IsZero() {
			return release, limitedUpdateCheck(result.CurrentVersion, retryAt.UnixMilli())
		}
		result.Error = fmt.Sprintf("更新服务返回 HTTP %d", response.StatusCode)
		return release, result
	}

	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&release); err != nil {
		result.Error = fmt.Sprintf("更新信息解析失败: %v", err)
	}
	return release, result
}

func (release githubLatestRelease) evaluate(result updateCheckResult) updateCheckResult {
	if release.Draft || release.Prerelease || !stableUpdateTag.MatchString(release.TagName) {
		result.Error = "更新服务未返回有效的稳定版本"
		return result
	}
	result.LatestVersion = normalizeUpdateVersion(release.TagName)
	result.ReleaseURL = updateReleasesURL + "/tag/" + release.TagName

	comparison, err := compareUpdateVersions(result.CurrentVersion, result.LatestVersion)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.OK = true
	result.UpdateAvailable = comparison < 0
	if result.Verified {
		result.Notes = release.Notes
	}
	if result.Verified && result.UpdateAvailable {
		release.selectInstaller(&result)
		portable := updateCheckResult{Verified: result.Verified}
		release.selectAsset(&portable, "LianXiangBrowser-"+strings.TrimLeft(release.TagName, "vV")+"-windows-amd64.exe")
		result.PortableURL = portable.InstallerURL
		result.PortableHash = portable.InstallerSHA256
		result.PortableSize = portable.InstallerSize
	}
	return result
}

func limitedUpdateCheck(version string, retryAtMs int64) updateCheckResult {
	return updateCheckResult{
		CurrentVersion: normalizeUpdateVersion(version),
		RetryAtMs:      retryAtMs,
		Error:          fmt.Sprintf("GitHub 更新检查已限流，可在 %s 后重试", time.UnixMilli(retryAtMs).Local().Format("2006-01-02 15:04:05")),
	}
}

// GitHub reports primary limits with a reset timestamp and secondary limits with
// Retry-After or a rate-limit message. An unrelated 403 must remain an ordinary error.
func githubUpdateRetryAt(response *http.Response, now time.Time) time.Time {
	if response.StatusCode != http.StatusTooManyRequests && response.StatusCode != http.StatusForbidden {
		return time.Time{}
	}
	header := response.Header
	retryAfter := strings.TrimSpace(header.Get("Retry-After"))
	remaining := strings.TrimSpace(header.Get("X-RateLimit-Remaining"))
	exhausted := remaining == "0"
	if response.StatusCode == http.StatusForbidden && !exhausted && retryAfter == "" {
		var body struct{ Message string }
		if err := json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&body); err != nil ||
			!strings.Contains(strings.ToLower(body.Message), "rate limit") {
			return time.Time{}
		}
	}
	var retryAt time.Time
	if delay, err := strconv.ParseUint(retryAfter, 10, 32); err == nil {
		retryAt = now.Add(time.Duration(delay) * time.Second)
	} else if date, err := http.ParseTime(retryAfter); err == nil {
		retryAt = date
	}
	if exhausted || remaining == "" {
		if reset, err := strconv.ParseUint(header.Get("X-RateLimit-Reset"), 10, 40); err == nil {
			resetAt := time.Unix(int64(reset), 0)
			if resetAt.After(retryAt) {
				retryAt = resetAt
			}
		}
	}
	if !retryAt.After(now) {
		return now.Add(time.Minute)
	}
	return retryAt
}

func (release githubLatestRelease) selectInstaller(result *updateCheckResult) {
	version := strings.TrimPrefix(strings.TrimPrefix(release.TagName, "v"), "V")
	release.selectAsset(result, "LianXiangBrowser-Setup-"+version+".exe")
}
func (release githubLatestRelease) selectAsset(result *updateCheckResult, name string) {
	expectedURL := updateReleasesURL + "/download/" + release.TagName + "/" + name
	for _, asset := range release.Assets {
		if asset.Name != name || asset.State != "uploaded" || asset.Size <= 0 || asset.Size > 1<<30 {
			continue
		}
		assetURL, err := url.Parse(asset.DownloadURL)
		if err != nil {
			continue
		}
		// GitHub can encode the '+' in release tags and asset names.
		assetURL.RawPath = ""
		if assetURL.String() != expectedURL && !(result.Verified && assetURL.Scheme == "https" && assetURL.Hostname() != "" && assetURL.User == nil && strings.HasSuffix(assetURL.Path, "/"+name)) {
			continue
		}
		digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
		if !ok || len(digest) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(digest); err != nil {
			continue
		}
		result.InstallerURL = assetURL.String()
		result.InstallerSHA256 = strings.ToLower(digest)
		result.InstallerSize = asset.Size
		return
	}
}

func normalizeUpdateVersion(value string) string {
	version := strings.TrimSpace(value)
	version = strings.TrimPrefix(version, "v")
	version = strings.TrimPrefix(version, "V")
	if metadataIndex := strings.Index(version, "+"); metadataIndex >= 0 {
		version = version[:metadataIndex]
	}
	return strings.TrimSpace(version)
}

func compareUpdateVersions(left string, right string) (int, error) {
	leftVersion, err := parseUpdateVersion(left)
	if err != nil {
		return 0, err
	}
	rightVersion, err := parseUpdateVersion(right)
	if err != nil {
		return 0, err
	}

	coreLength := len(leftVersion.core)
	if len(rightVersion.core) > coreLength {
		coreLength = len(rightVersion.core)
	}
	for index := 0; index < coreLength; index++ {
		leftPart := 0
		if index < len(leftVersion.core) {
			leftPart = leftVersion.core[index]
		}
		rightPart := 0
		if index < len(rightVersion.core) {
			rightPart = rightVersion.core[index]
		}
		if leftPart < rightPart {
			return -1, nil
		}
		if leftPart > rightPart {
			return 1, nil
		}
	}

	if len(leftVersion.prerelease) == 0 && len(rightVersion.prerelease) > 0 {
		return 1, nil
	}
	if len(leftVersion.prerelease) > 0 && len(rightVersion.prerelease) == 0 {
		return -1, nil
	}
	for index := 0; index < len(leftVersion.prerelease) && index < len(rightVersion.prerelease); index++ {
		comparison := compareUpdatePrereleasePart(leftVersion.prerelease[index], rightVersion.prerelease[index])
		if comparison != 0 {
			return comparison, nil
		}
	}
	if len(leftVersion.prerelease) < len(rightVersion.prerelease) {
		return -1, nil
	}
	if len(leftVersion.prerelease) > len(rightVersion.prerelease) {
		return 1, nil
	}
	return 0, nil
}

type parsedUpdateVersion struct {
	core       []int
	prerelease []string
}

func parseUpdateVersion(value string) (parsedUpdateVersion, error) {
	normalized := normalizeUpdateVersion(value)
	if normalized == "" {
		return parsedUpdateVersion{}, fmt.Errorf("版本号为空")
	}
	parts := strings.SplitN(normalized, "-", 2)
	coreParts := strings.Split(parts[0], ".")
	parsed := parsedUpdateVersion{core: make([]int, 0, len(coreParts))}
	for _, part := range coreParts {
		if part == "" {
			return parsedUpdateVersion{}, fmt.Errorf("无效版本号: %s", value)
		}
		for _, character := range part {
			if character < '0' || character > '9' {
				return parsedUpdateVersion{}, fmt.Errorf("无效版本号: %s", value)
			}
		}
		parsedNumber, err := strconv.Atoi(part)
		if err != nil {
			return parsedUpdateVersion{}, fmt.Errorf("无效版本号: %s", value)
		}
		parsed.core = append(parsed.core, parsedNumber)
	}
	if len(parts) == 2 {
		for _, identifier := range strings.Split(parts[1], ".") {
			if identifier == "" {
				return parsedUpdateVersion{}, fmt.Errorf("无效版本号: %s", value)
			}
			parsed.prerelease = append(parsed.prerelease, identifier)
		}
	}
	return parsed, nil
}

func compareUpdatePrereleasePart(left string, right string) int {
	leftNumber, leftIsNumber := parseUpdatePrereleaseNumber(left)
	rightNumber, rightIsNumber := parseUpdatePrereleaseNumber(right)
	if leftIsNumber && rightIsNumber {
		if leftNumber < rightNumber {
			return -1
		}
		if leftNumber > rightNumber {
			return 1
		}
		return 0
	}
	if leftIsNumber != rightIsNumber {
		if leftIsNumber {
			return -1
		}
		return 1
	}
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func parseUpdatePrereleaseNumber(value string) (int, bool) {
	if value == "" {
		return 0, false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return 0, false
		}
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, false
	}
	return parsed, true
}
