package backend

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsUpdateHelperRecoversAfterExit(t *testing.T) {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Read the UTF-8 fixtures explicitly under Windows PowerShell 5.1. The driver
	// mocks every process launch. The installer and application are plain text.
	cmd := exec.CommandContext(ctx, filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoProfile", "-NonInteractive", "-Command", `& ([ScriptBlock]::Create([IO.File]::ReadAllText('testdata/windows_update_recovery.ps1')))`)
	cmd.Env = append(os.Environ(), "LX_TEST_UPDATE_ROOT="+t.TempDir())
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("update recovery simulation: %v\n%s", err, output)
	}
}
