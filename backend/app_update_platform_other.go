//go:build !windows

package backend

import "fmt"

func installedUpdateExecutable() (string, error) {
	return "", fmt.Errorf("自动安装仅支持 Windows 安装版")
}
func portableUpdateExecutable() (string, error) { return installedUpdateExecutable() }
func startUpdateHelper(exe, path, digest string, portable bool) error {
	return fmt.Errorf("自动安装仅支持 Windows 安装版")
}
