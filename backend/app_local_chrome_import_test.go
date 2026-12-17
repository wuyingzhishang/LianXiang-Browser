package backend

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"lianxiang-browser/backend/internal/browser"
	"lianxiang-browser/backend/internal/config"
	"lianxiang-browser/backend/internal/database"
)

func localChromeFixture(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(root, "chrome")
	switch runtime.GOOS {
	case "windows":
		t.Setenv("LOCALAPPDATA", root)
		source = filepath.Join(root, "Google", "Chrome", "User Data")
	case "darwin":
		t.Setenv("HOME", root)
		source = filepath.Join(root, "Library", "Application Support", "Google", "Chrome")
	case "linux":
		t.Setenv("CHROME_USER_DATA_DIR", source)
	default:
		t.Skip("unsupported desktop")
	}
	cfg := config.DefaultConfig()
	cfg.Browser.UserDataRoot = filepath.Join(root, "instances")
	app := NewApp(root)
	app.config = cfg
	app.browserMgr = browser.NewManager(cfg, root)
	writeChromeImportTestFile(t, source, "Local State", `{"profile":{"info_cache":{"Default":{"name":"个人"},"Profile 1":{"name":"工作"},"Profile 3":{"name":"已删除"}}}}`)
	for _, dir := range []string{"Default", "Profile 1"} {
		writeChromeImportTestFile(t, source, dir+"/Bookmarks", dir)
		writeChromeImportTestFile(t, source, dir+"/Preferences", `{"intl":{"accept_languages":"zh-CN"},"extensions":{"settings":{}},"account_info":[{}]}`)
	}
	return app, source
}

func TestLocalChromeScanAndImport(t *testing.T) {
	app, root := localChromeFixture(t)
	for _, name := range []string{"Guest Profile", "System Profile", "Profile invalid"} {
		writeChromeImportTestFile(t, root, name+"/Preferences", `{}`)
	}
	writeChromeImportTestFile(t, root, "Profile 2/History", "abc")
	writeChromeImportTestFile(t, root, "Profile 2/Cache/file", "ignore")
	writeChromeImportTestFile(t, root, "Profile 1/History", "ignore")
	writeChromeImportTestFile(t, root, "Profile 1/Network/Cookies", "ignore")
	writeChromeImportTestFile(t, root, "Profile 1/Login Data", "ignore")
	items, err := app.BrowserLocalChromeScan()
	if err != nil || len(items) != 3 || items[0].Name != "个人" || items[1].Name != "工作" || items[2].Name != "Profile 2" || items[2].SizeBytes != 3 {
		t.Fatalf("unexpected scan: %+v, %v", items, err)
	}
	count, err := app.BrowserLocalChromeImport([]string{"Profile 1", "Default"}, []string{"bookmarks", "settings"})
	if err != nil || count != 2 || len(app.browserMgr.Profiles) != 2 || len(app.config.Browser.Profiles) != 2 {
		t.Fatalf("import: %d, %v", count, err)
	}
	for _, p := range app.browserMgr.Profiles {
		target := app.browserMgr.ResolveUserDataDir(p)
		want := map[string]string{"个人": "Default", "工作": "Profile 1"}[p.ProfileName]
		data, err := os.ReadFile(filepath.Join(target, "Default/Bookmarks"))
		if err != nil || string(data) != want || want == "" {
			t.Errorf("%s: %s, %v", p.ProfileName, data, err)
		}
		prefs, err := os.ReadFile(filepath.Join(target, "Default/Preferences"))
		if err != nil || string(prefs) != `{"intl":{"accept_languages":"zh-CN"}}` {
			t.Errorf("unexpected preferences: %s, %v", prefs, err)
		}
		for _, rel := range []string{"Local State", "Profile 1", "Default/History", "Default/Network", "Default/Login Data"} {
			if _, err := os.Stat(filepath.Join(target, rel)); !os.IsNotExist(err) {
				t.Errorf("copied excluded data: %s", rel)
			}
		}
		original, err := os.ReadFile(filepath.Join(root, want, "Preferences"))
		if err != nil || !strings.Contains(string(original), "account_info") {
			t.Fatal("source changed")
		}
	}
}

func TestLocalChromeOptionalData(t *testing.T) {
	app, root := localChromeFixture(t)
	files := []string{"History", "History-wal", "Extensions/demo/manifest.json", "Local Extension Settings/demo/0001.ldb", "IndexedDB/demo/db", "Local Storage/leveldb/0001.ldb"}
	for _, file := range files {
		writeChromeImportTestFile(t, root, "Profile 1/"+file, file)
	}
	writeChromeImportTestFile(t, root, "Profile 1/Local Storage/leveldb/LOCK", "ignore")
	writeChromeImportTestFile(t, root, "Profile 1/Secure Preferences", `{"extensions":{"settings":{}},"other":true}`)
	if err := os.Symlink(filepath.Join(root, "Default"), filepath.Join(root, "Profile 1/Extensions/link")); err != nil {
		t.Log("symlink unavailable:", err)
	}
	count, err := app.BrowserLocalChromeImport([]string{"Profile 1"}, []string{"extensions", "history", "storage"})
	if count != 1 || err != nil {
		t.Fatal(count, err)
	}
	for _, p := range app.browserMgr.Profiles {
		dst := filepath.Join(app.browserMgr.ResolveUserDataDir(p), "Default")
		for _, file := range files {
			if data, err := os.ReadFile(filepath.Join(dst, file)); err != nil || string(data) != file {
				t.Errorf("%s: %v", file, err)
			}
		}
		for _, file := range []string{"Preferences", "Secure Preferences"} {
			if data, err := os.ReadFile(filepath.Join(dst, file)); err != nil || string(data) != `{"extensions":{"settings":{}}}` {
				t.Errorf("%s: %s %v", file, data, err)
			}
		}
		for _, file := range []string{"Bookmarks", "Extensions/link", "Local Storage/leveldb/LOCK"} {
			if _, err := os.Lstat(filepath.Join(dst, file)); !os.IsNotExist(err) {
				t.Errorf("unexpected file: %s", file)
			}
		}
	}
}

func TestLocalChromeRejectsInvalidSelectionAndLocks(t *testing.T) {
	app, root := localChromeFixture(t)
	for _, dirs := range [][]string{nil, {"Default", "Default"}, {"../Default"}, {"Profile 3"}, {"System Profile"}} {
		if _, err := app.BrowserLocalChromeImport(dirs, []string{"bookmarks"}); err == nil {
			t.Errorf("accepted %q", dirs)
		}
	}
	for _, keys := range [][]string{nil, {"cookies"}, {"../Bookmarks"}} {
		if _, err := app.BrowserLocalChromeImport([]string{"Default"}, keys); err == nil {
			t.Errorf("accepted %q", keys)
		}
	}
	for _, lock := range []string{"lockfile", "SingletonLock"} {
		writeChromeImportTestFile(t, root, lock, "running")
		if _, err := app.BrowserLocalChromeImport([]string{"Default"}, []string{"bookmarks"}); err == nil {
			t.Errorf("accepted %s", lock)
		}
		if err := os.Remove(filepath.Join(root, lock)); err != nil {
			t.Fatal(err)
		}
	}
	app.config.Browser.UserDataRoot = filepath.Join(root, "overlap")
	if _, err := app.BrowserLocalChromeImport([]string{"Default"}, []string{"bookmarks"}); err == nil {
		t.Fatal("accepted overlapping paths")
	}
	if len(app.browserMgr.Profiles) != 0 {
		t.Fatal("unexpected profiles")
	}
}

func TestLocalChromeRollsBackWholeBatch(t *testing.T) {
	app, root := localChromeFixture(t)
	writeChromeImportTestFile(t, root, "Profile 1/Preferences", `not json`)
	writeChromeImportTestFile(t, app.config.Browser.UserDataRoot, "existing/file", "keep")
	count, err := app.BrowserLocalChromeImport([]string{"Default", "Profile 1"}, []string{"settings"})
	if count != 0 || err == nil || !strings.Contains(err.Error(), "工作") || len(app.browserMgr.Profiles) != 0 {
		t.Fatalf("rollback: %d %v", count, err)
	}
	entries, err := os.ReadDir(app.config.Browser.UserDataRoot)
	if err != nil || len(entries) != 1 || entries[0].Name() != "existing" {
		t.Fatalf("leftover or removed existing files: %v %v", entries, err)
	}
}

func TestLocalChromeSQLiteBatch(t *testing.T) {
	app, _ := localChromeFixture(t)
	db, err := database.NewDB(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	dao := browser.NewSQLiteProfileDAO(db.GetConn())
	app.browserMgr.ProfileDAO = dao
	if _, err := db.GetConn().Exec(`CREATE TRIGGER reject_work BEFORE INSERT ON browser_profiles WHEN NEW.profile_name = '工作' BEGIN SELECT RAISE(ABORT, 'test rollback'); END`); err != nil {
		t.Fatal(err)
	}
	importBatch := func() (int, error) {
		return app.BrowserLocalChromeImport([]string{"Default", "Profile 1"}, []string{"bookmarks"})
	}
	if _, err := importBatch(); err == nil || !strings.Contains(err.Error(), "test rollback") {
		t.Fatalf("expected SQLite failure, got %v", err)
	}
	rows, err := dao.List()
	if err != nil || len(rows) != 0 || len(app.browserMgr.Profiles) != 0 {
		t.Fatalf("partial import: %+v %v", rows, err)
	}
	if dirs, err := os.ReadDir(app.config.Browser.UserDataRoot); err != nil || len(dirs) != 0 {
		t.Fatalf("unexpected directories: %v %v", dirs, err)
	}
	if _, err := db.GetConn().Exec(`DROP TRIGGER reject_work`); err != nil {
		t.Fatal(err)
	}
	if count, err := importBatch(); count != 2 || err != nil {
		t.Fatal(count, err)
	}
	rows, err = dao.List()
	if err != nil || len(rows) != 2 || rows[0].UserDataDir == rows[1].UserDataDir {
		t.Fatalf("unexpected saved rows: %+v %v", rows, err)
	}
}

func TestLocalChromeCloneWhole(t *testing.T) {
	app, root := localChromeFixture(t)
	writeChromeImportTestFile(t, root, "Profile 1/Sessions/Session_42", "session")
	writeChromeImportTestFile(t, root, "Default/CustomData/file", "extra")
	writeChromeImportTestFile(t, root, "Default/Cache/file", "cache")
	writeChromeImportTestFile(t, root, "DevToolsActivePort", "volatile")
	writeChromeImportTestFile(t, root, "Profile 1/db/LOCK", "volatile")
	writeChromeImportTestFile(t, root, "Profile 1/db/temp.tmp", "volatile")
	if err := os.Symlink(filepath.Join(root, "Default"), filepath.Join(root, "linked")); err != nil {
		t.Log("symlink unavailable:", err)
	}
	count, err := app.BrowserLocalChromeClone([]string{"Profile 1", "Default"}, true)
	if err != nil || count != 1 || len(app.browserMgr.Profiles) != 1 {
		t.Fatalf("whole clone: %d, %v", count, err)
	}
	for _, p := range app.browserMgr.Profiles {
		dst := app.browserMgr.ResolveUserDataDir(p)
		for _, rel := range []string{"Local State", "Default/Preferences", "Default/CustomData/file", "Profile 1/Bookmarks", "Profile 1/Sessions/Session_42"} {
			want, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dst, rel))
			if err != nil || string(got) != string(want) {
				t.Errorf("%s not copied verbatim: %v", rel, err)
			}
		}
		for _, rel := range []string{"Default/Cache", "DevToolsActivePort", "Profile 1/db/LOCK", "Profile 1/db/temp.tmp", "linked"} {
			if _, err := os.Lstat(filepath.Join(dst, rel)); !os.IsNotExist(err) {
				t.Errorf("copied volatile path: %s", rel)
			}
		}
		writeChromeImportTestFile(t, dst, "Profile 1/Bookmarks", "changed")
		if data, err := os.ReadFile(filepath.Join(root, "Profile 1/Bookmarks")); err != nil || string(data) != "Profile 1" {
			t.Fatal("source modified")
		}
	}
}

func TestLocalChromeCloneSeparate(t *testing.T) {
	app, root := localChromeFixture(t)
	for _, dir := range []string{"Default", "Profile 1"} {
		writeChromeImportTestFile(t, root, dir+"/Sessions/Tabs_1", dir)
		writeChromeImportTestFile(t, root, dir+"/Secure Preferences", `{"unknown":"preserved"}`)
	}
	count, err := app.BrowserLocalChromeClone([]string{"Profile 1", "Default"}, false)
	if err != nil || count != 2 || len(app.browserMgr.Profiles) != 2 {
		t.Fatalf("split clone: %d, %v", count, err)
	}
	for _, p := range app.browserMgr.Profiles {
		dir := map[string]string{"工作": "Profile 1", "个人": "Default"}[p.ProfileName]
		dst := app.browserMgr.ResolveUserDataDir(p)
		for _, rel := range []string{"Sessions/Tabs_1", "Preferences", "Secure Preferences", "Bookmarks"} {
			want, err := os.ReadFile(filepath.Join(root, dir, rel))
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dst, "Default", rel))
			if err != nil || string(got) != string(want) {
				t.Errorf("wrong profile data: %s: %v", rel, err)
			}
		}
		entries, err := os.ReadDir(dst)
		if err != nil || len(entries) != 1 || entries[0].Name() != "Default" {
			t.Errorf("unexpected siblings: %v %v", entries, err)
		}
	}
}

func TestLocalChromeCloneChecksScopeAndSource(t *testing.T) {
	app, root := localChromeFixture(t)
	for _, whole := range []bool{true, false} {
		for _, dirs := range [][]string{nil, {"Default", "Default"}, {"Default", "../Profile 1"}, {"Guest Profile"}} {
			if _, err := app.BrowserLocalChromeClone(dirs, whole); err == nil {
				t.Errorf("accepted %q", dirs)
			}
		}
	}
	if _, err := app.BrowserLocalChromeClone([]string{"Profile 1"}, true); err == nil {
		t.Fatal("silently included unselected users")
	}
	writeChromeImportTestFile(t, root, "lockfile", "in use")
	if _, err := app.BrowserLocalChromeClone([]string{"Default", "Profile 1"}, true); err == nil {
		t.Fatal("cloned a locked directory")
	}
	if len(app.browserMgr.Profiles) != 0 {
		t.Fatal("registered failed clones")
	}
}

func TestLocalChromeImportsEncryptedBookmarks(t *testing.T) {
	app, root := localChromeFixture(t)
	files := []string{
		"AccountBookmarks", "AccountBookmarks.bak",
		"EncryptedAccountBookmarks2", "EncryptedAccountBookmarks2.bak",
		"EncryptedBookmarks2", "EncryptedBookmarks",
	}
	for _, file := range files {
		writeChromeImportTestFile(t, root, "Profile 1/"+file, file)
	}
	count, err := app.BrowserLocalChromeImport([]string{"Profile 1"}, []string{"bookmarks"})
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	for _, p := range app.browserMgr.Profiles {
		dst := filepath.Join(app.browserMgr.ResolveUserDataDir(p), "Default")
		for _, file := range files {
			if data, err := os.ReadFile(filepath.Join(dst, file)); err != nil || string(data) != file {
				t.Errorf("%s: %q, %v", file, data, err)
			}
		}
	}
}

func TestLocalChromeEncryptedBookmarksNeedBookmarksCategory(t *testing.T) {
	app, root := localChromeFixture(t)
	files := []string{
		"AccountBookmarks", "AccountBookmarks.bak",
		"EncryptedAccountBookmarks2", "EncryptedAccountBookmarks2.bak",
		"EncryptedBookmarks2", "EncryptedBookmarks",
	}
	for _, file := range files {
		writeChromeImportTestFile(t, root, "Profile 1/"+file, file)
	}
	writeChromeImportTestFile(t, root, "Profile 1/History", "h")
	if _, err := app.BrowserLocalChromeImport([]string{"Profile 1"}, []string{"history"}); err != nil {
		t.Fatal(err)
	}
	for _, p := range app.browserMgr.Profiles {
		dst := filepath.Join(app.browserMgr.ResolveUserDataDir(p), "Default")
		for _, file := range files {
			if _, err := os.Stat(filepath.Join(dst, file)); !os.IsNotExist(err) {
				t.Errorf("bookmark store copied without bookmarks selection: %s", file)
			}
		}
	}
}

func TestLocalChromeScanAcceptsEncryptedBookmarkOnlyProfile(t *testing.T) {
	app, root := localChromeFixture(t)
	for _, marker := range []string{"EncryptedBookmarks", "EncryptedAccountBookmarks", "EncryptedBookmarks2", "EncryptedAccountBookmarks2"} {
		t.Run(marker, func(t *testing.T) {
			dir := t.TempDir()
			writeChromeImportTestFile(t, dir, "Local State", "{}")
			writeChromeImportTestFile(t, dir, "Default/"+marker, "enc")
			if _, err := validateChromeUserDataDir(dir); err != nil {
				t.Fatal(err)
			}
			writeChromeImportTestFile(t, root, "Profile 4/"+marker, "enc")
			defer os.Remove(filepath.Join(root, "Profile 4", marker))
			items, err := app.BrowserLocalChromeScan()
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range items {
				if item.Directory == "Profile 4" {
					return
				}
			}
			t.Fatalf("profile with only %s not scanned: %+v", marker, items)
		})
	}
}
