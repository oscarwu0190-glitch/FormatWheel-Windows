package main

import (
	"syscall"
	"unsafe"
)

var paramActive bool
var paramForWorkflow bool
var paramEdit uintptr
var paramID, paramLabel string
var paramPaths []string
var paramSpec ParamSpec
var paramError string
var pSetFocus = user32.NewProc("SetFocus")
var pGetText = user32.NewProc("GetWindowTextW")
var pGetForeground = user32.NewProc("GetForegroundWindow")

func paramField(r rect) rect   { return rect{45, 173, r.R - 45, 215} }
func paramConfirm(r rect) rect { return rect{45, 245, 206, 291} }
func paramDismiss(r rect) rect { return rect{216, 245, 350, 291} }
func moveParamEdit(r rect) {
	if paramEdit == 0 {
		return
	}
	q := paramField(r)
	pSetPos.Call(paramEdit, 0, i32(q.L), i32(q.T), i32(q.R-q.L), i32(q.B-q.T), 0x0004|0x0010)
}
func openParameter(paths []string, id, label string) bool {
	spec, ok := parameterSpec(id)
	if !ok {
		return false
	}
	if busy {
		return true
	}
	closeParameter()
	paramSpec = spec
	paramActive = true
	paramID = id
	paramLabel = label
	paramPaths = append([]string{}, paths...)
	paramError = ""
	showMain()
	r := paramField(client(mainHwnd))
	paramEdit, _, _ = pCreate.Call(0, ptr(unsafe.Pointer(wp("EDIT"))), ptr(unsafe.Pointer(wp(spec.Default))), 0x40000000|0x10000000|0x00800000|0x80, i32(r.L), i32(r.T), i32(r.R-r.L), i32(r.B-r.T), mainHwnd, 987, instance, 0)
	if paramEdit == 0 {
		closeParameter()
		notify("無法開啟參數輸入", "請重新開啟 FormatWheel 再試。")
		return true
	}
	user32.NewProc("SendMessageW").Call(paramEdit, 0x0030, font(18, 500, "Microsoft JhengHei UI"), 1)
	user32.NewProc("SendMessageW").Call(paramEdit, 0x00C5, 1200, 0)        // EM_LIMITTEXT
	user32.NewProc("SendMessageW").Call(paramEdit, 0x00B1, 0, ^uintptr(0)) // EM_SETSEL
	pSetFocus.Call(paramEdit)
	invalid(mainHwnd)
	return true
}
func closeParameter() {
	if paramEdit != 0 {
		pDestroy.Call(paramEdit)
		paramEdit = 0
	}
	paramActive = false
	paramForWorkflow = false
	paramPaths = nil
	paramID = ""
	paramError = ""
	if mainHwnd != 0 {
		invalid(mainHwnd)
	}
}
func paintParameter(dc uintptr, r rect) {
	glassCanvas(dc, r)
	textDraw(dc, paramSpec.Title, rect{30, 25, r.R - 28, 70}, 28, 750, white, false)
	textDraw(dc, filepathHint(paramLabel), rect{32, 75, r.R - 30, 107}, 14, 500, muted, false)
	glassCard(dc, rect{28, 121, r.R - 28, 314}, 24, false)
	textDraw(dc, paramSpec.Hint, rect{45, 134, r.R - 45, 167}, 15, 550, white, false)
	confirm := "開始轉換"
	if paramForWorkflow {
		confirm = "加入工作流程"
	}
	drawButton(dc, paramConfirm(r), confirm, true)
	drawButton(dc, paramDismiss(r), "取消", false)
	textDraw(dc, paramError, rect{45, 324, r.R - 45, 353}, 14, 600, red, false)
}
func filepathHint(label string) string {
	return "工具：" + label + "  ·  將建立新的輸出檔，原始檔不變"
}
func parameterClick(p point, r rect) {
	if in(p, paramDismiss(r)) {
		closeParameter()
		return
	}
	if in(p, paramConfirm(r)) {
		buf := make([]uint16, 1201)
		n, _, _ := pGetText.Call(paramEdit, ptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		text := syscall.UTF16ToString(buf[:int(n)])
		arg, e := normalizeArgument(paramID, text)
		if e != nil {
			paramError = e.Error()
			invalid(mainHwnd)
			pSetFocus.Call(paramEdit)
			return
		}
		id, label, paths := paramID, paramLabel, append([]string{}, paramPaths...)
		forWorkflow := paramForWorkflow
		closeParameter()
		if forWorkflow {
			appendWorkflowStep(id, arg)
		} else {
			startConvertArg(paths, id, label, arg)
		}
	}
}
