package apply

import (
	"encoding/json"
	"testing"
)

func turns(ts ...int) []Compaction {
	out := make([]Compaction, len(ts))
	for i, t := range ts {
		out[i] = Compaction{Turns: t, SummaryChars: 1000}
	}
	return out
}

// recs makes records from (turns, summary chars) pairs.
func recs(pairs ...int64) []Compaction {
	out := make([]Compaction, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Compaction{Turns: int(pairs[i]), SummaryChars: pairs[i+1]})
	}
	return out
}

func TestCompactionLoop(t *testing.T) {
	cases := []struct {
		name    string
		records []Compaction
		max     int64
		want    string
	}{
		{"none", nil, 75000, ""},
		{"three at most 3 turns apart", turns(9, 2, 1, 1), 75000, LoopRuleTurns},
		{"three at exactly 3", turns(3, 3, 3), 75000, LoopRuleTurns},
		{"4 then 3, 3", turns(4, 3, 3), 75000, ""},
		{"only two records", turns(1, 1), 75000, ""},
		{"one of the last three above 3", turns(1, 1, 4, 1, 1), 75000, ""},
		{"loop over an earlier healthy run", turns(7, 4, 3), 60000, ""},
		{"turns rule without max_context", turns(2, 2, 2), 0, LoopRuleTurns},
		{"summary fills the window", []Compaction{{Turns: 9, SummaryChars: 1000}, {Turns: 6, SummaryChars: 80000}}, 75000, LoopRuleSummary},
		{"summary exactly max_context", []Compaction{{Turns: 6, SummaryChars: 75000}}, 75000, LoopRuleSummary},
		{"only record with a large summary", []Compaction{{Turns: 50, SummaryChars: 80000}}, 75000, LoopRuleSummary},
		{"summary just under", []Compaction{{Turns: 6, SummaryChars: 74999}}, 75000, ""},
		{"an older large summary does not count", []Compaction{{Turns: 6, SummaryChars: 80000}, {Turns: 6, SummaryChars: 100}}, 75000, ""},
		{"no max_context: summary rule off", []Compaction{{Turns: 6, SummaryChars: 1 << 30}}, 0, ""},
		{"healthy", []Compaction{{Turns: 7}, {Turns: 4}, {Turns: 3, SummaryChars: 15000}}, 60000, ""},
		{"shrinking summary is not a loop", recs(3, 52155, 3, 55304, 2, 25336), 75000, ""},
		{"equal summaries are a loop", recs(1, 30000, 2, 30000, 3, 30000), 75000, LoopRuleTurns},
		{"growing summaries at 3 turns", recs(3, 42361, 3, 44493, 3, 45948), 75000, LoopRuleTurns},
		{"compactions every turn (spec)", recs(9, 30000, 2, 41000, 1, 45000, 1, 47000), 75000, LoopRuleTurns},
		{"shrink in the middle", recs(1, 30000, 1, 20000, 1, 40000), 75000, ""},
		{"shrink before the last 3 does not count", recs(1, 60000, 1, 10000, 1, 20000, 1, 30000), 75000, LoopRuleTurns},
		{"shrinking summary, no max_context", recs(1, 300, 1, 200, 1, 100), 0, ""},
	}
	for _, c := range cases {
		if got := CompactionLoop(c.records, c.max); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCompactionWire(t *testing.T) {
	b, err := json.Marshal(Compaction{Turns: 5, SummaryChars: 12000})
	if err != nil || string(b) != `{"turns":5,"summary_chars":12000}` {
		t.Fatalf("%s, %v", b, err)
	}
	if CompactionsFile != "compactions.jsonl" || CompactionLoopFile != "compaction-loop" {
		t.Errorf("file names: %q %q", CompactionsFile, CompactionLoopFile)
	}
}

// treed makes records with the given trees (empty: no tree), 9 turns apart.
func treed(trees ...string) []Compaction {
	out := make([]Compaction, len(trees))
	for i, tr := range trees {
		out[i] = Compaction{Turns: 9, SummaryChars: int64(1000 * (i + 1)), Tree: tr}
	}
	return out
}

func TestCompactionLoopNoProgress(t *testing.T) {
	cases := []struct {
		name    string
		records []Compaction
		max     int64
		want    string
	}{
		{"three equal trees", treed("F", "F", "F"), 80000, LoopRuleNoProgress},
		{"ctf records", []Compaction{
			{Turns: 9, SummaryChars: 8846, Tree: "F"},
			{Turns: 10, SummaryChars: 11215, Tree: "F"},
			{Turns: 8, SummaryChars: 13810, Tree: "F"},
		}, 80000, LoopRuleNoProgress},
		{"no max_context", treed("F", "F", "F"), 0, LoopRuleNoProgress},
		{"only the last three count", treed("A", "F", "F", "F"), 80000, LoopRuleNoProgress},
		{"two equal trees", treed("F", "F"), 80000, ""},
		{"a different tree in the last three", treed("F", "G", "F"), 80000, ""},
		{"progress at the end", treed("F", "F", "G"), 80000, ""},
		{"record without tree among the last three", treed("F", "", "F"), 80000, ""},
		{"all without tree", treed("", "", ""), 80000, ""},
		{"older equal trees do not count", treed("F", "F", "F", "G"), 80000, ""},
		{"summary wins first", []Compaction{
			{Turns: 9, Tree: "F"}, {Turns: 9, Tree: "F"}, {Turns: 9, SummaryChars: 90000, Tree: "F"},
		}, 80000, LoopRuleSummary},
		{"turns wins over no-progress", []Compaction{
			{Turns: 1, SummaryChars: 10, Tree: "F"}, {Turns: 1, SummaryChars: 20, Tree: "F"}, {Turns: 1, SummaryChars: 30, Tree: "F"},
		}, 80000, LoopRuleTurns},
	}
	for _, c := range cases {
		if got := CompactionLoop(c.records, c.max); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCompactionWireTree(t *testing.T) {
	b, err := json.Marshal(Compaction{Turns: 5, SummaryChars: 12000, Tree: "abc"})
	if err != nil || string(b) != `{"turns":5,"summary_chars":12000,"tree":"abc"}` {
		t.Fatalf("%s, %v", b, err)
	}
	if LoopRuleNoProgress != "no-progress" {
		t.Errorf("rule name %q", LoopRuleNoProgress)
	}
}
