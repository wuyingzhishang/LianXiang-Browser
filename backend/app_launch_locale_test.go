package backend

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
)

func TestLaunchLocaleUsesSelectedEndpoint(t *testing.T) {
	oldFind := findBrowserUserDataProcesses
	findBrowserUserDataProcesses = func(string) ([]browserUserDataProcess, error) { return nil, nil }
	t.Cleanup(func() { findBrowserUserDataProcesses = oldFind })
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "http://health.invalid/test" {
			t.Errorf("unexpected request %s", r.URL)
		}
		switch calls.Add(1) {
		case 1:
			fmt.Fprint(w, `{"ip":"192.0.2.1","countryCode":"US","timezone":"America/Chicago"}`)
		case 2:
			fmt.Fprint(w, `{"ip":"192.0.2.2","countryCode":"JP","timezone":"bad/zone"}`)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	root := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Browser.UserDataRoot = filepath.Join(root, "profiles")
	cfg.ProxyCheck.IPHealthTargetID = "local-test"
	cfg.ProxyCheck.Targets = []config.ProxyCheckTarget{{ID: "local-test", Type: "ip_health", URL: "http://health.invalid/test"}}
	if err := os.WriteFile(filepath.Join(root, "chrome.exe"), []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg.Browser.Cores = []config.BrowserCore{{CoreId: "test", CorePath: root, IsDefault: true}}
	app := NewApp(root)
	app.config = cfg
	cfg.Browser.Proxies = []config.BrowserProxy{{
		ProxyId: "picked", ProxyConfig: srv.URL, LastTestOk: true, LastLatencyMs: 15,
		LastTestedAt: time.Now().Format(time.RFC3339), LastTestConnectorType: app.defaultProxyConnectorType(),
	}}
	app.browserMgr = browser.NewManager(cfg, root)
	p := &BrowserProfile{ProfileId: "example", ProfileName: "example", CoreId: "test", ProxyMode: browser.ProxyModeDynamic,
		FingerprintArgs: []string{"--lang=de-DE", "--timezone=Europe/Berlin"}, LaunchArgs: []string{"--lang=de-DE", "--no-first-run"}}
	app.browserMgr.Profiles[p.ProfileId] = p
	for _, tc := range []struct {
		auto, direct bool
		lang, tz     string
		count        int32
	}{
		{false, false, "de-DE", "Europe/Berlin", 0},
		{true, false, "en-US", "America/Chicago", 1},
		{true, false, "ja-JP", "Asia/Tokyo", 2},
		{true, false, "de-DE", "Europe/Berlin", 3},
		{true, true, "de-DE", "Europe/Berlin", 3},
	} {
		p.AutoProxyLocale = tc.auto
		input := browserStartInput{ProfileID: p.ProfileId, ForceDirectProxy: tc.direct}
		plan, err := app.prepareBrowserStartPlan(input, p)
		if err != nil {
			t.Fatal(err)
		}
		if !tc.direct && (plan.effectiveProxy != srv.URL || plan.acquiredProxyBridge.ProxyID != "picked") {
			t.Fatal("wrong proxy selected")
		}
		if wantWarning := tc.count == 3 && !tc.direct; strings.Contains(p.RuntimeWarning, "沿用手动") != wantWarning {
			t.Fatalf("unexpected warning for %+v: %s", tc, p.RuntimeWarning)
		}
		if calls.Load() != tc.count || browserArgValue(plan.args, "--lang") != tc.lang || browserArgValue(plan.args, "--timezone") != tc.tz || browserArgValue(plan.args, "--accept-lang") != buildAcceptLanguage(tc.lang) {
			t.Fatalf("want %+v, got %d requests and %q", tc, calls.Load(), plan.args)
		}
		if browserArgValue(p.FingerprintArgs, "--lang") != "de-DE" || browserArgValue(p.LaunchArgs, "--lang") != "de-DE" || !strings.Contains(strings.Join(plan.args, " "), "--no-first-run") {
			t.Fatal("saved or unrelated settings changed")
		}
	}
}

func TestLaunchLocationRejectsMissingData(t *testing.T) {
	for _, body := range []string{"null", "not-json", `{"countryCode":"US"}`, `{"ip":"192.0.2.4","countryCode":"ZZ"}`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		app := NewApp(t.TempDir())
		app.config = config.DefaultConfig()
		app.config.ProxyCheck = config.ProxyCheckConfig{IPHealthTargetID: "test", Targets: []config.ProxyCheckTarget{{ID: "test", Type: "ip_health", URL: "http://health.invalid/test"}}}
		loc, warning := app.resolveLaunchLocation(srv.URL, "test")
		srv.Close()
		if loc.Ok || !strings.Contains(warning, "沿用手动") {
			t.Errorf("body %q: location %v, warning %s", body, loc, warning)
		}
	}
}
