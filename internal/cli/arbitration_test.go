package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// arbitrate (#115), the forge helper's side: the verb issue-arbitrations, which lists a topic's
// arbitrations (criteria 3 and 4) and says whether a new one is allowed (criterion 5), on GitHub
// and GitLab, through the public command only. The usual cases are also in the forge contract
// (issue-arbitrations.json); the option, the instructions and the documents are in internal/render.

const (
	arHead   = "forge: issue-arbitrations: "
	arNone   = arHead + "no arbitration on #7\n"
	arSHA    = "0123456789abcdef0123456789abcdef01234567"
	arGoLine = "<!-- factory:release-go head=" + arSHA + " -->"
	arOwner  = "<!-- factory:arbitration outcome=owner -->"
	arFence  = "```"
)

// arNote is one comment of the topic: by a trusted author unless stranger is set.
type arNote struct {
	id       int
	at, body string
	stranger bool
	system   bool // a GitLab system note
}

// arThread is trusted comments, a minute apart, with the ids 101, 102, ...
func arThread(bodies ...string) []arNote {
	var out []arNote
	for i, b := range bodies {
		out = append(out, arNote{id: 101 + i, at: fmt.Sprintf("2026-12-01T10:%02d:00Z", i), body: b})
	}
	return out
}

func arAskMark(rule, by, against, criteria string) string {
	return "<!-- factory:arbitration-ask rule=" + rule + " by=" + by + " against=" + against + " criteria=" + criteria + " -->"
}
func arSettledMark(next string) string {
	return "<!-- factory:arbitration outcome=settled next=" + next + " -->"
}

// arAsk, arSettled and arPassed are the comments of criteria 6 and 9.
func arAsk(rule, by, against, criteria string) string {
	return "### 🛠️ " + by + " — Arbitration request\n**Rule:** " + rule + "  ·  **Point:** who rounds\n**Criteria:** " + criteria +
		", in specs/7-a.md\n**" + by + " says:** a\n**" + against + " says:** b\n**Ways out:** 1\n\n" + arAskMark(rule, by, against, criteria)
}
func arSettled(next string) string {
	return "### 🛡️ gatekeeper — Arbitration\n**Point:** who rounds ([request](https://x))\n**Decision:** the test. Decided by a bot, not by Alex.\n" +
		"**Reason:** the criterion says so\n**Next step:** tests (`" + next + "`): fixes it\n\n" + arSettledMark(next)
}

const arPassed = "### 🛡️ Needs a human\n**Rule:** disagreement  ·  **Question:** which one?\n<!-- factory:next=factory:ready-for-dev -->\n" + arOwner

const arBot = "factory:ready-for-tests"

// arURL is the URL `forge comments` prints for a comment.
func (f decideForge) arURL(id int) string {
	if f.name == "GitHub" {
		return fmt.Sprintf("https://github.com/o/r/issues/7#issuecomment-%d", id)
	}
	return fmt.Sprintf("https://git.example.com:8443/gitlab/grp/sub/proj/-/issues/7#note_%d", id)
}

func (f decideForge) arRead() string {
	if f.name == "GitHub" {
		return "gh api --paginate repos/o/r/issues/7/comments"
	}
	return gl(P + "/issues/7/notes?sort=asc&order_by=created_at&per_page=100&page=1")
}

func (f decideForge) arJSON(notes []arNote) string {
	items := []any{}
	for _, n := range notes {
		if f.name == "GitHub" {
			who, assoc := "alice", "OWNER"
			if n.stranger {
				who, assoc = "eve", "CONTRIBUTOR"
			}
			items = append(items, obj{"id": n.id, "user": obj{"login": who}, "author_association": assoc, "created_at": n.at, "updated_at": n.at,
				"html_url": f.arURL(n.id), "issue_url": "https://api.github.com/repos/o/r/issues/7", "body": n.body})
			continue
		}
		author := obj{"id": 1, "username": "alice"}
		if n.stranger {
			author = obj{"id": 2, "username": "eve"}
		}
		items = append(items, obj{"id": n.id, "system": n.system, "author": author, "created_at": n.at, "updated_at": n.at, "body": n.body})
	}
	b, _ := json.Marshal(items)
	return string(b)
}

// arEnv is an env whose forge holds these comments on #7.
func (f decideForge) arEnv(t *testing.T, notes []arNote) *forgetest.Env {
	t.Helper()
	env := forgetest.NewEnv(t, f.config)
	env.Fake.On(f.arRead(), forgetest.Answer{Out: f.arJSON(notes)}).
		On(gl(P+"/members/all?user_ids[]=1"), forgetest.Answer{Out: `[{"id": 1, "access_level": 40}]`}).
		On(gl(P+"/members/all?user_ids[]=2"), forgetest.Answer{Out: `[{"id": 2, "access_level": 10}]`})
	return env
}

// arRun runs the verb on #7. It only reads: no call but the issue's comments (and, on GitLab, the
// roles of their authors), and nothing written in the home or left behind.
func (f decideForge) arRun(t *testing.T, env *forgetest.Env, args ...string) (rc int, out, errs string) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	rc = run(env, append([]string{"issue-arbitrations", "-R", f.repo, "7"}, args...)...)
	for _, l := range env.Fake.Lines() {
		if l != f.arRead() && !strings.HasPrefix(l, gl(P+"/members/all?")) {
			t.Errorf("a call other than the read of the issue's comments: %q", l)
		}
	}
	if h, l := forgetest.Leftovers(env.Home), forgetest.Leftovers(tmp); strings.Join(h, " ") != "forge.json" || len(l) != 0 {
		t.Errorf("the verb wrote something: the home holds %v, the temporary folder %v", h, l)
	}
	return rc, env.Out.String(), env.ErrBuf.String()
}

var arRef = regexp.MustCompile(`\{([0-9]+)\}`)

// arFill puts the URL of the i-th comment of a thread in place of {i}.
func (f decideForge) arFill(s string) string {
	return arRef.ReplaceAllStringFunc(s, func(m string) string {
		var i int
		fmt.Sscanf(m, "{%d}", &i)
		return f.arURL(100 + i)
	})
}

// arLists fails unless the verb prints exactly these lines ({i}: see arFill), or, with none, says
// that there is no arbitration.
func (f decideForge) arLists(t *testing.T, notes []arNote, lines ...string) {
	t.Helper()
	rc, out, errs := f.arRun(t, f.arEnv(t, notes))
	wantRC, want, wantErr := 0, "", ""
	for _, l := range lines {
		want += f.arFill(l) + "\n"
	}
	if len(lines) == 0 {
		wantRC, wantErr = 4, arNone
	}
	if rc != wantRC || out != want || errs != wantErr {
		t.Errorf("exit %d, stderr %q, stdout\n%s\nwant exit %d, stderr %q, stdout\n%s", rc, errs, out, wantRC, wantErr, want)
	}
}

func arEach(t *testing.T, name string, test func(t *testing.T, f decideForge)) {
	t.Helper()
	for _, f := range decideForges {
		t.Run(name+" ("+f.name+")", func(t *testing.T) { test(t, f) })
	}
}

func arCheck(rule, by, against, criteria string) []string {
	return []string{"--rule", rule, "--by", by, "--against", against, "--criteria", criteria}
}

const arBad = "unreadable - - - - - new "

// --- Criterion 3 ----------------------------------------------------------------------------

func TestIssueArbitrationsLists(t *testing.T) {
	ask35 := arAsk("dev-attempts", "dev", "tests", "3,5")
	arEach(t, "AC3 — no record: nothing on stdout, exit 4", func(t *testing.T, f decideForge) {
		f.arLists(t, nil)
		f.arLists(t, arThread("Hello", "### 🛠️ dev — Topic state\nfactory:arbitration is a marker's name", "An Arbitration request"))
	})
	for _, c := range []struct {
		name   string
		bodies []string
		want   []string
	}{
		{"pending", []string{ask35}, []string{"pending dev-attempts dev tests 3,5 - new {1} -"}},
		{"settled", []string{ask35, arSettled(arBot)}, []string{"settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}"}},
		{"owner", []string{ask35, arPassed}, []string{"owner dev-attempts dev tests 3,5 - new {1} {2}"}},
		{"a request and its decision, with other comments around", []string{"a", ask35, "### 📌 dev — Topic state\n<!-- factory:state -->", arSettled(arBot), "b"},
			[]string{"settled dev-attempts dev tests 3,5 factory:ready-for-tests new {2} {4}"}},
		{"one line per arbitration, oldest first", []string{arAsk("disagreement", "review", "tests", "1"), arPassed, arAsk("disagreement", "tests", "dev", "2,4"), arSettled("factory:ready-for-dev")},
			[]string{"owner disagreement review tests 1 - new {1} {2}", "settled disagreement tests dev 2,4 factory:ready-for-dev new {3} {4}"}},
		{"refused: the same criterion", []string{ask35, arSettled(arBot), arAsk("disagreement", "review", "dev", "5")},
			[]string{"settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}", "refused disagreement review dev 5 - new {3} -"}},
		{"refused: the same criterion, passed to the owner", []string{ask35, arPassed, arAsk("disagreement", "review", "dev", "3")},
			[]string{"owner dev-attempts dev tests 3,5 - new {1} {2}", "refused disagreement review dev 3 - new {3} -"}},
		{"refused: a third one", []string{ask35, arSettled(arBot), arAsk("disagreement", "review", "dev", "7"), arPassed, arAsk("disagreement", "tests", "review", "9")},
			[]string{"settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}", "owner disagreement review dev 7 - new {3} {4}", "refused disagreement tests review 9 - new {5} -"}},
		{"refused: after a record that cannot be read", []string{arSettled(arBot), ask35}, []string{arBad + "{1} -", "refused dev-attempts dev tests 3,5 - new {2} -"}},
		{"a refused request passed to the owner", []string{ask35, arSettled(arBot), arAsk("disagreement", "review", "dev", "5"), arPassed},
			[]string{"settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}", "owner disagreement review dev 5 - new {3} {4}"}},
	} {
		arEach(t, "AC3 — "+c.name, func(t *testing.T, f decideForge) { f.arLists(t, arThread(c.bodies...), c.want...) })
	}

	arEach(t, "AC3 — every pair, and the label of each role", func(t *testing.T, f decideForge) {
		for _, x := range []string{"disagreement tests dev", "disagreement dev tests", "disagreement tests review", "disagreement review tests", "disagreement dev review", "disagreement review dev", "dev-attempts dev tests"} {
			w := strings.Fields(x)
			for _, next := range []string{"factory:ready-for-tests", "factory:ready-for-dev", "factory:in-review"} {
				f.arLists(t, arThread(arAsk(w[0], w[1], w[2], "1,12,999"), arSettled(next)), "settled "+x+" 1,12,999 "+next+" new {1} {2}")
			}
		}
	})

	arEach(t, "AC3 — shown once a release Go comes after the line's last comment", func(t *testing.T, f decideForge) {
		done := []string{ask35, arSettled(arBot)}
		line := func(go_ string) string {
			return "settled dev-attempts dev tests 3,5 factory:ready-for-tests " + go_ + " {%d} {%d}"
		}
		relay := "### 🛡️ gatekeeper — Decision relayed\nGo\n" + arGoLine
		f.arLists(t, arThread(append(done, relay)...), fmt.Sprintf(line("shown"), 1, 2))
		f.arLists(t, arThread(append(done, arGoLine+"\nmore text")...), fmt.Sprintf(line("shown"), 1, 2))
		f.arLists(t, arThread(append([]string{relay}, done...)...), fmt.Sprintf(line("new"), 2, 3))
		f.arLists(t, arThread(ask35, relay, arSettled(arBot)), fmt.Sprintf(line("new"), 1, 3))
		for _, near := range []string{"see `" + arGoLine + "`", "<!-- factory:release-go head=" + arSHA[1:] + " -->", "<!-- factory:release-ask head=" + arSHA + " -->",
			"<!-- factory:release-go head=" + arSHA + "0 -->"} {
			f.arLists(t, arThread(append(done, near)...), fmt.Sprintf(line("new"), 1, 2))
		}
		untrusted := arThread(append(done, relay)...)
		untrusted[2].stranger = true
		f.arLists(t, untrusted, fmt.Sprintf(line("new"), 1, 2))
		// Each line has its own: the Go came between the two.
		f.arLists(t, arThread(ask35, arSettled(arBot), relay, arAsk("disagreement", "review", "dev", "7"), arPassed),
			fmt.Sprintf(line("shown"), 1, 2), "owner disagreement review dev 7 - new {4} {5}")
		f.arLists(t, arThread(ask35, relay), "pending dev-attempts dev tests 3,5 - shown {1} -")
		f.arLists(t, arThread(arSettled(arBot), relay), "unreadable - - - - - shown {1} -")
	})

	arEach(t, "AC3 — oldest first, by creation time, then id", func(t *testing.T, f decideForge) {
		want := "settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}"
		f.arLists(t, []arNote{{id: 102, at: "2026-12-01T11:00:00Z", body: arSettled(arBot)}, {id: 101, at: "2026-12-01T10:00:00Z", body: ask35}}, want)
		// The time first, whatever the ids say.
		f.arLists(t, []arNote{{id: 101, at: "2026-12-01T10:00:00Z", body: ask35}, {id: 50, at: "2026-12-01T10:00:01Z", body: arSettled(arBot)}},
			strings.Replace(want, "{2}", f.arURL(50), 1))
		// The ids are numbers: 99 comes before 101.
		same := "2026-12-01T10:00:00Z"
		f.arLists(t, []arNote{{id: 101, at: same, body: arSettled(arBot)}, {id: 99, at: same, body: ask35}},
			strings.NewReplacer("{1}", f.arURL(99), "{2}", f.arURL(101)).Replace(want))
		if f.name == "GitLab" { // fractions and offsets
			f.arLists(t, []arNote{{id: 101, at: "2026-12-01T10:00:00.900Z", body: arSettled(arBot)}, {id: 102, at: "2026-12-01T10:00:00.100Z", body: ask35}},
				strings.NewReplacer("{1}", "{2}", "{2}", "{1}").Replace(want))
			f.arLists(t, []arNote{{id: 101, at: "2026-12-01T12:00:00.000+02:00", body: ask35}, {id: 102, at: "2026-12-01T10:30:00.000Z", body: arSettled(arBot)}}, want)
		}
	})

	arEach(t, "AC3 — only trusted comments count", func(t *testing.T, f decideForge) {
		notes := arThread(ask35, arSettled(arBot))
		notes[1].stranger = true
		f.arLists(t, notes, "pending dev-attempts dev tests 3,5 - new {1} -")
		notes[0].stranger = true
		f.arLists(t, notes)
		if f.name == "GitLab" {
			notes := arThread(ask35)
			notes[0].system = true
			f.arLists(t, notes)
		}
	})

	arEach(t, "AC3 — the URLs are those forge comments prints", func(t *testing.T, f decideForge) {
		notes := arThread(ask35, arSettled(arBot))
		env := f.arEnv(t, notes)
		if rc := run(env, "comments", "-R", f.repo, "issue", "7"); rc != 0 {
			t.Fatalf("comments: exit %d, %s", rc, env.ErrBuf)
		}
		shown := env.Out.String()
		_, out, _ := f.arRun(t, f.arEnv(t, notes))
		w := strings.Fields(out)
		if len(w) != 9 {
			t.Fatalf("%d fields in %q, want 9", len(w), out)
		}
		for _, u := range w[7:] {
			if !strings.Contains(shown, "\n"+u+"\n") {
				t.Errorf("forge comments does not print %s:\n%s", u, shown)
			}
		}
	})

	t.Run("AC3 — every page of the comments is read", func(t *testing.T) {
		f := decideForges[0]
		env := f.arEnv(t, nil)
		env.Fake.On(f.arRead(), forgetest.Answer{Out: f.arJSON(arThread(ask35)) + "\n" + f.arJSON(arThread("x", arSettled(arBot))[1:])})
		if rc, out, _ := f.arRun(t, env); rc != 0 || out != f.arFill("settled dev-attempts dev tests 3,5 factory:ready-for-tests new {1} {2}\n") {
			t.Errorf("exit %d, stdout %q", rc, out)
		}
	})

	arEach(t, "AC3 — comments that cannot be read: nothing on stdout, exit 1", arUnreadableComments(nil))
}

// arUnreadableComments runs the verb with args on every kind of answer that is no list of comments.
func arUnreadableComments(args []string) func(t *testing.T, f decideForge) {
	return func(t *testing.T, f decideForge) {
		one := func(change func(c obj)) string {
			var list []obj
			_ = json.Unmarshal([]byte(f.arJSON(arThread(arAsk("dev-attempts", "dev", "tests", "3,5")))), &list)
			change(list[0])
			b, _ := json.Marshal(list)
			return string(b)
		}
		cases := map[string]forgetest.Answer{
			"the call fails": {Err: "HTTP 500\n", RC: 1}, "not found": {Err: "gh: Not Found (HTTP 404)\n", RC: 1}, "no sign-in": {Err: "auth\n", RC: 4},
			"no JSON": {Out: "<html>"}, "an object": {Out: `{"message": "x"}`}, "a list of numbers": {Out: "[1]"},
			"no id":              {Out: one(func(c obj) { delete(c, "id") })},
			"no created_at":      {Out: one(func(c obj) { delete(c, "created_at") })},
			"a time that is not": {Out: one(func(c obj) { c["created_at"] = "yesterday" })},
		}
		check := func(name string, env *forgetest.Env) {
			t.Helper()
			rc, out, errs := f.arRun(t, env, args...)
			if rc != 1 || out != "" || !strings.Contains("\n"+errs, "\n"+arHead) {
				t.Errorf("%s: exit %d, stdout %q, stderr %q, want exit 1, nothing on stdout and a line %q…", name, rc, out, errs, arHead)
			}
		}
		for name, a := range cases {
			env := f.arEnv(t, nil)
			env.Fake.On(f.arRead(), a)
			check(name, env)
		}
		env := f.arEnv(t, nil)
		env.Fake.Missing = []string{"gh", "glab"}
		check("not installed", env)
		if f.name == "GitLab" {
			env := f.arEnv(t, arThread(arAsk("dev-attempts", "dev", "tests", "3,5")))
			env.Fake.On(gl(P+"/members/all?user_ids[]=1"), forgetest.Answer{Err: "HTTP 500\n", RC: 1})
			check("the author's role cannot be read", env)
		}
	}
}

// --- Criterion 4 ----------------------------------------------------------------------------

func TestIssueArbitrationsRecords(t *testing.T) {
	ok := arAskMark("disagreement", "review", "tests", "3")
	const pending = "pending disagreement review tests 3 - new {1} -"
	const none, bad = "", arBad + "{1} -"
	head := "### 🔍 review — Arbitration request\n"
	for _, c := range []struct{ name, body, want string }{
		// Valid: one marker line, the last non-empty line, at column 0.
		{"the marker alone", ok, pending},
		{"blank lines after the marker", ok + "\n\n\n", pending},
		{"CRLF line ends", head + "text\r\n\r\n" + ok + "\r\n", pending},

		// Quoted copies count for nothing.
		{"a quoted marker counts for nothing", "> " + ok, none},
		{"a marker quoted after 3 spaces", "   > " + ok, none},
		{"a marker in a nested quote", ">> " + ok, none},
		{"a marker after 4 spaces", "    " + ok, none},
		{"a marker after 6 spaces", "      " + ok, none},
		{"a marker in a closed fence", arFence + "\n" + ok + "\n" + arFence, none},
		{"a marker in a closed fence with a language", "a\n" + arFence + "html\n" + ok + "\n" + arFence + "\nb", none},
		{"a marker in a closed fence of tildes", "~~~\n" + ok + "\n~~~", none},
		{"a marker in a longer fence that holds a shorter one", "````\n" + arFence + "\n" + ok + "\n````", none},
		{"a marker right after a backtick", "the line `" + ok + "` ends it", none},
		{"a quoted copy above the marker", "> " + ok + "\n\n`" + arOwner + "`\n\n" + arFence + "\n" + arOwner + "\n" + arFence + "\n\n    " + arOwner + "\n\n" + ok, pending},

		// A fence that is never closed hides nothing.
		{"a marker after a fence never closed", arFence + "\ntext\n" + ok, pending},
		{"a marker after a closed fence, then one never closed", arFence + "\na\n" + arFence + "\n" + arFence + "\n" + ok, pending},
		{"two markers after a fence never closed", arFence + "\n" + ok + "\n" + ok, bad},

		// A heading is enough to make a record.
		{"the request's heading, no marker", head + "text", bad},
		{"the decision's heading, no marker", "### 🛡️ gatekeeper — Arbitration\ntext", bad},
		{"the heading, its marker in a closed fence", head + arFence + "\n" + ok + "\n" + arFence, bad},
		{"the heading, its marker quoted", head + "> " + ok, bad},
		{"the heading on another line than the first", "text\n" + head, none},
		{"another heading level", "## 🔍 review — Arbitration request\ntext", none},
		{"a longer heading", "### 🔍 review — Arbitration requested\ntext", none},
		{"a heading that only names it", "### Arbitration request\ntext", none},

		// Not the last line, not at column 0, not alone.
		{"text after the marker", ok + "\ntext", bad},
		{"the topic state's marker after it", ok + "\n<!-- factory:state -->", bad},
		{"one space before the marker", " " + ok, bad},
		{"three spaces before the marker", "   " + ok, bad},
		{"text before the marker on its line", "so " + ok, bad},
		{"a list item", "- " + ok, bad},
		{"text after the marker on its line", ok + " ok", bad},
		{"a space after the marker", ok + " ", bad},
		{"two markers", ok + "\n" + ok, bad},
		{"a request and a decision in one comment", ok + "\n" + arOwner, bad},

		// Not one of the three forms.
		{"another rule", arAskMark("spec-rounds", "review", "tests", "3"), bad},
		{"no rule", arAskMark("", "review", "tests", "3"), bad},
		{"a role that takes no part", arAskMark("disagreement", "spec", "tests", "3"), bad},
		{"the gatekeeper as a party", arAskMark("disagreement", "review", "gatekeeper", "3"), bad},
		{"a role with itself", arAskMark("disagreement", "dev", "dev", "3"), bad},
		{"a prefixed name", arAskMark("disagreement", "shop-dev", "tests", "3"), bad},
		{"dev-attempts by tests", arAskMark("dev-attempts", "tests", "dev", "3"), bad},
		{"dev-attempts against review", arAskMark("dev-attempts", "dev", "review", "3"), bad},
		{"no criterion", arAskMark("disagreement", "review", "tests", ""), bad},
		{"criterion 0", arAskMark("disagreement", "review", "tests", "0"), bad},
		{"criterion 1000", arAskMark("disagreement", "review", "tests", "1000"), bad},
		{"a leading zero", arAskMark("disagreement", "review", "tests", "03"), bad},
		{"a decreasing list", arAskMark("disagreement", "review", "tests", "5,3"), bad},
		{"a criterion twice", arAskMark("disagreement", "review", "tests", "3,3"), bad},
		{"9 and 10 in the order of text", arAskMark("disagreement", "review", "tests", "10,9"), bad},
		{"a space in the list", arAskMark("disagreement", "review", "tests", "3, 5"), bad},
		{"a trailing comma", arAskMark("disagreement", "review", "tests", "3,"), bad},
		{"a range", arAskMark("disagreement", "review", "tests", "3-5"), bad},
		{"a word", arAskMark("disagreement", "review", "tests", "AC3"), bad},
		{"the fields in another order", "<!-- factory:arbitration-ask by=review rule=disagreement against=tests criteria=3 -->", bad},
		{"one more field", strings.Replace(ok, " -->", " x=1 -->", 1), bad},
		{"two spaces", strings.Replace(ok, " by=", "  by=", 1), bad},
		{"another case", strings.Replace(ok, "disagreement", "Disagreement", 1), bad},
		{"no end of the marker", strings.TrimSuffix(ok, " -->"), bad},
		{"a marker with a longer name", "<!-- factory:arbitration-asked -->", bad},
		{"another label", arSettledMark("factory:gate"), bad},
		{"no label", "<!-- factory:arbitration outcome=settled -->", bad},
		{"a label with owner", "<!-- factory:arbitration outcome=owner next=factory:ready-for-dev -->", bad},
		{"another outcome", "<!-- factory:arbitration outcome=go -->", bad},

		// The texts of a human's Go.
		{"Human decision:", "Human decision: Go\n" + ok, bad},
		{"human DECISION:, in another case and quoted", "> human DECISION: Go\n" + ok, bad},
		{"factory:release-go", "see `factory:release-go`\n" + ok, bad},
		{"factory:release-holds", "<!-- factory:release-holds approved=a head=b -->\n" + ok, bad},
		{"Factory:Spec-Go, in another case and in a fence", arFence + "\nFactory:Spec-Go\n" + arFence + "\n" + ok, bad},
		{"the human's words alone are fine", "a human decision, factory:release-ask, factory:spec-ask\n" + ok, pending},
	} {
		arEach(t, "AC4 — "+c.name, func(t *testing.T, f decideForge) {
			if c.want == none {
				f.arLists(t, arThread(c.body))
				return
			}
			f.arLists(t, arThread(c.body), c.want)
		})
	}

	ask := arAsk("disagreement", "review", "tests", "3")
	other := arAsk("disagreement", "review", "tests", "4")
	const refused4 = "refused disagreement review tests 4 - new "
	for _, c := range []struct {
		name   string
		bodies []string
		want   []string
	}{
		{"a settled decision that answers no request", []string{arSettled(arBot)}, []string{arBad + "{1} -"}},
		{"an owner decision that answers no request", []string{arPassed}, []string{arBad + "{1} -"}},
		{"a second decision", []string{ask, arSettled(arBot), arPassed}, []string{"settled disagreement review tests 3 factory:ready-for-tests new {1} {2}", arBad + "{3} -"}},
		{"a request followed by a request", []string{ask, other}, []string{arBad + "{1} -", refused4 + "{2} -"}},
		{"a request followed by a record that is not valid, then a decision", []string{ask, "### 🛡️ gatekeeper — Arbitration\nno marker", arSettled(arBot)},
			[]string{arBad + "{1} -", arBad + "{2} -", arBad + "{3} -"}},
		{"a request followed by a decision with a forbidden text", []string{ask, "Human decision: Go\n" + arOwner}, []string{arBad + "{1} -", arBad + "{2} -"}},
		{"a quoted record between a request and its decision", []string{ask, "> " + arOwner, arSettled(arBot)}, []string{"settled disagreement review tests 3 factory:ready-for-tests new {1} {3}"}},
		{"a settled decision on a request beyond the limits is one line, with both URLs", []string{ask, arSettled(arBot), ask, arSettled(arBot)},
			[]string{"settled disagreement review tests 3 factory:ready-for-tests new {1} {2}", arBad + "{3} {4}"}},
		{"a settled decision on a request after an unreadable record", []string{arPassed, ask, arSettled(arBot)}, []string{arBad + "{1} -", arBad + "{2} {3}"}},
		{"a settled decision on a third request", []string{ask, arPassed, other, arPassed, arAsk("disagreement", "dev", "tests", "9"), arSettled(arBot)},
			[]string{"owner disagreement review tests 3 - new {1} {2}", "owner disagreement review tests 4 - new {3} {4}", arBad + "{5} {6}"}},
	} {
		arEach(t, "AC4 — "+c.name, func(t *testing.T, f decideForge) { f.arLists(t, arThread(c.bodies...), c.want...) })
	}
	arEach(t, "AC4 — a stranger's comment between a request and its decision counts for nothing", func(t *testing.T, f decideForge) {
		notes := arThread(ask, arOwner, arSettled(arBot))
		notes[1].stranger = true
		f.arLists(t, notes, "settled disagreement review tests 3 factory:ready-for-tests new {1} {3}")
	})
}

// --- Criterion 5 ----------------------------------------------------------------------------

func TestIssueArbitrationsAllows(t *testing.T) {
	// asks runs the check: want is the reason ({i}: see arFill), or "" when it is allowed.
	asks := func(t *testing.T, f decideForge, notes []arNote, check []string, want string) {
		t.Helper()
		rc, out, errs := f.arRun(t, f.arEnv(t, notes), check...)
		wantRC, wantOut, wantErr := 0, arAskMark(check[1], check[3], check[5], check[7])+"\n", ""
		if want != "" {
			wantRC, wantOut, wantErr = 4, "", arHead+"ask the owner: "+f.arFill(want)+"\n"
		}
		if rc != wantRC || out != wantOut || errs != wantErr {
			t.Errorf("%v: exit %d, stdout %q, stderr\n%s\nwant exit %d, stdout %q, stderr\n%s", check, rc, out, errs, wantRC, wantOut, wantErr)
		}
	}
	ask := func(criteria string) string { return arAsk("disagreement", "review", "tests", criteria) }
	settled := arSettled(arBot)

	arEach(t, "AC5 — allowed: exactly the request's marker line", func(t *testing.T, f decideForge) {
		for _, x := range []string{"disagreement tests dev", "disagreement dev tests", "disagreement tests review", "disagreement review tests", "disagreement dev review", "disagreement review dev", "dev-attempts dev tests"} {
			w := strings.Fields(x)
			asks(t, f, nil, arCheck(w[0], w[1], w[2], "3"), "")
		}
		asks(t, f, arThread("text"), arCheck("disagreement", "dev", "review", "1,9,10,999"), "")
		asks(t, f, arThread(ask("3,5"), settled), arCheck("disagreement", "review", "tests", "4"), "")
		asks(t, f, arThread(ask("3,5"), arPassed), arCheck("dev-attempts", "dev", "tests", "35"), "")
	})
	arEach(t, "AC5 — what it prints, once posted, is a pending request", func(t *testing.T, f decideForge) {
		rc, mark, _ := f.arRun(t, f.arEnv(t, nil), arCheck("dev-attempts", "dev", "tests", "3,5")...)
		if rc != 0 {
			t.Fatalf("exit %d", rc)
		}
		f.arLists(t, arThread("### 🛠️ dev — Arbitration request\ntext\n\n"+mark), "pending dev-attempts dev tests 3,5 - new {1} -")
	})
	arEach(t, "AC5 — reason 1: a pair no role can arbitrate, before any call", func(t *testing.T, f decideForge) {
		roles := strings.Fields("discovery po spec spec-review gatekeeper tests dev review release")
		party := map[string]bool{"tests": true, "dev": true, "review": true}
		for _, rule := range []string{"disagreement", "dev-attempts"} {
			for _, by := range roles {
				for _, against := range roles {
					if rule == "disagreement" && party[by] && party[against] && by != against || rule == "dev-attempts" && by == "dev" && against == "tests" {
						continue
					}
					env := forgetest.NewEnv(t, f.config)
					rc, out, errs := f.arRun(t, env, arCheck(rule, by, against, "3")...)
					want := arHead + "ask the owner: no role can arbitrate between " + by + " and " + against + "\n"
					if rc != 4 || out != "" || errs != want || len(env.Fake.Calls) != 0 {
						t.Errorf("%s: exit %d, stdout %q, stderr %q, calls %q, want exit 4 and %q", rule, rc, out, errs, env.Fake.Lines(), want)
					}
				}
			}
		}
	})
	check := func(criteria string) []string { return arCheck("disagreement", "dev", "review", criteria) }
	invalid := "### 🛡️ gatekeeper — Arbitration\nno marker"
	for _, c := range []struct {
		name, criteria string
		bodies         []string
		want           string
	}{
		{"reason 2: an unreadable record", "9", []string{invalid}, "an arbitration record cannot be read: {1}"},
		{"reason 2: the first unreadable line", "9", []string{ask("3"), settled, "x", invalid, invalid}, "an arbitration record cannot be read: {4}"},
		{"reason 2: a settled decision beyond the limits, by its request", "9", []string{ask("3"), settled, ask("3"), settled}, "an arbitration record cannot be read: {3}"},
		{"reason 2 comes before 3, 4 and 5", "3", []string{ask("3"), settled, ask("4"), settled, invalid, ask("5")}, "an arbitration record cannot be read: {5}"},
		{"reason 3: a pending request", "9", []string{ask("3")}, "an arbitration is not finished: {1}"},
		{"reason 3: a refused request", "9", []string{ask("3"), settled, ask("3")}, "an arbitration is not finished: {3}"},
		{"reason 3 comes before 4 and 5", "3", []string{ask("3"), settled, ask("4"), arPassed, ask("5")}, "an arbitration is not finished: {5}"},
		{"reason 3 comes before 5", "3", []string{ask("3")}, "an arbitration is not finished: {1}"},
		{"reason 4: two arbitrations, whatever their outcome", "9", []string{ask("3"), settled, ask("4"), arPassed}, "2 arbitrations already on #7: {1}, {3}"},
		{"reason 4: three, the first two are named", "9", []string{ask("3"), settled, "x", ask("4"), arPassed, ask("5"), arPassed}, "2 arbitrations already on #7: {1}, {4}"},
		{"reason 4 comes before 5", "3,4", []string{ask("3"), settled, ask("4"), arPassed}, "2 arbitrations already on #7: {1}, {3}"},
		{"reason 5: the same criterion", "3", []string{ask("3"), settled}, "criterion 3 was already arbitrated: {1}"},
		{"reason 5: the same criterion, passed to the owner", "3", []string{ask("3"), arPassed}, "criterion 3 was already arbitrated: {1}"},
		{"reason 5: the lowest number shared", "2,9,10,11", []string{ask("1,9,10"), settled}, "criterion 9 was already arbitrated: {1}"},
	} {
		arEach(t, "AC5 — "+c.name, func(t *testing.T, f decideForge) { asks(t, f, arThread(c.bodies...), check(c.criteria), c.want) })
	}
	arEach(t, "AC5 — a stranger's records do not count", func(t *testing.T, f decideForge) {
		notes := arThread(ask("3"), settled, invalid)
		for i := range notes {
			notes[i].stranger = true
		}
		asks(t, f, notes, check("3"), "")
	})
	arEach(t, "AC5 — comments that cannot be read: exit 1", arUnreadableComments(arCheck("dev-attempts", "dev", "tests", "9")))

	arEach(t, "AC5 — usage errors: exit 2, no call", func(t *testing.T, f decideForge) {
		usage := func(want string, args ...string) {
			t.Helper()
			env := f.arEnv(t, nil)
			rc, out, errs := f.arRun(t, env, args...)
			if rc != 2 || out != "" || !strings.HasPrefix(errs, "forge: ") || !strings.Contains(errs, "\nusage: ") || strings.Contains(errs, "unknown verb") || len(env.Fake.Calls) != 0 {
				t.Errorf("%q: exit %d, stdout %q, stderr %q, calls %q, want a usage error", args, rc, out, errs, env.Fake.Lines())
			}
			if want != "" && !strings.HasPrefix(errs, want+"\n") {
				t.Errorf("%q: stderr %q, want %q", args, errs, want)
			}
		}
		full := arCheck("disagreement", "dev", "review", "3")
		for mask := 1; mask < 15; mask++ { // some of the four, but not all
			var args []string
			for i := 0; i < 4; i++ {
				if mask&(1<<i) != 0 {
					args = append(args, full[2*i], full[2*i+1])
				}
			}
			usage(arHead+"give --rule, --by, --against and --criteria together, or none", args...)
		}
		for _, v := range []string{"spec-rounds", "review-rounds", "release", "guard-violation", "none", "Disagreement", ""} {
			usage("", arCheck(v, "dev", "tests", "3")...)
		}
		for _, v := range []string{"foreman", "owner", "human", "Dev", "shop-dev", ""} {
			usage("", arCheck("disagreement", v, "tests", "3")...)
			usage("", arCheck("disagreement", "tests", v, "3")...)
		}
		for _, v := range []string{"", "0", "1000", "03", "5,3", "3,3", "10,9", "3, 5", "3,", ",3", "3-5", "AC3", "3 5", "+3"} {
			usage("", arCheck("disagreement", "dev", "tests", v)...)
		}
		usage("", append(full, "--next", "factory:gate")...)
		usage("", "8")
	})
}
