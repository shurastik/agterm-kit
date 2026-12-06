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
