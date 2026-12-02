//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

// restrictTokenFile reemplaza la ACL heredada del token por una DACL protegida
// con acceso total solo para el usuario actual (equivalente a 0600). Best-effort:
// el llamador ignora el error (p. ej. sistemas de archivos sin ACL).
func restrictTokenFile(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, dacl, nil)
}
