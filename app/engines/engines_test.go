package engines

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegistry(t *testing.T) {
	ids := map[string]bool{}
	for _, e := range All() {
		if ids[e.ID] {
			t.Errorf("duplicate engine %s", e.ID)
		}
		ids[e.ID] = true
		if len(e.Inputs) == 0 {
			t.Errorf("%s accepts no input", e.ID)
		}
		valid := false
		for _, a := range Areas {
			valid = valid || a == e.Area
		}
		if !valid {
			t.Errorf("%s has unknown area %q", e.ID, e.Area)
		}
	}
	for _, want := range []string{"ansible", "helm", "bio", "fixplan", "greenlight", "docpipe", "lorekeeper", "vulnboard", "pentest", "labscout"} {
		if !ids[want] {
			t.Errorf("engine %s missing", want)
		}
	}
	if _, err := Get("nope"); err == nil {
		t.Error("Get(nope) should fail")
	}
}

func TestCleanOptions(t *testing.T) {
	e, _ := Get("ansible")
	got, err := e.CleanOptions(map[string]any{"use_llm": false, "min_severity": "high", "evil": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if got["use_llm"] != false || got["use_lint"] != true || got["min_severity"] != "high" {
		t.Errorf("unexpected options %v", got)
	}
	if _, ok := got["evil"]; ok {
		t.Error("unknown options must be dropped")
	}
	for _, bad := range []map[string]any{{"use_llm": "yes"}, {"min_severity": "extreme"}} {
		if _, err := e.CleanOptions(bad); err == nil {
			t.Errorf("CleanOptions(%v) should fail", bad)
		}
	}
}

// fakeEngine writes a shell script that behaves like an adapter.
func fakeEngine(t *testing.T, body string) *Runner {
	t.Helper()
	p := filepath.Join(t.TempDir(), "engine.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Runner{Command: []string{"/bin/sh", p}}
}

func spec(t *testing.T) Spec {
	return Spec{Engine: "ansible", OutDir: filepath.Join(t.TempDir(), "out"), Ollama: OllamaTarget{URL: "http://127.0.0.1:1"}}
}

func TestRunParsesLastJSONLine(t *testing.T) {
	r := fakeEngine(t, `
cat >/dev/null
echo "working..." >&2
echo "progress line"
echo '{"ok":true,"summary":"two","findings":[{"rule":"A","severity":"HIGH","message":"m"},{"rule":"B","severity":"warning","message":"n"},{"rule":"C","severity":"weird","message":"o"}]}'
`)
	var log bytes.Buffer
	res, err := r.Run(context.Background(), spec(t), &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary != "two" || len(res.Findings) != 3 {
		t.Fatalf("result: %+v", res)
	}
	if res.Findings[0].Severity != "high" || res.Findings[1].Severity != "medium" || res.Findings[2].Severity != "info" {
		t.Errorf("severities not normalised: %+v", res.Findings)
	}
	if res.Counts["high"] != 1 || res.Counts["medium"] != 1 || res.Counts["info"] != 1 {
		t.Errorf("counts: %v", res.Counts)
	}
	if !strings.Contains(log.String(), "working...") || !strings.Contains(log.String(), "progress line") {
		t.Errorf("log misses progress: %q", log.String())
	}
}

func TestRunReceivesSpecOnStdin(t *testing.T) {
	r := fakeEngine(t, `
in=$(cat)
case "$in" in *'"engine":"ansible"'*) echo '{"ok":true,"summary":"got spec"}';; *) echo '{"ok":false,"error":"no spec"}';; esac
`)
	res, err := r.Run(context.Background(), spec(t), &bytes.Buffer{})
	if err != nil || res.Summary != "got spec" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestRunEngineFailure(t *testing.T) {
	r := fakeEngine(t, `cat >/dev/null; echo '{"ok":false,"error":"helm is not installed"}'; exit 2`)
	_, err := r.Run(context.Background(), spec(t), &bytes.Buffer{})
	if !errors.Is(err, ErrEngine) || !strings.Contains(err.Error(), "helm is not installed") {
		t.Fatalf("want engine error, got %v", err)
	}
}

func TestRunNoResult(t *testing.T) {
	r := fakeEngine(t, `cat >/dev/null; echo "Traceback: boom" >&2; exit 1`)
	var log bytes.Buffer
	_, err := r.Run(context.Background(), spec(t), &log)
	if !errors.Is(err, ErrEngine) {
		t.Fatalf("want ErrEngine, got %v", err)
	}
	if !strings.Contains(log.String(), "Traceback") {
		t.Error("stderr should be in the log")
	}
}

// Cancelling must kill the whole process group, children included, quickly.
func TestRunCancelKillsChildren(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "child-survived")
	r := fakeEngine(t, `cat >/dev/null; (sleep 2; touch `+marker+`) & sleep 30`)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := r.Run(ctx, spec(t), &bytes.Buffer{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("cancel took too long")
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("a child process outlived the cancel")
	}
}
