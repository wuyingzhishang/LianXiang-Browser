package backend

import (
	"context"
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

//go:embed update_public_key.txt
var updatePublicKey string

// Only the signed payload, never its legacy outer fields, authorizes installation.
func verifiedRelease(envelope githubLatestRelease, key string) (githubLatestRelease, error) {
	pub, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return githubLatestRelease{}, fmt.Errorf("此构建尚未配置更新公钥，请从发布页手动更新")
	}
	sig, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || !ed25519.Verify(pub, []byte(envelope.Signed), sig) {
		return githubLatestRelease{}, fmt.Errorf("更新清单缺少有效签名，请从发布页核实版本")
	}
	var signed githubLatestRelease
	if err = json.Unmarshal([]byte(envelope.Signed), &signed); err != nil {
		return githubLatestRelease{}, err
	}
	return signed, nil
}
func updateClient(a *App, timeout time.Duration) (*http.Client, error) {
	c, _, err := a.unifiedProxyCoreHTTPClient(timeout, os.Getenv("LX_UPDATE_PROXY"))
	if err != nil {
		return nil, fmt.Errorf("更新代理不可用，请检查当前连接栈与 LX_UPDATE_PROXY")
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return fmt.Errorf("不安全的更新重定向")
		}
		return nil
	}
	return c, nil
}
func (a *App) latestUpdate(ctx context.Context, client *http.Client) updateCheckResult {
	endpoint := latestManifestURL
	if mirror := strings.TrimSpace(os.Getenv("LX_UPDATE_MANIFEST")); mirror != "" {
		u, err := url.Parse(mirror)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return updateCheckResult{Error: "更新镜像必须是 HTTPS 清单地址"}
		}
		endpoint = mirror
	}
	var result updateCheckResult
	if endpoint != latestManifestURL {
		probe, stop := context.WithTimeout(ctx, 5*time.Second)
		result = checkForUpdates(probe, a.appVersion(), endpoint, client)
		stop()
	}
	if !result.OK || !result.Verified || (result.UpdateAvailable && result.InstallerURL == "") {
		result = releaseChecks.latest(ctx, a.appVersion(), latestManifestURL, latestReleaseAPIURL, client)
	}
	if !result.Verified {
		result.InstallerURL = ""
		return result
	}
	if _, err := installedUpdateExecutable(); err != nil {
		if _, err = portableUpdateExecutable(); err == nil {
			result.Portable = true
			result.InstallerURL = result.PortableURL
			result.InstallerSHA256 = result.PortableHash
			result.InstallerSize = result.PortableSize
		}
	}
	return result
}
