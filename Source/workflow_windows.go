package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"
)

var workflowActive bool
var workflowPaths []string
var workflowSteps []WorkflowStep
var workflowInitial string
var workflowCurrent string
var workflowChoices []WorkflowOption
var workflowChoicePage int
var workflowError string
var workflowNotice string
var workflowPresetsMode bool
var jobIsWorkflow bool

func workflowMainButton(r rect) rect { return rect{253, 208, min(r.R-205, 410), 255} }
func workflowWheelButton() rect {
	cx, cy, _, _ := wheelCenter()
	s := float64(wheelSize)
	return rect{int32(cx + s*.008), int32(cy + s*.055), int32(cx + s*.115), int32(cy + s*.096)}
}
func rebuildWorkflowChoices() {
	k, _, e := workflowPlan(workflowInitial, workflowSteps)
	if e != nil {
		workflowError = e.Error()
		workflowChoices = nil
		return
	}
	workflowCurrent = k
	if k == "archive" || len(workflowSteps) >= 8 {
		workflowChoices = nil
	} else {
		workflowChoices = workflowOptions(k)
	}
	workflowChoicePage = 0
	workflowPresetsMode = false
}
func openWorkflow(paths []string) {
	if busy {
		return
	}
	k, e := workflowKind(paths)
	if e != nil {
		mainStatus = "無法開啟連續動作"
		mainDetail = e.Error()
		notify(mainStatus, mainDetail)
		showMain()
		return
	}
	hideWheel()
	closeSearch()
	closeParameter()
	settingsPage = false
	workflowActive = true
	workflowPaths = append([]string{}, paths...)
	workflowInitial = k
	workflowSteps = nil
	workflowError = ""
	workflowNotice = ""
	rebuildWorkflowChoices()
	showMain()
	invalid(mainHwnd)
}
func closeWorkflow() {
	workflowActive = false
	workflowPaths = nil
	workflowSteps = nil
	workflowChoices = nil
	workflowError = ""
	workflowNotice = ""
	workflowPresetsMode = false
	invalid(mainHwnd)
}
func appendWorkflowStep(id, arg string) {
	if !workflowActive {
		return
	}
	trial := append(append([]WorkflowStep{}, workflowSteps...), WorkflowStep{ID: id, Argument: arg})
	_, validated, e := workflowPlan(workflowInitial, trial)
	if e != nil {
		workflowError = e.Error()
		invalid(mainHwnd)
		return
	}
	workflowSteps = validated
	workflowError = ""
	workflowNotice = ""
	rebuildWorkflowChoices()
	invalid(mainHwnd)
}
func workflowGrid(r rect, i int) rect {
	col, row := i%2, i/2
	cw := (r.R - 68) / 2
	x := int32(28) + int32(col)*(cw+12)
	y := int32(286 + row*57)
	return rect{x, y, x + cw, y + 51}
}
func workflowPrev(r rect) rect         { return rect{28, 524, 128, 562} }
func workflowNext(r rect) rect         { return rect{r.R - 128, 524, r.R - 28, 562} }
func workflowUndo(r rect) rect         { return rect{28, r.B - 62, 157, r.B - 17} }
func workflowClear(r rect) rect        { return rect{167, r.B - 62, 276, r.B - 17} }
func workflowGo(r rect) rect           { return rect{r.R - 202, r.B - 62, r.R - 28, r.B - 17} }
func workflowSave(r rect) rect         { return rect{286, r.B - 62, min(410, r.R-214), r.B - 17} }
func workflowPresetButton(r rect) rect { return rect{r.R - 143, 123, r.R - 44, 148} }
func workflowBack(r rect) rect         { return rect{r.R - 135, 27, r.R - 28, 64} }

func paintWorkflow(dc uintptr, r rect) {
	glassCanvas(dc, r)
	w := r.R
	textDraw(dc, "連續動作", rect{28, 22, w - 144, 58}, 29, 750, white, false)
	textDraw(dc, "WORKFLOW / 只保留最後的輸出", rect{30, 59, w - 147, 82}, 12, 550, accentInk, false)
	drawButton(dc, workflowBack(r), "返回", false)
	filename := ""
	if len(workflowPaths) > 0 {
		filename = filepath.Base(workflowPaths[0])
	}
	if len(workflowPaths) > 1 {
		filename += fmt.Sprintf(" 等 %d 個檔案", len(workflowPaths))
	}
	textDraw(dc, kindLabel(workflowInitial)+" · "+filename, rect{30, 88, w - 30, 116}, 15, 600, white, false)
	glassCard(dc, rect{28, 120, w - 28, 252}, 20, false)
	textDraw(dc, fmt.Sprintf("動作順序  %d/8", len(workflowSteps)), rect{43, 124, w - 155, 147}, 14, 650, white, false)
	drawButton(dc, workflowPresetButton(r), "常用流程", false)
	if len(workflowSteps) == 0 {
		textDraw(dc, "從下方挑選第一個轉換動作。", rect{43, 159, w - 43, 197}, 15, 450, muted, false)
		textDraw(dc, "完成後可再加入與輸出格式相容的下一個動作。", rect{43, 196, w - 43, 230}, 13, 450, muted, false)
	} else {
		k := workflowInitial
		cw := (w - 84) / 2
		for i, s := range workflowSteps {
			col, row := i/4, i%4
			x := int32(43) + int32(col)*(cw+5)
			y := int32(149 + row*24)
			option, ok := workflowOption(k, s.ID)
			label := s.ID
			if ok {
				label = option.Action.Label
				k = option.OutputKind
			}
			if s.Argument != "" {
				label += " (" + s.Argument + ")"
			}
			textDraw(dc, fmt.Sprintf("%02d  %s", i+1, label), rect{x, y, x + cw, y + 22}, 13, 600, white, false)
		}
	}
	if workflowPresetsMode {
		presets := workflowPresets()
		textDraw(dc, "常用流程 · 點選後可再編輯", rect{29, 257, w - 28, 283}, 16, 650, white, false)
		if len(presets) == 0 {
			textDraw(dc, "沒有儲存過此類型的工作流程。", rect{31, 293, w - 28, 340}, 15, 500, muted, false)
		}
		for i := 0; i < 8 && workflowChoicePage*8+i < len(presets); i++ {
			p := presets[workflowChoicePage*8+i]
			rr := workflowGrid(r, i)
			glassCard(dc, rr, 13, false)
			textDraw(dc, p.Name, rect{rr.L + 12, rr.T + 4, rr.R - 10, rr.T + 31}, 15, 650, white, false)
			textDraw(dc, fmt.Sprintf("%d 個連續動作", len(p.Steps)), rect{rr.L + 12, rr.T + 30, rr.R - 10, rr.B - 4}, 11, 500, muted, false)
		}
		drawButton(dc, workflowPrev(r), "上一頁", false)
		drawButton(dc, workflowNext(r), "下一頁", false)
		drawButton(dc, rect{w/2 - 70, 524, w/2 + 70, 562}, "清除此類常用", false)
	} else {
		textDraw(dc, "新增動作 · "+kindLabel(workflowCurrent)+" 輸入", rect{29, 257, w - 28, 283}, 16, 650, white, false)
		total := len(workflowChoices)
		pages := max(1, (total+7)/8)
		if total == 0 {
			message := "沒有其他相容動作"
			if workflowCurrent == "archive" {
				message = "壓縮封存必須放在最後"
			}
			if len(workflowSteps) >= 8 {
				message = "已達 8 步上限"
			}
			textDraw(dc, message, rect{31, 293, w - 28, 340}, 16, 600, muted, false)
		} else {
			for i := 0; i < 8; i++ {
				j := workflowChoicePage*8 + i
				if j >= total {
					break
				}
				o := workflowChoices[j]
				rr := workflowGrid(r, i)
				glassCard(dc, rr, 13, false)
				primary, secondary := white, muted
				hint := o.Action.Hint + " · → " + kindLabel(o.OutputKind)
				if o.Action.Optional {
					primary, secondary = disabled, disabled
					hint = unavailableReason(o.Action.ID)
				}
				textDraw(dc, o.Action.Label, rect{rr.L + 12, rr.T + 4, rr.R - 10, rr.T + 31}, 16, 650, primary, false)
				textDraw(dc, hint, rect{rr.L + 12, rr.T + 30, rr.R - 10, rr.B - 4}, 11, 500, secondary, false)
			}
			drawButton(dc, workflowPrev(r), "上一頁", false)
			drawButton(dc, workflowNext(r), "下一頁", false)
			textDraw(dc, fmt.Sprintf("第 %d / %d 頁", workflowChoicePage+1, pages), rect{133, 524, w - 133, 562}, 13, 600, muted, true)
		}
	}
	message := "中間檔暫存並清除，原始檔保留。"
	if workflowNotice != "" {
		message = workflowNotice
	}
	if workflowError != "" {
		message = workflowError
	}
	textDraw(dc, message, rect{29, 565, w - 29, min(r.B-65, 599)}, 12, 500, func() uintptr {
		if workflowError != "" {
			return red
		}
		if workflowNotice != "" {
			return green
		}
		return muted
	}(), false)
	drawButton(dc, workflowUndo(r), "撤銷最後一步", false)
	drawButton(dc, workflowClear(r), "清空", false)
	drawButton(dc, workflowSave(r), "儲存流程", false)
	drawButton(dc, workflowGo(r), "執行連續動作", len(workflowSteps) >= 2)
}
func workflowPresets() []SavedWorkflow {
	result := []SavedWorkflow{}
	for _, p := range prefs.Workflows {
		if p.InitialKind == workflowInitial || (workflowInitial == "structured" && p.InitialKind == "text") {
			result = append(result, p)
		}
	}
	return result
}
func workflowClick(p point, r rect) {
	if in(p, workflowBack(r)) {
		closeWorkflow()
		return
	}
	if in(p, workflowPresetButton(r)) {
		workflowPresetsMode = !workflowPresetsMode
		workflowChoicePage = 0
		workflowError = ""
		workflowNotice = ""
		invalid(mainHwnd)
		return
	}
	if in(p, workflowSave(r)) {
		if len(workflowSteps) < 2 {
			workflowError = "加入至少兩個動作後才能儲存"
		} else {
			prefs.Workflows = rememberWorkflow(prefs.Workflows, workflowInitial, workflowSteps)
			persistSettings()
			workflowError = ""
			workflowNotice = "流程已儲存（只儲存動作與參數）"
		}
		invalid(mainHwnd)
		return
	}
	if workflowPresetsMode {
		list := workflowPresets()
		pages := max(1, (len(list)+7)/8)
		if in(p, workflowPrev(r)) {
			workflowChoicePage = (workflowChoicePage + pages - 1) % pages
			invalid(mainHwnd)
			return
		}
		if in(p, workflowNext(r)) {
			workflowChoicePage = (workflowChoicePage + 1) % pages
			invalid(mainHwnd)
			return
		}
		if in(p, rect{r.R/2 - 70, 524, r.R/2 + 70, 562}) {
			confirmed, _, _ := pMessage.Call(mainHwnd, ptr(unsafe.Pointer(wp("清除此類檔案常用流程？不會刪除任何檔案。"))), ptr(unsafe.Pointer(wp("清除流程"))), 0x24)
			if confirmed == 6 {
				remaining := []SavedWorkflow{}
				for _, s := range prefs.Workflows {
					if s.InitialKind != workflowInitial {
						remaining = append(remaining, s)
					}
				}
				prefs.Workflows = remaining
				persistSettings()
				workflowChoicePage = 0
				invalid(mainHwnd)
			}
			return
		}
		for i := 0; i < 8; i++ {
			j := workflowChoicePage*8 + i
			if j >= len(list) {
				break
			}
			if in(p, workflowGrid(r, i)) {
				_, s, e := workflowPlan(workflowInitial, list[j].Steps)
				if e != nil {
					workflowError = e.Error()
					invalid(mainHwnd)
					return
				}
				workflowSteps = s
				workflowError = ""
				workflowNotice = ""
				rebuildWorkflowChoices()
				invalid(mainHwnd)
				return
			}
		}
		// Footer controls still work while browsing presets.
	}
	if in(p, workflowUndo(r)) {
		if len(workflowSteps) > 0 {
			workflowSteps = workflowSteps[:len(workflowSteps)-1]
		}
		workflowError = ""
		workflowNotice = ""
		rebuildWorkflowChoices()
		invalid(mainHwnd)
		return
	}
	if in(p, workflowClear(r)) {
		workflowSteps = nil
		workflowError = ""
		workflowNotice = ""
		rebuildWorkflowChoices()
		invalid(mainHwnd)
		return
	}
	if in(p, workflowGo(r)) {
		if len(workflowSteps) < 2 {
			workflowError = "請加入至少兩個動作"
			invalid(mainHwnd)
			return
		}
		startWorkflow()
		return
	}
	if workflowPresetsMode {
		return
	}
	pages := max(1, (len(workflowChoices)+7)/8)
	if in(p, workflowPrev(r)) {
		workflowChoicePage = (workflowChoicePage + pages - 1) % pages
		invalid(mainHwnd)
		return
	}
	if in(p, workflowNext(r)) {
		workflowChoicePage = (workflowChoicePage + 1) % pages
		invalid(mainHwnd)
		return
	}
	for i := 0; i < 8; i++ {
		j := workflowChoicePage*8 + i
		if j >= len(workflowChoices) {
			break
		}
		if !in(p, workflowGrid(r, i)) {
			continue
		}
		o := workflowChoices[j]
		if o.Action.Optional {
			workflowError = unavailableReason(o.Action.ID)
			invalid(mainHwnd)
			return
		}
		if _, ok := parameterSpec(o.Action.ID); ok {
			if openParameter(workflowPaths, o.Action.ID, o.Action.Label) && paramActive {
				paramForWorkflow = true
			}
			return
		}
		appendWorkflowStep(o.Action.ID, "")
		return
	}
}
func startWorkflow() {
	if busy {
		return
	}
	paths, steps := append([]string{}, workflowPaths...), append([]WorkflowStep{}, workflowSteps...)
	_, steps, e := workflowPlan(workflowInitial, steps)
	if e != nil {
		workflowError = e.Error()
		invalid(mainHwnd)
		return
	}
	dest, e := preferredDestination()
	if e != nil {
		workflowError = e.Error()
		invalid(mainHwnd)
		return
	}
	if dest == "" {
		base := filepath.Dir(paths[0])
		for _, p := range paths[1:] {
			if !strings.EqualFold(base, filepath.Dir(p)) {
				workflowError = "不同來源資料夾請先在設定選擇共同輸出位置"
				invalid(mainHwnd)
				return
			}
		}
	}
	closeWorkflow()
	ctx, cancel := context.WithCancel(context.Background())
	jobCancel = cancel
	jobCanceling = false
	busy = true
	jobIsWorkflow = true
	jobDone, jobTotal = 0, len(steps)
	mainStatus = "連續轉檔中"
	mainDetail = fmt.Sprintf("步驟 0/%d", len(steps))
	invalid(mainHwnd)
	options := JobOptions{Destination: dest, JPEGQuality: prefs.JPEGQuality, FilenameMode: prefs.FilenameMode, Media: prefs.Media, Progress: func(done, total int) { pPost.Call(mainHwnd, progressMsg, uintptr(done), uintptr(total)) }}
	go func() {
		result := runWorkflow(ctx, paths, steps, options)
		resultMu.Lock()
		pendingResult = &result
		resultMu.Unlock()
		pPost.Call(mainHwnd, resultMsg, 0, 0)
	}()
}
