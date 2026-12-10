//go:build !windows

package backend

import "fmt"

func installedUpdateExecutable() (string, error) {
	return "", fmt.Errorf("自动安装仅支持 Windows 安装版")
}
func startUpdateHelper(exe, path, digest string) error {
	return fmt.Errorf("自动安装仅支持 Windows 安装版")
}
