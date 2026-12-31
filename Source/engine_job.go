package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type JobOptions struct {
	Destination  string // Empty: source sibling.
	Progress     func(done, total int)
	JPEGQuality  int
	FilenameMode int
	Media        MediaOptions
	nameTime     time.Time
	Argument     string
}
type fileStamp struct {
	size int64
	mod  int64
}

var jobMu sync.Mutex
var jobCtx = context.Background()
var activeJob JobOptions
var activeStamps map[string]fileStamp
var activeMediaCheckPath string

func runActionWithOptions(ctx context.Context, paths []string, id string, opts JobOptions) Result {
	jobMu.Lock()
	defer jobMu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Destination != "" {
		d, e := filepath.Abs(opts.Destination)
		if e != nil {
			return Result{Errors: []string{e.Error()}}
		}
		st, e := os.Stat(d)
		if e != nil || !st.IsDir() {
			return Result{Errors: []string{"輸出資料夾不存在或無法存取"}}
		}
		opts.Destination = d
	}
	if _, ok := parameterSpec(id); ok {
		arg, e := normalizeArgument(id, opts.Argument)
		if e != nil {
			return Result{Errors: []string{e.Error()}}
		}
		opts.Argument = arg
	}
	jobCtx = ctx
	opts.nameTime = time.Now()
	activeJob = opts
	activeMediaCheckPath = ""
	activeStamps = map[string]fileStamp{}
	for _, p := range paths {
		a, e := filepath.Abs(p)
		if e != nil {
			continue
		}
		if st, e := os.Stat(a); e == nil && st.Mode().IsRegular() {
			activeStamps[a] = fileStamp{st.Size(), st.ModTime().UnixNano()}
		}
	}
	defer func() {
		jobCtx = context.Background()
		activeJob = JobOptions{}
		activeStamps = nil
		activeMediaCheckPath = ""
	}()
	if err := jobCtx.Err(); err != nil {
		return Result{Errors: []string{"已取消轉檔"}}
	}
	return runActionInner(paths, id)
}
func canceled() error {
	if jobCtx.Err() != nil {
		return errors.New("已取消轉檔")
	}
	return nil
}
func reportProgress(done, total int) {
	if f := activeJob.Progress; f != nil {
		f(done, total)
	}
}
func getJPEGQuality(fallback int) int {
	if q := activeJob.JPEGQuality; q >= 35 && q <= 100 {
		return q
	}
	return fallback
}
func outputFolder(src string) string {
	if activeJob.Destination != "" {
		return activeJob.Destination
	}
	return filepath.Dir(src)
}
func verifyInputStamps() error {
	if e := canceled(); e != nil {
		return e
	}
	for f, s := range activeStamps {
		st, e := os.Stat(f)
		if e != nil || st.Size() != s.size || st.ModTime().UnixNano() != s.mod {
			return fmt.Errorf("轉換期間來源已變動：%s，已停止發布新的輸出", filepath.Base(f))
		}
	}
	return nil
}

type cancelReader struct{ r io.Reader }

func (r cancelReader) Read(b []byte) (int, error) {
	if e := canceled(); e != nil {
		return 0, e
	}
	return r.r.Read(b)
}

type cancelWriter struct{ w io.Writer }

func (w cancelWriter) Write(b []byte) (int, error) {
	if e := canceled(); e != nil {
		return 0, e
	}
	return w.w.Write(b)
}
func safeOutputBase(src string) string {
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	if st, e := os.Stat(src); e == nil && st.IsDir() {
		base = filepath.Base(src)
	}
	if base == "" {
		base = "converted"
	}
	return base
}
func outputCandidate(src, suffix, extension string, i int) string {
	name := namedBase(safeOutputBase(src)+suffix, activeJob.FilenameMode, activeJob.nameTime)
	if i > 0 {
		name += fmt.Sprintf(" (%d)", i+1)
	}
	return filepath.Join(outputFolder(src), name+extension)
}

// Write to a temporary sibling ON THE DESTINATION VOLUME; never expose a partial
// output as a completed file, never overwrite an existing file, and check source.
func stagedOutput(src, suffix, extension string, write func(io.Writer) error) (string, error) {
	if e := canceled(); e != nil {
		return "", e
	}
	f, e := os.CreateTemp(outputFolder(src), ".formatwheel-stage-")
	if e != nil {
		return "", e
	}
	temp := f.Name()
	defer os.Remove(temp)
	e = write(cancelWriter{f})
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return "", e
	}
	st, e := os.Stat(temp)
	if e != nil {
		return "", e
	}
	if st.Size() == 0 {
		return "", errors.New("轉換輸出為空，未發布檔案")
	}
	if e = verifyInputStamps(); e != nil {
		return "", e
	}
	for i := 0; i < 10000; i++ {
		candidate := outputCandidate(src, suffix, extension, i)
		e = commitNoReplace(temp, candidate)
		if e == nil {
			return candidate, nil
		}
		if _, statErr := os.Lstat(candidate); statErr == nil {
			continue
		}
		return "", e
	}
	return "", errors.New("無法取得未使用的輸出檔名")
}
func inTree(child, parent string) bool {
	rel, e := filepath.Rel(parent, child)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}
