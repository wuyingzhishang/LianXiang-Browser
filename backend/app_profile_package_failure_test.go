package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
)

func TestProfilePackageRollbackOnSecondProfile(t *testing.T) {
	archive, ext := createProfilePackageWithExtensionArtifacts(t, browser.Profile{ProfileId: "second", ProfileName: "second", UserDataDir: "second"})
	root := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Browser.UserDataRoot = filepath.Join(root, "profiles")
	app := NewApp(root)
	app.config = cfg
	app.db = newProfilePackageDatabase(t, root)
	conn := app.db.GetConn()
	defer app.db.Close()
	app.browserMgr = browser.NewManager(cfg, root)
	app.browserMgr.ProfileDAO = browser.NewSQLiteProfileDAO(conn)
	_, err := conn.Exec(`CREATE TRIGGER fail_second BEFORE INSERT ON browser_profiles WHEN NEW.profile_name='second' AND (SELECT COUNT(*) FROM browser_profiles)>0 BEGIN SELECT RAISE(ABORT,'fixture failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = app.importProfilePackageFromPath(archive); err == nil || !strings.Contains(err.Error(), "fixture failure") {
		t.Fatalf("expected failure on second profile, got %v", err)
	}
	for _, table := range []string{"browser_profiles", "browser_extensions", "browser_profile_extensions"} {
		var count int
		if err := conn.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s: count=%d err=%v", table, count, err)
		}
	}
	for _, path := range []string{filepath.Join(root, "data", "extensions", ext), filepath.Join(root, "data", "extensions", "packages", ext+".crx")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("artifact remains: %s (%v)", path, err)
		}
	}
	entries, err := os.ReadDir(cfg.Browser.UserDataRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != ".imports" {
			t.Fatalf("profile directory remains: %s", entry.Name())
		}
	}
	if len(app.browserMgr.Profiles) != 0 {
		t.Fatal("imported profiles remain in memory")
	}
}
