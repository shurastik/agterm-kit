// Package apply holds the applier's prompts, its round report and the
// decision of what an applier wait reports.
package apply

import (
	"strings"
	"text/template"

	"github.com/shurastik/agterm-kit/assets"
)

var (
	firstTmpl   = template.Must(template.New("apply").Parse(assets.ApplyPrompt))
	firstPiTmpl = template.Must(template.New("apply-pi").Parse(assets.ApplyPromptPi))
	fixTmpl     = template.Must(template.New("fix").Parse(assets.FixPrompt))
	freshTmpl   = template.Must(template.New("fresh").Parse(assets.FreshPrompt))
	piRulesTmpl = template.Must(template.New("rules-pi").Parse(assets.ApplierRulesPi))
)

// Rules are the applier's standing rules.
func Rules() string { return assets.ApplierRules }

// PiRules are the rules of a pi applier: the common rules followed by the
// section for a small window, which names the notes file by its absolute path.
func PiRules(notes string) string {
	var b strings.Builder
	b.WriteString(Rules())
	// the template is embedded and its data a string: execution cannot fail
	_ = piRulesTmpl.Execute(&b, struct{ Notes string }{notes})
	return b.String()
}

// ClaudeSettings is the claude applier's settings layer (deny rules).
func ClaudeSettings() []byte { return assets.ClaudeApplierSettings }

func render(t *template.Template, data any, notes string, inlineRules bool) (string, error) {
	var b strings.Builder
	if inlineRules {
		if notes != "" {
			b.WriteString(PiRules(notes))
		} else {
			b.WriteString(Rules())
		}
		b.WriteString("\n---\n\n")
	}
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}

// FirstPrompt is round 1: implement change, report to report. A non-empty
// notes (the absolute path of a pi applier's notes file) selects the pi
// prompt, which reads per task instead of every context file; "" is the
// prompt of every other harness. inlineRules prepends the rules, for a harness
// without a system-prompt flag (codex).
func FirstPrompt(change, report, notes string, inlineRules bool) (string, error) {
	t := firstTmpl
	if notes != "" {
		t = firstPiTmpl
	}
	return render(t, struct{ Change, Report, Notes string }{change, report, notes}, notes, inlineRules)
}

// FixPrompt is round k: address message, report to report. A non-empty notes
// tells the applier to read its notes file first.
func FixPrompt(k int, message, report, notes string, inlineRules bool) (string, error) {
	return render(fixTmpl, struct {
		Round                  int
		Message, Report, Notes string
	}{k, strings.TrimSpace(message), report, notes}, notes, inlineRules)
}

// FreshPrompt is round k of a fresh session: address message, report to
// report. The earlier session was set aside after a loop, so the prompt names
// the change and points at the record of the work so far.
func FreshPrompt(k int, change, message, report, notes string) (string, error) {
	var b strings.Builder
	if err := freshTmpl.Execute(&b, struct {
		Round                  int
		Change, Message, Report, Notes string
	}{k, change, strings.TrimSpace(message), report, notes}); err != nil {
		return "", err
	}
	return b.String(), nil
}
