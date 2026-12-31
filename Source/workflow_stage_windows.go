package main

import "syscall"

func hideStageDirectory(path string) {
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return
	}
	attrs, e := syscall.GetFileAttributes(p)
	if e == nil {
		_ = syscall.SetFileAttributes(p, attrs|syscall.FILE_ATTRIBUTE_HIDDEN)
	}
}
