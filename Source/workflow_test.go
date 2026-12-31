package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noWorkflowTemp(t *testing.T, dir string) {
	t.Helper()
	entries, e := os.ReadDir(dir)
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range entries {
		if strings.HasPrefix(f.Name(), ".formatwheel-workflow-") || strings.HasPrefix(f.Name(), ".formatwheel-stage-") {
			t.Fatal("staging leaked", f.Name())
		}
	}
}
func TestWorkflowOnlyPublishesFinal(t *testing.T) {
	dir := t.TempDir()
	p := sample(t, dir, "original.png")
	original, _ := os.ReadFile(p)
	r := runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "rotate"}, {ID: "png"}}, JobOptions{})
	out := take(t, r)
	if !strings.HasSuffix(out, ".png") || !strings.Contains(out, "-workflow") {
		t.Fatal(out)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatal("expected source and final only", entries)
	}
	now, _ := os.ReadFile(p)
	if string(now) != string(original) {
		t.Fatal("source modified")
	}
	noWorkflowTemp(t, dir)
	// Repeated recipe never overwrites the first result.
	second := take(t, runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "rotate"}, {ID: "png"}}, JobOptions{}))
	if second == out {
		t.Fatal("workflow overwritten")
	}
}
func TestWorkflowCustomDestinationAndBatch(t *testing.T) {
	d := t.TempDir()
	dest := filepath.Join(d, "outputs")
	os.Mkdir(dest, 0755)
	a := sample(t, d, "a.png")
	b := sample(t, d, "b.png")
	r := runWorkflow(context.Background(), []string{a, b}, []WorkflowStep{{ID: "jpg"}, {ID: "half"}, {ID: "zip"}}, JobOptions{Destination: dest})
	final := take(t, r)
	if filepath.Dir(final) != dest || !strings.HasSuffix(final, ".zip") {
		t.Fatal(final)
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) != 1 {
		t.Fatal("intermediates visible", entries)
	}
	noWorkflowTemp(t, d)
	noWorkflowTemp(t, dest)
}
func TestWorkflowCancellationAndPreflight(t *testing.T) {
	d := t.TempDir()
	p := sample(t, d, "a.png")
	ctx, cancel := context.WithCancel(context.Background())
	// Cancellation exactly after the first conversion; absolutely no intermediate published.
	r := runWorkflow(ctx, []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "png"}}, JobOptions{Progress: func(done, total int) {
		if done == 1 {
			cancel()
		}
	}})
	if len(r.Files) != 0 || len(r.Errors) == 0 {
		t.Fatal(r)
	}
	noWorkflowTemp(t, d)
	for _, recipe := range [][]WorkflowStep{
		{{ID: "jpg"}, {ID: "excelpdf"}}, {{ID: "jpg"}, {ID: "path"}}, {{ID: "zip"}, {ID: "jpg"}},
	} {
		r = runWorkflow(context.Background(), []string{p}, recipe, JobOptions{})
		if len(r.Errors) == 0 || len(r.Files) != 0 {
			t.Fatal("invalid chain accepted", recipe, r)
		}
	}
	entries, _ := os.ReadDir(d)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
}
func TestWorkflowSecondStepFailureCleansEverything(t *testing.T) {
	d := t.TempDir()
	p := sample(t, d, "a.png")
	// A format-preserving JPG -> GIF etc works. Force the original to change
	// between steps to check source verification and no partial publication.
	r := runWorkflow(context.Background(), []string{p}, []WorkflowStep{{ID: "jpg"}, {ID: "png"}}, JobOptions{Progress: func(done, total int) {
		if done == 1 {
			f, e := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0600)
			if e != nil {
				t.Fatal(e)
			}
			f.Write([]byte("changed"))
			f.Close()
		}
	}})
	if len(r.Files) != 0 || len(r.Errors) == 0 {
		t.Fatal(r)
	}
	noWorkflowTemp(t, d)
	entries, _ := os.ReadDir(d)
	if len(entries) != 1 {
		t.Fatal(entries)
	}
}
func TestWorkflowPresetsStoreOnlyRecipes(t *testing.T) {
	steps := []WorkflowStep{{ID: "jpg"}, {ID: "rotate"}}
	saved := rememberWorkflow(nil, "image", steps)
	if len(saved) != 1 || saved[0].InitialKind != "image" || len(saved[0].Steps) != 2 {
		t.Fatal(saved)
	}
	again := rememberWorkflow(saved, "image", steps)
	if len(again) != 1 {
		t.Fatal("duplicate recipe", again)
	}
	p := defaultPreferences()
	p.Workflows = saved
	file := filepath.Join(t.TempDir(), "pref.json")
	if e := writePrefs(file, p); e != nil {
		t.Fatal(e)
	}
	got, e := readPrefs(file)
	if e != nil || len(got.Workflows) != 1 || got.Workflows[0].Steps[0].ID != "jpg" {
		t.Fatal(got, e)
	}
}
