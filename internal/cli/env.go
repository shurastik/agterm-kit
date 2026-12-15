// Package cli implements the agk subcommands.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/shurastik/agterm-kit/internal/agterm"
	"github.com/shurastik/agterm-kit/internal/apply"
	"github.com/shurastik/agterm-kit/internal/harness"
	"github.com/shurastik/agterm-kit/internal/review"
	"github.com/shurastik/agterm-kit/internal/setup"
	"github.com/shurastik/agterm-kit/internal/worktree"
)

// Exit codes shared by all commands.
const (
	ExitOK    = 0
	ExitError = 1
	// 2 and 3 are reserved: earlier releases used them and scripts may
	// still branch on them.
)

// Env carries every side effect a command may have.
type Env struct {
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	Getenv         func(string) string
	Ctl            agterm.Ctl
	Driver         func(name string) (harness.Driver, error)
	Collect        func(ctx context.Context, dir, base string) (review.Scope, error)
	// IsAncestor reports whether a commit is an ancestor of HEAD in the repository
	// holding dir; a commit the repository lacks is an error.
	IsAncestor  func(ctx context.Context, dir, commit string) (bool, error)
	CollectPlan func(ctx context.Context, dir, change string) (review.PlanScope, error)
	RepoRoot    func(ctx context.Context, dir string) (string, error)
	// TreeFingerprint hashes the working tree of the repository at root
	// against its HEAD, .agk/ excluded; the compaction hook records it.
	TreeFingerprint func(ctx context.Context, root string) (string, error)
	// ApplyState reports an OpenSpec change's apply state (ready, blocked,
	// all_done) and the CLI's message.
	ApplyState func(ctx context.Context, root, change string) (state, message string, err error)
	// ProviderModels lists the models the provider server at endpoint serves;
	// an error means the server did not answer.
	ProviderModels func(ctx context.Context, endpoint string) ([]string, error)
	// Worktree runs the git steps of worktree mode.
	Worktree     Worktrees
	NewSessionID func() string
	Now          func() time.Time
	Executable   func() (string, error)
	Cwd          string
	// beat, when armed by a command on an autopilot run, keeps the autopilot
	// line of the run's session alive while the command waits.
	beat *heartbeat

	// Machine wiring for agk setup.
	Home      string
	LookPath  func(string) (string, error)
	GitConfig func(key string) (value string, set bool, err error)
	IsExec    func(string) bool
	// Caffeinate is the path of the macOS caffeinate utility, or empty when
	// it is not available: workers then run unprefixed.
	Caffeinate string
}

// NewEnv returns the production environment.
func NewEnv() (*Env, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return &Env{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Getenv: os.Getenv,
		Ctl:    agterm.NewCLI(),
		Driver: func(name string) (harness.Driver, error) {
			return harness.New(name, harness.DefaultRuntime())
		},
		ProviderModels:  ollamaModels,
		Collect:         review.Collect,
		IsAncestor:      review.IsAncestor,
		CollectPlan:     review.CollectPlan,
		RepoRoot:        review.RepoRoot,
		TreeFingerprint: review.TreeFingerprint,
		ApplyState:      apply.OpenSpecState,
		Worktree:        worktree.Git{},
		NewSessionID:    harness.NewSessionID,
		Now:             time.Now,
		Executable:      os.Executable,
		Cwd:             cwd,
		Home:            home,
		LookPath:        exec.LookPath,
		GitConfig:       setup.GlobalGitConfig,
		IsExec:          isExecutable,
		Caffeinate:      caffeinatePath(isExecutable),
	}, nil
}

// session returns the caller's agterm session id, or "" outside agterm.
func (e *Env) session() string {
	if e.Getenv("AGTERM_ENABLED") == "" {
		return ""
	}
	return e.Getenv("AGTERM_SESSION_ID")
}

func (e *Env) errorf(format string, args ...any) int {
	fmt.Fprintf(e.Stderr, "agk: "+format+"\n", args...)
	return ExitError
}

func isExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0
}

// caffeinatePath resolves the macOS caffeinate utility: present and
// executable, else empty.
func caffeinatePath(isExec func(string) bool) string {
	if isExec("/usr/bin/caffeinate") {
		return "/usr/bin/caffeinate"
	}
	return ""
}
