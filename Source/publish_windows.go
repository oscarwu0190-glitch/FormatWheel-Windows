package main

import "syscall"

// MoveFileW does not replace an existing destination. Temp lives on same volume.
func commitNoReplace(temp, dest string) error {
	a, e := syscall.UTF16PtrFromString(temp)
	if e != nil {
		return e
	}
	b, e := syscall.UTF16PtrFromString(dest)
	if e != nil {
		return e
	}
	return syscall.MoveFile(a, b)
}
