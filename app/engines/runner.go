package engines

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Spec is what the Go core sends to an adapter on stdin.
type Spec struct {
	Engine  string         `json:"engine"`
	Input   Input          `json:"input"`
	Options map[string]any `json:"options"`
	Lang    string         `json:"lang"`
	WorkDir string         `json:"work_dir"` // the prepared input lives here (for files)
	OutDir  string         `json:"out_dir"`  // the adapter writes reports here
	Ollama  OllamaTarget   `json:"ollama"`
}

// Input is the job input after the core prepared it.
type Input struct {
	Kind     string   `json:"kind"`
	Path     string   `json:"path,omitempty"` // absolute, after upload/clone/path resolution
	Text     string   `json:"text,omitempty"`
	Forge    string   `json:"forge,omitempty"`
	Repo     string   `json:"repo,omitempty"`
	Number   int      `json:"number,omitempty"`
	Networks []string `json:"networks,omitempty"`
}

// OllamaTarget is the server picked for this job.
type OllamaTarget struct {
	Name  string `json:"name"`
	URL   string `json:"url"`
	Model string `json:"model,omitempty"`
}

// Finding is one normalised problem, the same shape for every engine.
type Finding struct {
	Rule       string `json:"rule"`
	Severity   string `json:"severity"` // critical, high, medium, low, info
	Title      string `json:"title,omitempty"`
	Message    string `json:"message"`
	File       string `json:"file,omitempty"`
	Line       int    `json:"line,omitempty"`
	Source     string `json:"source,omitempty"`
	Category   string `json:"category,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Result is what an adapter prints as its last line on stdout.
type Result struct {
	OK        bool            `json:"ok"`
	Summary   string          `json:"summary"`
	Counts    map[string]int  `json:"counts"`
	Findings  []Finding       `json:"findings"`
	Plan      json.RawMessage `json:"plan,omitempty"`   // fixplan steps
	Answer    string          `json:"answer,omitempty"` // lorekeeper
	Sources   json.RawMessage `json:"sources,omitempty"`
	Metrics   json.RawMessage `json:"metrics,omitempty"` // vulnboard totals, labscout hosts
	Artifacts []string        `json:"artifacts"`         // files in out_dir, relative
	Error     string          `json:"error,omitempty"`
}

// Runner starts adapter processes.
type Runner struct {
	Python string
	// Command overrides the whole command line (tests use a fake engine).
	Command []string
	Env     []string
}

// ErrEngine is returned when the adapter ran but reported a failure.
var ErrEngine = errors.New("engine failed")

// Run executes one job. Progress lines (stderr and non-final stdout) go to log.
// The context ends the process group: cancel or timeout leaves no stray children.
func (r *Runner) Run(ctx context.Context, spec Spec, log io.Writer) (*Result, error) {
	if err := os.MkdirAll(spec.OutDir, 0o750); err != nil {
		return nil, err
	}
	in, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	argv := r.Command
	if len(argv) == 0 {
		argv = []string{r.Python, "-m", "terp_engines", spec.Engine}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = spec.OutDir
	cmd.Stdin = bytes.NewReader(in)
	cmd.Env = append(os.Environ(), r.Env...)
	cmd.Env = append(cmd.Env,
		"OLLAMA_HOST="+spec.Ollama.URL,
		"TERP_ENGINE="+spec.Engine,
		"PYTHONUNBUFFERED=1",
		"HOME="+filepath.Join(spec.OutDir, ".home"), // tools keep caches in $HOME
	)
	setProcessGroup(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	log = &syncWriter{w: log} // stderr is copied by os/exec in its own goroutine
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start engine: %w", err)
	}

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killProcessGroup(cmd)
		case <-done:
		}
	}()

	var last []byte
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024) // a report can be large
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) > 0 && line[0] == '{' {
			last = append(last[:0], line...)
			continue
		}
		_, _ = log.Write(append(line, '\n'))
	}
	scanErr := sc.Err()
	if scanErr != nil {
		killProcessGroup(cmd) // drain failed: don't wait on a writer that blocks
	}
	waitErr := cmd.Wait()
	close(done)

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if scanErr != nil {
		return nil, fmt.Errorf("read engine output: %w", scanErr)
	}
	if len(last) == 0 {
		if waitErr != nil {
			return nil, fmt.Errorf("%w: %v (no result; see the log)", ErrEngine, waitErr)
		}
		return nil, fmt.Errorf("%w: no result printed", ErrEngine)
	}
	var res Result
	if err := json.Unmarshal(last, &res); err != nil {
		return nil, fmt.Errorf("%w: unreadable result: %v", ErrEngine, err)
	}
	res.Normalise()
	if !res.OK {
		msg := res.Error
		if msg == "" {
			msg = "the engine reported a failure"
		}
		return &res, fmt.Errorf("%w: %s", ErrEngine, msg)
	}
	return &res, nil
}

var severities = map[string]bool{"critical": true, "high": true, "medium": true, "low": true, "info": true}

// Normalise makes sure counts match the findings and severities are known, so the
// UI never has to guess.
func (r *Result) Normalise() {
	counts := map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "info": 0}
	for i := range r.Findings {
		s := strings.ToLower(strings.TrimSpace(r.Findings[i].Severity))
		if s == "error" {
			s = "high"
		} else if s == "warning" {
			s = "medium"
		} else if !severities[s] {
			s = "info"
		}
		r.Findings[i].Severity = s
		counts[s]++
	}
	if len(r.Findings) > 0 || r.Counts == nil {
		r.Counts = counts
	}
	if r.Artifacts == nil {
		r.Artifacts = []string{}
	}
	if r.Findings == nil {
		r.Findings = []Finding{}
	}
}

// DoctorCheck asks the adapter package which engines can run here.
func (r *Runner) DoctorCheck(ctx context.Context) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	argv := []string{r.Python, "-m", "terp_engines", "--doctor"}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), r.Env...)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("terp_engines --doctor: %w", err)
	}
	status := map[string]string{}
	if err := json.Unmarshal(bytes.TrimSpace(out), &status); err != nil {
		return nil, fmt.Errorf("terp_engines --doctor: %w", err)
	}
	return status, nil
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}
