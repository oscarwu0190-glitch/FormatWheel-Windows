package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type WorkflowStep struct {
	ID       string `json:"id"`
	Argument string `json:"argument,omitempty"`
}
type WorkflowOption struct {
	Action     Action
	OutputKind string
}

// Explicit allowlist: only conversion actions with a predictable file-producing
// output are eligible. Clipboard actions, metadata reports, directory extraction,
// and arbitrary commands are intentionally outside the workflow builder.
var workflowOutputs = map[string]string{
	"png": "image", "jpg": "image", "bmp": "image", "tiff": "image", "gif": "image", "webp": "image", "removebg": "image",
	"half": "image", "gray": "image", "rotate": "image", "compress": "image", "imgavif": "image", "imgheic": "image", "imgstrip": "image", "imgbg": "image", "imgbgcolor": "image",
	"imgresize": "image", "imgwatermark": "image", "imgflip": "image", "imgflipv": "image", "imgsharpen": "image", "imgup2": "image", "imgico": "image", "imgtga": "image",
	"imgtarget500": "image", "imgtarget200": "image", "imgtarget1000": "image", "imgstitchh": "image", "imgstitchv": "image", "imggif": "image", "imgpptx": "ppt", "imgocr": "text",
	"pdf": "pdf", "pdfpng": "image", "pdfjpg": "image", "pdfdocx": "word", "pdfxlsx": "excel", "pdfpptx": "ppt", "pdftxt": "text",
	"pdfmerge": "pdf", "pdfsplit": "pdf", "pdflong": "image", "pdfmd": "text", "pdfrtf": "word", "pdfhtml": "text", "pdfrotate": "pdf", "pdfcompress": "pdf", "pdfgray": "pdf", "pdfstrip": "pdf", "pdfocr": "text", "pdfpages": "pdf", "pdfextractimages": "image",
	"wordpdf": "pdf", "worddocx": "word", "wordrtf": "word", "wordtxt": "text", "wordhtml": "text", "wordmd": "text", "wordodt": "word", "worddoc": "word", "wordstrip": "word",
	"excelpdf": "pdf", "excelxlsx": "excel", "excelcsv": "excel", "excelods": "excel", "pptpdf": "pdf", "pptxmodern": "ppt", "pptpng": "image", "pptjpg": "image",
	"mp4": "video", "mov": "video", "webm": "video", "mkv": "video", "avi": "video", "wmv": "video", "gifv": "image", "hevc": "video", "720p": "video", "mute": "video", "cover": "image", "vcompress": "video", "vfast": "video", "vslow": "video", "vtrim": "video", "vstrip": "video",
	"mp3": "audio", "wav": "audio", "flac": "audio", "m4a": "audio", "aiff": "audio", "opus": "audio", "ogg": "audio", "mono": "audio", "acomp": "audio", "loud": "audio", "fast": "audio", "alac": "audio", "m4r": "audio", "atrim": "audio",
	"txt": "text", "html": "text", "md": "text", "datajson": "structured", "datatsv": "data", "datamd": "text", "datahtml": "text", "datacsv": "excel",
	"structjson": "structured", "structyaml": "structured", "structtoml": "structured", "structxml": "structured", "structmin": "structured", "structcsv": "excel", "structtsv": "data", "dataxlsx": "excel", "recordjson": "structured", "subtxt": "text", "subsrt": "subtitle", "subvtt": "subtitle", "subshift": "subtitle", "qrmake": "image",
	"zip": "archive", "tar": "archive", "tgz": "archive", "gzip": "archive",
}

func workflowOptions(kind string) []WorkflowOption {
	out := []WorkflowOption{}
	seen := map[string]bool{}
	for _, tools := range []bool{false, true} {
		for _, a := range actionsForKind(kind, tools) {
			target, ok := workflowOutputs[a.ID]
			if !ok || seen[a.ID] {
				continue
			}
			seen[a.ID] = true
			out = append(out, WorkflowOption{a, target})
		}
	}
	return out
}
func workflowOption(kind, id string) (WorkflowOption, bool) {
	if kind == "structured" {
		switch id {
		case "datacsv":
			id = "structcsv"
		case "datatsv":
			id = "structtsv"
		}
	}
	for _, o := range workflowOptions(kind) {
		if o.Action.ID == id {
			return o, true
		}
	}
	return WorkflowOption{}, false
}
func workflowKind(paths []string) (string, error) {
	if len(paths) == 0 {
		return "", errors.New("請先選擇至少一個檔案")
	}
	k := extensionKind(paths[0])
	if k == "unknown" || k == "other" {
		return "", errors.New("連續動作目前需可辨識的檔案類型")
	}
	for _, p := range paths[1:] {
		if extensionKind(p) != k {
			return "", errors.New("請選同類型檔案，或在輪盤中切換到對應檔案分組")
		}
	}
	return k, nil
}
func workflowPlan(initial string, steps []WorkflowStep) (string, []WorkflowStep, error) {
	if len(steps) > 8 {
		return "", nil, errors.New("每個工作流程最多 8 個動作")
	}
	normalized := make([]WorkflowStep, 0, len(steps))
	kind := initial
	for i, s := range steps {
		option, ok := workflowOption(kind, s.ID)
		if !ok {
			return "", nil, fmt.Errorf("步驟 %d 不支援 %s 類型：%s", i+1, kindLabel(kind), s.ID)
		}
		if option.Action.Optional {
			return "", nil, fmt.Errorf("步驟 %d 尚未安裝必要轉換元件：%s", i+1, option.Action.Label)
		}
		arg := ""
		if _, hasParam := parameterSpec(s.ID); hasParam {
			var e error
			arg, e = normalizeArgument(s.ID, s.Argument)
			if e != nil {
				return "", nil, fmt.Errorf("步驟 %d：%w", i+1, e)
			}
		}
		normalized = append(normalized, WorkflowStep{ID: option.Action.ID, Argument: arg})
		kind = option.OutputKind
		if kind == "archive" && i < len(steps)-1 {
			return "", nil, errors.New("壓縮封存格式必須作為最後一步")
		}
	}
	return kind, normalized, nil
}
func workflowInputStamps(paths []string) map[string]fileStamp {
	m := map[string]fileStamp{}
	for _, p := range paths {
		if s, e := os.Stat(p); e == nil && s.Mode().IsRegular() {
			m[p] = fileStamp{s.Size(), s.ModTime().UnixNano()}
		}
	}
	return m
}
func workflowErr(prefix string, e error) Result {
	return Result{Errors: []string{prefix + e.Error()}}
}

// All intermediate outputs stay in per-step dirs inside a hidden random staging
// directory on the eventual destination volume. No output is published if a
// conversion step fails, is cancelled, or if a source stamp changes. Never
// retrospectively delete any published final output belonging to the user.
func runWorkflow(ctx context.Context, paths []string, steps []WorkflowStep, opts JobOptions) (result Result) {
	jobMu.Lock()
	defer jobMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if len(steps) < 2 || len(steps) > 8 {
		return Result{Errors: []string{"請加入 2–8 個連續動作"}}
	}
	if len(paths) < 1 || len(paths) > 200 {
		return Result{Errors: []string{"每次連續動作支援 1–200 個檔案"}}
	}
	normalized := []string{}
	seen := map[string]bool{}
	for _, p := range paths {
		a, e := filepath.Abs(p)
		if e != nil {
			return workflowErr("來源檔案：", e)
		}
		st, e := os.Stat(a)
		if e != nil || !st.Mode().IsRegular() {
			return Result{Errors: []string{"連續動作只支援一般檔案：" + filepath.Base(p)}}
		}
		if !seen[strings.ToLower(a)] {
			normalized = append(normalized, a)
			seen[strings.ToLower(a)] = true
		}
	}
	paths = normalized
	initial, e := workflowKind(paths)
	if e != nil {
		return workflowErr("", e)
	}
	if kind(paths[0]) != initial {
		return Result{Errors: []string{"無法辨識來源檔案類型"}}
	}
	_, steps, e = workflowPlan(initial, steps)
	if e != nil {
		return workflowErr("檢查連續動作：", e)
	}
	dest := opts.Destination
	if dest == "" {
		dest = filepath.Dir(paths[0])
		for _, p := range paths[1:] {
			if !strings.EqualFold(filepath.Dir(p), dest) {
				return Result{Errors: []string{"多個來源資料夾請在設定選擇同一個自訂輸出位置"}}
			}
		}
	}
	dest, e = filepath.Abs(dest)
	if e != nil {
		return workflowErr("輸出資料夾：", e)
	}
	if st, e := os.Stat(dest); e != nil || !st.IsDir() {
		return Result{Errors: []string{"輸出資料夾不存在或無法存取"}}
	}
	if ctx.Err() != nil {
		return Result{Errors: []string{"連續動作已取消"}}
	}
	root, e := os.MkdirTemp(dest, ".formatwheel-workflow-")
	if e != nil {
		return workflowErr("建立暫存：", e)
	}
	hideStageDirectory(root)
	defer func() {
		// Antivirus or a just-cancelled subprocess may briefly hold a handle.
		var cleanErr error
		for attempt := 0; attempt < 5; attempt++ {
			cleanErr = os.RemoveAll(root)
			if cleanErr == nil {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
		if cleanErr != nil {
			result.Errors = append(result.Errors, "暫存資料夾暫時被占用："+root+"；請在相關程序停止後清除。")
		}
	}()
	jobCtx = ctx
	opts.nameTime = time.Now()
	activeJob = opts
	activeMediaCheckPath = ""
	originalStamps := workflowInputStamps(paths)
	activeStamps = originalStamps
	defer func() {
		jobCtx = context.Background()
		activeJob = JobOptions{}
		activeStamps = nil
		activeMediaCheckPath = ""
	}()
	if len(originalStamps) != len(paths) {
		return Result{Errors: []string{"無法確認全部來源檔案"}}
	}
	current := append([]string{}, paths...)
	prevDir := ""
	report := opts.Progress
	if report != nil {
		report(0, len(steps))
	}
	for i, s := range steps {
		if e = canceled(); e != nil {
			return workflowErr("", e)
		}
		activeStamps = map[string]fileStamp{}
		for p, st := range originalStamps {
			activeStamps[p] = st
		}
		for p, st := range workflowInputStamps(current) {
			if _, ok := originalStamps[p]; !ok {
				activeStamps[p] = st
			}
		}
		if e = verifyInputStamps(); e != nil {
			return workflowErr("", e)
		}
		// Validate the actual intermediate file type before executing a step.
		actual := commonKind(current)
		action, ok := workflowOption(actual, s.ID)
		if !ok || action.Action.Optional {
			return Result{Errors: []string{fmt.Sprintf("步驟 %d 不支援實際檔案格式（%s）", i+1, kindLabel(actual))}}
		}
		stepDir := filepath.Join(root, fmt.Sprintf("%02d", i+1))
		if e = os.Mkdir(stepDir, 0700); e != nil {
			return workflowErr("建立暫存：", e)
		}
		activeJob = JobOptions{Destination: stepDir, JPEGQuality: opts.JPEGQuality, Media: opts.Media, Argument: s.Argument}
		r := runActionInner(current, s.ID)
		if len(r.Errors) > 0 {
			return Result{Errors: []string{fmt.Sprintf("步驟 %d（%s）失敗：%s。中間檔已暫存隔離，不會發布輸出。", i+1, action.Action.Label, strings.Join(r.Errors, "；"))}}
		}
		if len(r.Files) < 1 || len(r.Files) > 1000 {
			return Result{Errors: []string{fmt.Sprintf("步驟 %d 無輸出或輸出超過 1000 個檔案", i+1)}}
		}
		var total int64
		next := make([]string, 0, len(r.Files))
		for _, f := range r.Files {
			a, e := filepath.Abs(f)
			if e != nil || !inTree(a, stepDir) {
				return Result{Errors: []string{"轉換輸出超出預期暫存區"}}
			}
			st, e := os.Lstat(a)
			if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
				return Result{Errors: []string{"轉換沒有產生有效的一般檔案"}}
			}
			total += st.Size()
			if total > 16*1024*1024*1024 {
				return Result{Errors: []string{"連續動作單步輸出超過 16 GB，請分批處理"}}
			}
			next = append(next, a)
		}
		if prevDir != "" {
			_ = os.RemoveAll(prevDir)
		}
		current = next
		prevDir = stepDir
		if report != nil {
			report(i+1, len(steps))
		}
	}
	// No source may have changed since initial preflight, including earlier steps.
	activeStamps = originalStamps
	activeJob = JobOptions{Destination: dest, FilenameMode: opts.FilenameMode, nameTime: opts.nameTime}
	if e = verifyInputStamps(); e != nil {
		return workflowErr("", e)
	}
	// Once publishing final outputs starts, finish the bounded commit stage rather
	// than treating cancellation as a reason to strand a half-published batch.
	result = Result{}
	for _, final := range current {
		base := strings.TrimSuffix(filepath.Base(final), filepath.Ext(final)) + "-workflow"
		extn := filepath.Ext(final)
		if strings.HasSuffix(strings.ToLower(final), ".tar.gz") {
			base = strings.TrimSuffix(filepath.Base(final), ".tar.gz") + "-workflow"
			extn = ".tar.gz"
		}
		base = namedBase(base, opts.FilenameMode, opts.nameTime)
		done := false
		for attempt := 0; attempt < 10000; attempt++ {
			name := base
			if attempt > 0 {
				name += fmt.Sprintf(" (%d)", attempt+1)
			}
			target := filepath.Join(dest, name+extn)
			if e = commitNoReplace(final, target); e == nil {
				result.Files = append(result.Files, target)
				done = true
				break
			}
			if _, exists := os.Lstat(target); exists == nil {
				continue
			}
			result.Errors = append(result.Errors, "發布最後輸出失敗："+e.Error())
			break
		}
		if !done && len(result.Errors) == 0 {
			result.Errors = append(result.Errors, "無法取得未使用的輸出檔名")
		}
	}
	return result
}

// Presets store only the action IDs and parameters the user chooses to save;
// never source file paths. Saved recipes are revalidated whenever loaded/run.
type SavedWorkflow struct {
	Name        string         `json:"name"`
	InitialKind string         `json:"initialKind"`
	Steps       []WorkflowStep `json:"steps"`
}

func workflowPresetName(initial string, steps []WorkflowStep) string {
	k := initial
	labels := []string{}
	for _, s := range steps {
		if o, ok := workflowOption(k, s.ID); ok {
			labels = append(labels, o.Action.Label)
			k = o.OutputKind
		} else {
			labels = append(labels, s.ID)
		}
	}
	return strings.Join(labels, " → ")
}
func rememberWorkflow(old []SavedWorkflow, initial string, steps []WorkflowStep) []SavedWorkflow {
	if len(steps) < 2 || len(steps) > 8 {
		return old
	}
	new := SavedWorkflow{Name: workflowPresetName(initial, steps), InitialKind: initial, Steps: append([]WorkflowStep{}, steps...)}
	result := []SavedWorkflow{new}
	for _, p := range old {
		same := p.InitialKind == new.InitialKind && len(p.Steps) == len(new.Steps)
		if same {
			for i := range new.Steps {
				if p.Steps[i] != new.Steps[i] {
					same = false
					break
				}
			}
		}
		if !same {
			result = append(result, p)
			if len(result) >= 12 {
				break
			}
		}
	}
	return result
}
