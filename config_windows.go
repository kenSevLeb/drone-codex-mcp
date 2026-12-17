package main

import (
	"golang.org/x/sys/windows"
	"os"
)

// Windows synthesizes POSIX mode bits. Restrict the temporary file before
// writing credentials, then keep its protected DACL when moving it into place.
func privateMode(info os.FileInfo) bool { return info.Mode().IsRegular() }
func protectFile(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
