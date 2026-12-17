package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/shurastik/agterm-kit/internal/config"
	"github.com/shurastik/agterm-kit/internal/harness"
)

// repoRoot is the repository root of the working directory, or "" outside one.
func (e *Env) repoRoot(ctx context.Context) string {
	root, err := e.RepoRoot(ctx, e.Cwd)
	if err != nil {
		return ""
	}
	return root
}

// resolveConfig loads the user file and, when root is set, root/.agk.toml,
// then applies flags.
func (e *Env) resolveConfig(root string, flags config.Flags) (config.Resolved, error) {
	user, err := config.LoadFile(config.UserFile(e.Getenv, e.Home))
	if err != nil {
		return config.Resolved{}, err
	}
	var repo *config.File
	if root != "" {
		if repo, err = config.LoadFile(config.RepoFile(root)); err != nil {
			return config.Resolved{}, err
		}
	}
	r, err := config.Resolve([]*config.File{user, repo}, flags)
	if err != nil {
		return config.Resolved{}, err
	}
	for _, role := range []string{config.Applier, config.Reviewer} {
		w := &r.Applier
		if role == config.Reviewer {
			w = &r.Reviewer
		}
		if err := harness.CheckProviderArgs(role, *w); err != nil {
			return config.Resolved{}, err
		}
		if w.Provider == config.Ollama {
			w.Endpoint = config.OllamaEndpoint(e.Getenv("OLLAMA_HOST"))
		}
	}
	return r, nil
}

// warnSame warns when the reviewer would review its own kind of work.
func (e *Env) warnSame(r config.Resolved) {
	if !config.Same(r.Applier, r.Reviewer) {
		return
	}
	who := r.Applier.Harness
	if r.Applier.Provider != "" {
		who += "@" + r.Applier.Provider
	}
	if r.Applier.Model != "" {
		who += " " + r.Applier.Model
	}
	fmt.Fprintf(e.Stderr, "agk: warning: applier and reviewer are both %s: the review is not independent\n", who)
}

type shownWorker struct {
	Harness        string            `json:"harness"`
	Provider       string            `json:"provider"`
	Model          string            `json:"model"`
	Effort         string            `json:"effort"`
	ExtraArgs      []string          `json:"extra_args"`
	PermissionMode *string           `json:"permission_mode,omitempty"`
	Worktree       *bool             `json:"worktree,omitempty"`
	SandboxDomains *[]string         `json:"sandbox_domains,omitempty"`
	MaxContext     int64             `json:"max_context,omitempty"`
	Unsandboxed    *bool             `json:"unsandboxed,omitempty"`
	GenerationTimeout *int64         `json:"generation_timeout,omitempty"`
	Sources        map[string]string `json:"sources"`
}

func show(w config.Worker, src map[string]string) shownWorker {
	s := shownWorker{Harness: w.Harness, Provider: w.Provider, Model: w.Model, Effort: w.Effort, ExtraArgs: w.ExtraArgs, MaxContext: w.MaxContext, Sources: src}
	if s.ExtraArgs == nil {
		s.ExtraArgs = []string{}
	}
	if _, ok := src["permission_mode"]; ok {
		pm := w.PermissionMode
		s.PermissionMode = &pm
	}
	if _, ok := src["worktree"]; ok {
		wt := w.Worktree
		s.Worktree = &wt
	}
	if _, ok := src["unsandboxed"]; ok {
		u := w.Unsandboxed
		s.Unsandboxed = &u
	}
	if _, ok := src["generation_timeout"]; ok {
		t := w.GenerationTimeout
		s.GenerationTimeout = &t
	}
	if _, ok := src["sandbox_domains"]; ok {
		d := w.SandboxDomains
		if d == nil {
			d = []string{}
		}
		s.SandboxDomains = &d
	}
	return s
}

// Config implements `agk config [--applier H[@P][:M]] [--reviewer H[@P][:M]]`.
func (e *Env) Config(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("agk config", flag.ContinueOnError)
	fs.SetOutput(e.Stderr)
	var flags config.Flags
	fs.StringVar(&flags.Applier, "applier", "", "applier HARNESS[@PROVIDER][:MODEL] for this run")
	fs.StringVar(&flags.Reviewer, "reviewer", "", "reviewer HARNESS[@PROVIDER][:MODEL] for this run")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}
	if fs.NArg() != 0 {
		return e.errorf("unexpected arguments %q", fs.Args())
	}
	r, err := e.resolveConfig(e.repoRoot(ctx), flags)
	if err != nil {
		return e.errorf("%v", err)
	}
	e.warnSame(r)
	b, err := json.MarshalIndent(map[string]shownWorker{
		config.Applier:  show(r.Applier, r.Sources[config.Applier]),
		config.Reviewer: show(r.Reviewer, r.Sources[config.Reviewer]),
	}, "", "  ")
	if err != nil {
		return e.errorf("%v", err)
	}
	fmt.Fprintln(e.Stdout, strings.TrimSpace(string(b)))
	return ExitOK
}
