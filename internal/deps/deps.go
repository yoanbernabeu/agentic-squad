// Package deps reads `Depends on #n` lines: the forge-neutral part of squad/deps.py.
//
// A line counts when, after at most 3 spaces and an optional `- ` or `* `, it starts with
// `depends on` (case ignored), an optional `:`, then references `#<n>` separated by whitespace,
// `,` and/or `and`. Fenced code blocks, quotes, indented code and HTML comments are ignored.
package deps

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

var (
	prefix = regexp.MustCompile(`^(?i) {0,3}(?:[-*] )?depends on`)
	fence  = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

// Fence matches a line that opens (or closes) a code fence: the fence's text and the end of
// the match, or ok false.
func Fence(line string) (string, int, bool) {
	m := fence.FindStringSubmatchIndex(line)
	if m == nil {
		return "", 0, false
	}
	return line[m[2]:m[3]], m[1], true
}

func runeAt(s string, i int) rune {
	if i >= len(s) {
		return -1
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return r
}

func runeBefore(s string, i int) rune {
	if i <= 0 {
		return -1
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r
}

func word(r rune) bool { return r >= 0 && pyjson.IsWord(r) }

// sep matches (?:\s|,|\band\b)+ (case ignored) at pos: the end, or -1.
func sep(line string, pos int) int {
	start := pos
	for pos < len(line) {
		r, w := utf8.DecodeRuneInString(line[pos:])
		if pyjson.IsSpace(r) || r == ',' {
			pos += w
			continue
		}
		if pos+3 <= len(line) && strings.EqualFold(line[pos:pos+3], "and") &&
			!word(runeBefore(line, pos)) && !word(runeAt(line, pos+3)) {
			pos += 3
			continue
		}
		break
	}
	if pos == start {
		return -1
	}
	return pos
}

func asciiWord(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// ref matches #([1-9][0-9]*)(?![A-Za-z0-9_]) at pos: the number and the end, or ok false.
func ref(line string, pos int) (int, int, bool) {
	if pos >= len(line) || line[pos] != '#' || pos+1 >= len(line) || line[pos+1] < '1' || line[pos+1] > '9' {
		return 0, 0, false
	}
	end := pos + 2
	for end < len(line) && line[end] >= '0' && line[end] <= '9' {
		end++
	}
	if end < len(line) && asciiWord(line[end]) {
		return 0, 0, false // backtracking leaves a digit or a letter right after: no match
	}
	n, err := strconv.Atoi(line[pos+1 : end])
	if err != nil {
		return 0, 0, false
	}
	return n, end, true
}

// Refs returns the numbers of one `Depends on` line, or none.
func Refs(line string) []int {
	m := prefix.FindStringIndex(line)
	if m == nil {
		return nil
	}
	pos := m[1]
	if r := runeAt(line, pos); r != ':' && !(r >= 0 && pyjson.IsSpace(r)) {
		return nil // (?=[\s:])
	}
	for pos < len(line) {
		r, w := utf8.DecodeRuneInString(line[pos:])
		if !pyjson.IsSpace(r) {
			break
		}
		pos += w
	}
	if pos < len(line) && line[pos] == ':' {
		pos++
	}
	var found []int
	first := true
	for {
		if e := sep(line, pos); e >= 0 {
			pos = e
		} else if !first {
			break
		}
		n, end, ok := ref(line, pos)
		if !ok {
			break
		}
		found = append(found, n)
		pos, first = end, false
	}
	return found
}

// Numbers returns every number named by a `Depends on` line of one text (code and HTML
// comments skipped).
func Numbers(text string) []int {
	var found []int
	open := ""
	inComment := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if inComment {
			if strings.Contains(line, "-->") {
				inComment = false
			}
			continue
		}
		if open != "" {
			if f, end, ok := Fence(line); ok && f[0] == open[0] && len(f) >= len(open) && pyjson.Strip(line[end:]) == "" {
				open = ""
			}
			continue
		}
		if f, _, ok := Fence(line); ok {
			open = f
			continue
		}
		if start := strings.Index(line, "<!--"); start >= 0 {
			if !strings.Contains(line[start+4:], "-->") {
				inComment = true
			}
			continue
		}
		found = append(found, Refs(line)...)
	}
	return found
}

// Parse returns the sorted distinct numbers from the body (when trusted) and the trusted
// comments' bodies.
func Parse(body string, bodyTrusted bool, comments []string) []int {
	set := map[int]bool{}
	if bodyTrusted {
		for _, n := range Numbers(body) {
			set[n] = true
		}
	}
	for _, c := range comments {
		for _, n := range Numbers(c) {
			set[n] = true
		}
	}
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}
