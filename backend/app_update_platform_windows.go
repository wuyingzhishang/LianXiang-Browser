package backend

import (
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf16"
)

func installedUpdateExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOARCH == "amd64" && strings.EqualFold(filepath.Base(exe), "lianxiang-browser.exe") {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			k, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Uninstall\LianXiangBrowser`, registry.QUERY_VALUE|registry.WOW64_32KEY)
			if err != nil {
				continue
			}
			dir, _, err := k.GetStringValue("InstallLocation")
			k.Close()
			if err == nil && strings.EqualFold(filepath.Clean(dir), filepath.Dir(exe)) {
				return exe, nil
			}
		}
	}
	return "", fmt.Errorf("此功能适用于已安装的 Windows x64 版；便携版请从发布页更新")
}

func portableUpdateExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOARCH == "amd64" && strings.EqualFold(filepath.Base(exe), "lianxiang-browser.exe") {
		if st, err := os.Stat(filepath.Join(filepath.Dir(exe), "config.yaml")); err == nil && st.Mode().IsRegular() {
			return exe, nil
		}
	}
	return "", fmt.Errorf("未识别到标准 Windows x64 便携目录")
}

// The helper runs as the original desktop user. Only the NSIS installer requests elevation.
func startUpdateHelper(exe, path, digest string, portable bool) error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-EncodedCommand", encodedUpdateHelper())
	cmd.Env = append(os.Environ(), "LX_UPDATE_FILE="+path, "LX_UPDATE_HASH="+digest, "LX_UPDATE_APP="+exe, "LX_UPDATE_PID="+strconv.Itoa(os.Getpid()))
	cmd.Env = append(cmd.Env, fmt.Sprintf("LX_UPDATE_PORTABLE=%t", portable))
	hideWindow(cmd)
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

//go:embed windows_update_helper.ps1
var updateHelperSource string

func encodedUpdateHelper() string {
	units := utf16.Encode([]rune(updateHelperSource))
	bytes := make([]byte, 2*len(units))
	for index, unit := range units {
		binary.LittleEndian.PutUint16(bytes[2*index:], unit)
	}
	return base64.StdEncoding.EncodeToString(bytes)
}
