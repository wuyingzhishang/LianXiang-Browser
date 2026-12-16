package backend

import (
	"bytes"
	"lianxiang-browser/backend/internal/config"
	"lianxiang-browser/backend/internal/database"
	"lianxiang-browser/backend/internal/vault"
	"os"
	"path/filepath"
	"testing"
)

func TestEncryptedScheduleUsesCurrentWindowsAccount(t *testing.T) {
	const secret = "fixture-password-1234"
	dir := t.TempDir()
	app := NewApp(dir)
	app.config = config.DefaultConfig()
	s := newBackupScheduler(app)
	if _, err := s.saveOpenList(map[string]string{"baseURL": "http://127.0.0.1:5244/dav", "token": "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveSchedule(map[string]string{"enabled": "true", "encrypted": "true"}); err == nil {
		t.Fatal("accepted empty encryption password")
	}
	if _, err := s.saveSchedule(map[string]string{"enabled": "true", "encrypted": "true", "backupPassword": secret}); err != nil {
		t.Fatal(err)
	}
	local, err := os.ReadFile(s.localConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(local, []byte(secret)) || bytes.Contains(main, []byte(secret)) || bytes.Contains(main, []byte(s.settings.Schedule.SealedPassword)) || !bytes.Contains(main, []byte("encrypted: true")) {
		t.Fatal("unsafe scheduler state")
	}
	saved, _, err := loadBackupLocalConfig(s.localConfigPath(), config.DefaultConfig().Backup)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := scheduledSecret(saved.Schedule.SealedPassword, false)
	if err != nil || plain != secret {
		t.Fatal("could not open scheduled password", err)
	}
	s.settings.Schedule.SealedPassword = "invalid"
	s.execute(s.settings.Channels.OpenList)
	if s.state.Status != backupScheduleStatusFailed {
		t.Fatal("did not stop encrypted backup")
	}
}

func TestUpdateRecoveryPointEncryptedAndRestorable(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	a := NewApp(root)
	a.config = config.DefaultConfig()
	if err := a.config.Save(filepath.Join(root, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	db, err := database.NewDB(filepath.Join(root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Migrate(); err != nil {
		t.Fatal(err)
	}
	a.db = db
	if err = a.protectUpdateState(); err != nil {
		t.Fatal(err)
	}
	path, _ := a.updateRecoveryPath()
	src, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	secret, err := readRecoverySecret(src)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = vault.Open(&out, src, secret, 64<<20); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join(root, "test.zip")
	if err = os.WriteFile(zipPath, out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	dir, _, err := backupExtractAndValidate(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if dbPath := backupFindDatabaseFile(filepath.Join(dir, "payload")); dbPath == "" {
		t.Fatal("missing database")
	}
}
