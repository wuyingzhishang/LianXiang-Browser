package backend

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"lianxiang-browser/backend/internal/browser"
)

func TestEncryptedBookmarkCheckAfterOfflineSync(t *testing.T) {
	dir := t.TempDir()
	items := []BrowserBookmark{
		{Name: "enabled", URL: "https://one.example/"},
		{Name: "disabled", URL: "https://two.example/", DisabledProfileIDs: []string{"test"}},
	}
	enabled := bookmarksForProfile(items, "test")
	if err := browser.SyncDefaultBookmarks(dir, items, enabled); err != nil {
		t.Fatal(err)
	}
	if encryptedBookmarkCheck(dir, items, "test") != nil {
		t.Fatal("plain profiles should not open a bookmark manager page")
	}
	if err := os.WriteFile(filepath.Join(dir, "Default", "EncryptedBookmarks2"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	app := NewApp(t.TempDir())
	check := app.prepareLaunchBookmarks(&BrowserProfile{ProfileId: "test"}, dir, nil, items)
	if check == nil || len(check.enabled) != 1 || check.enabled[0].Name != "enabled" {
		t.Fatalf("unexpected runtime check: %#v", check)
	}
	if len(check.disabled) != 1 || check.disabled[0].Name != "disabled" {
		t.Fatalf("unexpected runtime disabled check: %#v", check.disabled)
	}
}

// Set LX_TEST_CHROME to a Chrome executable supporting encrypted bookmarks.
func TestChromeEncryptedBookmarkRestart(t *testing.T) {
	chrome := os.Getenv("LX_TEST_CHROME")
	if chrome == "" {
		t.Skip("LX_TEST_CHROME not set")
	}
	for _, existing := range []int{0, 3} {
		t.Run(fmt.Sprintf("existing_%d", existing), func(t *testing.T) {
			testChromeBookmarkRestart(t, chrome, existing)
		})
	}
}

func startEncryptedBookmarkChrome(t *testing.T, chrome, dir string, run func(port int)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless", "--no-first-run", "--no-default-browser-check",
		"--disable-background-networking", "--disable-sync", "--user-data-dir="+dir,
		"--enable-features=EncryptBookmarks:stage/write_both_read_prefer_encrypted",
		"--remote-debugging-port=0", "about:blank")
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	port, err := waitBrowserDebugPortReady(0, dir, 10*time.Second, nil)
	if err != nil {
		cancel()
		cmd.Wait()
		t.Fatal(err)
	}
	defer func() {
		tryCloseBrowserViaCDP(port, 4*time.Second)
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	}()
	run(port)
}

func testChromeBookmarkRestart(t *testing.T, chrome string, existing int) {
	dir := t.TempDir()
	items := make([]BrowserBookmark, 6)
	for i := range items {
		items[i] = BrowserBookmark{Name: fmt.Sprintf("link %d", i), URL: fmt.Sprintf("https://test%d.example/", i), Folder: "ip测试"}
	}
	personal := BrowserBookmark{Name: "personal", URL: "https://personal.example/"}
	if err := browser.EnsureDefaultBookmarks(dir, append([]BrowserBookmark{personal}, items[:existing]...)); err != nil {
		t.Fatal(err)
	}
	start := func(wantAdded int) {
		t.Helper()
		startEncryptedBookmarkChrome(t, chrome, dir, func(port int) {
			if wantAdded < 0 {
				return
			}
			counts, err := syncBrowserBookmarks(port, encryptedBookmarkCheck(dir, items, "profile"))
			if err != nil || counts.added != wantAdded {
				t.Fatalf("added = %d, expected %d; err=%v", counts.added, wantAdded, err)
			}
			t.Logf("Chrome added %d bookmarks", counts.added)
		})
	}
	start(-1)
	if err := browser.EnsureDefaultBookmarks(dir, items); err != nil {
		t.Fatal(err)
	}
	start(len(items) - existing)
	start(0)
	data, err := os.ReadFile(filepath.Join(dir, "Default", "Bookmarks"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte("ip测试")) != 1 {
		t.Fatal("expected one ip测试 folder")
	}
	for _, item := range append(items, personal) {
		if bytes.Count(data, []byte(item.URL)) != 1 {
			t.Errorf("missing or duplicate: %s", item.URL)
		}
	}
}

// Disabling a managed bookmark for an encrypted profile cannot be applied by
// rewriting the plain Bookmarks file: Chrome reloads the encrypted copy and
// restores it. The runtime check must remove it through the bookmarks API.
func TestChromeEncryptedBookmarkRestartRemovesDisabled(t *testing.T) {
	chrome := os.Getenv("LX_TEST_CHROME")
	if chrome == "" {
		t.Skip("LX_TEST_CHROME not set")
	}
	dir := t.TempDir()
	items := make([]BrowserBookmark, 6)
	for i := range items {
		items[i] = BrowserBookmark{Name: fmt.Sprintf("link %d", i), URL: fmt.Sprintf("https://test%d.example/", i), Folder: "ip测试"}
	}
	personal := BrowserBookmark{Name: "personal", URL: "https://personal.example/"}
	if err := browser.EnsureDefaultBookmarks(dir, []BrowserBookmark{personal}); err != nil {
		t.Fatal(err)
	}
	start := func(check *bookmarkRuntimeCheck, wantAdded, wantRemoved int) {
		t.Helper()
		startEncryptedBookmarkChrome(t, chrome, dir, func(port int) {
			counts, err := syncBrowserBookmarks(port, check)
			if err != nil || counts.added != wantAdded || counts.removed != wantRemoved {
				t.Fatalf("counts = %+v, want added=%d removed=%d; err=%v", counts, wantAdded, wantRemoved, err)
			}
		})
	}
	// First launch so Chrome reads the plain file and starts writing its encrypted copy.
	start(nil, 0, 0)
	// Runtime-created bookmarks carry Chrome-generated GUIDs, matching the real
	// path taken when the encrypted tree was stale.
	if err := browser.SyncDefaultBookmarks(dir, items, items); err != nil {
		t.Fatal(err)
	}
	start(&bookmarkRuntimeCheck{enabled: items}, len(items), 0)
	disabled := items[:1]
	enabled := items[1:]
	if err := browser.SyncDefaultBookmarks(dir, items, enabled); err != nil {
		t.Fatal(err)
	}
	start(&bookmarkRuntimeCheck{enabled: enabled, disabled: disabled}, 0, 1)
	start(&bookmarkRuntimeCheck{enabled: enabled, disabled: disabled}, 0, 0)
	data, err := os.ReadFile(filepath.Join(dir, "Default", "Bookmarks"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte(disabled[0].URL)) != 0 {
		t.Error("disabled bookmark should be removed")
	}
	for _, item := range append(enabled, personal) {
		if bytes.Count(data, []byte(item.URL)) != 1 {
			t.Errorf("missing or duplicate: %s", item.URL)
		}
	}
}
