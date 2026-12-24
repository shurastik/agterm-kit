package limit

import (
	"os"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const codexMsg = "■ You’ve hit your usage limit. Upgrade to Pro (https://chatgpt.com/explore/pro), visit https://chatgpt.com/\nsettings/usage to purchase more credits or try again at 7:28 PM."

func TestCodexScreen(t *testing.T) {
	input := "\n\n\n› Ask Codex to do anything\n\n  GPT-6.2 Sol high · Context 27% left · …\n"
	for name, tc := range map[string]struct {
		screen string
		ok     bool
		ends   string
	}{
		"time alone":     {fixture(t, "codex-time.txt"), true, "try again at 7:28 PM."},
		"with a date":    {fixture(t, "codex-date.txt"), true, "try again at Dec 27th, 2026 2:13 AM."},
		"for a model":    {"■ You’ve hit your usage limit for GPT-6.2-codex. Switch to another model now,\nor try again at 7:28 PM." + input, true, "7:28 PM."},
		"try later":      {"■ You’ve hit your usage limit. Upgrade to Plus or try again later." + input, true, "later."},
		"nothing below":  {codexMsg + "\n", true, "7:28 PM."},
		"answer below":   {codexMsg + "\n\n• Which of the two did you mean?" + input, false, ""},
		"command below":  {codexMsg + "\n\n▸ Ran go test ./..." + input, false, ""},
		"sent below":     {codexMsg + "\n\n› continue\n" + input, false, ""},
		"quoted by text": {"• The screen said:\n  ■ You’ve hit your usage limit. try again at 7:28 PM." + input, false, ""},
		"other error":    {"■ stream disconnected before completion" + input, false, ""},
		"later error":    {codexMsg + "\n\n■ Conversation interrupted" + input, false, ""},
		"no message":     {"• All good." + input, false, ""},
		"empty":          {"", false, ""},
	} {
		msg, ok := CodexScreen(tc.screen)
		if ok != tc.ok {
			t.Errorf("%s: ok = %v, want %v (%q)", name, ok, tc.ok, msg)
			continue
		}
		if ok && (!strings.HasSuffix(msg, tc.ends) || strings.Contains(msg, "\n")) {
			t.Errorf("%s: msg = %q, want one line ending in %q", name, msg, tc.ends)
		}
		if !ok && msg != "" {
			t.Errorf("%s: msg = %q without a limit", name, msg)
		}
	}
}

func TestClaudeFailure(t *testing.T) {
	for _, tc := range []struct {
		errorType, message string
		ok                 bool
	}{
		{"rate_limit", "You've hit your limit · resets 8:39pm (Europe/Riga)", true},
		{"rate_limit", "You’ve hit your 5-hour limit · resets 11pm (Europe/Riga)", true},
		{"rate_limit", "API Error: Request rejected (429) · too many requests", false},
		{"rate_limit", "You've hit your stride", false},
		{"rate_limit", "", false},
		{"server_error", "You've hit your limit · resets 8:39pm (Europe/Riga)", false},
	} {
		if got := ClaudeFailure(tc.errorType, tc.message); got != tc.ok {
			t.Errorf("ClaudeFailure(%q, %q) = %v, want %v", tc.errorType, tc.message, got, tc.ok)
		}
	}
}

func TestResetTime(t *testing.T) {
	riga, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	at := func(loc *time.Location, y int, m time.Month, d, h, min int) time.Time {
		return time.Date(y, m, d, h, min, 0, 0, loc)
	}
	after := at(riga, 2026, 12, 24, 18, 30)
	for name, tc := range map[string]struct {
		msg   string
		after time.Time
		local *time.Location
		want  time.Time
		dated bool
		ok    bool
	}{
		"codex time":           {"try again at 7:28 PM.", after, riga, at(riga, 2026, 12, 24, 19, 28), false, true},
		"codex capitalized":    {"You’ve hit your usage limit. Try again at 7:28 PM.", after, riga, at(riga, 2026, 12, 24, 19, 28), false, true},
		"codex date":           {"or try again at Dec 27th, 2026 2:13 AM.", after, riga, at(riga, 2026, 12, 27, 2, 13), true, true},
		"claude time":          {"You've hit your limit · resets 8:39pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 20, 39), false, true},
		"claude hour alone":    {"You've hit your 5-hour limit · resets 9pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 21, 0), false, true},
		"claude minutes":       {"resets 9:07pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 21, 7), false, true},
		"claude date":          {"resets Dec 27 at 6:54pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 27, 18, 54), true, true},
		"claude date and year": {"resets Jan 1, 2027 at 9:07pm (Europe/Riga)", after, riga, at(riga, 2027, 1, 1, 21, 7), true, true},
		"claude year and hour": {"resets Jan 1, 2027 at 9pm (Europe/Riga)", after, riga, at(riga, 2027, 1, 1, 21, 0), true, true},
		"time before after":    {"resets 6pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 18, 0), false, true},
		"30 minutes past":      {"resets 6:00pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 18, 0), false, true},
		"31 minutes past":      {"resets 5:59pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 25, 17, 59), false, true},
		"past midnight":        {"try again at 12:10 AM.", after, riga, at(riga, 2026, 12, 25, 0, 10), false, true},
		"noon":                 {"try again at 12:10 PM.", at(riga, 2026, 12, 24, 11, 0), riga, at(riga, 2026, 12, 24, 12, 10), false, true},
		"no year, next one":    {"resets Jan 2 at 9am (Europe/Riga)", after, riga, at(riga, 2027, 1, 2, 9, 0), true, true},
		"no year, just passed": {"resets Dec 24 at 6:10pm (Europe/Riga)", after, riga, at(riga, 2026, 12, 24, 18, 10), true, true},
		"named zone":           {"resets 3am (Asia/Tokyo)", after, riga, at(tokyo, 2026, 12, 25, 3, 0), false, true},
		"unknown zone":         {"resets 9pm (Mars/Olympus)", after, riga, at(riga, 2026, 12, 24, 21, 0), false, true},
		"last marker wins":     {"it resets daily; try again at 7:28 PM.", after, riga, at(riga, 2026, 12, 24, 19, 28), false, true},
		"later":                {"Upgrade to Plus or try again later.", after, riga, time.Time{}, false, false},
		"no marker":            {"API Error: Request rejected (429)", after, riga, time.Time{}, false, false},
		"not a time":           {"resets soon", after, riga, time.Time{}, false, false},
		"no such hour":         {"resets 13pm (Europe/Riga)", after, riga, time.Time{}, false, false},
		"no such minute":       {"resets 1:75pm (Europe/Riga)", after, riga, time.Time{}, false, false},
		"no such day":          {"resets Feb 30 at 1pm (Europe/Riga)", after, riga, time.Time{}, false, false},
		"text after the time":  {"resets 9pm tomorrow maybe", after, riga, time.Time{}, false, false},
	} {
		got, dated, ok := ResetTime(tc.msg, tc.after, tc.local)
		if ok != tc.ok || dated != tc.dated || !got.Equal(tc.want) {
			t.Errorf("%s: ResetTime(%q) = %v, dated %v, ok %v; want %v, %v, %v", name, tc.msg, got, dated, ok, tc.want, tc.dated, tc.ok)
		}
	}
}
