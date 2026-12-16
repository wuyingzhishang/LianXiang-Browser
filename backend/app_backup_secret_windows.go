package backend

import (
	"encoding/base64"
	"errors"
	"golang.org/x/sys/windows"
	"unsafe"
)

// The scheduler has no interactive user at run time. DPAPI binds its secret
// to the current Windows account. The sealed value never goes into config.yaml.
func scheduledSecret(value string, protect bool) (string, error) {
	return protectLocalSecret(value, protect, "scheduled-backup")
}
func protectLocalSecret(value string, protect bool, purpose string) (string, error) {
	invalid := errors.New("当前 Windows 用户无法访问本机备份密钥")
	data := []byte(value)
	var err error
	if !protect {
		data, err = base64.StdEncoding.DecodeString(value)
	}
	if err != nil || len(data) == 0 || len(data) > 16384 {
		return "", invalid
	}
	defer clear(data)
	domain := []byte("LianXiangBrowser/" + purpose + "/v1")
	entropy := windows.DataBlob{Size: uint32(len(domain)), Data: &domain[0]}
	input := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var output windows.DataBlob
	if protect {
		err = windows.CryptProtectData(&input, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	} else {
		err = windows.CryptUnprotectData(&input, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	}
	if err != nil {
		return "", invalid
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(output.Data)))
	b := unsafe.Slice(output.Data, output.Size)
	defer clear(b)
	if protect {
		return base64.StdEncoding.EncodeToString(b), nil
	}
	return string(b), nil
}
