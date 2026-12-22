package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fullCfg(e *linkEnv) Config {
	c := e.cfg()
	c.GitConfig = func(string) (string, bool, error) { return "", false, nil }
	c.LookPath = func(n string) (string, error) { return "/bin/" + n, nil }
	c.IsExec = func(string) bool { return false }
	return c
}

func applyPlan(t *testing.T, c Config) []Action {
	t.Helper()
	acts, err := Plan(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(acts); err != nil {
		t.Fatal(err)
	}
	return acts
}

func TestApplyPiSecondPlanAllOK(t *testing.T) {
	e := newLinkEnv(t)
	piSetUp(t, e)
	applyPlan(t, fullCfg(e))
	if got, _ := os.Readlink(filepath.Join(e.home, ".agents", "skills", "agk-review")); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("pi link = %q", got)
	}
	acts, err := Plan(fullCfg(e))
	if err != nil {
		t.Fatal(err)
	}
	if a := find(t, acts, filepath.Join(e.home, ".agents", "skills", "agk-review")); a.Kind != KindOK {
		t.Fatalf("%+v, want ok", a)
	}
	for _, a := range acts {
		if a.Mutates() || a.Failed() {
			t.Errorf("second plan not clean: %+v", a)
		}
	}
}

func TestApplyPiSharedSkillsDirBeforeTargetExists(t *testing.T) {
	e := newLinkEnv(t)
	piSetUp(t, e)
	shared := filepath.Join(e.home, ".agents", "skills") // does not exist yet
	claudeSkills := filepath.Join(e.home, ".claude", "skills")
	symlink(t, shared, claudeSkills)
	c := fullCfg(e)
	acts, err := Plan(c)
	if err != nil {
		t.Fatal(err)
	}
	for p, n := range func() map[string]int {
		m := map[string]int{}
		for _, a := range acts {
			m[a.Path]++
		}
		return m
	}() {
		if n > 1 {
			t.Errorf("%s planned %d times: %+v", p, n, acts)
		}
	}
	a := find(t, acts, shared)
	if a.Kind != KindSkip || !strings.Contains(a.Detail, "Claude Code") {
		t.Fatalf("%+v, want pi skipped for sharing Claude Code", a)
	}
	if err := Apply(acts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if fi, err := os.Lstat(claudeSkills); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("~/.claude/skills no longer a symlink: %v %v", fi, err)
	}
	if got, _ := os.Readlink(shared + "/agk-review"); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("link in ~/.agents/skills = %q", got)
	}
	if got, _ := os.Readlink(claudeSkills + "/agk-review"); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("link via ~/.claude/skills = %q", got)
	}
}

func TestPlanRejectsSharedSkillsDirAsSourceWithPi(t *testing.T) {
	e := newLinkEnv(t)
	piSetUp(t, e)
	c := fullCfg(e)
	applyPlan(t, c)
	installed := filepath.Join(e.home, ".agents", "skills", "agk-review")
	c.SkillsDir = filepath.Join(e.home, ".agents", "skills")
	if _, err := Plan(c); err == nil || !strings.Contains(err.Error(), "agent skills directory") {
		t.Fatalf("err = %v, want agent skills directory", err)
	}
	if got, _ := os.Readlink(installed); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("installed link changed: %q", got)
	}
}

func TestPlanAcceptsSharedSkillsDirAsSourceWithoutPi(t *testing.T) {
	e := newLinkEnv(t) // no ~/.pi/agent: pi is not set up
	src := mkdir(t, e.home, ".agents", "skills", "agk-review")
	touch(t, filepath.Join(src, "SKILL.md"))
	c := fullCfg(e)
	c.SkillsDir = filepath.Join(e.home, ".agents", "skills")
	acts, err := Plan(c)
	if err != nil {
		t.Fatalf("err = %v, want ~/.agents/skills accepted as source without pi", err)
	}
	if a := find(t, acts, filepath.Join(e.home, ".claude", "skills", "agk-review")); a.Kind != KindCreate || a.Target != src {
		t.Fatalf("%+v, want create -> %s", a, src)
	}
}

func TestApplyCreatesAbsoluteLinksAndIgnore(t *testing.T) {
	e := newLinkEnv(t)
	applyPlan(t, fullCfg(e))
	want := filepath.Join(e.skills, "agk-review")
	for _, agent := range []string{".claude", ".codex"} {
		got, err := os.Readlink(filepath.Join(e.home, agent, "skills", "agk-review"))
		if err != nil || got != want {
			t.Errorf("%s: %q, %v", agent, got, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(e.home, ".config", "git", "ignore"))
	if err != nil || string(data) != ".agk/\n" {
		t.Fatalf("ignore = %q, %v", data, err)
	}
}

func TestApplySecondPlanAllOK(t *testing.T) {
	e := newLinkEnv(t)
	symlink(t, "/old/agk-review", filepath.Join(e.home, ".claude", "skills", "agk-review"))
	symlink(t, "/x/agterm-codex-review", filepath.Join(e.home, ".claude", "skills", LegacyLink))
	applyPlan(t, fullCfg(e))
	acts, err := Plan(fullCfg(e))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range acts {
		if a.Mutates() || a.Failed() {
			t.Errorf("second plan not clean: %+v", a)
		}
	}
	if _, err := os.Lstat(filepath.Join(e.home, ".claude", "skills", LegacyLink)); !os.IsNotExist(err) {
		t.Errorf("legacy link still there: %v", err)
	}
}

func TestApplyKeepsSymlinkedExcludesFile(t *testing.T) {
	e := newLinkEnv(t)
	dot := filepath.Join(e.home, "dotfiles", "gitignore")
	touch(t, dot)
	os.WriteFile(dot, []byte("**/.claude/settings.local.json"), 0o600) // no trailing newline
	os.Chmod(dot, 0o600)
	link := filepath.Join(e.home, ".config", "git", "ignore")
	symlink(t, dot, link)
	applyPlan(t, fullCfg(e))
	applyPlan(t, fullCfg(e))
	fi, err := os.Lstat(link)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("excludes symlink replaced: %v %v", fi, err)
	}
	data, _ := os.ReadFile(dot)
	if string(data) != "**/.claude/settings.local.json\n.agk/\n" {
		t.Fatalf("dotfile = %q", data)
	}
	if st, _ := os.Stat(dot); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", st.Mode())
	}
}

func TestApplyRemoveOnlySymlinks(t *testing.T) {
	dir := realTemp(t)
	real := mkdir(t, dir, "agk-real")
	if err := Apply([]Action{{Kind: KindRemove, Path: real}}); err == nil {
		t.Fatal("removing a real dir must fail")
	}
	if !isDir(real) {
		t.Fatal("real dir removed")
	}
}

func TestApplyLeavesConflictsAndContinues(t *testing.T) {
	e := newLinkEnv(t)
	conflict := mkdir(t, e.home, ".claude", "skills", "agk-review")
	acts := applyPlan(t, fullCfg(e))
	if find(t, acts, conflict).Kind != KindConflict || !isDir(conflict) {
		t.Fatal("conflict not left alone")
	}
	if _, err := os.Readlink(filepath.Join(e.home, ".codex", "skills", "agk-review")); err != nil {
		t.Fatalf("other link not created: %v", err)
	}
}

// TestApplyIgnoreHonouredByGit checks the result with git itself: whatever the
// excludes file held before, .agk/ is ignored after setup.
func TestApplyIgnoreHonouredByGit(t *testing.T) {
	for _, before := range []string{
		"", "  .agk/\n", ".agk/\n!.agk/\n", "**/.claude/settings.local.json",
		".agk/\n!**/.agk/\n", ".agk/\n!*\n", ".agk/\t\n",
	} {
		e := newLinkEnv(t)
		excludes := filepath.Join(e.home, "gitignore")
		os.WriteFile(excludes, []byte(before), 0o644)
		c := fullCfg(e)
		c.GitConfig = func(string) (string, bool, error) { return excludes, true, nil }
		applyPlan(t, c)
		repo := mkdir(t, e.home, "repo")
		if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
		cmd := exec.Command("git", "-C", repo, "-c", "core.excludesFile="+excludes, "check-ignore", "-q", ".agk/reviews/x")
		if err := cmd.Run(); err != nil {
			data, _ := os.ReadFile(excludes)
			t.Errorf("before %q: .agk/ not ignored by git (%v); file now %q", before, err, data)
		}
	}
}

func TestPlanRejectsSkillsDirWithoutSkills(t *testing.T) {
	e := newLinkEnv(t)
	installed := filepath.Join(e.home, ".claude", "skills", "agk-review")
	symlink(t, filepath.Join(e.skills, "agk-review"), installed)
	c := fullCfg(e)
	c.SkillsDir = mkdir(t, e.home, "checkout") // e.g. --skills-dir . from a repo root
	if _, err := Plan(c); err == nil || !strings.Contains(err.Error(), "no agk-* skills") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Readlink(installed); err != nil {
		t.Fatalf("installed link touched: %v", err)
	}
}

func TestPlanRejectsAgentSkillsDirAsSource(t *testing.T) {
	e := newLinkEnv(t)
	c := fullCfg(e)
	applyPlan(t, c)
	installed := filepath.Join(e.home, ".claude", "skills", "agk-review")
	for _, src := range []string{
		filepath.Join(e.home, ".claude", "skills"),
		filepath.Join(e.home, ".codex", "skills"),
	} {
		c.SkillsDir = src
		if _, err := Plan(c); err == nil || !strings.Contains(err.Error(), "agent skills directory") {
			t.Errorf("%s: err = %v", src, err)
		}
	}
	// also through a symlinked directory
	alias := filepath.Join(e.home, "alias")
	symlink(t, filepath.Join(e.home, ".claude", "skills"), alias)
	c.SkillsDir = alias
	if _, err := Plan(c); err == nil {
		t.Error("symlinked agent skills dir accepted")
	}
	if got, _ := os.Readlink(installed); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("installed link changed: %q", got)
	}
}

func TestApplyCreatesMissingSymlinkedExcludesTarget(t *testing.T) {
	e := newLinkEnv(t)
	target := filepath.Join(e.home, "dotfiles", "git", "ignore") // neither file nor dirs exist
	link := filepath.Join(e.home, ".config", "git", "ignore")
	symlink(t, "../../dotfiles/git/ignore", link) // relative, dangling
	applyPlan(t, fullCfg(e))
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink not kept: %v %v", fi, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != ".agk/\n" {
		t.Fatalf("target = %q, %v", data, err)
	}
	acts, _ := Plan(fullCfg(e))
	if a := find(t, acts, link); a.Kind != KindOK {
		t.Fatalf("second plan: %+v", a)
	}
}

func TestApplyExcludesLinkInsideSymlinkedDir(t *testing.T) {
	e := newLinkEnv(t)
	// ~/.config -> dotfiles/config, and ~/.config/git/ignore -> ../../gitignore (relative to the real dir)
	real := mkdir(t, e.home, "dotfiles", "config", "git")
	symlink(t, filepath.Join(e.home, "dotfiles", "config"), filepath.Join(e.home, ".config"))
	symlink(t, "../../gitignore", filepath.Join(real, "ignore"))
	applyPlan(t, fullCfg(e))
	if data, err := os.ReadFile(filepath.Join(e.home, "dotfiles", "gitignore")); err != nil || string(data) != ".agk/\n" {
		t.Fatalf("physical target = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(e.home, "gitignore")); !os.IsNotExist(err) {
		t.Fatalf("lexical path written: %v", err)
	}
}

func TestPlanRejectsSkillLinkedFromAgentDir(t *testing.T) {
	e := newLinkEnv(t)
	installed := filepath.Join(e.home, ".claude", "skills", "agk-review")
	symlink(t, filepath.Join(e.skills, "agk-review"), installed) // installed from the package
	src := mkdir(t, e.home, "src")
	symlink(t, installed, filepath.Join(src, "agk-review")) // new source points back at the install
	c := fullCfg(e)
	c.SkillsDir = src
	if _, err := Plan(c); err == nil || !strings.Contains(err.Error(), "agent skills directory") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.Readlink(installed); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("installed link changed: %q", got)
	}
}

func TestPlanRejectsRelativeSkillLinkThroughSymlinkedAgentDir(t *testing.T) {
	e := newLinkEnv(t)
	// ~/.claude -> dotfiles/claude (agent config kept in dotfiles)
	os.Remove(filepath.Join(e.home, ".claude"))
	real := mkdir(t, e.home, "dotfiles", "claude")
	symlink(t, real, filepath.Join(e.home, ".claude"))
	installed := filepath.Join(real, "skills", "agk-review")
	symlink(t, filepath.Join(e.skills, "agk-review"), installed)
	src := mkdir(t, e.home, "newskills")
	symlink(t, "../.claude/skills/agk-review", filepath.Join(src, "agk-review"))
	c := fullCfg(e)
	c.SkillsDir = src
	if _, err := Plan(c); err == nil || !strings.Contains(err.Error(), "agent skills directory") {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.Readlink(installed); got != filepath.Join(e.skills, "agk-review") {
		t.Fatalf("installed link changed: %q", got)
	}
}

func TestSharedAgentSkillsDirPlannedOnce(t *testing.T) {
	e := newLinkEnv(t)
	e.vars["CODEX_HOME"] = filepath.Join(e.home, ".claude") // both agents read one skills dir
	legacy := filepath.Join(e.home, ".claude", "skills", LegacyLink)
	symlink(t, "/old/agterm-codex-review", legacy)
	c := fullCfg(e)
	acts, err := Plan(c)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, a := range acts {
		if a.Mutates() {
			seen[a.Path]++
		}
	}
	for p, n := range seen {
		if n > 1 {
			t.Errorf("%s planned %d times", p, n)
		}
	}
	if err := Apply(acts); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if _, err := os.Lstat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy link left: %v", err)
	}
}

func TestApplyRemoveAlreadyGoneIsFine(t *testing.T) {
	gone := filepath.Join(realTemp(t), "agk-gone")
	if err := Apply([]Action{{Kind: KindRemove, Path: gone}}); err != nil {
		t.Fatalf("err = %v", err)
	}
}
