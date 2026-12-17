package assets

import (
	"strings"
	"testing"
	"text/template"
)

func TestPlanReviewPromptParses(t *testing.T) {
	if _, err := template.New("plan").Parse(PlanReviewPrompt); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<role>", "<finding_bar>", "<untrusted_input>", "<output_contract>", "<change_file", "<main_spec", "Do not run `agk`"} {
		if !strings.Contains(PlanReviewPrompt, want) {
			t.Errorf("plan review prompt lacks %q", want)
		}
	}
}

func TestReviewFixupPromptParses(t *testing.T) {
	if _, err := template.New("fixup").Parse(ReviewFixupPrompt); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<validator_error>", "{{.Error}}", "{{.Out}}", "{{.Schema}}", "Do not run `agk`"} {
		if !strings.Contains(ReviewFixupPrompt, want) {
			t.Errorf("fix-up prompt lacks %q", want)
		}
	}
}

func TestDefaultSandboxDomains(t *testing.T) {
	got := DefaultSandboxDomains()
	if len(got) == 0 {
		t.Fatal("no default sandbox domains")
	}
	seen := map[string]bool{}
	for _, d := range got {
		if d == "" || strings.ContainsAny(d, " \t\n\r\\/:*#@") || strings.HasPrefix(d, ".") || !strings.Contains(d, ".") {
			t.Errorf("%q is not a plain host name", d)
		}
		if seen[d] {
			t.Errorf("%q listed twice", d)
		}
		seen[d] = true
	}
	for _, want := range []string{"proxy.golang.org", "sum.golang.org", "storage.googleapis.com",
		"github.com", "codeload.github.com", "objects.githubusercontent.com", "raw.githubusercontent.com",
		"registry.npmjs.org", "registry.yarnpkg.com", "pypi.org", "files.pythonhosted.org",
		"crates.io", "index.crates.io", "static.crates.io"} {
		if !seen[want] {
			t.Errorf("default sandbox domains lack %q", want)
		}
	}
	if len(got) != 14 {
		t.Errorf("got %d domains: %q", len(got), got)
	}
}

func TestSandboxDomainsAssetSkipsCommentsAndBlankLines(t *testing.T) {
	if !strings.Contains(SandboxDomains, "#") {
		t.Fatal("the asset documents itself with # comments")
	}
	for _, d := range DefaultSandboxDomains() {
		if strings.Contains(d, "#") {
			t.Errorf("comment leaked into %q", d)
		}
	}
}

func TestPiStatusExtension(t *testing.T) {
	const agk = `/Applications/my "agk" tools/bin/agk <&>`
	const run = `/Users/me/"repo" __AGK__/.agk/applies/20261215-181757`
	got := PiStatusExtension(agk, run, 900)
	for _, want := range []string{
		`const agk = "/Applications/my \"agk\" tools/bin/agk <&>";`,
		`const run = "/Users/me/\"repo\" __AGK__/.agk/applies/20261215-181757";`,
		`pi.on("agent_start", () => report("active"));`,
		`pi.on("agent_settled", () => report("completed"));`,
		`pi.exec(agk, ["review", "hook", state], { timeout: `,
		`if (!process.env.AGTERM_SESSION_ID) return;`,
		"} catch {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("extension lacks %q:\n%s", want, got)
		}
	}
	// no runtime imports: only the type import, which is erased
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(l, "import ") && !strings.HasPrefix(l, "import type ") || strings.Contains(l, "require(") {
			t.Errorf("runtime import: %q", l)
		}
	}
	if strings.Contains(got, piRunPlaceholder) {
		t.Error("run placeholder left in the extension")
	}
	if strings.Count(got, piAgkPlaceholder) != 1 { // only the one inside the run path
		t.Error("agk placeholder left in the extension")
	}
	for _, p := range []string{piAgkPlaceholder, piRunPlaceholder} {
		if n := strings.Count(piStatusExtension, p); n != 1 {
			t.Errorf("the asset holds %q %d times", p, n)
		}
	}
}

func TestPiStatusExtensionTimeout(t *testing.T) {
	const agk = `/opt/agk bin/agk`
	const run = `/repo/.agk/applies/20261215-181757`
	got := PiStatusExtension(agk, run, 900)
	if !strings.Contains(got, `const generationTimeout = 900;`) {
		t.Errorf("extension lacks the timeout:\n%s", got)
	}
	// a run path that contains a placeholder string is not substituted again
	got2 := PiStatusExtension(agk, `/repo/__AGK__/.agk/applies/x`, 900)
	if !strings.Contains(got2, `const run = "/repo/__AGK__/.agk/applies/x";`) {
		t.Errorf("run path was substituted again:\n%s", got2)
	}
	if strings.Contains(got2, `const run = "/repo/" + agk`) {
		t.Errorf("run path was substituted again:\n%s", got2)
	}
}
