package jobs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
)

type nopPrep struct{}

func (nopPrep) Prepare(ctx context.Context, j Job, dir string, log io.Writer) (engines.Input, error) {
	return engines.Input{Kind: j.Input.Kind}, nil
}

type onePicker struct{}

func (onePicker) Pick(ctx context.Context, want string) engines.OllamaTarget {
	return engines.OllamaTarget{Name: "default", URL: "http://127.0.0.1:1"}
}

// fakeExec runs fn for every job.
type fakeExec struct {
	fn    func(ctx context.Context, s engines.Spec) (*engines.Result, error)
	calls atomic.Int32
}

func (f *fakeExec) Run(ctx context.Context, s engines.Spec, log io.Writer) (*engines.Result, error) {
	f.calls.Add(1)
	return f.fn(ctx, s)
}

func newJob(engine string) *Job {
	return &Job{ID: NewID(), Engine: engine, Input: UserInput{Kind: "none"}, CreatedAt: time.Now().UTC()}
}

func waitFor(t *testing.T, s *Store, id string, want ...string) Job {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		j, err := s.Get(id)
		if err == nil {
			for _, w := range want {
				if j.Status == w {
					return j
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	j, _ := s.Get(id)
	t.Fatalf("job %s: status %q, want %v (error %q)", id, j.Status, want, j.Error)
	return j
}

func TestStorePersistsAndRecovers(t *testing.T) {
	dir := t.TempDir()
	s, requeue, err := OpenStore(dir)
	if err != nil || len(requeue) != 0 {
		t.Fatal(err, requeue)
	}
	queued, running, done := newJob("a"), newJob("b"), newJob("c")
	queued.Status, running.Status, done.Status = Queued, Running, Done
	for _, j := range []*Job{queued, running, done} {
		if err := s.Create(j); err != nil {
			t.Fatal(err)
		}
	}
	// a broken folder must be ignored, not crash the start-up
	_ = os.MkdirAll(filepath.Join(dir, "jobs", "0123456789abcdef"), 0o750)
	_ = os.WriteFile(filepath.Join(dir, "jobs", "0123456789abcdef", "job.json"), []byte("{broken"), 0o640)

	s2, requeue, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(requeue) != 1 || requeue[0] != queued.ID {
		t.Fatalf("requeue = %v, want [%s]", requeue, queued.ID)
	}
	r, _ := s2.Get(running.ID)
	if r.Status != Failed || r.Error == "" || r.FinishedAt == nil {
		t.Fatalf("a job running at shutdown should come back failed: %+v", r)
	}
	if got := len(s2.List("", "", 0)); got != 3 {
		t.Fatalf("List = %d jobs, want 3", got)
	}
	if got := len(s2.List("c", Done, 0)); got != 1 {
		t.Fatalf("filtered list = %d", got)
	}
}

func TestStoreDeleteAndPrune(t *testing.T) {
	s, _, _ := OpenStore(t.TempDir())
	old, fresh, active := newJob("a"), newJob("a"), newJob("a")
	past, now := time.Now().Add(-48*time.Hour), time.Now()
	old.Status, old.FinishedAt = Done, &past
	fresh.Status, fresh.FinishedAt = Failed, &now
	active.Status = Running
	for _, j := range []*Job{old, fresh, active} {
		_ = s.Create(j)
	}
	if err := s.Delete(active.ID); err == nil {
		t.Fatal("deleting a running job must fail")
	}
	if n := s.Prune(time.Now().Add(-24 * time.Hour)); n != 1 {
		t.Fatalf("pruned %d, want 1", n)
	}
	if _, err := s.Get(old.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("old job should be gone")
	}
	if _, err := os.Stat(s.Dir(old.ID)); !os.IsNotExist(err) {
		t.Fatal("old job folder should be gone")
	}
}

func TestQueueRunsJobs(t *testing.T) {
	s, _, _ := OpenStore(t.TempDir())
	ex := &fakeExec{fn: func(ctx context.Context, sp engines.Spec) (*engines.Result, error) {
		if sp.Engine == "bad" {
			return nil, errors.New("tool crashed")
		}
		return &engines.Result{OK: true, Summary: "fine " + sp.Lang}, nil
	}}
	q := NewQueue(s, nopPrep{}, ex, onePicker{}, QueueOptions{Workers: 2, Timeout: time.Minute})
	q.Start(nil)
	defer q.Shutdown(time.Second)

	good, bad := newJob("good"), newJob("bad")
	good.Lang = "fy"
	if err := q.Submit(good); err != nil {
		t.Fatal(err)
	}
	if err := q.Submit(bad); err != nil {
		t.Fatal(err)
	}
	g := waitFor(t, s, good.ID, Done)
	if g.Result == nil || g.Result.Summary != "fine fy" || g.StartedAt == nil || g.FinishedAt == nil || g.Server != "default" {
		t.Fatalf("good job: %+v", g)
	}
	b := waitFor(t, s, bad.ID, Failed)
	if b.Error != "tool crashed" {
		t.Fatalf("bad job error = %q", b.Error)
	}
}

func TestQueueCancel(t *testing.T) {
	s, _, _ := OpenStore(t.TempDir())
	started := make(chan struct{}, 1)
	ex := &fakeExec{fn: func(ctx context.Context, sp engines.Spec) (*engines.Result, error) {
		started <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	q := NewQueue(s, nopPrep{}, ex, onePicker{}, QueueOptions{Workers: 1, Timeout: time.Minute})
	q.Start(nil)
	defer q.Shutdown(time.Second)

	running, waiting := newJob("x"), newJob("x")
	_ = q.Submit(running)
	<-started
	_ = q.Submit(waiting)

	// the queued one is cancelled without ever running
	if j, err := q.Cancel(waiting.ID); err != nil || j.Status != Cancelled {
		t.Fatalf("cancel queued: %+v %v", j, err)
	}
	// the running one stops through its context
	if _, err := q.Cancel(running.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, running.ID, Cancelled)
	time.Sleep(50 * time.Millisecond)
	if n := ex.calls.Load(); n != 1 {
		t.Fatalf("executor ran %d times, want 1 (cancelled job must not run)", n)
	}
	if _, err := q.Cancel(running.ID); err == nil {
		t.Fatal("cancelling a finished job should fail")
	}
}

func TestQueueTimeout(t *testing.T) {
	s, _, _ := OpenStore(t.TempDir())
	ex := &fakeExec{fn: func(ctx context.Context, sp engines.Spec) (*engines.Result, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	q := NewQueue(s, nopPrep{}, ex, onePicker{}, QueueOptions{Workers: 1, Timeout: 100 * time.Millisecond})
	q.Start(nil)
	defer q.Shutdown(time.Second)
	j := newJob("slow")
	_ = q.Submit(j)
	got := waitFor(t, s, j.ID, Failed)
	if got.Error == "" {
		t.Fatal("a timed-out job needs an error message")
	}
}

func TestQueueRequeueAfterRestart(t *testing.T) {
	dir := t.TempDir()
	s, _, _ := OpenStore(dir)
	j := newJob("x")
	j.Status = Queued
	_ = s.Create(j)

	s2, requeue, _ := OpenStore(dir)
	ex := &fakeExec{fn: func(ctx context.Context, sp engines.Spec) (*engines.Result, error) {
		return &engines.Result{OK: true}, nil
	}}
	q := NewQueue(s2, nopPrep{}, ex, onePicker{}, QueueOptions{Workers: 1})
	q.Start(requeue)
	defer q.Shutdown(time.Second)
	waitFor(t, s2, j.ID, Done)
}

func TestQueuePanicIsContained(t *testing.T) {
	s, _, _ := OpenStore(t.TempDir())
	ex := &fakeExec{fn: func(ctx context.Context, sp engines.Spec) (*engines.Result, error) {
		if sp.Engine == "panics" {
			panic("boom")
		}
		return &engines.Result{OK: true}, nil
	}}
	q := NewQueue(s, nopPrep{}, ex, onePicker{}, QueueOptions{Workers: 1})
	q.Start(nil)
	defer q.Shutdown(time.Second)
	p, ok := newJob("panics"), newJob("fine")
	_ = q.Submit(p)
	_ = q.Submit(ok)
	waitFor(t, s, p.ID, Failed)
	waitFor(t, s, ok.ID, Done) // the worker survived
}

func TestValidID(t *testing.T) {
	if !ValidID(NewID()) {
		t.Fatal("NewID must be valid")
	}
	for _, bad := range []string{"", "../etc/passwd", "ABCDEF0123456789", "0123"} {
		if ValidID(bad) {
			t.Errorf("ValidID(%q) should be false", bad)
		}
	}
}
