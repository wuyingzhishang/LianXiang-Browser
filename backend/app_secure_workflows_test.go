package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"lianxiang-browser/backend/internal/backup"
	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
	"lianxiang-browser/backend/internal/database"
	"lianxiang-browser/backend/internal/syncset"
	"lianxiang-browser/backend/internal/vault"
)

func TestSignedReleaseAndResumableCache(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	key := base64.StdEncoding.EncodeToString(pub)
	envelope := githubLatestRelease{TagName: "v9.9.9", Signed: `{"tag_name":"v2.0.0"}`}
	envelope.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(envelope.Signed)))
	if verified, err := verifiedRelease(envelope, key); err != nil || verified.TagName != "v2.0.0" {
		t.Fatal(verified, err)
	}
	envelope.Signed += " "
	if _, err := verifiedRelease(envelope, key); err == nil {
		t.Fatal("accepted changed payload")
	}
	if _, err := verifiedRelease(envelope, ""); err == nil {
		t.Fatal("missing key")
	}
	data := "abcdef"
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
	path := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(path, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=3-" {
			t.Error("missing range")
		}
		w.Header().Set("Content-Range", "bytes 3-5/6")
		w.WriteHeader(206)
		io.WriteString(w, "def")
	}))
	defer server.Close()
	if err := downloadVerifiedUpdate(context.Background(), server.Client(), server.URL, hash, 6, path, nil); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := downloadVerifiedUpdate(context.Background(), server.Client(), server.URL, hash, 6, path, nil); err != nil {
		t.Fatal("cached download", err)
	}
}
func TestEncryptedBackupStreamRestoresValidatedManifest(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(src, []byte("private-marker"), 0600); err != nil {
		t.Fatal(err)
	}
	scope := backup.Scope{Format: backup.PackageFormat, ManifestVersion: 1, Entries: []backup.ScopeEntry{{ID: "system_config_main", ArchivePath: "payload/system/config.yaml", SourcePath: src, Exists: true, Required: true, EntryType: backup.EntryTypeFile, Category: backup.CategorySystemConfig}}}
	var sealed bytes.Buffer
	key, err := sealBackupStream(&sealed, filepath.Join(dir, "out.lxbak"), scope, backup.BuildManifest(scope, "LX", "1.0.0", time.Now()), "strong test passphrase", func(string, int, string, *backupProgressMeta) {})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed.Bytes(), []byte("manifest.json")) || bytes.Contains(sealed.Bytes(), []byte("config.yaml")) {
		t.Fatal("exposed manifest")
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatal("plaintext sidecar")
	}
	zipPath := filepath.Join(dir, "stage.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	err = vault.Open(f, &sealed, key, 8<<20)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	extracted, manifest, err := backupExtractAndValidate(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(extracted)
	data, err := os.ReadFile(filepath.Join(extracted, "payload/system/config.yaml"))
	if err != nil || string(data) != "private-marker" || manifest.Entries[0].SHA256 == "" {
		t.Fatal("invalid roundtrip", err)
	}
}
func TestLANShareRejectsArbitraryEndpoints(t *testing.T) {
	key, _ := syncset.NewKey()
	for _, host := range []string{"example.com:8080", "127.0.0.1:8080", "8.8.8.8:9999", "192.168.0.1:80", "169.254.169.254:8080", "192.168.0.1:8080/foo"} {
		if _, _, err := parseLANCode("LXLAN1|" + host + "|" + key); err == nil {
			t.Fatal(host)
		}
	}
	if _, _, err := parseLANCode("LXLAN1|192.168.0.1:55555|" + key); err != nil {
		t.Fatal(err)
	}
}
func TestDesktopSyncTwoSQLiteDevices(t *testing.T) {
	// No user directories, network providers, real browser instances or real keys.
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	var mu sync.Mutex
	files := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Query().Get("list-type") == "2" {
			fmt.Fprint(w, "<ListBucketResult>")
			for name, b := range files {
				fmt.Fprintf(w, "<Contents><Key>%s</Key><Size>%d</Size></Contents>", name, len(b))
			}
			fmt.Fprint(w, "</ListBucketResult>")
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/bucket/")
		if r.Method == "PUT" {
			files[name], _ = io.ReadAll(r.Body)
			return
		}
		data, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		if r.Method == "GET" {
			w.Write(data)
		}
	}))
	defer server.Close()
	device := func() *App {
		dir := t.TempDir()
		a := NewApp(dir)
		a.ctx = context.Background()
		a.config = config.DefaultConfig()
		a.config.Backup.Channels.S3 = config.S3ChannelConfig{Endpoint: server.URL, Bucket: "bucket", Prefix: "test", Region: "us-east-1", AccessKeyID: "test", SecretAccessKey: "test", ForcePathStyle: true}
		db, err := database.NewDB(filepath.Join(dir, "app.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		if err = db.Migrate(); err != nil {
			t.Fatal(err)
		}
		a.db = db
		a.browserMgr = browser.NewManager(a.config, dir)
		a.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(db.GetConn())
		return a
	}
	a, b := device(), device()
	secret, _ := syncset.NewKey()
	id := uuid.NewString()
	p := syncset.Profile{ID: id, Name: "private-instance", Direct: true}
	if err := a.applySyncProfiles(nil, []syncset.Profile{p}); err != nil {
		t.Fatal(err)
	}
	original := a.browserMgr.Profiles[id]
	delete(a.browserMgr.Profiles, id)
	if err := a.applySyncProfiles(nil, []syncset.Profile{{ID: id, Name: "unexpected", Direct: true}}); err == nil {
		t.Fatal("overwrote an unloaded local profile")
	}
	if stored, err := a.browserMgr.ProfileDAO.GetById(id); err != nil || stored.ProfileName != p.Name {
		t.Fatal("local row changed", err)
	}
	a.browserMgr.Profiles[id] = original
	syncOne := func(app *App, action, choice string) {
		t.Helper()
		plan, err := app.SyncDesktop("s3", secret, "", nil)
		if err != nil || len(plan.Rows) != 1 || plan.Rows[0].Action != action {
			t.Fatalf("expected %s: %+v %v", action, plan, err)
		}
		if choice == "" {
			return
		}
		if choice == "remote" {
			for rev := range plan.Rows[0].Versions {
				choice = rev
			}
		}
		if _, err = app.SyncDesktop("s3", secret, plan.Token, map[string]string{id: choice}); err != nil {
			t.Fatal(err)
		}
	}
	syncOne(a, "upload", "local")
	syncOne(b, "add", "remote")
	syncOne(b, "same", "")
	if b.syncProfiles()[id].Name != p.Name {
		t.Fatal("missing name")
	}
	b.browserMgr.Profiles[id].ProxyConfig = "private-proxy"
	b.browserMgr.Profiles[id].ProxyId = "private-id"
	b.browserMgr.Profiles[id].LaunchArgs = []string{"private-launch"}
	a.browserMgr.Profiles[id].ProfileName = "new"
	syncOne(a, "upload", "local")
	syncOne(b, "download", "remote")
	current := b.browserMgr.Profiles[id]
	if current.ProxyConfig != "private-proxy" || current.ProfileName != "new" || len(current.LaunchArgs) != 1 {
		t.Fatal("local properties changed")
	}
	current.ProfileName = "office"
	a.browserMgr.Profiles[id].ProfileName = "home"
	syncOne(a, "upload", "local")
	syncOne(b, "conflict", "local")
	syncOne(a, "download", "remote")
	if a.syncProfiles()[id].Name != "office" {
		t.Fatal("conflict resolution")
	}
	serialized, _ := json.Marshal(b.syncProfiles())
	if bytes.Contains(serialized, []byte("private-")) {
		t.Fatal("secret fields leaked")
	}
	mu.Lock()
	for name, data := range files {
		if !strings.HasSuffix(name, ".lxsync") || bytes.Contains(data, []byte("private-instance")) {
			t.Fatal("bad cloud object")
		}
		delete(files, name)
		break
	}
	mu.Unlock()
	if _, err := a.SyncDesktop("s3", secret, "", nil); err == nil {
		t.Fatal("accepted cloud rollback")
	}
}

func TestBackupRespectsRestoreBudget(t *testing.T) {
	w := &backupZipWriter{Writer: zip.NewWriter(io.Discard), remaining: 3, entries: backupImportUnzipLimits.MaxEntries - 2}
	if _, err := w.Create("dir/"); err != nil {
		t.Fatal(err)
	}
	entry, err := w.Create("dir/data")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(entry, "abc"); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(entry, "x"); err == nil {
		t.Fatal("accepted excess uncompressed bytes")
	}
	if _, err = w.Create("manifest.json"); err == nil {
		t.Fatal("accepted excess entries")
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	out := &backupBudgetWriter{dst: io.Discard, remaining: 2}
	if _, err = io.WriteString(out, "abc"); err == nil {
		t.Fatal("accepted excess compressed bytes")
	}
}
