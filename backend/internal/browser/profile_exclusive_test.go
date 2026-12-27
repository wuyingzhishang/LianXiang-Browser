package browser

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"lianxiang-browser/backend/internal/config"
	"lianxiang-browser/backend/internal/database"
)

func newExclusiveTestManager(t *testing.T) *Manager {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Browser.Proxies = []config.BrowserProxy{
		{ProxyId: "p1", ProxyName: "P1", ProxyConfig: "http://127.0.0.1:8001"},
		{ProxyId: "p2", ProxyName: "P2", ProxyConfig: "http://127.0.0.1:8002"},
	}
	dir := t.TempDir()
	db, err := database.NewDB(filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	m := NewManager(cfg, dir)
	m.ProfileDAO = NewSQLiteProfileDAO(db.GetConn())
	return m
}

func TestExclusiveProxyBlocksConflictsWithoutChangingSavedProfiles(t *testing.T) {
	m := newExclusiveTestManager(t)
	input := ProfileInput{ProfileName: "owner", ProxyId: "p1", ProxyExclusive: true}
	owner, err := m.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(owner.ProfileId, input); err != nil {
		t.Fatalf("owner could not edit its own binding: %v", err)
	}
	if _, err := m.Create(ProfileInput{ProfileName: "other", ProxyId: " P1 "}); err == nil || !strings.Contains(err.Error(), "owner") {
		t.Fatalf("missing conflict for existing owner: %v", err)
	}
	if _, err := m.Copy(owner.ProfileId, "copy"); err == nil {
		t.Fatal("copy reused an exclusive node")
	}
	other, err := m.Create(ProfileInput{ProfileName: "other", ProxyId: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(other.ProfileId, ProfileInput{ProfileName: "changed", ProxyId: "p1"}); err == nil {
		t.Fatal("update reused an exclusive node")
	}
	if other.ProfileName != "other" || other.ProxyId != "p2" {
		t.Fatal("failed update changed in-memory state")
	}
	saved, err := m.ProfileDAO.GetById(owner.ProfileId)
	if err != nil || !saved.ProxyExclusive {
		t.Fatalf("missing persisted exclusivity: %v", err)
	}
	saved, err = m.ProfileDAO.GetById(other.ProfileId)
	if err != nil || saved.ProxyId != "p2" {
		t.Fatalf("failed update changed database state: %v", err)
	}
	input.ProxyExclusive = false
	if _, err := m.Update(owner.ProfileId, input); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Update(other.ProfileId, ProfileInput{ProfileName: "other", ProxyId: "p1"}); err != nil {
		t.Fatalf("shared binding refused after releasing exclusivity: %v", err)
	}
	input.ProxyExclusive = true
	if _, err := m.Update(owner.ProfileId, input); err == nil || owner.ProxyExclusive {
		t.Fatal("claimed a shared node while still bound to another profile")
	}
}

func TestExclusiveProxyChecksRecycleBinAndRuntime(t *testing.T) {
	m := newExclusiveTestManager(t)
	input := ProfileInput{ProfileName: "owner", ProxyId: "p1", ProxyExclusive: true}
	owner, err := m.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(owner.ProfileId); err != nil {
		t.Fatal(err)
	}
	other, err := m.Create(ProfileInput{ProfileName: "other", ProxyId: "p1"})
	if err != nil {
		t.Fatalf("trash should release node: %v", err)
	}
	if _, err := m.Restore(owner.ProfileId); err == nil {
		t.Fatal("restore silently claimed a shared node")
	}
	if _, err := m.Update(other.ProfileId, ProfileInput{ProfileName: "other", ProxyMode: ProxyModeDynamic}); err != nil {
		t.Fatal(err)
	}
	other.Running, other.ActiveProxyID = true, "p1"
	if _, err := m.Restore(owner.ProfileId); err == nil {
		t.Fatal("restore ignored an active dynamic profile")
	}
	other.Running, other.ActiveProxyID = false, ""
	if _, err := m.Restore(owner.ProfileId); err != nil {
		t.Fatalf("restore failed after release: %v", err)
	}
}

func TestExclusiveProxyRejectsInvalidTargets(t *testing.T) {
	m := newExclusiveTestManager(t)
	for _, input := range []ProfileInput{
		{ProxyId: directProxyID},
		{ProxyMode: ProxyModeDynamic},
		{ProxyMode: ProxyModeLocal, ProxyConfig: "http://127.0.0.1:9001"},
		{ProxyMode: ProxyModeFixed, ProxyConfig: "http://127.0.0.1:9001"},
	} {
		input.ProxyExclusive = true
		if _, err := m.Create(input); err == nil {
			t.Fatalf("accepted invalid target: %+v", input)
		}
	}
}

func TestExclusiveProxyConcurrentClaimsOnlyOneSucceeds(t *testing.T) {
	m := newExclusiveTestManager(t)
	var wg sync.WaitGroup
	success := make(chan bool, 4)
	for i := 0; i < cap(success); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := m.Create(ProfileInput{ProfileName: "concurrent", ProxyId: "p1", ProxyExclusive: true})
			if err == nil {
				success <- true
			}
		}()
	}
	wg.Wait()
	if len(success) != 1 || len(m.Profiles) != 1 {
		t.Fatalf("got %d grants for %d profiles", len(success), len(m.Profiles))
	}
}
