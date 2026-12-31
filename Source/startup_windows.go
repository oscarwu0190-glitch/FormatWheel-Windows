package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValue = "FluxFormatWheel"

var advapi = syscall.NewLazyDLL("advapi32.dll")
var regSet = advapi.NewProc("RegSetValueExW")
var regDelete = advapi.NewProc("RegDeleteValueW")

func startupCommand() (string, error) {
	p, e := os.Executable()
	if e != nil {
		return "", e
	}
	return `"` + p + `" --startup`, nil
}
func startupRegistration() (bool, error) {
	var key syscall.Handle
	e := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wp(runKey), 0, syscall.KEY_QUERY_VALUE, &key)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	defer syscall.RegCloseKey(key)
	var n, kind uint32
	e = syscall.RegQueryValueEx(key, wp(runValue), nil, &kind, nil, &n)
	if e == syscall.ERROR_FILE_NOT_FOUND {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if kind != syscall.REG_SZ || n < 2 || n > 32768 {
		return false, fmt.Errorf("登入啟動項目格式不正確")
	}
	buf := make([]uint16, (n+1)/2)
	e = syscall.RegQueryValueEx(key, wp(runValue), nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &n)
	if e != nil {
		return false, e
	}
	want, e := startupCommand()
	if e != nil {
		return false, e
	}
	return strings.EqualFold(strings.TrimSpace(syscall.UTF16ToString(buf)), want), nil
}

// No admin and no system changes until the person explicitly toggles this setting.
// Only our own HKCU Run value is created, updated, or removed.
func setStartupRegistration(enabled bool) error {
	var key syscall.Handle
	e := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wp(runKey), 0, syscall.KEY_SET_VALUE, &key)
	if e != nil {
		return e
	}
	defer syscall.RegCloseKey(key)
	if !enabled {
		r, _, _ := regDelete.Call(uintptr(key), ptr(unsafe.Pointer(wp(runValue))))
		if r != 0 && r != 2 {
			return syscall.Errno(r)
		}
		return nil
	}
	val, e := startupCommand()
	if e != nil {
		return e
	}
	u, e := syscall.UTF16FromString(val)
	if e != nil {
		return e
	}
	r, _, _ := regSet.Call(uintptr(key), ptr(unsafe.Pointer(wp(runValue))), 0, syscall.REG_SZ, ptr(unsafe.Pointer(&u[0])), uintptr(2*len(u)))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}
