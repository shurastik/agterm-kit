package apply

import (
	"encoding/json"
	"fmt"
)

// GenerationLoopFile is the per-round marker the pi applier's extension
// writes when it is stopped in a generation loop. It is a JSON object
// {"rule": "...", "tail": "..."}.
const GenerationLoopFile = "generation-loop"

// The generation-loop rules, named in the marker.
const (
	GenerationRuleTimeout = "timeout"
	GenerationRuleRepeat  = "repeat"
	GenerationRuleLength  = "length"
)

// GenerationTailChars is the most characters of the response the marker keeps.
const GenerationTailChars = 2000

// GenerationLoop is the marker of a pi applier stopped in a generation loop.
type GenerationLoop struct {
	Rule string `json:"rule"`
	Tail string `json:"tail"`
}

// KnownGenerationRule reports whether rule is a generation-loop rule.
func KnownGenerationRule(rule string) bool {
	switch rule {
	case GenerationRuleTimeout, GenerationRuleRepeat, GenerationRuleLength:
		return true
	}
	return false
}

// ParseGenerationLoop reads a generation-loop marker. It rejects anything that
// is not a JSON object with a known rule.
func ParseGenerationLoop(b []byte) (GenerationLoop, error) {
	var m GenerationLoop
	if err := json.Unmarshal(b, &m); err != nil {
		return GenerationLoop{}, fmt.Errorf("generation-loop marker is not a JSON object: %v", err)
	}
	if !KnownGenerationRule(m.Rule) {
		return GenerationLoop{}, fmt.Errorf("generation-loop rule %q is not known", m.Rule)
	}
	return m, nil
}

// GenerationTail cuts s to its last GenerationTailChars characters, rune-safe.
func GenerationTail(s string) string {
	r := []rune(s)
	if len(r) <= GenerationTailChars {
		return s
	}
	return string(r[len(r)-GenerationTailChars:])
}
