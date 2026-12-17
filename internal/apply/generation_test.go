package apply

import (
	"strings"
	"testing"
)

func TestGenerationLoopMarker(t *testing.T) {
	for _, rule := range []string{GenerationRuleTimeout, GenerationRuleRepeat, GenerationRuleLength} {
		m, err := ParseGenerationLoop([]byte(`{"rule":"` + rule + `","tail":"the tail"}`))
		if err != nil {
			t.Errorf("%s: %v", rule, err)
			continue
		}
		if m.Rule != rule || m.Tail != "the tail" {
			t.Errorf("%s: marker = %+v", rule, m)
		}
	}
	for _, b := range []string{
		`not json`,
		`[1,2]`,
		`"a string"`,
		`{"rule":"loop","tail":"x"}`,
		`{"rule":"","tail":"x"}`,
		`{"tail":"x"}`,
	} {
		if m, err := ParseGenerationLoop([]byte(b)); err == nil {
			t.Errorf("%s: accepted marker %+v", b, m)
		}
	}
}

func TestGenerationTail(t *testing.T) {
	if got := GenerationTail("short"); got != "short" {
		t.Errorf("short = %q", got)
	}
	// exactly the cap: unchanged
	s := strings.Repeat("a", GenerationTailChars)
	if got := GenerationTail(s); got != s {
		t.Errorf("cap = %d chars", len([]rune(got)))
	}
	// longer: the last GenerationTailChars runes, without splitting a rune
	s = strings.Repeat("é", GenerationTailChars+1)
	got := GenerationTail(s)
	if len([]rune(got)) != GenerationTailChars || !strings.HasSuffix(got, "é") {
		t.Errorf("cut = %d runes, %q", len([]rune(got)), got)
	}
	// the boundary rune is kept whole
	s = strings.Repeat("é", GenerationTailChars-1) + "z" + strings.Repeat("é", 100)
	got = GenerationTail(s)
	if len([]rune(got)) != GenerationTailChars || !strings.HasSuffix(got, "é") {
		t.Errorf("cut = %d runes", len([]rune(got)))
	}
}
