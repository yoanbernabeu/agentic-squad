package forge

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// What tells an issue a bot opened from one the owner opened (#114): with the owner's token, the
// forge shows the owner as the author of both. The helper leaves a mark in the body of every
// issue it opens, and issue-body never loses it.
const (
	openedMark = "<!-- factory:opened-by-bot -->"
	openedName = "factory:opened-by-bot"
	partMark   = "<!-- factory:part parent=" // the pieces issue-split creates
)

// Marked says whether a body carries a mark of the bots, anywhere: a quote or a code block counts.
func Marked(body string) bool {
	return strings.Contains(body, openedName) || strings.Contains(body, partMark)
}

// Mark is the text with the mark on its last line, or the text as it is when it carries one.
func Mark(text string) string {
	if Marked(text) {
		return text
	}
	if text = strings.TrimRight(text, "\r\n"); text != "" {
		text += "\n\n"
	}
	return text + openedMark + "\n"
}

// ReadText is the content of a text file given to a verb.
func ReadText(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s: %s", path, Strerror(err))
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("%s is not UTF-8", path)
	}
	return string(raw), nil
}

// SinceFile is the file of the squad's home that says when decide_on_spec was turned on: one line
// the render writes. An issue opened before may be a bot's without a mark.
const SinceFile = "decide-on-spec-since"

const sinceLayout = "2006-01-02T15:04:05Z"

// SinceText is the content of SinceFile for a time.
func SinceText(t time.Time) string { return t.UTC().Format(sinceLayout) + "\n" }

// ParseSince reads the content of SinceFile; ok is false when it is not exactly in its format.
func ParseSince(text string) (time.Time, bool) {
	t, err := time.Parse(sinceLayout, strings.TrimSuffix(text, "\n"))
	return t, err == nil && strings.TrimSuffix(SinceText(t), "\n") == strings.TrimSuffix(text, "\n")
}

// Since reads SinceFile in the squad's home.
func (e *Env) Since() (time.Time, error) {
	path := filepath.Join(e.Home, SinceFile)
	raw, err := os.ReadFile(path)
	if err == nil {
		if t, ok := ParseSince(string(raw)); ok {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%s cannot be read: render the squad again (render.sh)", path)
}

var createdRe = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})$`)

// ParseCreated reads a forge's created_at, with its fraction and offset.
func ParseCreated(v string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, v)
	return t, err == nil && createdRe.MatchString(v)
}

// NotOwnersOwn is why an issue the owner is the author of does not count as opened by the owner
// ("" when it does): a bot's mark in its body, or a creation not later than since.
func NotOwnersOwn(n, body string, created, since time.Time) string {
	if Marked(body) {
		return "#" + n + " was opened by a bot of the squad (its body carries a factory: mark)"
	}
	if !created.After(since) {
		return "#" + n + " was opened before decide_on_spec was turned on (" + strings.TrimSpace(SinceText(since)) + ")"
	}
	return ""
}
