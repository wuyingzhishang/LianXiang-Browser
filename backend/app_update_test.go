package backend

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testManifestSigner(t *testing.T) func(string) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	original := updatePublicKey
	updatePublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { updatePublicKey = original })
	return func(payload string) string {
		data, err := json.Marshal(githubLatestRelease{
			Signed:    payload,
			Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(payload))),
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func TestCheckForUpdatesDetectsNewRelease(t *testing.T) {
	body := testManifestSigner(t)(`{
			"tag_name":"v1.9.4",
			"assets":[
				{"name":"LianXiangBrowser-1.9.4-windows-amd64.exe","state":"uploaded","size":38158848,
				 "digest":"sha256:b69212ecfa3b33794c0cb9126ccf3010231a881692adb4ff3102246c4265c47c",
				 "browser_download_url":"https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.4/LianXiangBrowser-1.9.4-windows-amd64.exe"},
				{"name":"LianXiangBrowser-Setup-1.9.4.exe","state":"uploaded","size":30793294,
				 "digest":"sha256:081df390c5f4ac8fc087a39303b43a6324d5ac7399affa7114dbf678ecfa4fce",
				 "browser_download_url":"https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.4/LianXiangBrowser-Setup-1.9.4.exe"}
			]}`)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, body)
	}))
	defer server.Close()

	result := checkForUpdates(context.Background(), "1.8.0", server.URL, server.Client())
	if !result.OK || !result.Verified || result.PortableSize != 38158848 {
		t.Fatalf("checkForUpdates failed: %+v", result)
	}
	if !result.UpdateAvailable {
		t.Fatalf("expected update available: %+v", result)
	}
	if result.LatestVersion != "1.9.4" || result.ReleaseURL != "https://github.com/wuyingzhishang/LianXiang-Browser/releases/tag/v1.9.4" {
		t.Fatalf("unexpected release: %+v", result)
	}
	if result.InstallerURL != "https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.4/LianXiangBrowser-Setup-1.9.4.exe" ||
		result.InstallerSHA256 != "081df390c5f4ac8fc087a39303b43a6324d5ac7399affa7114dbf678ecfa4fce" || result.InstallerSize != 30793294 {
		t.Fatalf("unexpected installer: %+v", result)
	}
}

func TestSelectUpdateInstallerRequiresOfficialVerifiedAsset(t *testing.T) {
	const installer = "LianXiangBrowser-Setup-1.9.4.exe"
	valid := githubUpdateAsset{
		Name: installer, State: "uploaded", Size: 1024, Digest: "sha256:" + strings.Repeat("0", 64),
		DownloadURL: updateReleasesURL + "/download/v1.9.4/" + installer,
	}
	cases := []struct {
		name   string
		change func(*githubUpdateAsset)
	}{
		{"other repository", func(a *githubUpdateAsset) {
			a.DownloadURL = strings.Replace(a.DownloadURL, updateRepository, "black-ant/Ant-Browser", 1)
		}},
		{"different release", func(a *githubUpdateAsset) { a.DownloadURL = strings.Replace(a.DownloadURL, "/v1.9.4/", "/v1.9.3/", 1) }},
		{"unfinished upload", func(a *githubUpdateAsset) { a.State = "starter" }},
		{"missing digest", func(a *githubUpdateAsset) { a.Digest = "" }},
		{"invalid sha256", func(a *githubUpdateAsset) { a.Digest = "sha256:" + strings.Repeat("Z", 64) }},
		{"zero size", func(a *githubUpdateAsset) { a.Size = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asset := valid
			tc.change(&asset)
			release := githubLatestRelease{TagName: "v1.9.4", Assets: []githubUpdateAsset{asset}}
			var result updateCheckResult
			release.selectInstaller(&result)
			if result.InstallerURL != "" || result.InstallerSHA256 != "" || result.InstallerSize != 0 {
				t.Fatalf("accepted invalid installer: %+v", result)
			}
		})
	}
}

func TestCheckForUpdatesRejectsUnpublishedOrPrereleaseTags(t *testing.T) {
	sign := testManifestSigner(t)
	for _, body := range []string{
		`{"tag_name":"v2.0.0","draft":true}`,
		`{"tag_name":"v2.0.0","prerelease":true}`,
		`{"tag_name":"v2.0.0-beta.1"}`,
		`{"tag_name":"v2.0.0+bad/path"}`,
	} {
		manifest := sign(body)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, manifest)
		}))
		result := checkForUpdates(context.Background(), "1.9.4", server.URL, server.Client())
		server.Close()
		if result.OK || result.UpdateAvailable || result.ReleaseURL != "" {
			t.Errorf("accepted invalid release %s: %+v", body, result)
		}
	}
}

func TestCheckForUpdatesReportsNoUpdate(t *testing.T) {
	body := testManifestSigner(t)(`{"tag_name":"v1.8.0","name":"1.8.0"}`)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, body)
	}))
	defer server.Close()

	result := checkForUpdates(context.Background(), "1.8.0", server.URL, server.Client())
	if !result.OK {
		t.Fatalf("checkForUpdates failed: %+v", result)
	}
	if result.UpdateAvailable {
		t.Fatalf("expected no update: %+v", result)
	}
}

func TestCheckForUpdatesReportsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "service unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	result := checkForUpdates(context.Background(), "1.8.0", server.URL, server.Client())
	if result.OK {
		t.Fatalf("expected HTTP error: %+v", result)
	}
	if result.Error != "更新服务返回 HTTP 503" {
		t.Fatalf("error = %q, want HTTP 503 error", result.Error)
	}
}

func TestGitHubUpdateRetryAt(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	reset := strconv.FormatInt(now.Add(4*time.Minute).Unix(), 10)
	tests := []struct {
		name, after, remaining, reset, body string
		status                              int
		wait                                time.Duration
	}{
		{name: "retry seconds", status: 429, after: "15", wait: 15 * time.Second},
		{name: "retry HTTP date", status: 403, after: now.Add(time.Hour).Format(http.TimeFormat), wait: time.Hour},
		{name: "primary reset", status: 403, remaining: "0", reset: reset, wait: 4 * time.Minute},
		{name: "reset with no remaining count", status: 429, reset: reset, wait: 4 * time.Minute},
		{name: "respect both limits", status: 429, after: "30", remaining: "0", reset: reset, wait: 4 * time.Minute},
		{name: "secondary limit with unused primary quota", status: 403, remaining: "57", reset: reset, body: `{"message":"You have exceeded a secondary rate limit."}`, wait: time.Minute},
		{name: "malformed header", status: 429, after: "bad", wait: time.Minute},
		{name: "expired reset", status: 403, remaining: "0", reset: "1", wait: time.Minute},
		{name: "ordinary forbidden", status: 403, remaining: "57", body: `{"message":"Forbidden"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			response := &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}
			response.Header.Set("Retry-After", tc.after)
			response.Header.Set("X-RateLimit-Remaining", tc.remaining)
			response.Header.Set("X-RateLimit-Reset", tc.reset)
			retryAt := githubUpdateRetryAt(response, now)
			if tc.wait == 0 && !retryAt.IsZero() || tc.wait != 0 && !retryAt.Equal(now.Add(tc.wait)) {
				t.Fatalf("retryAt = %v, want delay %v", retryAt, tc.wait)
			}
		})
	}
}

func TestReleaseChecksRespectCooldownAndResume(t *testing.T) {
	var checks updateCheckBackoff
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "15")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, `{"tag_name":"v1.9.5"}`)
	}))
	defer server.Close()
	check := func() updateCheckResult {
		return checks.check(context.Background(), "1.9.4", server.URL, server.Client())
	}
	limited := check()
	if limited.OK || limited.RetryAtMs <= time.Now().UnixMilli() {
		t.Fatalf("missing cooldown: %+v", limited)
	}
	if result := check(); calls != 1 || result != limited {
		t.Fatalf("unexpected retry during cooldown: %+v, calls = %d", result, calls)
	}
	checks.retryAtMs = time.Now().Add(-time.Second).UnixMilli()
	if result := check(); calls != 2 || !result.OK || result.LatestVersion != "1.9.5" || result.RetryAtMs != 0 {
		t.Fatalf("expired cooldown did not resume: %+v, calls = %d", result, calls)
	}
}

func TestCheckForUpdatesReportsInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"tag_name":`))
	}))
	defer server.Close()

	result := checkForUpdates(context.Background(), "1.8.0", server.URL, server.Client())
	if result.OK {
		t.Fatalf("expected invalid response error: %+v", result)
	}
	if result.Error == "" {
		t.Fatal("expected invalid response error")
	}
}

func TestCheckForUpdatesDoesNotRequestWithUnknownCurrentVersion(t *testing.T) {
	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = true
	}))
	defer server.Close()

	result := checkForUpdates(context.Background(), "unknown", server.URL, server.Client())
	if result.OK || result.Error != "当前应用版本未知" {
		t.Fatalf("expected unknown version error: %+v", result)
	}
	if requested {
		t.Fatal("update check requested release data with unknown current version")
	}
}

func TestCompareUpdateVersionsHandlesPrerelease(t *testing.T) {
	cases := []struct {
		left  string
		right string
		want  int
	}{
		{left: "v1.8.0", right: "1.8.0", want: 0},
		{left: "1.8.0-beta.1", right: "1.8.0", want: -1},
		{left: "1.8.0", right: "1.8.1", want: -1},
		{left: "1.9.0", right: "1.8.1", want: 1},
	}

	for _, item := range cases {
		got, err := compareUpdateVersions(item.left, item.right)
		if err != nil {
			t.Fatalf("compareUpdateVersions(%q, %q) failed: %v", item.left, item.right, err)
		}
		if got != item.want {
			t.Fatalf("compareUpdateVersions(%q, %q) = %d, want %d", item.left, item.right, got, item.want)
		}
	}
}

func TestUpdateManifestAndFallback(t *testing.T) {
	sign := testManifestSigner(t)
	const valid = `{"tag_name":"v1.9.7","assets":[{"name":"LianXiangBrowser-Setup-1.9.7.exe","size":20,"state":"uploaded","digest":"sha256:081df390c5f4ac8fc087a39303b43a6324d5ac7399affa7114dbf678ecfa4fce","browser_download_url":"https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.7/LianXiangBrowser-Setup-1.9.7.exe"}]}`
	for _, tc := range []struct {
		name, body string
		fallback   bool
	}{
		{"valid", sign(valid), false},
		{"unsigned", valid, true},
		{"missing", "", true},
		{"malformed", "<html>", true},
		{"bad asset", sign(strings.Replace(valid, "https:", "http:", 1)), true},
		{"incomplete", sign(`{"tag_name":"v1.9.7"}`), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/latest.json" {
					if tc.body == "" {
						http.NotFound(w, r)
						return
					}
					io.WriteString(w, tc.body)
					return
				}
				io.WriteString(w, `{"tag_name":"v1.9.6"}`)
			}))
			defer server.Close()
			var checks updateCheckBackoff
			result := checks.latest(context.Background(), "1.9.6", server.URL+"/latest.json", server.URL, server.Client())
			if !result.OK || result.UpdateAvailable == tc.fallback || (result.InstallerURL == "") != tc.fallback {
				t.Fatalf("unexpected release: %+v", result)
			}
		})
	}
}

func TestReleaseAPIFetchesSignedManifestAsset(t *testing.T) {
	sign := testManifestSigner(t)
	const payload = `{"tag_name":"v1.9.14","body":"已签名","assets":[
		{"name":"LianXiangBrowser-Setup-1.9.14.exe","size":20,"state":"uploaded","digest":"sha256:081df390c5f4ac8fc087a39303b43a6324d5ac7399affa7114dbf678ecfa4fce","browser_download_url":"https://cdn.example.org/LianXiangBrowser-Setup-1.9.14.exe"}
	]}`
	const metadata = `{"tag_name":"v1.9.14","body":"未签名","assets":[
		{"name":"latest.json","id":42,"state":"uploaded","browser_download_url":"https://untrusted.invalid/latest.json"},
		{"name":"LianXiangBrowser-Setup-1.9.14.exe","size":99,"state":"uploaded","digest":"sha256:081df390c5f4ac8fc087a39303b43a6324d5ac7399affa7114dbf678ecfa4fce","browser_download_url":"https://github.com/wuyingzhishang/LianXiang-Browser/releases/download/v1.9.14/LianXiangBrowser-Setup-1.9.14.exe"}
	]}`
	for _, tc := range []struct {
		name, metadata, body, reason string
	}{
		{"valid", metadata, sign(payload), ""},
		{"missing", strings.Replace(metadata, "latest.json", "other.json", 1), "", "未提供更新清单"},
		{"unavailable", metadata, "", "无法获取"},
		{"unsigned", metadata, payload, "签名"},
		{"tampered", metadata, strings.Replace(sign(payload), "已签名", "修改", 1), "签名"},
		{"wrong tag", metadata, sign(`{"tag_name":"v1.9.15"}`), "版本不一致"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/latest.json":
					w.WriteHeader(http.StatusGatewayTimeout)
				case "/releases/latest":
					io.WriteString(w, tc.metadata)
				case "/releases/assets/42":
					if r.Header.Get("Accept") != "application/octet-stream" || tc.name == "missing" {
						t.Errorf("unexpected asset request: %v", r)
					}
					if tc.body == "" {
						http.NotFound(w, r)
						return
					}
					io.WriteString(w, tc.body)
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			var checks updateCheckBackoff
			got := checks.latest(context.Background(), "1.9.13", server.URL+"/latest.json", server.URL+"/releases/latest", server.Client())
			if !got.OK || !got.UpdateAvailable || got.LatestVersion != "1.9.14" {
				t.Fatalf("missing version notice: %+v", got)
			}
			if tc.reason == "" {
				if !got.Verified || got.InstallerSize != 20 || got.Notes != "已签名" || got.SignatureError != "" {
					t.Fatalf("expected signed asset: %+v", got)
				}
			} else if got.Verified || got.InstallerURL != "" || got.PortableURL != "" || got.Notes != "" || !strings.Contains(got.SignatureError, tc.reason) {
				t.Fatalf("unexpected fallback: %+v", got)
			}
		})
	}
}
