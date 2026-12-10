package backend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProfileStorageClearsOnlyChromeCache(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"Default/Cache/chunk", "Profile 1/Code Cache/js/chunk", "Default/GPUCache/chunk", "Default/Network/Cookies", "Default/Bookmarks", "Default/Extensions/id/file", "Default/Service Worker/CacheStorage/token", "Default/Local Storage/token", "other/Cache/chunk"} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("1234"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var usage, after ProfileStorageUsage
	removed, err := scanProfileStorage(root, true, &usage)
	if err != nil || removed != 12 || usage.Total != 36 || usage.Cache != 12 {
		t.Fatalf("removed=%d usage=%+v error=%v", removed, usage, err)
	}
	if _, err := scanProfileStorage(root, false, &after); err != nil || after.Total != 24 || after.Cache != 0 {
		t.Fatalf("after=%+v error=%v", after, err)
	}
}
