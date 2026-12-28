// Package forge is the squad's one way to the forge: forge-neutral verbs, one adapter per forge.
// It holds what every adapter shares: the verbs and their arguments, forge.json, the process
// runner, and the lock protocol (issue-claim, issue-take, issue-taken). It is the Go port of
// squad/forge.py; the adapters live in forge/github and forge/gitlab.
package forge

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/arbitration"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// Usage is the line printed after every usage error.
const Usage = usageLine + " (squad forge --help lists every verb)"

const usageLine = "usage: squad forge <verb> -R <owner>/<name> [args]"

// RepoMessage is the usage error of a repo that does not fit the forge.
const RepoMessage = "the repo must look like owner/name, got %s"

// HumanOwned is the label the owner puts on a topic taken out of the squad.
const HumanOwned = "factory:human-owned"

var (
	numberRe = regexp.MustCompile(`^[1-9][0-9]*$`)
	tagRe    = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	colorRe  = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
	commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hoursRe  = regexp.MustCompile(`^(?:0|[1-9][0-9]*)$`)
	reserved = []string{"owner:topic"}
)

// UsageError is a usage error: exit 2, nothing is called.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

func usagef(format string, a ...any) error { return &UsageError{fmt.Sprintf(format, a...)} }

// r is Python's repr() of a string, as the usage messages quote values.
func r(s string) string { return pyjson.Repr(s) }

// Args are the parsed arguments of one verb: positionals by name (n, kind, tag, run_id, name,
// parent, comment_id) and options by flag (--with, ...). Values are strings, []string (label
// lists), bool (flags) or int (--hours).
type Args map[string]any

// S is a string argument ("" when absent).
func (a Args) S(k string) string { s, _ := a[k].(string); return s }

// L is a label list argument (nil when absent).
func (a Args) L(k string) []string { l, _ := a[k].([]string); return l }

// B is a flag.
func (a Args) B(k string) bool { b, _ := a[k].(bool); return b }

// Has says whether the argument was given.
func (a Args) Has(k string) bool { _, ok := a[k]; return ok }

// N is the number positional as an int.
func (a Args) N() int { n, _ := strconv.Atoi(a.S("n")); return n }

type check func(string) (any, error)

func number(what string) check {
	return func(v string) (any, error) {
		if !numberRe.MatchString(v) {
			return nil, usagef("the %s must be a positive whole number without leading zeros, got %s", what, r(v))
		}
		return v, nil
	}
}

// IsLabel is forge.py's LABEL rule: non-empty, no whitespace (Python's \s), '"' or ','.
func IsLabel(v string) bool {
	if v == "" {
		return false
	}
	for _, c := range v {
		if c == '"' || c == ',' || pyjson.IsSpace(c) {
			return false
		}
	}
	return true
}

func labels(v string) (any, error) {
	names := strings.Split(v, ",")
	for _, n := range names {
		if !IsLabel(n) {
			return nil, usagef("labels must be comma-separated names, each non-empty, with no whitespace, '\"' or ',': got %s", r(v))
		}
	}
	return names, nil
}

func text(v string) (any, error) {
	if v == "" {
		return nil, usagef("an option value must not be empty")
	}
	return v, nil
}

func anyText(v string) (any, error) { return v, nil }

func tag(v string) (any, error) {
	if !tagRe.MatchString(v) {
		return nil, usagef("the tag must look like vX.Y.Z, got %s", r(v))
	}
	return v, nil
}

// IsCommit says whether v is a full commit SHA: 40 lowercase hexadecimal characters.
func IsCommit(v string) bool { return commitRe.MatchString(v) }

func matchHead(v string) (any, error) {
	if !IsCommit(v) {
		return nil, usagef("--match-head must be 40 lowercase hexadecimal characters, got %s", r(v))
	}
	return v, nil
}

func color(v string) (any, error) {
	if !colorRe.MatchString(v) {
		return nil, usagef("the colour must be 6 hexadecimal digits, got %s", r(v))
	}
	return v, nil
}

func labelName(v string) (any, error) {
	if !IsLabel(v) {
		return nil, usagef("a label name must be non-empty, with no whitespace, '\"' or ',': got %s", r(v))
	}
	return v, nil
}

func choice(allowed ...string) check {
	return func(v string) (any, error) {
		for _, a := range allowed {
			if v == a {
				return v, nil
			}
		}
		return nil, usagef("expected one of %s, got %s", strings.Join(allowed, ", "), r(v))
	}
}

func hours(v string) (any, error) {
	n, err := strconv.Atoi(v)
	if !hoursRe.MatchString(v) || err != nil || n > 168 {
		return nil, usagef("--hours must be a whole number from 0 to 168 without leading zeros, got %s", r(v))
	}
	return n, nil
}

// anyRole is a role of the squad, by its name without the squad's prefix.
var anyRole = choice("discovery", "po", "spec", "spec-review", "gatekeeper", "tests", "dev", "review", "release")

func criteria(v string) (any, error) {
	if _, ok := arbitration.Criteria(v); !ok {
		return nil, usagef("--criteria must be increasing whole numbers from 1 to 999, separated by a comma alone, got %s", r(v))
	}
	return v, nil
}

type positional struct {
	name  string
	check check
}

type option struct {
	name     string
	check    check // nil: a flag
	required bool
}

type verbSpec struct {
	pos  []positional
	opts []option
}

func opt(name string, c check, required bool) option { return option{name, c, required} }

var n = positional{"n", number("number")}

// Verbs is every verb, with its positionals and options (forge.py's VERBS).
var Verbs = map[string]verbSpec{
	"issue-next":        {nil, []option{opt("--with", labels, true), opt("--without", labels, true)}},
	"issue-count":       {nil, []option{opt("--with", labels, true), opt("--any", labels, true), opt("--without", labels, false)}},
	"issue-claim":       {[]positional{n}, []option{opt("--with", labels, true), opt("--any", labels, false), opt("--without", labels, false), opt("--lock", labelName, true)}},
	"issue-take":        {nil, []option{opt("--any", labels, true), opt("--without", labels, false), opt("--lock", labelName, true)}},
	"issue-taken":       {nil, []option{opt("--any", labels, true), opt("--without", labels, false), opt("--lock", labelName, true)}},
	"issue-list":        {nil, nil},
	"issue-search":      {nil, []option{opt("--label", labels, true), opt("--search", text, false)}},
	"issue-view":        {[]positional{n}, nil},
	"issue-deps":        {[]positional{n}, nil},
	"issue-owner-topic": {[]positional{n}, nil},
	"issue-labels":      {[]positional{n}, []option{opt("--remove", labels, false), opt("--add", labels, false)}},
	"issue-body":        {[]positional{n}, []option{opt("--body-file", text, true)}},
	"issue-close":       {[]positional{n}, []option{opt("--reason", choice("not-planned", "completed"), true)}},
	"cr-view":           {[]positional{n}, nil},
	"cr-diff":           {[]positional{n}, nil},
	"cr-checks":         {[]positional{n}, []option{opt("--watch", nil, false)}},
	"cr-ready":          {[]positional{n}, nil},
	"cr-merge": {[]positional{n}, []option{opt("--method", choice("merge", "rebase", "squash"), true),
		opt("--match-head", matchHead, true)}},
	"cr-create": {nil, []option{opt("--base", text, true), opt("--head", text, true), opt("--title", text, true),
		opt("--body-file", text, true), opt("--draft", nil, false)}},
	"release-create": {[]positional{{"tag", tag}}, []option{opt("--notes-file", text, true)}},
	"run-watch":      {[]positional{{"run_id", number("run id")}}, nil},
	"label-create":   {[]positional{{"name", labelName}}, []option{opt("--color", color, true), opt("--description", anyText, true)}},
	"comments":       {[]positional{{"kind", choice("issue", "pr")}, n}, nil},
	"issue-stale": {nil, []option{opt("--lock", labelName, true), opt("--hours", hours, true), opt("--inputs", labels, true),
		opt("--asked", labelName, true), opt("--go", labelName, true), opt("--no-go", labelName, true)}},
	"issue-locked-at": {[]positional{n}, []option{opt("--lock", labelName, true)}},
	"comment-create":  {[]positional{{"kind", choice("issue", "pr")}, n}, []option{opt("--body-file", text, true)}},
	"issue-create":    {nil, []option{opt("--title", text, true), opt("--body-file", text, true), opt("--label", labels, false)}},
	"cr-close":        {[]positional{n}, nil},
	"run-list":        {nil, []option{opt("--branch", text, false)}},
	"release-queue":   {nil, []option{opt("--steps", labels, true), opt("--without", labels, true)}},
	"issue-waiting":   {nil, []option{opt("--blocked", labelName, true), opt("--asked", labelName, true), opt("--lock", labelName, true)}},
	"split-check":     {[]positional{{"parent", number("number")}, {"comment_id", number("number")}}, nil},
	"issue-split":     {[]positional{{"parent", number("number")}}, nil},
	"issue-part":      {[]positional{n}, nil},

	"issue-arbitrations": {[]positional{n}, []option{opt("--rule", choice(arbitration.Disagreement, arbitration.DevAttempts), false),
		opt("--by", anyRole, false), opt("--against", anyRole, false), opt("--criteria", criteria, false)}},
	"issue-opened-by-owner": {[]positional{n}, nil},
	"cr-protected":          {[]positional{n}, []option{opt("--issue", number("issue number"), true), opt("--clone", text, true), opt("--declared", nil, false)}},
	"cr-declared-checks":    {[]positional{n}, []option{opt("--issue", number("issue number"), true), opt("--clone", text, true)}},
	"cr-update":             {[]positional{n}, []option{opt("--issue", number("issue number"), true), opt("--clone", text, true), opt("--base", text, true)}},
}

// Help is what `squad forge --help` prints: the usage line, then every verb with its arguments,
// read from Verbs.
func Help() string {
	names := make([]string, 0, len(Verbs))
	for name := range Verbs {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(usageLine + "\n\nVerbs:\n")
	for _, name := range names {
		b.WriteString("  " + name)
		for _, p := range Verbs[name].pos {
			b.WriteString(" <" + p.name + ">")
		}
		for _, o := range Verbs[name].opts {
			form := o.name
			if o.check != nil {
				form += " <value>"
			}
			if !o.required {
				form = "[" + form + "]"
			}
			b.WriteString(" " + form)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Contains says whether a list of names holds one name, exactly.
func Contains(list []string, s string) bool { return contains(list, s) }

// casefold is Python's str.casefold(), close enough for label names.
func casefold(s string) string { return strings.ToLower(strings.ReplaceAll(s, "ß", "ss")) }

// Casefold is Python's str.casefold() of a label name.
func Casefold(s string) string { return casefold(s) }

// Parse reads argv (without the program): the verb, the repo and the arguments.
func Parse(argv []string) (string, string, Args, error) {
	if len(argv) == 0 {
		return "", "", nil, usagef("no verb given")
	}
	verb := argv[0]
	spec, ok := Verbs[verb]
	if !ok {
		return "", "", nil, usagef("unknown verb %s", r(verb))
	}
	if len(argv) < 3 || argv[1] != "-R" {
		return "", "", nil, usagef("-R <owner>/<name> must come right after the verb")
	}
	repo := argv[2]
	bad := strings.HasPrefix(repo, "-") || !strings.Contains(repo, "/")
	for _, p := range strings.Split(repo, "/") {
		if p == "." || p == ".." {
			bad = true
		}
	}
	if bad || !pyWordRepo(repo) {
		return "", "", nil, usagef(RepoMessage, r(repo))
	}
	rest := argv[3:]
	a := Args{}
	for _, p := range spec.pos {
		if len(rest) == 0 || strings.HasPrefix(rest[0], "-") {
			return "", "", nil, usagef("%s: missing <%s>", verb, p.name)
		}
		v, err := p.check(rest[0])
		if err != nil {
			return "", "", nil, err
		}
		a[p.name] = v
		rest = rest[1:]
	}
	find := func(name string) (option, bool) {
		for _, o := range spec.opts {
			if o.name == name {
				return o, true
			}
		}
		return option{}, false
	}
	for len(rest) > 0 {
		name := rest[0]
		rest = rest[1:]
		o, ok := find(name)
		if !ok {
			return "", "", nil, usagef("%s: unexpected argument %s", verb, r(name))
		}
		if a.Has(name) {
			return "", "", nil, usagef("%s: %s given twice", verb, name)
		}
		if o.check == nil {
			a[name] = true
			continue
		}
		if len(rest) == 0 {
			return "", "", nil, usagef("%s: %s needs a value", verb, name)
		}
		v := rest[0]
		rest = rest[1:]
		if strings.HasPrefix(v, "-") {
			return "", "", nil, usagef("%s: the value of %s must not start with '-', got %s", verb, name, r(v))
		}
		val, err := o.check(v)
		if err != nil {
			return "", "", nil, err
		}
		a[name] = val
	}
	for _, o := range spec.opts {
		if o.required && !a.Has(o.name) {
			return "", "", nil, usagef("%s: %s is required", verb, o.name)
		}
	}
	if verb == "issue-labels" && !a.Has("--add") && !a.Has("--remove") {
		return "", "", nil, usagef("issue-labels: give --add, --remove or both")
	}
	if given := len(a) - len(spec.pos); verb == "issue-arbitrations" && given != 0 && given != len(spec.opts) {
		return "", "", nil, usagef("issue-arbitrations: give --rule, --by, --against and --criteria together, or none")
	}
	// Every path that adds a label: issue-labels --add, and the --lock of the lock verbs.
	var added []string
	if verb == "issue-labels" {
		added = a.L("--add")
	}
	if verb == "issue-claim" || verb == "issue-take" || verb == "issue-taken" {
		added = []string{a.S("--lock")}
	}
	for _, name := range added {
		if contains(reserved, casefold(name)) {
			return "", "", nil, usagef("%s: the label %s (owner:topic) is reserved for the owner, who adds it by hand", verb, r(name))
		}
	}
	changed := append(append([]string(nil), added...), func() []string {
		if verb == "issue-labels" {
			return a.L("--remove")
		}
		return nil
	}()...)
	for _, name := range changed {
		if casefold(name) == HumanOwned {
			return "", "", nil, usagef("%s: the label %s (%s) is reserved for the owner, who adds and removes it by hand", verb, r(name), HumanOwned)
		}
	}
	if verb == "issue-take" || verb == "issue-taken" {
		lock := a.S("--lock")
		for _, o := range []string{"--any", "--without"} {
			if contains(a.L(o), lock) {
				return "", "", nil, usagef("%s: the --lock label %s must not be in %s", verb, lock, o)
			}
		}
	}
	if verb == "issue-stale" {
		lock := a.S("--lock")
		if contains(a.L("--inputs"), lock) {
			return "", "", nil, usagef("%s: the --lock label %s must not be in --inputs", verb, lock)
		}
		for _, o := range []string{"--asked", "--go", "--no-go"} {
			if a.S(o) == lock {
				return "", "", nil, usagef("%s: the --lock label %s must not be the %s label", verb, lock, o)
			}
		}
	}
	return verb, repo, a, nil
}

// pyWordRepo checks the repo with Python's \w (Unicode letters and digits, not only ASCII).
func pyWordRepo(repo string) bool {
	for _, part := range strings.Split(repo, "/") {
		if part == "" {
			return false
		}
		for _, c := range part {
			if !(pyjson.IsWord(c) || c == '.' || c == '-') {
				return false
			}
		}
	}
	return true
}
