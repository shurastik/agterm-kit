package config

import (
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strings"
)

// Worker is the resolved configuration of one role.
type Worker struct {
	Harness string `json:"harness"`
	// Provider is "" (the harness's own service) or "ollama".
	Provider       string   `json:"provider,omitempty"`
	Model          string   `json:"model,omitempty"`
	Effort         string   `json:"effort,omitempty"`
	ExtraArgs      []string `json:"extra_args,omitempty"`
	PermissionMode string   `json:"permission_mode,omitempty"`
	// Worktree is the applier's worktree mode; always false for the reviewer.
	Worktree bool `json:"worktree"`
	// SandboxDomains are the applier's extra network hosts; only a claude
	// applier on ollama has them.
	SandboxDomains []string `json:"sandbox_domains,omitempty"`
	// Endpoint is the provider's resolved endpoint, pinned when a run starts;
	// empty for a worker with no provider and in old run directories.
	Endpoint string `json:"endpoint,omitempty"`
	// MaxContext is the context size, in tokens, at which the harness starts
	// compacting; 0 leaves it to the harness.
	MaxContext int64 `json:"max_context,omitempty"`
	// Unsandboxed is the user's consent to an applier harness with no sandbox;
	// always false for the reviewer.
	Unsandboxed bool `json:"unsandboxed,omitempty"`
	// GenerationTimeout is the applier's watchdog timeout, in seconds; always
	// 0 for the reviewer, which has no watchdog.
	GenerationTimeout int64 `json:"generation_timeout,omitempty"`
}

// Flags are the raw role flags, HARNESS[@PROVIDER][:MODEL]; empty when not given.
type Flags struct {
	Applier, Reviewer string
	// Worktree is --worktree (true) or --no-worktree (false) for the applier;
	// nil when neither was given.
	Worktree *bool
}

// Resolved is the configuration of both roles and where each key came from:
// "flag", a file path or "default".
type Resolved struct {
	Applier, Reviewer Worker
	Sources           map[string]map[string]string
}

// Source names.
const (
	SourceFlag    = "flag"
	SourceDefault = "default"
)

// DefaultGenerationTimeout is the applier's watchdog timeout: seconds a pi
// response may stream without a tool call before agk stops it.
const DefaultGenerationTimeout = 900

// DefaultPermissionMode is a claude applier's permission mode unless configured.
const DefaultPermissionMode = "auto"

// OllamaPermissionMode is the default permission mode of a claude applier on
// ollama: its auto mode sends the safety classifier to the same endpoint, which
// does not work behind a local model.
const OllamaPermissionMode = "acceptEdits"

// DefaultOllamaEndpoint is the endpoint when OLLAMA_HOST is unset.
const DefaultOllamaEndpoint = "http://localhost:11434"

const defaultOllamaPort = "11434"

// OllamaEndpoint normalizes an OLLAMA_HOST value into an endpoint URL: no
// value is the local default, a value without a scheme gets http://, one
// without a port :11434, and trailing slashes are dropped.
func OllamaEndpoint(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return DefaultOllamaEndpoint
	}
	scheme := "http://"
	if i := strings.Index(host, "://"); i > 0 {
		scheme, host = host[:i+3], host[i+3:]
	}
	host = strings.TrimRight(host, "/")
	hostport, rest := host, ""
	if i := strings.IndexByte(host, '/'); i >= 0 {
		hostport, rest = host[:i], host[i:]
	}
	if _, _, err := net.SplitHostPort(hostport); err != nil {
		hostport += ":" + defaultOllamaPort
	}
	return scheme + hostport + rest
}

// ClaudeApplierOnOllama reports whether w is the sandboxed claude applier.
func ClaudeApplierOnOllama(role string, w Worker) bool {
	return role == Applier && w.Harness == Claude && w.Provider == Ollama
}

func defaults(role string) Worker {
	if role == Applier {
		return Worker{Harness: Claude, PermissionMode: DefaultPermissionMode, GenerationTimeout: DefaultGenerationTimeout}
	}
	return Worker{Harness: Codex}
}

// state tracks one role while layers are applied.
type state struct {
	role string
	w    Worker
	src  map[string]string
}

func newState(role string) *state {
	s := &state{role: role, w: defaults(role), src: map[string]string{}}
	for _, k := range []string{"harness", "provider", "model", "effort", "extra_args", "max_context"} {
		s.src[k] = SourceDefault
	}
	if role == Applier {
		s.src["worktree"] = SourceDefault
		s.src["sandbox_domains"] = SourceDefault
		s.src["unsandboxed"] = SourceDefault
		s.src["generation_timeout"] = SourceDefault
	}
	s.fixPermission()
	return s
}

// fixPermission keeps permission_mode only for a claude applier.
func (s *state) fixPermission() {
	if s.role == Applier && s.w.Harness == Claude {
		if _, ok := s.src["permission_mode"]; !ok {
			s.w.PermissionMode = DefaultPermissionMode
			if s.w.Provider == Ollama {
				s.w.PermissionMode = OllamaPermissionMode
			}
			s.src["permission_mode"] = SourceDefault
		}
		return
	}
	s.w.PermissionMode = ""
	delete(s.src, "permission_mode")
}

// switchTo changes the worker identity, (harness, provider); options set for
// another identity are dropped, the worktree mode and the consent to run
// unsandboxed are kept.
func (s *state) switchTo(h, provider string) {
	if h == s.w.Harness && provider == s.w.Provider {
		return
	}
	s.w = Worker{Harness: h, Provider: provider, Worktree: s.w.Worktree, Unsandboxed: s.w.Unsandboxed, GenerationTimeout: s.w.GenerationTimeout}
	for _, k := range []string{"model", "effort", "extra_args", "max_context"} {
		s.src[k] = SourceDefault
	}
	if s.role == Applier {
		s.src["sandbox_domains"] = SourceDefault
	}
	delete(s.src, "permission_mode")
}

// setHarness switches harness, keeping the provider.
func (s *state) setHarness(h, source string) {
	s.switchTo(h, s.w.Provider)
	s.src["harness"] = source
	s.fixPermission()
}

// setProvider switches provider, keeping the harness.
func (s *state) setProvider(p, source string) {
	s.switchTo(s.w.Harness, p)
	s.src["provider"] = source
	s.fixPermission()
}

func (s *state) apply(l *Layer, source string) error {
	if l.Harness != nil {
		s.setHarness(*l.Harness, source)
	}
	if l.Provider != nil {
		s.setProvider(*l.Provider, source)
	}
	if l.Model != nil {
		s.w.Model, s.src["model"] = *l.Model, source
	}
	if l.Effort != nil {
		s.w.Effort, s.src["effort"] = *l.Effort, source
	}
	if l.ExtraArgs != nil {
		s.w.ExtraArgs, s.src["extra_args"] = slices.Clone(*l.ExtraArgs), source
	}
	if l.Worktree != nil {
		if s.role != Applier {
			return fmt.Errorf("%s: %s.worktree: only the applier has a worktree mode", source, s.role)
		}
		s.w.Worktree, s.src["worktree"] = *l.Worktree, source
	}
	if l.SandboxDomains != nil {
		if s.role != Applier {
			return fmt.Errorf("%s: %s.sandbox_domains: only the applier has sandbox domains", source, s.role)
		}
		s.w.SandboxDomains, s.src["sandbox_domains"] = slices.Clone(*l.SandboxDomains), source
	}
	if l.MaxContext != nil {
		s.w.MaxContext, s.src["max_context"] = *l.MaxContext, source
	}
	if l.Unsandboxed != nil {
		if s.role != Applier {
			return fmt.Errorf("%s: %s.unsandboxed: only the applier can run unsandboxed", source, s.role)
		}
		s.w.Unsandboxed, s.src["unsandboxed"] = *l.Unsandboxed, source
	}
	if l.GenerationTimeout != nil {
		if s.role != Applier {
			return fmt.Errorf("%s: %s.generation_timeout: only the applier has a generation timeout", source, s.role)
		}
		s.w.GenerationTimeout, s.src["generation_timeout"] = *l.GenerationTimeout, source
	}
	if l.PermissionMode != nil {
		if s.role != Applier || s.w.Harness != Claude {
			return fmt.Errorf("%s: %s.permission_mode: only a claude applier has a permission mode", source, s.role)
		}
		s.w.PermissionMode, s.src["permission_mode"] = *l.PermissionMode, source
	}
	return nil
}

// Resolve applies files (weakest first; nil entries are skipped) and then
// the flags over the built-in defaults.
func Resolve(files []*File, flags Flags) (Resolved, error) {
	out := Resolved{Sources: map[string]map[string]string{}}
	for _, role := range []string{Applier, Reviewer} {
		s := newState(role)
		for _, f := range files {
			if f == nil || f.Roles[role] == nil {
				continue
			}
			if err := s.apply(f.Roles[role], f.Path); err != nil {
				return Resolved{}, err
			}
		}
		flag := flags.Applier
		if role == Reviewer {
			flag = flags.Reviewer
		}
		if flag != "" {
			h, p, m, err := ParseFlag(role, flag)
			if err != nil {
				return Resolved{}, err
			}
			s.switchTo(h, p)
			s.src["harness"], s.src["provider"] = SourceFlag, SourceFlag
			s.fixPermission()
			if m != "" {
				s.w.Model, s.src["model"] = m, SourceFlag
			}
		}
		if role == Applier && flags.Worktree != nil {
			s.w.Worktree, s.src["worktree"] = *flags.Worktree, SourceFlag
		}
		if err := s.check(); err != nil {
			return Resolved{}, err
		}
		out.Sources[role] = s.src
		if role == Applier {
			out.Applier = s.w
		} else {
			out.Reviewer = s.w
		}
	}
	return out, nil
}

// check validates the resolved role: what a single layer cannot know.
func (s *state) check() error {
	w := s.w
	if w.Harness == Pi && w.Provider != Ollama {
		return fmt.Errorf("%s: %s.provider: the pi applier needs provider %q (as in pi@%s:<model>)", s.src["harness"], s.role, Ollama, Ollama)
	}
	if err := s.checkContext(); err != nil {
		return err
	}
	if w.Provider != "" && w.Model == "" {
		return fmt.Errorf("%s: %s.model: provider %q needs a model, none is set", s.src["provider"], s.role, w.Provider)
	}
	if ClaudeApplierOnOllama(s.role, w) && w.PermissionMode == "auto" {
		return fmt.Errorf("%s: %s.permission_mode: \"auto\" does not work with provider %q (its safety classifier is sent to the same endpoint); use acceptEdits or another mode",
			s.src["permission_mode"], s.role, w.Provider)
	}
	if src := s.src["sandbox_domains"]; s.role == Applier && src != SourceDefault && !ClaudeApplierOnOllama(s.role, w) {
		return fmt.Errorf("%s: %s.sandbox_domains: only a claude applier on provider %q has a sandbox", src, s.role, Ollama)
	}
	return nil
}

// checkContext refuses a max_context below what the worker's harness takes.
func (s *state) checkContext() error {
	n, h := s.w.MaxContext, s.w.Harness
	low, note := int64(MinContext), ""
	if h == Claude {
		low, note = ClaudeMinContext, fmt.Sprintf(" (%d for any harness)", MinContext)
	}
	if n == 0 || n >= low {
		return nil
	}
	return fmt.Errorf("%s: %s.max_context: %d is below the minimum for a %s worker, %d tokens%s",
		s.src["max_context"], s.role, n, h, low, note)
}

// ParseFlag splits role's flag value HARNESS[@PROVIDER][:MODEL]: the model is
// everything after the first ':' (tags keep their colons), the provider the
// text between '@' and that ':'. A flag without @PROVIDER names no provider.
func ParseFlag(role, v string) (harness, provider, model string, err error) {
	name := "--" + role
	head, m, hasModel := strings.Cut(v, ":")
	h, p, hasProvider := strings.Cut(head, "@")
	bad := func(why string) (string, string, string, error) {
		return "", "", "", fmt.Errorf("%s %q: %s; want HARNESS[@PROVIDER][:MODEL] with HARNESS %s and PROVIDER %s",
			name, v, why, strings.Join(harnessesOf(role), " or "), strings.Join(Providers, " or "))
	}
	if role == Reviewer && h == Pi {
		return "", "", "", piReviewer(fmt.Sprintf("%s %q", name, v))
	}
	if !slices.Contains(harnessesOf(role), h) {
		return bad("unknown harness")
	}
	if hasProvider && !slices.Contains(Providers, p) {
		return bad("unknown provider")
	}
	if hasModel && m == "" {
		return bad("empty model")
	}
	if err := plain(name, m); err != nil {
		return bad("model contains a backslash or line break")
	}
	return h, p, m, nil
}

// Same reports whether two workers are the same model: the same harness,
// provider and model (an unset model counts as the same), or the same provider
// other than none with the same model whatever the harness, since the model,
// not the agent around it, decides how independent a review is.
func Same(a, b Worker) bool {
	if a.Provider != "" && a.Provider == b.Provider && a.Model == b.Model {
		return true
	}
	return a.Harness == b.Harness && a.Provider == b.Provider && a.Model == b.Model
}

// UserFile is $XDG_CONFIG_HOME/agk/config.toml (absolute XDG only), else
// ~/.config/agk/config.toml.
func UserFile(getenv func(string) string, home string) string {
	if x := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "agk", "config.toml")
	}
	return filepath.Join(home, ".config", "agk", "config.toml")
}

// RepoFile is the optional per-repository config file.
func RepoFile(root string) string { return filepath.Join(root, ".agk.toml") }
