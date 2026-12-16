//go:build !windows

package backend

import "errors"

func scheduledSecret(string, bool) (string, error) {
	return "", errors.New("当前平台暂不支持定时备份凭据保护")
}

func protectLocalSecret(string, bool, string) (string, error) {
	return "", errors.New("当前平台不支持本机恢复点")
}
