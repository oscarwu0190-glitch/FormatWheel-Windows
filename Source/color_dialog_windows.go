package main

import (
	"syscall"
	"unsafe"
)

var chooseColorProc = syscall.NewLazyDLL("comdlg32.dll").NewProc("ChooseColorW")
var customColors = [16]uint32{0x358BFF, 0xFFA155, 0x91CE5A, 0xFE81BA, 0x7D74F6, 0xD0CA41, 0x50C4EF, 0xCFC2BA, 0xffffff, 0xeeeeee, 0xcccccc, 0xaaaaaa, 0x777777, 0x333333, 0x111111, 0x000000}

// CHOOSECOLORW, native pointer-aligned fields on Windows x64. The native dialog
// is only opened by an explicit click inside settings, never at startup.
type chooseColorW struct {
	Size                     uint32
	Owner, Instance          uintptr
	Result                   uint32
	Colors                   *uint32
	Flags                    uint32
	UserData, Hook, Template uintptr
}

func selectCustomAccent() {
	if chooseColorProc.Find() != nil {
		return
	}
	cc := chooseColorW{Owner: mainHwnd, Result: uint32(chosenAccent(prefs)), Colors: &customColors[0], Flags: 0x00000001 | 0x00000002}
	cc.Size = uint32(unsafe.Sizeof(cc))
	result, _, _ := chooseColorProc.Call(ptr(unsafe.Pointer(&cc)))
	if result != 0 {
		prefs.CustomAccentEnabled = true
		prefs.CustomAccent = cc.Result & 0xffffff
		applyTheme()
	}
}
