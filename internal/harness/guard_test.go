package harness

import (
	"strings"
	"testing"

	"github.com/shurastik/agterm-kit/internal/config"
)

func TestCheckReviewerArgsRefusesWidening(t *testing.T) {
	cases := []struct {
		harness string
		args    []string
		named   string // what the error must name
	}{
		{config.Codex, []string{"--sandbox", "danger-full-access"}, "--sandbox"},
		{config.Codex, []string{"--sandbox=danger-full-access"}, "--sandbox=danger-full-access"},
		{config.Codex, []string{"-s", "danger-full-access"}, "-s"},
		{config.Codex, []string{"-sdanger-full-access"}, "-sdanger-full-access"},
		{config.Codex, []string{"--ask-for-approval", "on-request"}, "--ask-for-approval"},
		{config.Codex, []string{"--ask-for-approval=never"}, "--ask-for-approval=never"},
		{config.Codex, []string{"-a", "never"}, "-a"},
		{config.Codex, []string{"--full-auto"}, "--full-auto"},
		{config.Codex, []string{"--dangerously-bypass-approvals-and-sandbox"}, "--dangerously-bypass-approvals-and-sandbox"},
		{config.Codex, []string{"--yolo"}, "--yolo"},
		{config.Codex, []string{"--add-dir", "/x"}, "--add-dir"},
		{config.Codex, []string{"--add-dir=/x"}, "--add-dir=/x"},
		{config.Codex, []string{"-C", "/x"}, "-C"},
		{config.Codex, []string{"--cd", "/x"}, "--cd"},
		{config.Codex, []string{"--cd=/x"}, "--cd=/x"},
		{config.Codex, []string{"-c", "sandbox_mode=\"danger-full-access\""}, "sandbox_mode"},
		{config.Codex, []string{"--config", "approval_policy=\"never\""}, "approval_policy"},
		{config.Codex, []string{"--config=sandbox_workspace_write.writable_roots=[\"/\"]"}, "sandbox_workspace_write.writable_roots"},
		{config.Codex, []string{"-c=approval_policy=never"}, "approval_policy"},
		{config.Codex, []string{"-capproval_policy=never"}, "approval_policy"},
		{config.Codex, []string{"-c", " sandbox_mode = \"x\""}, "sandbox_mode"},
		{config.Claude, []string{"--dangerously-skip-permissions"}, "--dangerously-skip-permissions"},
		{config.Claude, []string{"--permission-mode", "bypassPermissions"}, "--permission-mode"},
		{config.Claude, []string{"--permission-mode=acceptEdits"}, "--permission-mode=acceptEdits"},
		{config.Claude, []string{"--allowedTools", "Bash"}, "--allowedTools"},
		{config.Claude, []string{"--allowed-tools=Bash"}, "--allowed-tools=Bash"},
		{config.Claude, []string{"--tools", "Bash,Edit"}, "--tools"},
		{config.Claude, []string{"--add-dir", "/x"}, "--add-dir"},
		{config.Claude, []string{"--settings", "/x.json"}, "--settings"},
		{config.Claude, []string{"--setting-sources", "user"}, "--setting-sources"},
		{config.Claude, []string{"--mcp-config", "/x.json"}, "--mcp-config"},
	}
	for _, c := range cases {
		t.Run(c.harness+" "+strings.Join(c.args, " "), func(t *testing.T) {
			err := CheckReviewerArgs(c.harness, c.args)
			if err == nil || !strings.Contains(err.Error(), c.named) {
				t.Fatalf("err = %v, want it to name %q", err, c.named)
			}
		})
	}
}

func TestCheckReviewerArgsAllowsTuning(t *testing.T) {
	cases := []struct {
		harness string
		args    []string
	}{
		{config.Codex, nil},
		{config.Codex, []string{"-c", `model_verbosity="low"`}},
		{config.Codex, []string{"--config", `model_verbosity="low"`}},
		{config.Codex, []string{"--search", "--profile", "review", "-c", "tui.notifications=false"}},
		{config.Codex, []string{"-c", "tui.disable_paste_burst=false"}},
		{config.Codex, []string{"--config=tui.disable_paste_burst=true"}},
		{config.Claude, []string{"--max-turns", "9", "--model", "x"}},
		// The sandbox is codex's; claude has no such flag, and the other way round.
		{config.Claude, []string{"--sandbox"}},
		{config.Codex, []string{"--permission-mode", "plan"}},
	}
	for _, c := range cases {
		if err := CheckReviewerArgs(c.harness, c.args); err != nil {
			t.Errorf("%s %q: %v", c.harness, c.args, err)
		}
	}
}

func TestCheckRulePath(t *testing.T) {
	for _, p := range []string{"/Users/a/proj", "/tmp/it's/proj-1_x.y", "/tmp/a=b+c@d:e"} {
		if err := CheckRulePath(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{
		"/tmp/review),Bash,Read(x", "/tmp/a(b", "/tmp/a)b", "/tmp/a,b", "/tmp/a b", "/tmp/a\tb",
		"/tmp/a*b", "/tmp/a?b", "/tmp/a[b", "/tmp/a]b", "/tmp/a{b", "/tmp/a}b", "/tmp/a\nb",
	} {
		if err := CheckRulePath(p); err == nil {
			t.Errorf("%q: want an error", p)
		}
	}
}

func TestCheckProviderArgsRefusesRerouting(t *testing.T) {
	cases := []struct {
		role, harness string
		args          []string
		named         string // what the error must name
	}{
		{config.Applier, config.Claude, []string{"--model", "x"}, "--model"},
		{config.Reviewer, config.Claude, []string{"--model=x"}, "--model=x"},
		{config.Applier, config.Claude, []string{"--settings", "/x/custom.json"}, "--settings"},
		{config.Reviewer, config.Claude, []string{"--settings=/x.json"}, "--settings=/x.json"},
		{config.Applier, config.Claude, []string{"--setting-sources", "user"}, "--setting-sources"},
		{config.Reviewer, config.Claude, []string{"--bare"}, "--bare"},
		{config.Applier, config.Claude, []string{"--permission-mode", "auto"}, "--permission-mode"},
		{config.Applier, config.Claude, []string{"--permission-mode=bypassPermissions"}, "--permission-mode=bypassPermissions"},
		{config.Applier, config.Claude, []string{"--dangerously-skip-permissions"}, "--dangerously-skip-permissions"},
		{config.Applier, config.Claude, []string{"--allow-dangerously-skip-permissions"}, "--allow-dangerously-skip-permissions"},
		{config.Applier, config.Claude, []string{"--add-dir", "/x"}, "--add-dir"},
		{config.Applier, config.Codex, []string{"-m", "x"}, "-m"},
		{config.Reviewer, config.Codex, []string{"-mx"}, "-mx"},
		{config.Reviewer, config.Codex, []string{"--model", "x"}, "--model"},
		{config.Reviewer, config.Codex, []string{"--model=x"}, "--model=x"},
		{config.Applier, config.Codex, []string{"--oss"}, "--oss"},
		{config.Applier, config.Codex, []string{"--local-provider", "lmstudio"}, "--local-provider"},
		{config.Applier, config.Codex, []string{"--local-provider=lmstudio"}, "--local-provider=lmstudio"},
		{config.Applier, config.Codex, []string{"-p", "x"}, "-p"},
		{config.Applier, config.Codex, []string{"-px"}, "-px"},
		{config.Reviewer, config.Codex, []string{"--profile", "x"}, "--profile"},
		{config.Reviewer, config.Codex, []string{"--profile=x"}, "--profile=x"},
		{config.Reviewer, config.Codex, []string{"-c", "model_provider=openai"}, "model_provider"},
		{config.Reviewer, config.Codex, []string{"--config", "model_providers.x.base_url=\"u\""}, "model_providers.x.base_url"},
		{config.Applier, config.Codex, []string{"--config=model_provider=openai"}, "model_provider"},
		{config.Applier, config.Codex, []string{"-c=model_provider=openai"}, "model_provider"},
		{config.Applier, config.Codex, []string{"-cmodel_provider=openai"}, "model_provider"},
		{config.Applier, config.Codex, []string{"-c", " model_provider = \"x\""}, "model_provider"},
	}
	for _, c := range cases {
		t.Run(c.role+" "+c.harness+" "+strings.Join(c.args, " "), func(t *testing.T) {
			w := config.Worker{Harness: c.harness, Provider: config.Ollama, Model: "m", ExtraArgs: c.args}
			err := CheckProviderArgs(c.role, w)
			if err == nil || !strings.Contains(err.Error(), c.named) || !strings.Contains(err.Error(), c.role+".extra_args") {
				t.Fatalf("err = %v, want it to name %q and %s.extra_args", err, c.named, c.role)
			}
		})
	}
}

func TestCheckProviderArgsRoleSpecificFlags(t *testing.T) {
	// the reviewer's claude has its own permissions flags guarded by CheckReviewerArgs;
	// the provider guard lists them for the applier only
	w := config.Worker{Harness: config.Claude, Provider: config.Ollama, Model: "m"}
	for _, a := range []string{"--permission-mode", "--dangerously-skip-permissions", "--allow-dangerously-skip-permissions", "--add-dir"} {
		w.ExtraArgs = []string{a, "x"}
		if err := CheckProviderArgs(config.Reviewer, w); err != nil {
			t.Errorf("reviewer %s: %v", a, err)
		}
	}
}

func TestCheckProviderArgsNativeWorkerUnchanged(t *testing.T) {
	for _, w := range []config.Worker{
		{Harness: config.Claude, ExtraArgs: []string{"--settings", "/x/custom.json", "--model", "x", "--permission-mode", "auto"}},
		{Harness: config.Codex, ExtraArgs: []string{"-c", "model_provider=openai", "--profile", "p", "-m", "x"}},
	} {
		if err := CheckProviderArgs(config.Applier, w); err != nil {
			t.Errorf("%s: %v", w.Harness, err)
		}
	}
}

func TestCheckProviderArgsAllowsTuning(t *testing.T) {
	for _, w := range []config.Worker{
		{Harness: config.Claude, Provider: config.Ollama, Model: "m", ExtraArgs: []string{"--verbose", "--max-turns", "5", "--model-x"}},
		{Harness: config.Codex, Provider: config.Ollama, Model: "m", ExtraArgs: []string{"-c", "model_reasoning_effort=high", "--full-auto"}},
	} {
		if err := CheckProviderArgs(config.Applier, w); err != nil {
			t.Errorf("%s: %v", w.Harness, err)
		}
	}
}
