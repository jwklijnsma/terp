// Package jobs keeps terp's jobs: a small persistent store (one JSON file per job,
// written atomically) and a queue with a fixed number of workers.
package jobs

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
)

// Status values.
const (
	Queued    = "queued"
	Running   = "running"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// UserInput is the input as the user gave it (what the UI shows), before preparation.
type UserInput struct {
	Kind     string   `json:"kind"`
	Filename string   `json:"filename,omitempty"`
	URL      string   `json:"url,omitempty"`
	Ref      string   `json:"ref,omitempty"`
	Path     string   `json:"path,omitempty"`
	Text     string   `json:"text,omitempty"`
	Forge    string   `json:"forge,omitempty"`
	Repo     string   `json:"repo,omitempty"`
	Number   int      `json:"number,omitempty"`
	Networks []string `json:"networks,omitempty"`
}

// Job is one run of one engine.
type Job struct {
	ID         string          `json:"id"`
	Engine     string          `json:"engine"`
	Status     string          `json:"status"`
	Input      UserInput       `json:"input"`
	Options    map[string]any  `json:"options"`
	Lang       string          `json:"lang"`
	Server     string          `json:"server,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	StartedAt  *time.Time      `json:"started_at,omitempty"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
	Error      string          `json:"error,omitempty"`
	Result     *engines.Result `json:"result,omitempty"`
}

// Finished reports whether the job is in a final state.
func (j *Job) Finished() bool {
	return j.Status == Done || j.Status == Failed || j.Status == Cancelled
}

// ErrNotFound is returned for an unknown job id.
var ErrNotFound = errors.New("job not found")

var idRe = regexp.MustCompile(`^[a-f0-9]{16}$`)

// ValidID reports whether s looks like a job id (also guards path building).
func ValidID(s string) bool { return idRe.MatchString(s) }

// NewID returns a random 16-hex-digit id.
func NewID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}

// Store keeps jobs in memory and on disk under <dir>/jobs/<id>/.
type Store struct {
	dir  string
	mu   sync.RWMutex
	jobs map[string]*Job
}

// OpenStore loads every job from disk. Jobs that were running when terp stopped are
// marked failed; queued jobs are returned so the queue can pick them up again.
func OpenStore(dir string) (*Store, []string, error) {
	s := &Store{dir: filepath.Join(dir, "jobs"), jobs: map[string]*Job{}}
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return nil, nil, err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, nil, err
	}
	var requeue []string
	for _, e := range entries {
		if !e.IsDir() || !ValidID(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.dir, e.Name(), "job.json"))
		if err != nil {
			continue // a half-created job; the cleaner removes it later
		}
		var j Job
		if err := json.Unmarshal(b, &j); err != nil || j.ID != e.Name() {
			continue
		}
		switch j.Status {
		case Running:
			now := time.Now().UTC()
			j.Status, j.Error, j.FinishedAt = Failed, "interrupted: terp restarted while this job ran", &now
			if err := s.write(&j); err != nil {
				return nil, nil, err
			}
		case Queued:
			requeue = append(requeue, j.ID)
		}
		s.jobs[j.ID] = &j
	}
	sort.Slice(requeue, func(a, b int) bool {
		return s.jobs[requeue[a]].CreatedAt.Before(s.jobs[requeue[b]].CreatedAt)
	})
	return s, requeue, nil
}

// Dir returns the folder of one job.
func (s *Store) Dir(id string) string { return filepath.Join(s.dir, id) }

// WorkDir holds the prepared input; OutDir the reports.
func (s *Store) WorkDir(id string) string { return filepath.Join(s.dir, id, "work") }
func (s *Store) OutDir(id string) string  { return filepath.Join(s.dir, id, "out") }
func (s *Store) LogPath(id string) string { return filepath.Join(s.dir, id, "log.txt") }

// Create saves a new job.
func (s *Store) Create(j *Job) error {
	if err := os.MkdirAll(s.WorkDir(j.ID), 0o750); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[j.ID]; ok {
		return fmt.Errorf("job %s exists", j.ID)
	}
	if err := s.write(j); err != nil {
		return err
	}
	cp := *j
	s.jobs[j.ID] = &cp
	return nil
}

// Get returns a copy of a job.
func (s *Store) Get(id string) (Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return *j, nil
}

// List returns copies of all jobs, newest first, optionally filtered.
func (s *Store) List(engine, status string, limit int) []Job {
	s.mu.RLock()
	out := make([]Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		if (engine == "" || j.Engine == engine) && (status == "" || j.Status == status) {
			cp := *j
			cp.Result = summaryOnly(j.Result)
			out = append(out, cp)
		}
	}
	s.mu.RUnlock()
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.After(out[b].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// summaryOnly drops the big parts of a result for list views.
func summaryOnly(r *engines.Result) *engines.Result {
	if r == nil {
		return nil
	}
	return &engines.Result{OK: r.OK, Summary: r.Summary, Counts: r.Counts, Findings: []engines.Finding{}, Artifacts: []string{}}
}

// Update changes a job under the lock and saves it. fn must not block.
func (s *Store) Update(id string, fn func(*Job)) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	cp := *j
	fn(&cp)
	if err := s.write(&cp); err != nil {
		return Job{}, err
	}
	s.jobs[id] = &cp
	return cp, nil
}

// Delete removes a finished job and its files.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return ErrNotFound
	}
	if !j.Finished() {
		return fmt.Errorf("job %s is still %s", id, j.Status)
	}
	delete(s.jobs, id)
	return os.RemoveAll(s.Dir(id))
}

// Prune deletes finished jobs that ended before cutoff. It returns how many.
func (s *Store) Prune(cutoff time.Time) int {
	s.mu.RLock()
	var old []string
	for id, j := range s.jobs {
		if j.Finished() && j.FinishedAt != nil && j.FinishedAt.Before(cutoff) {
			old = append(old, id)
		}
	}
	s.mu.RUnlock()
	n := 0
	for _, id := range old {
		if s.Delete(id) == nil {
			n++
		}
	}
	return n
}

// write saves job.json atomically: a crash leaves the old or the new file, never half.
// Callers hold s.mu.
func (s *Store) write(j *Job) error {
	b, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	dir := s.Dir(j.ID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".job-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "job.json"))
}
