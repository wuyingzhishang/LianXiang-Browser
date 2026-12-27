package backend

import (
	"strings"
	"testing"
	"time"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
)

func TestExclusiveProxyVirtualAndTemporarySelection(t *testing.T) {
	app := newVirtualGroupIntegrationApp(t, map[string]string{
		"a": "http://127.0.0.1:8001",
		"b": "http://127.0.0.1:8002",
	})
	group := BrowserProxyVirtualGroup{GroupId: "group", GroupName: "test", Strategy: "sticky", SelectedProxyId: "a", MemberProxyIds: []string{"a", "b"}}
	if err := app.SaveBrowserProxyVirtualGroup(group); err != nil {
		t.Fatal(err)
	}
	owner := &BrowserProfile{ProfileId: "owner", ProfileName: "owner", ProxyMode: "fixed", ProxyId: "a", ProxyExclusive: true}
	app.browserMgr.Profiles[owner.ProfileId] = owner
	other := &BrowserProfile{ProfileId: "other", ProxyMode: "fixed", ProxyId: "group"}
	input := browserStartInput{ProfileID: other.ProfileId}
	for _, temp := range []string{"", "group"} {
		input.TemporaryProxyID = temp
		url, ref, acquired, err := app.resolveBrowserStartProxy(input, other)
		if err != nil || url != "http://127.0.0.1:8002" || ref.ProxyID != "b" || acquired || ref.valid() {
			t.Fatalf("temp=%q, url=%q, ref=%+v, acquired=%v, err=%v", temp, url, ref, acquired, err)
		}
	}
	input.TemporaryProxyID = "a"
	if url, _, _, err := app.resolveBrowserStartProxy(input, other); err == nil || !strings.Contains(err.Error(), "owner") || url != "" {
		t.Fatalf("temporary proxy bypassed exclusive binding: %q %v", url, err)
	}
	url, ref, _, err := app.resolveBrowserStartProxy(browserStartInput{ProfileID: owner.ProfileId}, owner)
	if err != nil || url != "http://127.0.0.1:8001" || ref.ProxyID != "a" {
		t.Fatalf("owner should retain access: %q %v", url, err)
	}
}

func TestExclusiveProxyDynamicFallbackAndNoFreeNodes(t *testing.T) {
	app := NewApp(t.TempDir())
	app.config = config.DefaultConfig()
	now := time.Now().Format(time.RFC3339)
	stack := app.defaultProxyConnectorType()
	app.config.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "a", ProxyConfig: "http://127.0.0.1:8001", LastTestOk: true, LastLatencyMs: 1, LastTestedAt: now, LastTestConnectorType: stack},
		{ProxyId: "b", ProxyConfig: "http://127.0.0.1:8002", LastTestOk: true, LastLatencyMs: 2, LastTestedAt: now, LastTestConnectorType: stack},
	}
	app.browserMgr = browser.NewManager(app.config, app.appRoot)
	app.browserMgr.Profiles["owner"] = &BrowserProfile{ProfileId: "owner", ProfileName: "A", ProxyId: "a", ProxyExclusive: true}
	p := &BrowserProfile{ProfileId: "other", ProxyMode: browser.ProxyModeDynamic}
	input := browserStartInput{ProfileID: p.ProfileId}
	if _, ref, _, err := app.resolveBrowserStartProxy(input, p); err != nil || ref.ProxyID != "b" {
		t.Fatalf("dynamic selection failed to skip exclusive node: %+v %v", ref, err)
	}
	app.browserMgr.Profiles["owner2"] = &BrowserProfile{ProfileId: "owner2", ProfileName: "B", ProxyId: "b", ProxyExclusive: true}
	if url, _, _, err := app.resolveBrowserStartProxy(input, p); err == nil || !strings.Contains(err.Error(), "独占") || url != "" {
		t.Fatalf("must fail with no available nodes: %q %v", url, err)
	}
}

func TestExclusiveProxyRelinkPreservesOldSnapshotOnConflict(t *testing.T) {
	app := newVirtualGroupIntegrationApp(t, map[string]string{"a": "http://127.0.0.1:8001"})
	app.browserMgr.Profiles["owner"] = &BrowserProfile{ProfileId: "owner", ProfileName: "owner", ProxyId: "a", ProxyExclusive: true}
	p := &BrowserProfile{ProfileId: "other", ProxyId: "expired-id", ProxyBindName: "a", ProxyConfig: "http://127.0.0.1:8002"}
	app.browserMgr.Profiles[p.ProfileId] = p
	app.reconcileProfileProxyBindings()
	if _, _, err := app.browserMgr.ApplyDefaults(p); err == nil || !strings.Contains(err.Error(), "独占") {
		t.Fatalf("relink should report conflict: %v", err)
	}
	if p.ProxyId != "expired-id" || p.ProxyConfig != "http://127.0.0.1:8002" {
		t.Fatal("conflicting relink changed the original snapshot")
	}
}
