//go:build !windows

package main

import "os"

func privateMode(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0077 == 0
}
func protectFile(string) error { return nil } // os.CreateTemp already uses 0600.
