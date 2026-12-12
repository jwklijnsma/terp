package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
)

// Preparer turns the user input into the engine input (extract, clone, resolve).
type Preparer interface {
	Prepare(ctx context.Context, j Job, workDir string, log io.Writer) (engines.Input, error)
}

// Executor runs an engine. *engines.Runner implements it; tests use a fake.
type Executor interface {
	Run(ctx context.Context, spec engines.Spec, log io.Writer) (*engines.Result, error)
}

// ServerPicker picks the Ollama server for a job.
type ServerPicker interface {
	Pick(ctx context.Context, want string) engines.OllamaTarget
}

// Queue runs jobs with a fixed number of workers.
type Queue struct {
	store    *Store
	prep     Preparer
	exec     Executor
	servers  ServerPicker
	timeout  time.Duration
	workers  int
	log      *slog.Logger
	pending  chan string
	mu       sync.Mutex
	cancels  map[string]context.CancelFunc
	wg       sync.WaitGroup
	stopOnce sync.Once
	stop     chan struct{}
}

// QueueOptions configures a Queue.
type QueueOptions struct {
	Workers int
	Timeout time.Duration
	Backlog int
	Logger  *slog.Logger
}

// NewQueue builds a queue; call Start to run it.
func NewQueue(s *Store, p Preparer, e Executor, sp ServerPicker, o QueueOptions) *Queue {
	if o.Workers < 1 {
		o.Workers = 1
	}
	if o.Backlog < 1 {
		o.Backlog = 1000
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Queue{
		store: s, prep: p, exec: e, servers: sp,
		timeout: o.Timeout, workers: o.Workers, log: o.Logger,
		pending: make(chan string, o.Backlog),
		cancels: map[string]context.CancelFunc{},
		stop:    make(chan struct{}),
	}
}

// ErrQueueFull is returned when the backlog is full.
var ErrQueueFull = errors.New("the queue is full, try again later")

// Start launches the workers and re-queues the jobs left from a previous run.
func (q *Queue) Start(requeue []string) {
	for i := 0; i < q.workers; i++ {
		q.wg.Add(1)
		go q.worker()
	}
	for _, id := range requeue {
		if err := q.enqueue(id); err != nil {
			q.fail(id, err)
		}
	}
}

// Submit stores a new job and queues it.
func (q *Queue) Submit(j *Job) error {
	j.Status = Queued
	if err := q.store.Create(j); err != nil {
		return err
	}
	if err := q.enqueue(j.ID); err != nil {
		q.fail(j.ID, err)
		return err
	}
	return nil
}

func (q *Queue) enqueue(id string) error {
	select {
	case q.pending <- id:
		return nil
	default:
		return ErrQueueFull
	}
}

// Cancel stops a queued or running job.
func (q *Queue) Cancel(id string) (Job, error) {
	j, err := q.store.Get(id)
	if err != nil {
		return Job{}, err
	}
	if j.Finished() {
		return j, fmt.Errorf("job is already %s", j.Status)
	}
	q.mu.Lock()
	cancel, running := q.cancels[id]
	q.mu.Unlock()
	if running {
		cancel() // the worker records the cancelled state
		return q.store.Get(id)
	}
	now := time.Now().UTC()
	return q.store.Update(id, func(j *Job) {
		if j.Status == Queued {
			j.Status, j.FinishedAt = Cancelled, &now
		}
	})
}

// Stats returns how many jobs are queued and running.
func (q *Queue) Stats() (queued, running int) {
	q.mu.Lock()
	running = len(q.cancels)
	q.mu.Unlock()
	return len(q.pending), running
}

// Shutdown stops taking jobs, cancels running ones after grace and waits for workers.
func (q *Queue) Shutdown(grace time.Duration) {
	q.stopOnce.Do(func() { close(q.stop) })
	waited := make(chan struct{})
	go func() { q.wg.Wait(); close(waited) }()
	select {
	case <-waited:
		return
	case <-time.After(grace):
	}
	q.mu.Lock()
	for _, c := range q.cancels {
		c()
	}
	q.mu.Unlock()
	<-waited
}

func (q *Queue) worker() {
	defer q.wg.Done()
	for {
		select {
		case <-q.stop:
			return
		case id := <-q.pending:
			q.runOne(id)
		}
	}
}

func (q *Queue) fail(id string, err error) {
	now := time.Now().UTC()
	_, _ = q.store.Update(id, func(j *Job) {
		j.Status, j.Error, j.FinishedAt = Failed, err.Error(), &now
	})
}

func (q *Queue) runOne(id string) {
	j, err := q.store.Get(id)
	if err != nil || j.Status != Queued {
		return // cancelled or deleted while waiting
	}

	var (
		ctx    context.Context
		cancel context.CancelFunc
	)
	if q.timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), q.timeout)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()
	q.mu.Lock()
	q.cancels[id] = cancel
	q.mu.Unlock()
	defer func() {
		q.mu.Lock()
		delete(q.cancels, id)
		q.mu.Unlock()
	}()

	// A panic in preparation must not take the whole server down.
	defer func() {
		if r := recover(); r != nil {
			q.log.Error("job panicked", "job", id, "panic", r)
			q.fail(id, fmt.Errorf("internal error: %v", r))
		}
	}()

	started := time.Now().UTC()
	target := q.servers.Pick(ctx, j.Server)
	claimed := false
	j, err = q.store.Update(id, func(j *Job) {
		if j.Status == Queued { // a cancel may have landed since Get
			j.Status, j.StartedAt, j.Server = Running, &started, target.Name
			claimed = true
		}
	})
	if err != nil {
		q.log.Error("job update", "job", id, "err", err)
		return
	}
	if !claimed {
		return
	}
	q.log.Info("job started", "job", id, "engine", j.Engine, "server", target.Name)

	logf, err := os.OpenFile(q.store.LogPath(id), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		q.fail(id, err)
		return
	}
	defer logf.Close()
	lw := &lockedWriter{w: logf}

	res, runErr := q.execute(ctx, j, target, lw)
	now := time.Now().UTC()
	final, _ := q.store.Update(id, func(j *Job) {
		j.FinishedAt, j.Result = &now, res
		switch {
		case runErr == nil:
			j.Status, j.Error = Done, ""
		case errors.Is(runErr, context.Canceled):
			j.Status, j.Error = Cancelled, ""
		case errors.Is(runErr, context.DeadlineExceeded):
			j.Status, j.Error = Failed, fmt.Sprintf("stopped after the time limit of %s", q.timeout)
		default:
			j.Status, j.Error = Failed, runErr.Error()
		}
	})
	q.log.Info("job finished", "job", id, "status", final.Status, "seconds", int(now.Sub(started).Seconds()))
}

func (q *Queue) execute(ctx context.Context, j Job, target engines.OllamaTarget, log io.Writer) (*engines.Result, error) {
	in, err := q.prep.Prepare(ctx, j, q.store.WorkDir(j.ID), log)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("prepare input: %w", err)
	}
	spec := engines.Spec{
		Engine:  j.Engine,
		Input:   in,
		Options: j.Options,
		Lang:    j.Lang,
		WorkDir: q.store.WorkDir(j.ID),
		OutDir:  q.store.OutDir(j.ID),
		Ollama:  target,
	}
	if err := os.MkdirAll(spec.OutDir, 0o750); err != nil {
		return nil, err
	}
	res, err := q.exec.Run(ctx, spec, log)
	if res != nil {
		res.Normalise()
	}
	return res, err
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}
