package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

type browseInfo struct {
	Owner, Root     uintptr
	Display, Title  *uint16
	Flags           uint32
	Callback, Param uintptr
	Image           int32
}

var ole = syscall.NewLazyDLL("ole32.dll")

func pickFolder(title string) (string, error) {
	// Only called from an explicit settings action; no custom cross-process drag callbacks.
	hideWheel()
	init := ole.NewProc("CoInitializeEx")
	hr, _, _ := init.Call(0, 2)
	if int32(hr) >= 0 {
		defer ole.NewProc("CoUninitialize").Call()
	} else {
		return "", errors.New("無法初始化資料夾選擇器")
	}
	display := make([]uint16, 260)
	bi := browseInfo{Owner: mainHwnd, Display: &display[0], Title: wp(title), Flags: 0x1 | 0x40}
	pidl, _, _ := shell32.NewProc("SHBrowseForFolderW").Call(ptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil
	}
	defer ole.NewProc("CoTaskMemFree").Call(pidl)
	buf := make([]uint16, 32768)
	p := shell32.NewProc("SHGetPathFromIDListEx")
	var ok uintptr
	if p.Find() == nil {
		ok, _, _ = p.Call(pidl, ptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	} else {
		ok, _, _ = shell32.NewProc("SHGetPathFromIDListW").Call(pidl, ptr(unsafe.Pointer(&buf[0])))
	}
	if ok == 0 {
		return "", errors.New("請選擇本機檔案系統中的資料夾")
	}
	return syscall.UTF16ToString(buf), nil
}
func preferredDestination() (string, error) {
	switch prefs.OutputMode {
	case 0:
		return "", nil
	case 1:
		root, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		dir := filepath.Join(root, "Downloads")
		if st, e := os.Stat(dir); e != nil || !st.IsDir() {
			return "", errors.New("找不到下載資料夾，請在設定中選擇自訂位置")
		}
		return dir, nil
	case 2:
		if prefs.OutputPath == "" {
			return "", errors.New("請在設定選擇輸出資料夾")
		}
		return prefs.OutputPath, nil
	}
	return "", nil
}
