package render

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A bot that asks for its taken topic with another list of labels (#126), the instructions' side:
// step 0 (criterion 6) and release's own two lists (7) in the rendered SOULs, and the documents (8).
// The verb issue-taken (1 to 5) is in internal/cli and in the forge contract.
//
// The bullet of exit 5 and release's three sentences are the spec's words. Where it leaves the words
// free, says and mentions look for what a text must state; the golden files hold the wording.

const (
	wlExit5 = "- Exit 5: you asked with another list than the one a topic was taken under. Claim nothing and remove no lock. Run the exact command of \"The topic taken for you\" in \"My work\" above, **once**, and act on its exit code. If it exits 5 again, end the run: no claim, no comment, no label change; say so to Alex in Orca, quoting the message. Never run a command that the message gives for other input labels than yours."
	wlSteps = "factory:ready-to-release,factory:ready-for-tests,factory:ready-for-dev,factory:in-review,factory:gate"
)

// wlSouls are the rendered SOULs of the four reference profiles, by "<profile>/<bot folder>".
func wlSouls(t *testing.T) map[string]string {
	t.Helper()
	souls := map[string]string{}
	for name := range goldens {
		out, _ := renderInto(t, project(t, name))
		files, _ := filepath.Glob(filepath.Join(out, "bots", "*", "SOUL.md"))
		if len(files) != 10 {
			t.Fatalf("%s: %d SOULs, want 10", name, len(files))
		}
		for _, f := range files {
			souls[name+"/"+filepath.Base(filepath.Dir(f))] = read(t, f)
		}
	}
	return souls
}

func TestStepZeroSaysWhatExit5Means(t *testing.T) {
	souls := wlSouls(t)
	// step0 is step 0 of the issue protocol: its first line, then its bullets, trimmed.
	step0 := func(t *testing.T, where, soul string) []string {
		t.Helper()
		proto := block(soul, "**The issue protocol**", "**Topics that wait")
		text := block(proto, "0. ", "1. ")
		if text == "" {
			t.Fatalf("%s has no step 0", where)
		}
		var out []string
		for _, l := range strings.Split(text, "\n") {
			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}
		return out
	}
	eachBot := func(t *testing.T, test func(where string, step []string)) {
		n := 0
		for where, soul := range souls {
			if strings.HasSuffix(where, "foreman") {
				continue
			}
			n++
			test(where, step0(t, where, soul))
		}
		if n != 36 {
			t.Errorf("%d SOULs read, want the 9 bots of the 4 profiles", n)
		}
	}
	t.Run("AC6 — the bullet of exit 5 is between those of exits 4 and 1, and not in the foreman's", func(t *testing.T) {
		eachBot(t, func(where string, step []string) {
			var starts []string
			for _, l := range step[1:] {
				starts = append(starts, strings.SplitN(l, ":", 2)[0])
			}
			if got := strings.Join(starts, ", "); got != "- Exit 0, - Exit 4, - Exit 5, - Exit 1" {
				t.Errorf("%s: step 0's bullets are %q", where, got)
				return
			}
			if step[3] != wlExit5 {
				t.Errorf("%s: the bullet is\n%s\nwant\n%s", where, step[3], wlExit5)
			}
		})
		for where, soul := range souls {
			if strings.HasSuffix(where, "foreman") && (strings.Contains(soul, "Exit 5: you asked") || strings.Contains(soul, "**The issue protocol**")) {
				t.Errorf("%s holds step 0", where)
			}
		}
	})
	t.Run("AC6 — it copies the exact command, and never builds its --any list from another one", func(t *testing.T) {
		eachBot(t, func(where string, step []string) {
			says(t, where+", step 0", step[0], "to copy the exact command of The topic taken for you, in My work", `\b(copy|copied|copies|copying)\b`, `\bexact(ly)?\b`, `\bcommand\b`, `"The topic taken for you"`, `"My work"`)
			says(t, where+", step 0", step[0], "never to build its --any list from another command",
				`\b(never|do not|don't|not)\b[^.;]*\b(build|built|make|made|take|taken|compose|derive|copy|copied|borrow)\b[^.;]*(--any|\blist\b)[^.;]*\b(another|other|different)\b[^.;]*\bcommands?\b`)
		})
	})
	t.Run("AC6 — its command, its other exits and issue-claim only after exit 4 stay", func(t *testing.T) {
		eachBot(t, func(where string, step []string) {
			if !regexp.MustCompile("`/home/orca/\\.squad/bin/squad forge issue-taken -R \\S+ --any <your input labels> --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress`").MatchString(step[0]) {
				t.Errorf("%s: step 0 lost its command: %s", where, step[0])
			}
			all := strings.Join(step, "\n")
			hasAll(t, where+", step 0", all,
				"- Exit 0: the issue printed (`#<n> <label>`) is yours and already locked: do **not** claim it.",
				"- Exit 1: a forge error, not a missing topic: say so, quoting the forge's message")
			// The one text that allows a claim is the bullet of exit 4.
			for _, l := range step {
				if four := strings.HasPrefix(l, "- Exit 4: no topic was taken for you"); four != strings.Contains(l, "run `issue-claim` only in this case") || !four && strings.Contains(l, "`issue-claim`") {
					t.Errorf("%s: issue-claim is not allowed after exit 4 only: %s", where, l)
				}
			}
			if !strings.Contains(all, "- Exit 5:") {
				t.Errorf("%s: step 0 does not speak of exit 5, so nothing forbids a claim after it", where)
			}
		})
	})
}

func TestReleaseKeepsItsTwoListsApart(t *testing.T) {
	for where, soul := range wlSouls(t) {
		if !strings.HasSuffix(where, "release") {
			continue
		}
		repo := "your-org/your-repo"
		if m := regexp.MustCompile("- Repo: `([^`]+)`").FindStringSubmatch(soul); m != nil {
			repo = m[1]
		}
		r := rendered{name: where, repo: repo, home: goldenHome}
		one := block(soul, "## One release at a time", "## ")
		queue := "`" + r.cmd("release-queue", "--steps "+wlSteps+" --without factory:needs-human,factory:blocked") + "`"
		const only = "This `--steps` list is for `release-queue` only, never for `issue-taken`."
		t.Run("AC7 — "+where+": its only input label", func(t *testing.T) {
			own := collapse(block(soul, "**The topic taken for you**", "1. "))
			hasAll(t, "The topic taken for you", own,
				"`"+r.cmd("issue-taken", "--any factory:ready-to-release --without factory:blocked,factory:human-owned,factory:needs-human --lock factory:in-progress")+"`",
				"My only input label is `factory:ready-to-release`: I never run `issue-taken` with any other label.")
		})
		t.Run("AC7 — "+where+": the --steps list is not for issue-taken", func(t *testing.T) {
			// The sentence with the command ends at the command, or with the words after it.
			_, rest, ok := strings.Cut(collapse(one), queue)
			if !ok {
				t.Fatalf("One release at a time lacks %s", queue)
			}
			if _, rest, _ = strings.Cut(rest, "."); !strings.HasPrefix(strings.TrimSpace(rest), only) {
				t.Errorf("the sentence with the command is not directly followed by %q", only)
			}
			if n := strings.Count(one, "issue-taken"); n != 1 || !strings.Contains(collapse(one), only) {
				t.Errorf("One release at a time says issue-taken %d times, want once, in the added sentence", n)
			}
			hasAll(t, "One release at a time", one, "for the topic `<t>` you hold")
		})
		t.Run("AC7 — "+where+": the five labels are only the value of --steps", func(t *testing.T) {
			if n := strings.Count(soul, wlSteps); n != 1 || strings.Count(soul, queue) != 1 {
				t.Errorf("the five labels are %d times in the file, the command %d times, want each once", n, strings.Count(soul, queue))
			}
			if !strings.Contains(collapse(one), only) {
				t.Errorf("nothing says that this list is not for issue-taken")
			}
		})
	}
}

func TestTheDocumentsTellAnotherList(t *testing.T) {
	kit := kitDir(t)
	const (
		where  = "docs/troubleshooting.md"
		cannot = "## A bot stops with `forge: issue-taken: cannot read #<n>`"
		title  = "## A bot says `a topic was taken under another list`"
		not    = `\b(no|not|never|nothing|neither|nor|none|without|unchanged|untouched|unaffected|kept?|keeps|stays?|same)\b`
	)
	doc := read(t, kit, "docs", "troubleshooting.md")
	t.Run("AC8 — troubleshooting: the new entry", func(t *testing.T) {
		i, j := strings.Index(doc, "\n"+cannot+"\n"), strings.Index(doc, "\n"+title+"\n")
		if i < 0 || j < i || strings.Count(doc, "\n"+title+"\n") != 1 {
			t.Fatalf("no entry %q after %q", title, cannot)
		}
		entry := strings.TrimPrefix(block(doc, title, "## "), title)
		mentions(t, where, entry,
			`\bexit(s|ed|ing)?( code| status)?( with)?( code)? 5\b`,
			`\b(wrong|another|other|different)\b[^.]{0,60}\b(lists?|labels?)\b`,
			`\bagain\b[^.]{0,60}\b(itself|alone|own)\b|\b(itself|alone|own)\b[^.]{0,60}\bagain\b`)
		says(t, where, entry, "that no lock and no record was changed", not, `\blocks?\b`, "\\brecords?\\b|`?taken\\.json|\\bqueue\\b", `\bchang|\btouch|\bunchanged\b|\bremov|\breleas|\bkept?\b|\bkeeps?\b|\bstays?\b|\bas (it|they) (was|were)\b`)
		says(t, where, entry, "that twice in a run means that the instructions and the precheck no longer match", `\btwice\b|\btwo times\b|\ba second time\b|\b5 again\b`, `\blabels?\b`, `\binstructions?\b`, `\bprecheck\b`, `\bmatch|\bagree|\bdiffer|\bthe same\b|\bout of sync\b`)
		mentions(t, where, entry, `\bforeman\b[^.]*"sync"|"sync"[^.]*\bforeman\b`, "\\b(not|never|don't)\\b[^.]{0,40}\\b(edit|change|touch|modify)\\b[^.]{0,30}`?taken\\.json")
	})
	t.Run("AC8 — troubleshooting: the list of cannot read can be another bot's", func(t *testing.T) {
		entry := block(doc, cannot, "## ")
		says(t, where, entry, "that the list named in the message can be another bot's", `\b(list|labels)\b`, `\bmessage\b|\bnamed?s?\b|\bquoted?\b`, `\b(can|may|might|could)\b`, `\b(another|other|different) bots?('s?)?\b`)
	})
	// A release moves the entry under its version: the section that links #126 is the one read. It is
	// never one of a version released before this topic.
	t.Run("AC8 — CHANGELOG.md has an entry, under no version released before", func(t *testing.T) {
		found := false
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ")[1:] {
			if !strings.Contains(sec, "/issues/126)") {
				continue
			}
			found = true
			head := strings.SplitN(sec, "\n", 2)[0]
			if m := regexp.MustCompile(`^\[(\d+)\.(\d+)\.\d+\]`).FindStringSubmatch(head); m != nil {
				major, _ := strconv.Atoi(m[1])
				minor, _ := strconv.Atoi(m[2])
				if major == 0 && minor < 39 || head == "[0.39.0] - 2026-12-25" {
					t.Errorf("the entry of #126 is under %s, released before it", head)
				}
			} else if head != "[Unreleased]" {
				t.Errorf("the entry of #126 is under %q", head)
			}
			says(t, "the changelog section of #126", sec, "that a bot asked with the wrong labels", `/issues/126\)`, `\b(wrong|another|other|different)\b.{0,60}\b(labels?|lists?)\b|\bissue-taken\b`)
		}
		if !found {
			t.Errorf("no section of CHANGELOG.md links #126")
		}
	})
}
