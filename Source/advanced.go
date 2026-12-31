package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

//go:embed office.ps1
var officeScript string

type helperOutput struct {
	Files []string `json:"files"`
	Error string   `json:"error"`
}

func bundledRuntime() (string, bool) {
	exe, e := os.Executable()
	if e != nil {
		return "", false
	}
	dir := filepath.Join(filepath.Dir(exe), "Runtime")
	for _, f := range []string{"python.exe", "helper.py", "u2netp.onnx"} {
		if st, e := os.Stat(filepath.Join(dir, f)); e != nil || st.IsDir() {
			return dir, false
		}
	}
	return dir, true
}
func pythonAvailable() bool { _, ok := bundledRuntime(); return ok }
func advancedPython(id string) bool {
	if strings.HasPrefix(id, "imgbasic-") {
		return true
	}
	switch id {
	case "removebg", "pdfpng", "pdfjpg", "pdftxt", "pdfpptx", "pdfxlsx", "pdfsplit", "pdfmerge", "imgavif", "imgheic", "imgstrip", "imgbg", "imgocr", "pdflong", "pdfmd", "pdfrtf", "pdfhtml", "pdfrotate", "pdfcompress", "pdfgray", "pdfstrip", "pdfocr", "wordstrip", "imgpdf", "imgresize", "imgwatermark", "imgflip", "imgflipv", "imgsharpen", "imgup2", "imgico", "imgtga", "imgtarget500", "imgtarget200", "imgtarget1000", "imgstitchh", "imgstitchv", "imggif", "imgpptx", "pdfpages", "pdfextractimages", "datajson", "datatsv", "datahtml", "datamd", "datacsv", "imgbarcode", "qrmake", "imgmeta", "pdfmeta", "wordmeta", "structjson", "structyaml", "structtoml", "structxml", "structmin", "structcsv", "structtsv", "dataxlsx", "recordjson", "imgbgcolor", "imgpalette":
		return true
	}
	return false
}
func advancedOffice(id string) bool {
	switch id {
	case "wordpdf", "worddocx", "wordrtf", "wordtxt", "wordhtml", "wordmd", "wordodt", "worddoc", "pdfdocx", "excelpdf", "excelxlsx", "excelcsv", "excelods", "pptpdf", "pptxmodern", "pptpng", "pptjpg":
		return true
	}
	return false
}
func utf16Encoded(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return base64.StdEncoding.EncodeToString(b)
}
func parseHelperOutput(raw []byte, err error) (helperOutput, error) {
	var out helperOutput
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(line, "{") {
			if e := json.Unmarshal([]byte(line), &out); e == nil {
				if out.Error != "" {
					return out, errors.New(out.Error)
				}
				if len(out.Files) > 0 && err == nil {
					return out, nil
				}
			}
		}
	}
	if err != nil {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 600 {
			msg = msg[len(msg)-600:]
		}
		return out, fmt.Errorf("轉換引擎無法執行：%s (%v)", msg, err)
	}
	return out, errors.New("轉換引擎沒有輸出檔案")
}
func runAdvanced(paths []string, id string) Result {
	if len(paths) == 0 {
		return Result{Errors: []string{"未選擇檔案"}}
	}
	r := Result{}
	groups := [][]string{}
	if id == "pdfmerge" || id == "imgpdf" || id == "imgpptx" || id == "imgstitchh" || id == "imgstitchv" || id == "imggif" {
		groups = append(groups, paths)
	} else {
		for _, p := range paths {
			groups = append(groups, []string{p})
		}
	}
	for i, g := range groups {
		if e := canceled(); e != nil {
			r.Errors = append(r.Errors, e.Error())
			break
		}
		reportProgress(i, len(groups))
		files, e := advancedGroup(g, id)
		if e != nil {
			r.Errors = append(r.Errors, filepath.Base(g[0])+": "+e.Error())
		}
		r.Files = append(r.Files, files...)
		reportProgress(i+1, len(groups))
	}
	return r
}
func advancedGroup(paths []string, id string) ([]string, error) {
	input := paths[0]
	tmp, e := os.MkdirTemp(outputFolder(input), ".formatwheel-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(tmp)
	parent := jobCtx
	if advancedOffice(id) {
		parent = context.Background()
	} // never interrupt a live Office COM session mid-document
	ctx, cancel := context.WithTimeout(parent, 15*time.Minute)
	defer cancel()
	var cmd *exec.Cmd
	if advancedPython(id) {
		dir, ok := bundledRuntime()
		if !ok {
			return nil, errors.New("請完整解壓縮 0.2 ZIP，保留 Runtime 資料夾與 EXE 在同一層")
		}
		args := []string{filepath.Join(dir, "helper.py"), id, tmp}
		args = append(args, paths...)
		cmd = exec.CommandContext(ctx, filepath.Join(dir, "python.exe"), args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "FW_TESSERACT="+ocrPath(), "FW_ARGUMENT="+activeJob.Argument)
	} else if advancedOffice(id) {
		if runtime.GOOS != "windows" {
			return nil, errors.New("Office 轉換需要 Windows 桌面版 Microsoft Office")
		}
		systemRoot := os.Getenv("SystemRoot")
		if systemRoot == "" {
			systemRoot = `C:\Windows`
		}
		powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		cmd = exec.CommandContext(ctx, powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-EncodedCommand", utf16Encoded(officeScript))
		cmd.Env = append(os.Environ(), "FW_IN="+input, "FW_OUT="+tmp, "FW_ACTION="+id)
	} else {
		return nil, errors.New("不支援的進階轉換")
	}
	hideCommand(cmd)
	raw, e := cmd.CombinedOutput()
	out, e := parseHelperOutput(raw, e)
	if e != nil {
		return nil, e
	}
	var files []string
	seen := map[string]bool{}
	for _, name := range out.Files {
		if e := canceled(); e != nil {
			return files, e
		}
		if name == "" || filepath.Base(name) != name || seen[strings.ToLower(name)] {
			return files, errors.New("輸出檔名無效")
		}
		seen[strings.ToLower(name)] = true
		p := filepath.Join(tmp, name)
		st, e := os.Stat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return files, fmt.Errorf("轉換未完成：%s", name)
		}
		ex := filepath.Ext(name)
		suffix := strings.TrimSuffix(name, ex)
		if suffix == "converted" || suffix == "text" || suffix == "slides" || suffix == "tables" {
			suffix = ""
		} else {
			suffix = "-" + suffix
		}
		dest, e := output(input, suffix, ex, func(w io.Writer) error {
			f, e := os.Open(p)
			if e != nil {
				return e
			}
			defer f.Close()
			_, e = io.Copy(w, f)
			return e
		})
		if e != nil {
			return files, e
		}
		files = append(files, dest)
	}
	return files, nil
}
