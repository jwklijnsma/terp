// Package engines describes terp's modules and runs them.
//
// Each module is an engine: the Go core prepares the input (an upload, a git clone,
// a path under TERP_REPOS_DIR, a question...), then runs the Python adapter
// `python -m terp_engines <id>` with a JSON job on stdin. The adapter calls the
// original tool (ansreview, helmreview, ...) and prints one JSON result.
package engines

import (
	"fmt"
	"sort"
)

// Areas group the engines in the UI, in this order.
var Areas = []string{"review", "fix", "knowledge", "security", "discover"}

// Input kinds an engine accepts.
const (
	InputUpload   = "upload"   // a .zip / .tar.gz / single file
	InputGit      = "git"      // https git URL, cloned shallow
	InputPath     = "path"     // relative path under TERP_REPOS_DIR
	InputText     = "text"     // pasted text (a log, a stack trace, a manifest)
	InputQuestion = "question" // a question in natural language
	InputPR       = "pr"       // forge + repo + number
	InputNetworks = "networks" // CIDRs
	InputScope    = "scope"    // a PenLocal-lite scope file (YAML)
	InputNone     = "none"     // nothing; the engine uses its own config
)

// Option is one setting a user can change per job.
type Option struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"` // bool, string, choice
	Default any      `json:"default"`
	Choices []string `json:"choices,omitempty"`
}

// Engine is one module.
type Engine struct {
	ID        string   `json:"id"`
	Area      string   `json:"area"`
	Tool      string   `json:"tool"`    // the original project
	Project   string   `json:"project"` // its GitHub repo
	Inputs    []string `json:"inputs"`
	Options   []Option `json:"options"`
	UsesLLM   bool     `json:"uses_llm"`
	Dangerous bool     `json:"dangerous"` // acts on real systems; off unless enabled
}

var sevChoices = []string{"info", "low", "medium", "high", "critical"}

var all = []Engine{
	{
		ID: "ansible", Area: "review", Tool: "ansreview", Project: "jwklijnsma/ansreview",
		Inputs:  []string{InputUpload, InputGit, InputPath},
		Options: []Option{{Name: "use_llm", Type: "bool", Default: true}, {Name: "use_lint", Type: "bool", Default: true}, {Name: "min_severity", Type: "choice", Default: "low", Choices: sevChoices}},
		UsesLLM: true,
	},
	{
		ID: "helm", Area: "review", Tool: "helmreview", Project: "jwklijnsma/helmreview",
		Inputs:  []string{InputUpload, InputGit, InputPath},
		Options: []Option{{Name: "use_llm", Type: "bool", Default: true}, {Name: "use_lint", Type: "bool", Default: true}, {Name: "min_severity", Type: "choice", Default: "low", Choices: sevChoices}},
		UsesLLM: true,
	},
	{
		ID: "bio", Area: "review", Tool: "bio-pipeline-check", Project: "jwklijnsma/Test-bio-pipeline-check",
		Inputs:  []string{InputUpload, InputGit, InputPath},
		Options: []Option{{Name: "fail_on", Type: "choice", Default: "high", Choices: []string{"low", "medium", "high", "critical"}}},
	},
	{
		ID: "fixplan", Area: "fix", Tool: "fixplan", Project: "jwklijnsma/fixplan",
		Inputs:  []string{InputUpload, InputText, InputGit, InputPath},
		Options: []Option{{Name: "goal", Type: "string", Default: ""}, {Name: "use_llm", Type: "bool", Default: true}, {Name: "use_lint", Type: "bool", Default: true}},
		UsesLLM: true,
	},
	{
		ID: "greenlight", Area: "fix", Tool: "greenlight", Project: "jwklijnsma/greenlight",
		Inputs:    []string{InputPR},
		Options:   []Option{{Name: "push", Type: "bool", Default: false}},
		UsesLLM:   true,
		Dangerous: false, // pushes only when the user ticks "push"
	},
	{
		ID: "docpipe", Area: "knowledge", Tool: "docpipe", Project: "jwklijnsma/docpipe",
		Inputs:  []string{InputUpload, InputGit, InputPath},
		Options: []Option{{Name: "fast", Type: "bool", Default: true}, {Name: "dry_run", Type: "bool", Default: false}},
		UsesLLM: true,
	},
	{
		ID: "lorekeeper", Area: "knowledge", Tool: "lorekeeper", Project: "jwklijnsma/lorekeeper",
		Inputs:  []string{InputQuestion},
		Options: []Option{{Name: "top_k", Type: "string", Default: ""}},
		UsesLLM: true,
	},
	{
		ID: "vulnboard", Area: "security", Tool: "vulnboard", Project: "jwklijnsma/vulnboard",
		Inputs:  []string{InputNone},
		Options: []Option{{Name: "demo", Type: "bool", Default: false}, {Name: "namespaces", Type: "string", Default: ""}},
	},
	{
		ID: "pentest", Area: "security", Tool: "penlocal-lite", Project: "jwklijnsma/Penlocal-lite",
		Inputs:    []string{InputScope, InputNone},
		Options:   []Option{{Name: "mode", Type: "choice", Default: "demo", Choices: []string{"demo", "plan", "run"}}, {Name: "toolpack", Type: "choice", Default: "web", Choices: []string{"web", "kubernetes", "openshift"}}},
		UsesLLM:   true,
		Dangerous: true,
	},
	{
		ID: "labscout", Area: "discover", Tool: "labscout", Project: "jwklijnsma/labscout",
		Inputs:    []string{InputNetworks},
		Options:   []Option{{Name: "use_llm", Type: "bool", Default: true}},
		UsesLLM:   true,
		Dangerous: false,
	},
}

// All returns every engine, sorted by area order, then ID.
func All() []Engine {
	out := append([]Engine(nil), all...)
	order := map[string]int{}
	for i, a := range Areas {
		order[a] = i
	}
	sort.SliceStable(out, func(i, j int) bool {
		if order[out[i].Area] != order[out[j].Area] {
			return order[out[i].Area] < order[out[j].Area]
		}
		return false // keep the declared order inside an area
	})
	return out
}

// Get returns one engine.
func Get(id string) (Engine, error) {
	for _, e := range all {
		if e.ID == id {
			return e, nil
		}
	}
	return Engine{}, fmt.Errorf("unknown engine %q", id)
}

// Accepts reports whether the engine takes this input kind.
func (e Engine) Accepts(kind string) bool {
	for _, k := range e.Inputs {
		if k == kind {
			return true
		}
	}
	return false
}

// CleanOptions keeps only known options, with the right types, filling defaults.
func (e Engine) CleanOptions(in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for _, o := range e.Options {
		v, ok := in[o.Name]
		if !ok || v == nil {
			out[o.Name] = o.Default
			continue
		}
		switch o.Type {
		case "bool":
			b, ok := v.(bool)
			if !ok {
				return nil, fmt.Errorf("option %s must be true or false", o.Name)
			}
			out[o.Name] = b
		case "string":
			s, ok := v.(string)
			if !ok || len(s) > 2000 {
				return nil, fmt.Errorf("option %s must be text (at most 2000 characters)", o.Name)
			}
			out[o.Name] = s
		case "choice":
			s, _ := v.(string)
			valid := false
			for _, c := range o.Choices {
				valid = valid || c == s
			}
			if !valid {
				return nil, fmt.Errorf("option %s must be one of %v", o.Name, o.Choices)
			}
			out[o.Name] = s
		}
	}
	return out, nil
}
