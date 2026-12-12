// Package ollama tracks terp's Ollama servers: which ones answer, which models they
// have, and which one a job should use.
package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/jwklijnsma/terp/app/engines"
	"github.com/jwklijnsma/terp/config"
)

// Status is one server's last known state.
type Status struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Up        bool      `json:"up"`
	Models    []string  `json:"models"`
	Error     string    `json:"error,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

// Pool checks servers and picks one per job.
type Pool struct {
	servers []config.OllamaServer
	model   string
	client  *http.Client
	ttl     time.Duration

	mu     sync.Mutex
	status map[string]Status
}

// NewPool builds a pool. ttl is how long a check result is reused.
func NewPool(servers []config.OllamaServer, model string, ttl time.Duration) *Pool {
	return &Pool{
		servers: servers,
		model:   model,
		client:  &http.Client{Timeout: 3 * time.Second},
		ttl:     ttl,
		status:  map[string]Status{},
	}
}

// Statuses checks every server (in parallel, cached for ttl) and returns them in
// configuration order.
func (p *Pool) Statuses(ctx context.Context) []Status {
	out := make([]Status, len(p.servers))
	var wg sync.WaitGroup
	for i, s := range p.servers {
		wg.Add(1)
		go func(i int, s config.OllamaServer) {
			defer wg.Done()
			out[i] = p.check(ctx, s)
		}(i, s)
	}
	wg.Wait()
	return out
}

func (p *Pool) check(ctx context.Context, s config.OllamaServer) Status {
	p.mu.Lock()
	st, ok := p.status[s.Name]
	p.mu.Unlock()
	if ok && time.Since(st.CheckedAt) < p.ttl {
		return st
	}
	st = Status{Name: s.Name, URL: s.URL, CheckedAt: time.Now().UTC(), Models: []string{}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL+"/api/tags", nil)
	if err == nil {
		var resp *http.Response
		resp, err = p.client.Do(req)
		if err == nil {
			var body struct {
				Models []struct {
					Name string `json:"name"`
				} `json:"models"`
			}
			if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&body) == nil {
				st.Up = true
				for _, m := range body.Models {
					st.Models = append(st.Models, m.Name)
				}
				sort.Strings(st.Models)
			} else {
				st.Error = resp.Status
			}
			resp.Body.Close()
		}
	}
	if err != nil {
		st.Error = err.Error()
	}
	p.mu.Lock()
	p.status[s.Name] = st
	p.mu.Unlock()
	return st
}

// Pick returns the wanted server if it is up, else the first one that is up, else
// the first configured one (the engine then reports the connection error itself).
func (p *Pool) Pick(ctx context.Context, want string) engines.OllamaTarget {
	sts := p.Statuses(ctx)
	choice := p.servers[0]
	found := false
	for i, s := range sts {
		if s.Up && s.Name == want {
			choice, found = p.servers[i], true
			break
		}
	}
	if !found {
		for i, s := range sts {
			if s.Up {
				choice = p.servers[i]
				break
			}
		}
	}
	return engines.OllamaTarget{Name: choice.Name, URL: choice.URL, Model: p.model}
}

// Names returns the configured server names.
func (p *Pool) Names() []string {
	out := make([]string, len(p.servers))
	for i, s := range p.servers {
		out[i] = s.Name
	}
	return out
}
