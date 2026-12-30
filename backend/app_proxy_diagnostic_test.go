package backend

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
	"lianxiang-browser/backend/internal/database"
)

func TestBrowserProxyDiagnoseIPPersistsExitAndSpeed(t *testing.T) {
	var extra atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "delay.invalid":
			w.WriteHeader(http.StatusNoContent)
		case "health.invalid":
			io.WriteString(w, `{"ip":"1.1.1.1","countryCode":"AU"}`)
		case "ip-api.com":
			extra.Add(1)
			io.WriteString(w, `{"query":"1.1.1.1","status":"success","hosting":true}`)
		default:
			extra.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	root := t.TempDir()
	db, err := database.NewDB(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	app := NewApp(root)
	app.config = config.DefaultConfig()
	app.config.ProxyCheck.Targets = []config.ProxyCheckTarget{
		{ID: "delay", Type: "speed", URL: "http://delay.invalid/"}, {ID: "health", Type: "ip_health", URL: "http://health.invalid/"},
	}
	app.browserMgr = browser.NewManager(app.config, root)
	app.browserMgr.ProxyDAO = browser.NewSQLiteProxyDAO(db.GetConn())
	const id = "diagnostic-node"
	if err := app.browserMgr.ProxyDAO.Upsert(BrowserProxy{ProxyId: id, ProxyName: "Test", ProxyConfig: server.URL}); err != nil {
		t.Fatal(err)
	}
	if r := app.BrowserProxyCheckIPHealth(id); !r.Ok || r.Diagnostic != nil || extra.Load() != 0 {
		t.Fatalf("regular health request changed: %+v", r)
	}
	r := app.BrowserProxyDiagnoseIP(id)
	if !r.Ok || r.IP != "1.1.1.1" || r.Source != "health" || extra.Load() != 4 {
		t.Fatalf("custom exit failed: %+v", r)
	}
	saved, found := app.cachedProxyIPHealthResult(id)
	if !found || saved.Diagnostic == nil || saved.Diagnostic.IPPure == nil || saved.Diagnostic.IPPure.Error == "" || len(saved.Diagnostic.Sources) != 1 || saved.Diagnostic.Sources[0] != "IP-API" {
		t.Fatalf("partial diagnosis was not saved correctly: %+v", saved)
	}
	speed, ok := app.readFreshProxySpeedResult(id, app.defaultProxyConnectorType(), app.getLatestProxies())
	if !ok || !speed.Ok || speed.Engine != "native" {
		t.Fatalf("speed result missing: %+v", speed)
	}
}
