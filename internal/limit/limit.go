// Package limit recognizes that a worker stopped on its subscription's usage
// limit and reads from the message when the limit resets. It does no I/O.
package limit

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// codexPhrase is what codex's usage limit message says, lower-cased.
const codexPhrase = "hit your usage limit"

// CodexScreen returns codex's usage limit message when it is the last message
// on screen: the last paragraph that starts with `■` at column 0, followed by
// no other output and by at most one `›` line, the input box. msg is that
// paragraph joined into one line. Codex indents model text under `•`, so a
// quoted message never puts `■` in column 0.
func CodexScreen(screen string) (msg string, ok bool) {
	lines := strings.Split(screen, "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "■") {
			start = i
		}
	}
	if start < 0 {
		return "", false
	}
	end := start
	var paragraph []string
	for ; end < len(lines) && strings.TrimSpace(lines[end]) != ""; end++ {
		paragraph = append(paragraph, strings.TrimSpace(lines[end]))
	}
	msg = strings.Join(paragraph, " ")
	if !strings.Contains(strings.ToLower(msg), codexPhrase) {
		return "", false
	}
	inputs := 0
	for _, l := range lines[end:] {
		switch {
		case strings.HasPrefix(l, "›"):
			inputs++
		case strings.HasPrefix(l, "•"), strings.HasPrefix(l, "▸"):
			return "", false
		}
	}
	if inputs > 1 {
		return "", false
	}
	return msg, true
}

// ClaudeFailure reports whether the error type and the last message of a
// claude StopFailure hook say that the turn ended on a usage limit.
func ClaudeFailure(errorType, message string) bool {
	return errorType == "rate_limit" &&
		(strings.HasPrefix(message, "You've hit your") || strings.HasPrefix(message, "You’ve hit your")) &&
		strings.Contains(message, "limit")
}

var (
	// resetMarker introduces the reset time: codex's and claude's wording.
	resetMarker = regexp.MustCompile(`(?i)try again at |resets `)
	zoneSuffix  = regexp.MustCompile(`\s*\(([A-Za-z0-9_+/-]+)\)$`)
	// resetWhen is an optional date (month, day, optional year), an optional
	// "at" or comma, and a time of day on the 12-hour clock.
	resetWhen = regexp.MustCompile(`^(?:(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]* (\d{1,2})(?:st|nd|rd|th)?(?:, (\d{4}))?(?:,| at)? )?(\d{1,2})(?::(\d{2}))? ?([AaPp])[Mm]$`)
)

// justPassed is how far before `after` a reset without a full date may lie and
// still count as the one that has just passed.
const justPassed = 30 * time.Minute

// ResetTime reads when the limit resets from a limit message. The time is read
// in the zone the message names, else in local. A time of day alone means its
// first occurrence not earlier than 30 minutes before after, a date without a
// year likewise. dated reports that the message carried a date; ok is false
// when the message has no readable reset time.
func ResetTime(msg string, after time.Time, local *time.Location) (at time.Time, dated, ok bool) {
	markers := resetMarker.FindAllStringIndex(msg, -1)
	if markers == nil {
		return time.Time{}, false, false
	}
	text := msg[markers[len(markers)-1][1]:]
	text = strings.TrimSuffix(strings.TrimSpace(text), ".")
	loc := local
	if m := zoneSuffix.FindStringSubmatch(text); m != nil {
		text = strings.TrimSuffix(strings.TrimSuffix(text, m[0]), ".")
		if named, err := time.LoadLocation(m[1]); err == nil {
			loc = named
		}
	}
	m := resetWhen.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}, false, false
	}
	month, day, year := m[1], atoi(m[2]), atoi(m[3])
	hour, minute := atoi(m[4]), atoi(m[5])
	if hour < 1 || hour > 12 || minute > 59 {
		return time.Time{}, false, false
	}
	hour %= 12
	if m[6] == "p" || m[6] == "P" {
		hour += 12
	}
	earliest := after.Add(-justPassed).In(loc)
	if month == "" {
		y, mon, d := earliest.Date()
		at = time.Date(y, mon, d, hour, minute, 0, 0, loc)
		if at.Before(earliest) {
			at = time.Date(y, mon, d+1, hour, minute, 0, 0, loc)
		}
		return at, false, true
	}
	mon := monthOf(month)
	given := year != 0
	if !given {
		year = earliest.Year()
	}
	at = time.Date(year, mon, day, hour, minute, 0, 0, loc)
	if !given && at.Before(earliest) {
		at = time.Date(year+1, mon, day, hour, minute, 0, 0, loc)
	}
	if at.Month() != mon || at.Day() != day {
		return time.Time{}, false, false // no such day
	}
	return at, true, true
}

// atoi reads a group of digits the pattern matched; an empty group is 0.
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// monthOf maps the three-letter name the pattern matched.
func monthOf(name string) time.Month {
	for m := time.January; m <= time.December; m++ {
		if strings.HasPrefix(m.String(), name) {
			return m
		}
	}
	return 0
}
