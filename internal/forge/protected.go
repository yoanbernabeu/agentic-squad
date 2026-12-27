package forge

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// cr-protected (#116): are the protected files a spec declares in the branch as declared, and is the
// guard red for them only? It reads the PR, the owner's Go and the checks on the forge, everything
// else with git in the clone, where it only fetches. Exit codes: 0 with an answer on stdout, 5 a
// refusal, 1 anything that cannot be read. Every doubt is 1 or 5: release merges on `planned`.
//
// The lanes are factory-guard's (templates/.github/workflows/factory-guard.yml): keep the two in
// step. TestCrProtectedHoldsTheGuardsLanes runs both on the same branches.

// Change is what cr-protected reads of a PR.
type Change struct {
	Open, SameRepo     bool // SameRepo: the branch is in this repo, not in a fork
	Branch, Base, Head string
}

// The states of a Check. Any other state is one that is not over.
const (
	CheckPassed    = "passed"
	CheckFailed    = "failed"
	CheckCancelled = "cancelled"
	CheckSkipped   = "skipped"
)

// Check is one check of a PR's head.
type Check struct {
	Name, State string
	Guard       bool // it is factory-guard's own check
}

// ProtectedForge is what cr-protected needs of a forge.
type ProtectedForge interface {
	Change(e *Env, repo, n string) (Change, error)
	// ChangeChecks is the checks of the PR as it was read, never empty: an error when the PR
	// changed since, or when a check cannot be told.
	ChangeChecks(e *Env, repo, n string, was Change) ([]Check, error)
	GuardName() string
}

// refusal is an exit 5: one reason per line.
type refusal []string

func (r refusal) Error() string { return strings.Join(r, "; ") }

func (r *refusal) add(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	if !contains(*r, s) {
		*r = append(*r, s)
	}
}

// Protected is the cr-protected verb. lastGo is the blob of the latest trusted factory:protected-go
// line of the issue ("" when there is none).
func Protected(e *Env, f ProtectedForge, repo string, a Args, lastGo func() (string, error)) int {
	out, err := protected(e, f, repo, a, lastGo)
	return answer(e, "cr-protected", out, err)
}

// answer prints what a verb found, or why it refuses or cannot tell: the exit code.
func answer(e *Env, verb, out string, err error) int {
	switch x := err.(type) {
	case nil:
		e.Outf("%s", out)
		return 0
	case refusal:
		e.Outf("%s", out) // cr-update's `back` line; the others say nothing
		for _, reason := range x {
			e.Errf("forge: %s: refused: %s\n", verb, reason)
		}
		return 5
	}
	e.Errf("forge: %s: %s\n", verb, pyjson.OneLine(err.Error()))
	return 1
}

// topicSpec is a topic's PR and its spec, as the clone holds them once fetched.
type topicSpec struct {
	g              gitClone
	pr             Change
	base           string // the base branch's tip
	atBase, atHead map[string]entry
	paths          *pyyaml.Map // of the base branch's profile
	specs          string      // the specs folder
	path           string
	blob, text     string
}

// readTopic checks the PR of --issue, fetches it in --clone and finds its spec.
func readTopic(e *Env, f ProtectedForge, repo string, a Args) (t topicSpec, err error) {
	n, topic := a.S("n"), a.S("--issue")
	if t.pr, err = f.Change(e, repo, n); err != nil {
		return t, fmt.Errorf("could not read #%s: %w", n, err)
	}
	if !t.pr.Open || !t.pr.SameRepo || !strings.HasPrefix(t.pr.Branch, "factory/"+topic+"-") {
		return t, refusal{"not an open PR of this repo on a factory/" + topic + "- branch"}
	}
	t.g = gitClone{e: e, dir: a.S("--clone")}
	if t.base, err = t.g.fetch(t.pr); err != nil {
		return t, err
	}
	if t.atBase, err = t.g.tree(t.base); err != nil {
		return t, err
	}
	if t.atHead, err = t.g.tree(t.pr.Head); err != nil {
		return t, err
	}
	if t.paths, err = t.g.profile(t.atBase); err != nil {
		return t, err
	}
	if t.specs, err = lanePrefix(t.paths, "specs", "specs/"); err != nil {
		return t, err
	}
	if t.path, err = findSpec(t.atHead, t.specs, topic); err != nil {
		return t, err
	}
	t.blob = t.atHead[t.path].id
	t.text, err = t.g.run("cat-file", "blob", t.blob)
	return t, err
}

func protected(e *Env, f ProtectedForge, repo string, a Args, lastGo func() (string, error)) (string, error) {
	t, err := readTopic(e, f, repo, a)
	if err != nil {
		return "", err
	}
	n, topic, g, pr, paths, blob := a.S("n"), a.S("--issue"), t.g, t.pr, t.paths, t.blob
	files, badLine := readDeclaration(t.text)
	if badLine > 0 {
		return "", refusal{fmt.Sprintf(`the "Protected files" section cannot be read at line %d`, badLine)}
	}
	if len(files) == 0 {
		return "none\n", nil
	}
	guarded, err := protectedPrefixes(paths)
	if err != nil {
		return "", err
	}
	if bad := checkDeclaration(files, guarded); len(bad) > 0 {
		return "", bad
	}
	if a.B("--declared") {
		out := "declared " + blob + "\n"
		for _, d := range files {
			if d.isCopy {
				out += "- `" + d.path + "`: copy of `" + d.source + "`\n"
			} else {
				out += fmt.Sprintf("- `%s`: the content written in the spec (%d lines)\n", d.path, d.last-d.first+1)
			}
		}
		return out, nil
	}

	given, err := lastGo()
	if err != nil {
		return "", err
	}
	if given != blob {
		return "", refusal{"no Go on the declared files of this spec"}
	}
	tests, err := testsLane(paths)
	if err != nil {
		return "", err
	}
	planned, err := g.plannedCommits(t.base, pr.Head, files, lanes{t.specs, guarded, tests})
	if err != nil {
		return "", err
	}
	right, bad := compare(files, t.atBase, t.atHead)
	if len(bad) > 0 {
		return "", bad
	}
	if !right {
		return pushCommand(files, pr, t.path, topic)
	}
	checks, err := f.ChangeChecks(e, repo, n, pr)
	if err != nil {
		return "", fmt.Errorf("could not read the checks of #%s: %w", n, err)
	}
	if len(checks) == 0 {
		return "", fmt.Errorf("no check on #%s", n)
	}
	return verdict(checks, files, planned, pr.Head, f.GuardName()), nil
}

// verdict is the answer when every declared file is right. planned holds, for each path, the
// planned commits that changed it.
func verdict(checks []Check, files []declared, planned map[string][]string, head, guard string) string {
	red, waiting, guardRed := "", false, false
	for _, c := range checks {
		switch c.State {
		case CheckPassed, CheckSkipped:
		case CheckFailed, CheckCancelled:
			if c.Guard && c.State == CheckFailed && len(planned) > 0 {
				guardRed = true
			} else {
				red += "- `" + strings.ReplaceAll(shown(c.Name), "`", "'") + "`\n"
			}
		default:
			waiting = true
		}
	}
	switch {
	case red != "":
		return "red " + head + "\n" + red
	case waiting:
		return "waiting " + head + "\n"
	case !guardRed:
		return "green " + head + "\n"
	}
	out := "planned " + head + "\n"
	for _, d := range files {
		if by := planned[d.path]; len(by) > 0 {
			out += "- `" + guard + "` is red for `" + d.path + "` (commit `" + strings.Join(by, "`, `") + "`)\n"
		}
	}
	return out
}

// shown is a text of the PR on one line: a character that does not print is escaped.
func shown(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c == utf8.RuneError || !unicode.IsPrint(c) {
			b.WriteString(strings.Trim(strconv.QuoteRuneToASCII(c), "'"))
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// --- The declaration ------------------------------------------------------------------------

// declared is one entry of the spec's "Protected files" section: a copy of source, or text, the
// lines first to last of the spec. mode is the one it must have, once compared.
type declared struct {
	path        string
	isCopy      bool
	source      string
	text        string
	first, last int
	mode        string
}

var (
	fenceRe   = regexp.MustCompile("^`{3,}$")
	copyRe    = regexp.MustCompile("^- `([^`\r]*)` is a copy of `([^`\r]*)`$")
	contentRe = regexp.MustCompile("^- `([^`\r]*)` has exactly this content:$")
	plainRe   = regexp.MustCompile(`^[A-Za-z0-9._/@+-]+$`)
)

// readDeclaration reads the section "Protected files" of a spec: its entries (none for `None` or no
// section), or the line that cannot be read.
func readDeclaration(text string) (files []declared, badLine int) {
	lines := strings.Split(text, "\n")
	seen, inside, none, fence := 0, false, false, ""
	for i := 0; i < len(lines); i++ {
		l, at := lines[i], i+1
		switch {
		case fence != "": // in a block of another section
			if l == fence {
				fence = ""
			}
		case l == "## Protected files":
			if seen > 0 {
				return nil, at
			}
			seen, inside = at, true
		case strings.HasPrefix(l, "## "):
			inside = false
		case !inside:
			if fenceRe.MatchString(l) {
				fence = l
			}
		case strings.Trim(l, " \t") == "":
		case none:
			return nil, at
		case l == "None":
			if len(files) > 0 {
				return nil, at
			}
			none = true
		default:
			if m := copyRe.FindStringSubmatch(l); m != nil {
				files = append(files, declared{path: m[1], isCopy: true, source: m[2]})
				continue
			}
			m := contentRe.FindStringSubmatch(l)
			if m == nil {
				return nil, at
			}
			if i++; i == len(lines) || !fenceRe.MatchString(lines[i]) {
				return nil, at
			}
			end := i + 1
			for ; end < len(lines) && lines[end] != lines[i]; end++ {
				if strings.Contains(lines[end], "\r") {
					return nil, end + 1
				}
			}
			if end == len(lines) || end == i+1 {
				return nil, i + 1
			}
			files = append(files, declared{path: m[1], text: strings.Join(lines[i+1:end], "\n") + "\n", first: i + 2, last: end})
			i = end
		}
	}
	if seen > 0 && !none && len(files) == 0 {
		return nil, seen // an empty section says nothing
	}
	return files, 0
}

// plainPath says whether p can be named in the owner's command: a relative path of plain
// characters, which neither a shell nor git reads as anything else.
func plainPath(p string) bool {
	if !plainRe.MatchString(p) || p[0] == '-' {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") {
			return false
		}
	}
	return true
}

func hasPrefix(p string, prefixes []string) bool {
	for _, x := range prefixes {
		if strings.HasPrefix(p, x) {
			return true
		}
	}
	return false
}

// checkDeclaration is what is wrong with the entries, one line per problem.
func checkDeclaration(files []declared, guarded []string) refusal {
	var bad refusal
	count := map[string]int{}
	for _, d := range files {
		count[d.path]++
	}
	for _, d := range files {
		switch {
		case !plainPath(d.path):
			bad.add("%s: not a plain file path", shown(d.path))
		case strings.EqualFold(d.path, ".factory/policy.yaml") || strings.EqualFold(d.path, profilePath):
			bad.add("%s: the owner changes this file, no spec may declare it", d.path)
		case !hasPrefix(d.path, guarded):
			bad.add("%s: not a protected path", d.path)
		case count[d.path] > 1:
			bad.add("%s: declared twice", d.path)
		}
		if d.isCopy && !plainPath(d.source) {
			bad.add("%s: not a plain file path", shown(d.source))
		} else if d.isCopy && count[d.source] > 0 {
			bad.add("%s: a source cannot be a declared file", d.source)
		}
	}
	return bad
}

// --- The lanes ------------------------------------------------------------------------------

const profilePath = ".factory/project.yaml"

// lanes are the guard's: two prefixes, or more, and the tests lane.
type lanes struct {
	specs   string
	guarded []string
	tests   func(string) bool
}

// out says whether a commit of this role leaves its lane by changing p.
func (l lanes) out(role, p string) bool {
	switch role {
	case "spec":
		return !strings.HasPrefix(p, l.specs)
	case "tests":
		return !l.tests(p)
	}
	return strings.HasPrefix(p, l.specs) || hasPrefix(p, l.guarded) || l.tests(p)
}

// prefixText is a path prefix of the profile. What the guard's shell would read in another way (a
// control character, `|` or a backslash) is refused, as is anything but text.
func prefixText(v any, what string) (string, error) {
	s, ok := v.(string)
	if !ok || strings.ContainsAny(s, "|\\") || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("cannot read %s in the base branch's %s", what, profilePath)
	}
	return s, nil
}

// lanePrefix is a folder of the profile; absent or empty, the guard's default.
func lanePrefix(paths *pyyaml.Map, key, def string) (string, error) {
	v := paths.Get(key)
	if v == nil {
		return def, nil
	}
	s, err := prefixText(v, "paths."+key)
	if s == "" {
		s = def
	}
	return s, err
}

func protectedPrefixes(paths *pyyaml.Map) ([]string, error) {
	const what = "paths.protected"
	v := paths.Get("protected")
	if v == nil {
		return []string{".github/", ".factory/"}, nil
	}
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		s, err := prefixText(x, what)
		if err != nil {
			return nil, err
		}
		if s != "" {
			out = append(out, s)
		}
	}
	// The guard reads an empty item, or an empty list, as every path.
	if len(out) == 0 || len(out) != len(list) {
		return nil, fmt.Errorf("cannot read %s in the base branch's %s: it must be a list of paths", what, profilePath)
	}
	return out, nil
}

func testsLane(paths *pyyaml.Map) (func(string) bool, error) {
	list, ok := paths.Get("tests").([]any)
	if !ok {
		prefix, err := lanePrefix(paths, "tests", "tests/")
		return func(p string) bool { return strings.HasPrefix(p, prefix) }, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("paths.tests is an empty list in the base branch's %s", profilePath)
	}
	var all []*regexp.Regexp
	for _, g := range list {
		if why := PatternProblem(g); why != "" {
			return nil, fmt.Errorf("paths.tests has a pattern factory-guard cannot use in the base branch's %s: %s", profilePath, why)
		}
		re, err := regexp.Compile(globRegexp(asBytes(g.(string))))
		if err != nil {
			return nil, err
		}
		all = append(all, re)
	}
	return func(p string) bool {
		for _, re := range all {
			if re.MatchString(asBytes(p)) {
				return true
			}
		}
		return false
	}, nil
}

// asBytes gives each byte its own character: the guard matches paths byte for byte.
func asBytes(s string) string {
	out := make([]rune, len(s))
	for i := range out {
		out[i] = rune(s[i])
	}
	return string(out)
}

// globRegexp is the guard's glob_re: a pattern of paths.tests as a regexp on the whole path.
func globRegexp(g string) string {
	under := ""
	if strings.HasSuffix(g, "/") {
		g, under = g[:len(g)-1], "/.*"
	}
	segs := strings.Split(g, "/")
	out := ""
	for i, seg := range segs {
		last := i == len(segs)-1
		switch {
		case seg == "**" && last:
			out += ".*"
			continue
		case seg == "**":
			out += "(.*/)?"
			continue
		}
		out += strings.NewReplacer(`\*`, "[^/]*", `\?`, "[^/]").Replace(regexp.QuoteMeta(seg))
		if !last {
			out += "/"
		}
	}
	return `(?s)\A` + out + under + `\z`
}

// PatternProblem says why factory-guard cannot use g as a pattern of paths.tests, or "".
func PatternProblem(g any) string {
	s, ok := g.(string)
	switch {
	case !ok:
		return "it is not text"
	case s == "":
		return "it is empty"
	case strings.HasPrefix(s, "/"):
		return "it starts with /"
	case strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0:
		return "it holds a control character"
	case strings.ContainsAny(s, "[]{}\\"):
		return "it holds [ ] { } or \\ (only * ? and ** are special)"
	case strings.Trim(s, "*?/") == "":
		return "it matches every path: it needs a character other than * ? and /"
	}
	segs := strings.Split(strings.TrimSuffix(s, "/"), "/")
	for _, x := range segs {
		if x == "" {
			return "it has an empty folder name (//)"
		}
	}
	for _, x := range segs {
		if strings.Contains(x, "**") && x != "**" {
			return "** must be a whole folder name, as in **/x or x/**"
		}
	}
	return ""
}

// --- What git says --------------------------------------------------------------------------

// gitClone runs git in the clone. Its messages are kept for the error, never printed as they come.
type gitClone struct {
	e       *Env
	dir     string
	noHooks bool // no hook of the clone runs, whatever the command
}

func (g gitClone) run(args ...string) (string, error) {
	out, _, err := g.ask(false, args...)
	return out, err
}

// ask is run for a command that may answer no: with orOne, exit 1 is an answer and not an error.
func (g gitClone) ask(orOne bool, args ...string) (out string, yes bool, err error) {
	var errb bytes.Buffer
	argv := []string{"git", "-C", g.dir, "--no-replace-objects", "-c", "log.showSignature=false", "-c", "trailer.separators=:"}
	if g.noHooks {
		argv = append(argv, "-c", "core.hooksPath=/dev/null")
	}
	raw, rc, err := g.e.Output(append(argv, args...), nil, &errb)
	if err != nil {
		return "", false, fmt.Errorf("could not run git: %s", Strerror(err))
	}
	if rc != 0 && !(orOne && rc == 1) {
		return "", false, fmt.Errorf("git %s exited with code %d: %.300s", args[0], rc, pyjson.OneLine(errb.String()))
	}
	return string(raw), rc == 0, nil
}

// records splits what git printed with -z; every record must be whole.
func records(out string) ([]string, error) {
	if out == "" {
		return nil, nil
	}
	if !strings.HasSuffix(out, "\x00") {
		return nil, fmt.Errorf("unexpected answer: git's output is cut")
	}
	return strings.Split(out[:len(out)-1], "\x00"), nil
}

// fetch fetches the PR's branch and its base branch, and nothing else: the base's tip. The branch
// must be at the PR's head.
func (g gitClone) fetch(pr Change) (string, error) {
	branch, base := "refs/heads/"+pr.Branch, "refs/heads/"+pr.Base
	for _, ref := range []string{branch, base} { // no refspec, no pattern
		if _, err := g.run("check-ref-format", ref); err != nil {
			return "", fmt.Errorf("the forge gave a branch git refuses: %w", err)
		}
	}
	out, err := g.run("ls-remote", "origin", branch, base)
	if err != nil {
		return "", err
	}
	tip := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if id, ref, ok := strings.Cut(l, "\t"); ok {
			tip[ref] = id
		}
	}
	for _, ref := range []string{branch, base} {
		if !IsCommit(tip[ref]) {
			return "", fmt.Errorf("origin has no branch %s", shown(ref))
		}
	}
	if tip[branch] != pr.Head {
		return "", fmt.Errorf("the branch is at %s, not at the PR's head %s", tip[branch], pr.Head)
	}
	if _, err := g.run("fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--refmap=", "origin", branch, base); err != nil {
		return "", err
	}
	for _, ref := range []string{branch, base} {
		if kind, err := g.run("cat-file", "-t", tip[ref]); err != nil || kind != "commit\n" {
			return "", fmt.Errorf("the clone has no commit %s", tip[ref])
		}
	}
	return tip[base], nil
}

type entry struct{ mode, id string }

const folderMode = "040000"

func (x entry) regular() bool { return x.mode == "100644" || x.mode == "100755" }

// tree is every path of a commit, folders included.
func (g gitClone) tree(commit string) (map[string]entry, error) {
	out, err := g.run("ls-tree", "-r", "-t", "-z", "--full-tree", commit)
	if err != nil {
		return nil, err
	}
	list, err := records(out)
	if err != nil {
		return nil, err
	}
	all := make(map[string]entry, len(list))
	for _, x := range list {
		info, p, ok := strings.Cut(x, "\t")
		f := strings.Split(info, " ")
		if !ok || len(f) != 3 || !IsCommit(f[2]) {
			return nil, fmt.Errorf("unexpected answer: git ls-tree")
		}
		all[p] = entry{f[0], f[2]}
	}
	return all, nil
}

// profile is the paths of the base branch's profile; none when it has no profile.
func (g gitClone) profile(atBase map[string]entry) (*pyyaml.Map, error) {
	x, exists := atBase[profilePath]
	if !exists {
		return pyyaml.NewMap(), nil
	}
	if !x.regular() {
		return nil, fmt.Errorf("the base branch's %s is not a regular file", profilePath)
	}
	text, err := g.run("cat-file", "blob", x.id)
	if err != nil {
		return nil, err
	}
	v, err := pyyaml.Load(text)
	if err != nil {
		return nil, fmt.Errorf("the base branch's %s does not parse: %w", profilePath, err)
	}
	data, ok := v.(*pyyaml.Map)
	if ok && data.Get("paths") == nil {
		return pyyaml.NewMap(), nil
	}
	if ok {
		data, ok = data.Get("paths").(*pyyaml.Map)
	}
	if !ok {
		return nil, fmt.Errorf("cannot read the paths of the base branch's %s", profilePath)
	}
	return data, nil
}

// findSpec is the path of the topic's spec: the only regular file <topic>-*.md of the folder.
func findSpec(atHead map[string]entry, specs, topic string) (string, error) {
	dir, found := strings.TrimRight(specs, "/"), []string{}
	for p, x := range atHead {
		name := path.Base(p)
		if x.regular() && path.Dir(p) == dir && strings.HasPrefix(name, topic+"-") && strings.HasSuffix(name, ".md") {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%d specs %s-*.md in %s on the branch, want one", len(found), topic, specs)
	}
	return found[0], nil
}

// plannedCommits checks every commit of the branch as the guard does. It gives, for each declared
// path, the planned commits that changed it (their first 7 characters, oldest first).
func (g gitClone) plannedCommits(base, head string, files []declared, l lanes) (map[string][]string, error) {
	isDeclared := map[string]bool{}
	for _, d := range files {
		isDeclared[d.path] = true
	}
	out, err := g.run("rev-list", "--reverse", "--parents", base+".."+head)
	if err != nil {
		return nil, err
	}
	planned := map[string][]string{}
	var bad refusal
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if line == "" {
			continue // the base holds the whole branch
		}
		ids := strings.Split(line, " ")
		for _, id := range ids {
			if !IsCommit(id) {
				return nil, fmt.Errorf("unexpected answer: git rev-list")
			}
		}
		sha, parents := ids[0], len(ids)-1
		switch {
		case parents == 0: // git lists no file for it, and a shallow clone looks the same
			return nil, fmt.Errorf("commit %s has no parent in the clone: its files cannot be told", sha[:7])
		case parents > 2:
			bad.add("commit %s is an octopus merge", sha[:7])
			continue
		}
		role, blank, err := g.role(sha)
		if err != nil {
			return nil, err
		}
		changed, err := g.changed(sha, parents == 2)
		if err != nil {
			return nil, err
		}
		inside := 0
		for _, p := range changed {
			if isDeclared[p] {
				inside++
			}
		}
		if blank && parents == 1 && inside > 0 && inside == len(changed) {
			for _, p := range changed {
				planned[p] = append(planned[p], sha[:7])
			}
			continue
		}
		for _, p := range changed {
			if l.out(role, p) || role == "" && inside > 0 && !isDeclared[p] {
				bad.add("commit %s changes %s, which is not planned", sha[:7], shown(p))
			}
		}
	}
	if len(bad) > 0 {
		return nil, bad
	}
	return planned, nil
}

// role is a commit's Factory-Role as the guard reads it: the first trailer, without its spaces.
// blank says that no Factory-Role trailer of the commit has a value.
func (g gitClone) role(sha string) (role string, blank bool, err error) {
	out, err := g.run("log", "-1", "--format=%(trailers:key=Factory-Role,valueonly)", sha)
	if err != nil {
		return "", false, err
	}
	if out == "" {
		return "", false, fmt.Errorf("unexpected answer: git log says nothing of %s", sha[:7])
	}
	first, _, _ := strings.Cut(out, "\n")
	return strings.NewReplacer(" ", "", "\t", "", "\v", "", "\f", "", "\r", "").Replace(first), strings.Trim(out, " \t\n\v\f\r") == "", nil
}

// changed is the files a commit changes, as the guard lists them: for a merge, what its author
// changed on top of git's own merge of the two parents.
func (g gitClone) changed(sha string, merge bool) ([]string, error) {
	args := []string{"diff-tree", "--no-commit-id", "--name-only", "-r", "-z", "--no-renames", "--ignore-submodules=none", sha}
	if merge {
		args = []string{"show", "--remerge-diff", "--no-renames", "--format=", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", sha}
	}
	out, err := g.run(args...)
	if err != nil {
		return nil, err
	}
	list, err := records(out)
	var files []string
	for _, p := range list {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, err
}

// --- The content, and the owner's command ---------------------------------------------------

// fileAt is a path of a commit; ok is false when it is there but is no regular file, or when one of
// its parent folders is no folder.
func fileAt(tree map[string]entry, p string) (x entry, exists, ok bool) {
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		if d, there := tree[dir]; there && d.mode != folderMode {
			return entry{}, false, false
		}
	}
	x, exists = tree[p]
	return x, exists, !exists || x.regular()
}

// blobOf is the id git gives to a file with this content.
func blobOf(text string) string {
	sum := sha1.Sum([]byte("blob " + strconv.Itoa(len(text)) + "\x00" + text))
	return hex.EncodeToString(sum[:])
}

// compare says whether every declared file of the head is right, and sets the mode each must have.
func compare(files []declared, atBase, atHead map[string]entry) (right bool, bad refusal) {
	right = true
	for i := range files {
		d := &files[i]
		was, before, ok1 := fileAt(atBase, d.path)
		is, exists, ok2 := fileAt(atHead, d.path)
		if !ok1 || !ok2 {
			bad.add("%s: not a regular file", d.path)
		}
		want := entry{"100644", ""}
		if d.isCopy {
			if want = atHead[d.source]; !want.regular() {
				bad.add("%s: not a file of the branch yet", d.source)
			}
		} else {
			want.id = blobOf(d.text)
		}
		if before {
			want.mode = was.mode
		}
		d.mode = want.mode
		right = right && exists && is == want
	}
	return right, bad
}

// pushCommand is the owner's command: it writes every declared file in one commit on top of the
// head. It is pasted in a shell, so every name in it is a plain path.
func pushCommand(files []declared, pr Change, spec, topic string) (string, error) {
	var bad refusal
	for _, p := range []string{pr.Branch, spec} {
		if !plainPath(p) {
			bad.add("%s: not a plain file path", shown(p))
		}
	}
	if len(bad) > 0 {
		return "", bad
	}
	const next = " && \\\n"
	branch, all := "refs/heads/"+pr.Branch, ""
	out := "push " + pr.Head + "\ngit fetch origin " + branch + " && git switch --detach " + pr.Head + next
	for _, d := range files {
		all += " " + d.path
		if dir := path.Dir(d.path); dir != "." {
			out += "mkdir -p " + dir + " && "
		}
		if d.isCopy {
			out += "git show " + pr.Head + ":" + d.source
		} else {
			out += fmt.Sprintf("git show %s:%s | sed -n '%d,%dp'", pr.Head, spec, d.first, d.last)
		}
		out += " > " + d.path + " && chmod " + strings.TrimPrefix(d.mode, "100") + " " + d.path + next
	}
	return out + "git add --" + all + next +
		`git commit -m "chore: push the planned protected files of #` + topic + `" --` + all + next +
		"git push origin HEAD:" + branch + "\n", nil
}
