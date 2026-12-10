package backend

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
)

// Set LIANXIANG_AUDIT_BROWSER to an absolute Chromium executable to enable.
func TestBrowserProfileStorageIsolation(t *testing.T) {
	binary := os.Getenv("LIANXIANG_AUDIT_BROWSER")
	if binary == "" {
		t.Skip("set LIANXIANG_AUDIT_BROWSER to run the kernel audit")
	}
	root := t.TempDir()
	app := NewApp(root)
	cfg := config.DefaultConfig()
	cfg.Browser.Cores = []config.BrowserCore{{CoreId: "audit", CoreName: "audit", CorePath: binary, IsDefault: true}}
	cfg.Browser.UserDataRoot = filepath.Join(root, "profiles")
	app.config = cfg
	app.browserMgr = browser.NewManager(cfg, root)
	for _, id := range []string{"A", "B"} {
		app.browserMgr.Profiles[id] = &browser.Profile{ProfileId: id, ProfileName: id, CoreId: "audit", LaunchArgs: []string{"--headless=new"}, ProxyId: "__direct__", ProxyConfig: "direct://"}
	}
	type report struct{ Phase, Error, Version string }
	results := make(chan report, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sw.js":
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write([]byte("self.addEventListener('install',()=>self.skipWaiting())"))
		case "/result":
			var result report
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&result); err != nil {
				http.Error(w, "invalid", 400)
				return
			}
			select {
			case results <- result:
			default:
			}
		case "/audit":
			http.ServeFile(w, r, "testdata/storage-audit.html")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	for _, step := range []struct{ id, prior, write, phase string }{{"A", "", "A", "initial-a"}, {"B", "", "B", "initial-b"}, {"A", "A", "", "restart-a"}, {"B", "B", "", "restart-b"}} {
		if step.phase == "restart-a" {
			if _, err := app.ProfileStorageClear(step.id); err != nil {
				t.Fatal(err)
			}
		}
		url := server.URL + "/audit?phase=" + step.phase + "&prior=" + step.prior + "&write=" + step.write
		_, err := app.BrowserInstanceStartWithParams(step.id, nil, []string{url}, true)
		if err != nil {
			t.Fatal(step.phase, err)
		}
		func() {
			defer func() {
				if _, err := app.BrowserInstanceStop(step.id); err != nil {
					t.Error(err)
				}
			}()
			timer := time.NewTimer(25 * time.Second)
			defer timer.Stop()
			for {
				select {
				case r := <-results:
					if r.Phase != step.phase {
						continue
					}
					if r.Error != "" {
						t.Fatalf("%s: %s", r.Phase, r.Error)
					}
					t.Log(r.Phase, r.Version)
					return
				case <-timer.C:
					t.Fatalf("%s timed out", step.phase)
				}
			}
		}()
	}
	// Exercise the real ZIP writer using only the temporary profile and its synthetic cookie.
	archive := filepath.Join(root, "fixture.zip")
	app.db = newProfilePackageDatabase(t, root)
	defer app.db.Close()
	profile := *app.browserMgr.Profiles["A"]
	if _, _, err := app.writeProfilePackageWithPortableSessions(archive, []browser.Profile{profile}, "audit-password"); err != nil {
		t.Fatal(err)
	}
	contents, err := openProfilePackageContents(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer contents.Reader.Close()
	if len(contents.Profiles) != 1 || contents.Profiles[0].ProfileName != "A" || contents.Profiles[0].ProxyConfig != "direct://" {
		t.Fatal("unexpected plaintext profile metadata")
	}
	entry := contents.PortableSessionEntries["A"]
	if entry == nil {
		t.Fatal("missing portable session")
	}
	f, err := entry.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decryptPortableProfileSession("A", data, "wrong-password"); err == nil {
		t.Fatal("wrong password accepted")
	}
	cookies, err := decryptPortableProfileSession("A", data, "audit-password")
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range cookies {
		if cookie.Name == "audit" && cookie.Value == "A" {
			return
		}
	}
	t.Fatal("missing persistent audit cookie in export")
}
