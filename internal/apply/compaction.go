package apply

// Files of a pi applier's round about its compactions: the hook appends one
// record per compaction to CompactionsFile and writes CompactionLoopFile when
// it decides the applier is in a compaction loop.
const (
	CompactionsFile    = "compactions.jsonl"
	CompactionLoopFile = "compaction-loop"
)

// Compaction is one compaction a pi applier completed: the turns it ended
// since the previous compaction and the length of the new summary in
// characters. Counts only, never model text.
type Compaction struct {
	Turns        int   `json:"turns"`
	SummaryChars int64 `json:"summary_chars"`
}

// The compaction loop rule: loopRecords compactions in a row, each at most
// loopTurns turns after the one before it, with summaries that do not shrink.
const (
	loopRecords = 3
	loopTurns   = 3
)

// Rules that decide a compaction loop, named in the loop marker.
const (
	LoopRuleTurns   = "turns"   // the last loopRecords compactions came at most loopTurns turns apart, summaries not shrinking
	LoopRuleSummary = "summary" // the newest summary has at least max_context characters
)

// CompactionLoop decides from a round's compaction records, oldest first, and
// the run's max_context (0 when unset) whether the applier is in a compaction
// loop. It returns the rule that fired, or "" for none. Compactions that come
// close together are a loop only while their summaries do not shrink: a run
// whose summary shrinks has recovered room. A summary of at least
// maxContext characters (about a quarter of the window in tokens) fills the
// room the kept tail is kept for; without maxContext only the turns rule
// applies.
func CompactionLoop(records []Compaction, maxContext int64) string {
	if n := len(records); n > 0 && maxContext > 0 && records[n-1].SummaryChars >= maxContext {
		return LoopRuleSummary
	}
	if len(records) < loopRecords {
		return ""
	}
	last := records[len(records)-loopRecords:]
	for i, r := range last {
		if r.Turns > loopTurns || i > 0 && r.SummaryChars < last[i-1].SummaryChars {
			return ""
		}
	}
	return LoopRuleTurns
}
