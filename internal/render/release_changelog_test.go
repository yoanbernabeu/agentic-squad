package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// A release Go holds when only the surroundings of the topic's changelog entry moved (#111): one
// subtest per case of each criterion. Criteria 1 to 7 run the "Release Go check" as rendered, in
// throwaway repos (see release_test.go for the helpers).
//
// testdata/changelog-108 holds the CHANGELOG.md of #108 on both sides, cut before 0.30.0, and
// testdata/before-111/release-check.sh the check as it was before #111: the strict comparison,
// which every file but the changelog, and any changelog of another format, must keep.

const changelog = "CHANGELOG.md"

const movedLine = changelog + " (entry moved)"

// blob is a file of a commit. An empty mode is a regular file's.
type blob struct{ mode, text string }

type files map[string]blob

// sides are the four commits of the check: <B> and <A> for the approved side, <N> and <H> for the
// current one, each as its whole tree.
type sides struct{ b, a, n, h files }

func (s *sides) each(change func(f files)) {
	for _, f := range []files{s.b, s.a, s.n, s.h} {
		change(f)
	}
}

// texts changes the text of path in the four commits.
func (s *sides) texts(path string, change func(string) string) {
	s.each(func(f files) { f[path] = blob{f[path].mode, change(f[path].text)} })
}

// changelogs are four commits whose file at path has these texts. The topic also changes app.txt,
// and main other.txt.
func changelogs(path, b, a, n, h string) *sides {
	tree := func(text, app, other string) files {
		return files{path: {"", text}, "app.txt": {"", numbered("line %d", 9) + app}, "other.txt": {"", other}}
	}
	return &sides{tree(b, "", "1\n"), tree(a, "topic\n", "1\n"), tree(n, "", "2\n"), tree(h, "topic\n", "2\n")}
}

// commitTree commits the files, exactly as given, without the working tree.
func (g repo) commitTree(f files, parents ...string) string {
	g.t.Helper()
	g.git("read-tree", "--empty")
	for path, b := range f {
		tmp := filepath.Join(g.t.TempDir(), "blob")
		if err := os.WriteFile(tmp, []byte(b.text), 0o644); err != nil {
			g.t.Fatal(err)
		}
		mode := b.mode
		if mode == "" {
			mode = "100644"
		}
		g.git("update-index", "--add", "--cacheinfo", mode+","+g.git("hash-object", "-w", "--no-filters", tmp)+","+path)
	}
	args := []string{"commit-tree", g.git("write-tree"), "-m", "commit"}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	return g.git(args...)
}

// build makes the repo of the four commits: <A> and <N> on <B>, <H> the merge of both, and
// origin/main at <N>. The working tree is an unrelated commit's: the check does not read it.
func (s *sides) build(t *testing.T) (g repo, a, h string) {
	t.Helper()
	g = repo{t, t.TempDir()}
	g.git("init", "-q")
	b := g.commitTree(s.b)
	a, n := g.commitTree(s.a, b), g.commitTree(s.n, b)
	h = g.commitTree(s.h, a, n)
	g.git("update-ref", "refs/remotes/origin/main", n)
	g.git("reset", "-q", "--hard", g.commitTree(files{"unrelated.txt": {"", "x\n"}}))
	return g, a, h
}

// checked is what the check says of a repo, next to what the strict check says.
type checked struct {
	result, strictResult string
	lines, strict        map[string][2]string
}

// checkBoth runs the block and the strict check, and requires what holds in every case: one line
// per file (check refuses two), and today's line for every file but the root changelog.
func (g repo) checkBoth(block, a, h string) checked {
	g.t.Helper()
	var c checked
	c.result, c.lines = g.check(block, a, h)
	c.strictResult, c.strict = g.check(read(g.t, "testdata", "before-111", "release-check.sh"), a, h)
	if len(c.lines) != len(c.strict) {
		g.t.Errorf("%d lines, want one per file, %d:\n%v", len(c.lines), len(c.strict), c.lines)
	}
	for path, want := range c.strict {
		if got, ok := c.lines[path]; path != changelog && (!ok || got != want) {
			g.t.Errorf("the line of %s is %v, want today's, %v", path, got, want)
		}
	}
	if s := g.git("status", "--porcelain", "--ignored"); s != "" {
		g.t.Errorf("the block leaves files in the working tree:\n%s", s)
	}
	return c
}

// moved requires the line "<e> <e> CHANGELOG.md (entry moved)", and strict fingerprints that differ.
func (c checked) moved(t *testing.T) {
	t.Helper()
	if s := c.strict[changelog]; s[0] == s[1] || s[0] == "-" || s[1] == "-" {
		t.Fatalf("the case proves nothing: the strict fingerprints are %v", s)
	}
	if !equal(c.lines, movedLine) {
		t.Errorf("no line `<e> <e> %s`; lines %v", movedLine, c.lines)
	}
	if l, ok := c.lines[changelog]; ok {
		t.Errorf("a line for %s too: %v", changelog, l)
	}
}

// strictly requires the line of the strict check for the changelog.
func (c checked) strictly(t *testing.T) {
	t.Helper()
	want, ok := c.strict[changelog]
	if got := c.lines[changelog]; !ok || got != want {
		t.Errorf("the changelog's line is %v, want the strict one, %v; lines %v", got, want, c.lines)
	}
}

func (c checked) is(t *testing.T, want string) {
	t.Helper()
	if c.result != want {
		t.Errorf("result %q, want %q; lines %v", c.result, want, c.lines)
	}
}

// The parts the changelogs are made of.
const (
	clIntro      = "# Changelog\n\nNotable changes.\n\n"
	clUnreleased = "## [Unreleased]\n\n"
	clOld        = "## [1.2.0] - 2026-01-02\n\n### Added\n- Old one, over\n  two lines.\n- Old two.\n\n### Fixed\n- Old fix.\n\n" +
		"## [1.1.0] - 2026-01-01\n\n### Added\n- Older one.\n- Older two.\n- Older three.\n- Older four.\n"
	clShipped = "## [1.3.0] - 2026-01-03\n\n### Added\n- Shipped by main.\n\n"

	clItems = "- Topic one, over\n  two lines.\n- Topic two.\n"
	clAdded = "### Added\n" + clItems
	clFixed = "### Fixed\n- Topic fix.\n"
	clEntry = clAdded + "\n" + clFixed + "\n"

	clOther = "- Other one, over\n  two lines too.\n- Other two.\n"
)

// approvedBase and approved are the approved side of most cases: the topic adds its entry, with
// "## [Unreleased]", above the last version.
const (
	approvedBase = clIntro + clOld
	approved     = clIntro + clUnreleased + clEntry + clOld
)

// shipped is a current side where main has released a version, with rest under "## [Unreleased]".
func shipped(rest string) string { return clIntro + clUnreleased + rest + clShipped + clOld }

// movedBy is the four commits of a topic whose entry stays the same while main ships a version.
func movedBy(path string) *sides {
	return changelogs(path, approvedBase, approved, shipped(""), shipped(clEntry))
}

// swap replaces old, which text must hold exactly once.
func swap(t *testing.T, text, old, new string) string {
	t.Helper()
	if n := strings.Count(text, old); n != 1 {
		t.Fatalf("%q is %d times in the text, want once", old, n)
	}
	return strings.Replace(text, old, new, 1)
}

func TestReleaseGoHoldsWhenOnlyTheSurroundingsOfTheEntryMoved(t *testing.T) {
	block := releaseCheck(t)

	t.Run("AC1 — the case of #108: the Go holds", func(t *testing.T) {
		t.Parallel()
		cl := func(name string) string { return read(t, "testdata", "changelog-108", name+".md") }
		s := changelogs(changelog, cl("1-approved-base-ddca028"), cl("2-approved-7b04be2"), cl("3-current-base-38f3a46"), cl("4-current-e272a22"))
		if strings.Contains(s.b[changelog].text, "## [Unreleased]") || !strings.Contains(s.n[changelog].text, "## [Unreleased]") {
			t.Fatal("the frozen files are not those of #108: main has the heading on the current side only")
		}
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "same")
		c.moved(t)
	})

	section := func(title, items string) string { return "### " + title + "\n" + items + "\n" }
	noHeading := clIntro + clShipped + clOld
	withOther := clIntro + clUnreleased + section("Added", clOther) + clOld
	for _, c := range []struct {
		name       string
		b, a, n, h string
	}{
		{"main shipped a version, and had the Unreleased heading on both sides",
			clIntro + clUnreleased + clOld, approved, shipped(""), shipped(clEntry)},
		{"main shipped a version, and had the Unreleased heading at the Go only",
			clIntro + clUnreleased + clOld, approved, noHeading, shipped(clEntry)},
		{"main shipped a version, and has the Unreleased heading now only",
			approvedBase, approved, shipped(""), shipped(clEntry)},
		{"main shipped a version, and never had the Unreleased heading",
			approvedBase, approved, noHeading, shipped(clEntry)},
		{"main has another entry under the same title, the topic's lines before it",
			approvedBase, approved,
			shipped(section("Added", clOther)), shipped(section("Added", clItems+clOther) + clFixed + "\n")},
		{"main has another entry under the same title, the topic's lines after it",
			approvedBase, approved,
			shipped(section("Added", clOther)), shipped(section("Added", clOther+clItems) + clFixed + "\n")},
		{"main has another entry under the same title, the topic's lines between its items",
			approvedBase, approved,
			shipped(section("Added", clOther)),
			shipped(section("Added", "- Other one, over\n  two lines too.\n"+clItems+"- Other two.\n") + clFixed + "\n")},
		{"main has another entry under the same title, and shipped nothing",
			approvedBase, approved,
			withOther, clIntro + clUnreleased + section("Added", clOther+clItems) + clFixed + "\n" + clOld},
		{"main has another entry under a different title, above the topic's",
			approvedBase, approved,
			shipped(section("Security", clOther)), shipped(section("Security", clOther) + clEntry)},
		{"main has another entry under a different title, below the topic's",
			approvedBase, approved,
			shipped(section("Security", clOther)), shipped(clEntry + section("Security", clOther))},
		{"main has another entry under a different title, between the topic's sections",
			approvedBase, approved,
			shipped(section("Changed", clOther)), shipped(clAdded + "\n" + section("Changed", clOther) + clFixed + "\n")},
		{"main had another entry under the same title at the Go, and has shipped it since",
			withOther, clIntro + clUnreleased + section("Added", clOther+clItems) + clFixed + "\n" + clOld,
			shipped(""), shipped(clEntry)},
		{"main had another entry under a different title at the Go, and has shipped it since",
			clIntro + clUnreleased + section("Changed", clOther) + clOld,
			clIntro + clUnreleased + clAdded + "\n" + section("Changed", clOther) + clFixed + "\n" + clOld,
			shipped(""), shipped(clEntry)},
		{"blank lines around the topic's lines do not count",
			approvedBase, approved,
			shipped(section("Added", clOther)),
			shipped("### Added\n\n" + clOther + "\n" + clItems + "\n\n" + clFixed + "\n\n")},
		{"the topic's lines take the place of the blank line between two items of main",
			approvedBase, approved,
			shipped("### Added\n- Other one.\n\n- Other two.\n\n"),
			shipped("### Added\n- Other one.\n" + clItems + "- Other two.\n\n" + clFixed + "\n")},
	} {
		t.Run("AC2 — "+c.name+": the Go holds", func(t *testing.T) {
			t.Parallel()
			g, a, h := changelogs(changelog, c.b, c.a, c.n, c.h).build(t)
			got := g.checkBoth(block, a, h)
			got.is(t, "same")
			got.moved(t)
		})
	}

	// Criterion 6 allows these: the format is recognised.
	for name, change := range map[string]func(s *sides){
		"versions written with a v": func(s *sides) {
			s.texts(changelog, func(x string) string { return strings.ReplaceAll(x, "## [1.", "## [v1.") })
		},
		"a code fence and a comment under a released version": func(s *sides) {
			s.texts(changelog, func(x string) string { return x + "\n```sh\n## [9.9.9]\n```\n<!-- end -->\n" })
		},
		"an executable changelog": func(s *sides) {
			s.each(func(f files) { f[changelog] = blob{"100755", f[changelog].text} })
		},
	} {
		t.Run("AC2 — "+name+", and main shipped a version: the Go holds", func(t *testing.T) {
			t.Parallel()
			s := movedBy(changelog)
			change(s)
			g, a, h := s.build(t)
			got := g.checkBoth(block, a, h)
			got.is(t, "same")
			got.moved(t)
		})
	}

	t.Run("AC3 — the entry moved: one hash twice, and every other file keeps its line", func(t *testing.T) {
		t.Parallel()
		s := movedBy(changelog)
		for _, f := range []files{s.a, s.h} {
			f["new file.txt"] = blob{"", "new\n"}
			f["docs/CHANGELOG.md"] = blob{"", "docs\n"}
		}
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "same")
		c.moved(t)
		if len(c.lines) != 4 || !equal(c.lines, "app.txt") || !equal(c.lines, "new file.txt") || !equal(c.lines, "docs/CHANGELOG.md") {
			t.Errorf("lines %v", c.lines)
		}
	})
	t.Run("AC3 — the hash is the entry's: the same for the same entry, another for another", func(t *testing.T) {
		t.Parallel()
		hash := func(s *sides) string {
			g, a, h := s.build(t)
			c := g.checkBoth(block, a, h)
			c.moved(t)
			return c.lines[movedLine][0]
		}
		one := hash(movedBy(changelog))
		same := hash(changelogs(changelog, approvedBase, approved, shipped(section("Security", clOther)), shipped(clEntry+section("Security", clOther))))
		s := movedBy(changelog)
		s.texts(changelog, func(x string) string { return strings.Replace(x, "Topic fix.", "Topic fixed.", 1) })
		if other := hash(s); one != same || one == other {
			t.Errorf("the entry gives %s, then %s; another entry gives %s", one, same, other)
		}
	})
	t.Run("AC3 — the strict fingerprints are equal too: today's line", func(t *testing.T) {
		t.Parallel()
		backport := func(x string) string {
			return swap(t, x, "## [1.1.0]", "## [1.1.1] - 2026-01-03\n\n### Fixed\n- A backport.\n\n## [1.1.0]")
		}
		g, a, h := changelogs(changelog, approvedBase, approved, backport(approvedBase), backport(approved)).build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "same")
		c.strictly(t)
		if !equal(c.lines, changelog) {
			t.Errorf("lines %v", c.lines)
		}
	})
}

func TestReleaseGoFallsWhenTheEntryChanged(t *testing.T) {
	block := releaseCheck(t)
	const other = "### Added\n" + clOther + "\n"
	both := shipped("### Added\n" + clOther + clItems + "\n" + clFixed + "\n")
	for _, c := range []struct{ name, n, h string }{
		{"a word of the entry changed", shipped(""), swap(t, shipped(clEntry), "Topic two", "Topic 2")},
		{"a blank line inside the entry", shipped(""), swap(t, shipped(clEntry), "- Topic two.", "\n- Topic two.")},
		{"two lines of the entry changed places", shipped(""),
			swap(t, shipped(clEntry), clItems, "- Topic two.\n- Topic one, over\n  two lines.\n")},
		{"two sections of the entry changed places", shipped(""), shipped(clFixed + "\n" + clAdded + "\n")},
		{"a section title changed", shipped(""), swap(t, shipped(clEntry), clFixed, "### Changed\n- Topic fix.\n")},
		{"the topic changes a line of a released version", shipped(""), swap(t, shipped(clEntry), "- Old two.", "- Old 2.")},
		{"the topic removes a line of a released version", shipped(""), swap(t, shipped(clEntry), "- Old two.\n", "")},
		{"the topic changes a line above the Unreleased part", shipped(""), swap(t, shipped(clEntry), "Notable", "All")},
		{"the topic changes a line of another topic's entry", shipped(other), swap(t, both, "- Other two.", "- Other 2.")},
		// awk compares two lines that look like numbers by value, unless they are strings.
		{"the topic changes a line of another topic's entry to one of the same value, 1.10 to 1.1",
			shipped("### Added\n- Other needs Go\n  1.10\n\n"),
			shipped("### Added\n- Other needs Go\n  1.1\n" + clItems + "\n" + clFixed + "\n")},
		{"the topic changes a line of another topic's entry to one of the same value, 007 to 7",
			shipped("### Added\n- Other needs Go\n  007\n\n"),
			shipped("### Added\n- Other needs Go\n  7\n" + clItems + "\n" + clFixed + "\n")},
		{"the topic removes a line of another topic's entry", shipped(other), swap(t, both, "- Other two.\n", "")},
		{"the topic removes a section of another topic's entry",
			shipped("### Security\n" + clOther + "\n"), shipped(clEntry)},
		{"the entry is split around another topic's item",
			shipped("### Added\n- Other.\n\n"),
			shipped("### Added\n- Topic one, over\n  two lines.\n- Other.\n- Topic two.\n\n" + clFixed + "\n")},
		{"the entry sits inside another topic's item", shipped(other),
			swap(t, shipped(other+clFixed+"\n"), "- Other one, over\n", "- Other one, over\n"+clItems)},
	} {
		t.Run("AC4 — "+c.name+": the Go falls", func(t *testing.T) {
			t.Parallel()
			g, a, h := changelogs(changelog, approvedBase, approved, c.n, c.h).build(t)
			g.checkBoth(block, a, h).is(t, "differs "+changelog)
		})
	}
	t.Run("AC4 — another file differs too: the Go falls and names it, and the entry moved", func(t *testing.T) {
		t.Parallel()
		s := movedBy(changelog)
		s.h["app.txt"] = blob{"", numbered("line %d", 9) + "topic, changed\n"}
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "differs app.txt")
		c.moved(t)
	})
	t.Run("AC4 — another file differs and the changelog is equal: as today", func(t *testing.T) {
		t.Parallel()
		// The version main ships is a backport, far from the entry.
		backport := func(x string) string {
			return swap(t, x, "## [1.1.0]", "## [1.1.1] - 2026-01-03\n\n### Fixed\n- A backport.\n\n## [1.1.0]")
		}
		s := changelogs(changelog, approvedBase, approved, backport(approvedBase), backport(approved))
		s.h["app.txt"] = blob{"", numbered("line %d", 9) + "topic, changed\n"}
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "differs app.txt")
		c.strictly(t)
		if !equal(c.lines, changelog) {
			t.Errorf("lines %v", c.lines)
		}
	})

	t.Run("AC5 — the entry landed under a released version, its context changed: the Go falls", func(t *testing.T) {
		t.Parallel()
		h := swap(t, shipped(""), "- Shipped by main.\n\n", "- Shipped by main.\n"+clItems+"\n"+clFixed+"\n")
		g, a, head := changelogs(changelog, approvedBase, approved, shipped(""), h).build(t)
		c := g.checkBoth(block, a, head)
		if s := c.strict[changelog]; s[0] == s[1] {
			t.Fatalf("the strict fingerprints are equal: %v", s)
		}
		c.is(t, "differs "+changelog)
	})
	t.Run("AC5 — the entry landed under a released version, the strict fingerprints are equal: the Go falls", func(t *testing.T) {
		t.Parallel()
		// Four entries of other topics, then the topic's. main releases the four, and git merges
		// the topic's lines under that version with no conflict.
		others := "### Added\n- Other 1.\n- Other 2.\n- Other 3.\n- Other 4.\n"
		g := repo{t, t.TempDir()}
		g.git("init", "-q")
		g.write(changelog, clIntro+clUnreleased+others+"\n"+clOld)
		g.commit("base")
		g.git("checkout", "-q", "-b", "topic")
		g.write(changelog, clIntro+clUnreleased+others+"- Topic one.\n\n"+clOld)
		a := g.commit("topic")
		g.mainMove(func() {
			g.write(changelog, clIntro+clUnreleased+"## [1.3.0] - 2026-01-03\n\n"+others+"\n"+clOld)
		})
		if err := g.mergeMain(); err != nil {
			t.Fatalf("the merge conflicts: %v", err)
		}
		if got, want := g.read(changelog), clIntro+clUnreleased+"## [1.3.0] - 2026-01-03\n\n"+others+"- Topic one.\n\n"+clOld; got != want {
			t.Fatalf("the merge does not leave the entry under the released version:\n%s", got)
		}
		c := g.checkBoth(block, a, g.git("rev-parse", "HEAD"))
		if !equal(c.strict, changelog) || c.strictResult != "same" {
			t.Fatalf("the case proves nothing: the strict check says %s, %v", c.strictResult, c.strict)
		}
		c.is(t, "differs "+changelog)
	})
}

func TestReleaseGoComparesOtherChangelogsStrictly(t *testing.T) {
	block := releaseCheck(t)
	crlf := func(x string) string { return strings.ReplaceAll(x, "\n", "\r\n") }
	noBrackets := func(x string) string {
		return regexp.MustCompile(`(?m)^## \[([0-9.]+)\]`).ReplaceAllString(x, "## $1")
	}
	// Each case is the entry of criterion 2 that only moved, but for one point of the format.
	text := func(change func(string) string) func(*sides) {
		return func(s *sides) { s.texts(changelog, change) }
	}
	entry := func(old, new string) func(*sides) {
		return func(s *sides) {
			for _, f := range []files{s.a, s.h} {
				f[changelog] = blob{"", swap(t, f[changelog].text, old, new)}
			}
		}
	}
	modes := func(mode string, fs ...files) {
		for _, f := range fs {
			f[changelog] = blob{mode, f[changelog].text}
		}
	}
	// under puts text right under the Unreleased heading, on main and on the topic.
	under := func(extra string) func(*sides) {
		return func(s *sides) {
			*s = *changelogs(changelog, clIntro+clUnreleased+extra+clOld, clIntro+clUnreleased+extra+clEntry+clOld, shipped(extra), shipped(extra+clEntry))
		}
	}
	for _, c := range []struct {
		name   string
		change func(s *sides)
	}{
		{"a second Unreleased heading", text(func(x string) string { return x + "\n## [Unreleased]\n\n### Added\n- Lost.\n" })},
		{"a second Unreleased heading, in another case", text(func(x string) string { return x + "\n## [UNRELEASED]\n\n### Added\n- Lost.\n" })},
		{"a title twice in the Unreleased part", entry(clFixed, "### Added\n- Topic fix.\n")},
		{"a code fence in the entry, holding a ## line", entry("- Topic fix.\n", "- Topic fix:\n```md\n## [9.9.9]\n```\n")},
		{"an indented code fence in the entry, holding a ## line", entry("- Topic fix.\n", "- Topic fix:\n  ```md\n  ## [9.9.9]\n  ```\n")},
		{"a ~~~ fence in the entry", entry("- Topic fix.\n", "- Topic fix:\n  ~~~\n  code\n  ~~~\n")},
		{"a comment in the entry", entry("- Topic fix.\n", "- Topic fix.\n  <!-- why -->\n")},
		{"a comment above the Unreleased part", text(func(x string) string { return swap(t, x, "Notable changes.", "<!-- Notable changes. -->") })},
		{"CRLF line ends", text(crlf)},
		{"a carriage return in one line", text(func(x string) string { return swap(t, x, "- Older two.\n", "- Older two.\r\n") })},
		{"a NUL byte", text(func(x string) string { return x + "- \x00\n" })},
		{"no final newline", text(func(x string) string { return strings.TrimSuffix(x, "\n") })},
		{"a mode change by the topic", func(s *sides) { modes("100755", s.a, s.h) }},
		{"CHANGELOG.md a symbolic link", func(s *sides) { modes("120000", s.b, s.a, s.n, s.h) }},
		{"CHANGELOG.md renamed by the topic after the Go", func(s *sides) {
			s.h["HISTORY.md"] = s.h[changelog]
			delete(s.h, changelog)
		}},
		{"versions with no brackets", text(noBrackets)},
		{"free text in the Unreleased part", under("Coming soon.\n\n")},
		{"an item under no title in the Unreleased part", under("- Coming soon.\n\n")},
		{"an Unreleased heading with more text", text(func(x string) string { return strings.Replace(x, "## [Unreleased]", "## [Unreleased] - soon", 1) })},
		{"free text that came with main after the Go", func(s *sides) {
			*s = *changelogs(changelog, approvedBase, approved, shipped("Coming soon.\n\n"), shipped("Coming soon.\n\n"+clEntry))
		}},
		{"an approved side that adds to another topic's item", func(s *sides) {
			main, topic := "### Added\n- Other.\n\n", "### Added\n- Other.\n  More of it.\n\n"
			*s = *changelogs(changelog, clIntro+clUnreleased+main+clOld, clIntro+clUnreleased+topic+clOld, shipped(main), shipped(topic))
		}},
		{"an approved side that changes a released version too", entry("- Older four.\n", "- Older 4.\n")},
	} {
		t.Run("AC6 — "+c.name+": the strict line, and the Go falls", func(t *testing.T) {
			t.Parallel()
			s := movedBy(changelog)
			c.change(s)
			g, a, h := s.build(t)
			got := g.checkBoth(block, a, h)
			if l := got.strict[changelog]; l[0] == l[1] {
				t.Fatalf("the case proves nothing: the strict fingerprints are equal, %v", l)
			}
			got.strictly(t)
			got.is(t, got.strictResult)
			if !strings.HasPrefix(got.result, "differs "+changelog) {
				t.Errorf("the result %q does not name %s", got.result, changelog)
			}
		})
	}
	for name, change := range map[string]func(string) string{"CRLF line ends": crlf, "versions with no brackets": noBrackets} {
		t.Run("AC6 — "+name+", and main changed nothing near the entry: the Go holds as today", func(t *testing.T) {
			t.Parallel()
			far := func(x string) string { return change(x + "- Older five, added by main.\n") }
			g, a, h := changelogs(changelog, change(approvedBase), change(approved), far(approvedBase), far(approved)).build(t)
			c := g.checkBoth(block, a, h)
			c.is(t, "same")
			c.strictly(t)
		})
	}
}

func TestReleaseGoCheckChangesNoOtherResult(t *testing.T) {
	block := releaseCheck(t)
	t.Run("AC7 — no CHANGELOG.md: as today", func(t *testing.T) {
		t.Parallel()
		s := movedBy(changelog)
		s.each(func(f files) { delete(f, changelog) })
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "same")
		if len(c.lines) != 1 || !equal(c.lines, "app.txt") {
			t.Errorf("lines %v", c.lines)
		}
	})
	t.Run("AC7 — the topic does not touch CHANGELOG.md: as today", func(t *testing.T) {
		t.Parallel()
		g, a, h := changelogs(changelog, approvedBase, approvedBase, shipped(""), shipped("")).build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "same")
		if len(c.lines) != 1 || !equal(c.lines, "app.txt") {
			t.Errorf("lines %v", c.lines)
		}
	})
	for _, path := range []string{"docs/CHANGELOG.md", "changelog.md", "CHANGES.md"} {
		t.Run("AC7 — the entry moved in "+path+": the Go falls as today", func(t *testing.T) {
			t.Parallel()
			g, a, h := movedBy(path).build(t)
			g.checkBoth(block, a, h).is(t, "differs "+path)
		})
	}
	t.Run("AC7 — the entry moved in CHANGELOG.md and in docs/CHANGELOG.md: the Go falls, naming the second only", func(t *testing.T) {
		t.Parallel()
		s := movedBy(changelog)
		s.each(func(f files) { f["docs/CHANGELOG.md"] = f[changelog] })
		g, a, h := s.build(t)
		c := g.checkBoth(block, a, h)
		c.is(t, "differs docs/CHANGELOG.md")
		c.moved(t)
	})
	t.Run("AC7 — <A> is not an ancestor of <H>, and the entry moved: the Go falls", func(t *testing.T) {
		t.Parallel()
		s := movedBy(changelog)
		g, a, _ := s.build(t)
		h := g.commitTree(s.h, g.git("rev-parse", "refs/remotes/origin/main"))
		g.git("reset", "-q", "--hard")
		c := g.checkBoth(block, a, h)
		c.is(t, "differs ")
		c.moved(t)
	})
}

// goCheck is the "Release Go check" of a review SOUL.
func goCheck(t *testing.T, r rendered) string {
	t.Helper()
	sec := block(r.souls["review"], "**Release Go check:**", "**Noise rule:**")
	if sec == "" {
		t.Fatalf("%s: review's SOUL has no Release Go check", r.name)
	}
	return sec
}

func TestReviewSaysWhatTheEntryLineMeans(t *testing.T) {
	const reads = "only `main` came in (`CHANGELOG.md`: same entry, only its surroundings moved)"
	for _, r := range renderAll(t) {
		t.Run("AC3 — "+r.name+": the line, the comment's row and its result", func(t *testing.T) {
			where, sec := r.name+"/review", goCheck(t, r)
			// The text only: the block may hold the same words.
			sec = shBlock.ReplaceAllString(sec, "")
			says(t, where, sec, "that the line means compared by its entry, not by its surroundings",
				`\(entry moved\)`, `\bcompared by (its|the) entry\b`, `\bnot\b.*\bsurroundings\b`)
			says(t, where, sec, "that the comment's row copies the path with (entry moved)",
				`\brow\b`, `\bpath\b`, `\(entry moved\)`)
			if !strings.Contains(collapse(sec), reads) {
				t.Errorf("%s does not give the result %q", where, reads)
			}
		})
		t.Run("AC3 — "+r.name+": a block that fails, or prints no line for a file, is never same", func(t *testing.T) {
			says(t, r.name+"/review", shBlock.ReplaceAllString(goCheck(t, r), ""), "that a failed block or a missing line is never `same`",
				`\bblock\b`, `\bfails?\b`, `\bno line\b|\bmissing\b|\bwithout a line\b`, "\\bnever\\b.*\\bsame\\b")
		})
		t.Run("AC3 — "+r.name+": the comment's heading, table header and marker are today's", func(t *testing.T) {
			sec := goCheck(t, r)
			for _, l := range []string{
				"### 🔍 review — Release Go check",
				"| File | Approved | Now | Same |\n|---|---|---|---|",
				"<!-- factory:release-check approved=<A> base=<B> head=<H> main=<N> result=<same|differs> -->",
			} {
				if n := strings.Count("\n"+sec+"\n", "\n"+l+"\n"); n != 1 {
					t.Errorf("%s: %q is there %d times, want once", r.name, l, n)
				}
			}
		})
	}
}

func TestReleaseGoCheckIsTheSameOnBothForges(t *testing.T) {
	var blocks []string
	for _, r := range renderAll(t) {
		var found []string
		for _, b := range shBlocks(r.souls["review"]) {
			if strings.Contains(b, "fp() {") {
				found = append(found, b)
			}
		}
		if len(found) != 1 {
			t.Fatalf("AC8 — %s: %d blocks define fp(), want 1", r.name, len(found))
		}
		blocks = append(blocks, found[0])
	}
	t.Run("AC8 — the block is the same for GitHub and GitLab", func(t *testing.T) {
		if blocks[0] != blocks[1] {
			t.Errorf("the blocks differ\n%s", firstDiff(blocks[0], blocks[1]))
		}
	})
	t.Run("AC8 — the block calls no forge command", func(t *testing.T) {
		if m := regexp.MustCompile(`\b(gh|glab|squad|curl|wget|jq|python3?|perl|node)\b`).FindString(blocks[0]); m != "" {
			t.Errorf("the block uses %s: only git and the standard text tools are allowed", m)
		}
	})
	t.Run("AC8 — the block runs with only git and the standard text tools", func(t *testing.T) {
		bin := t.TempDir()
		for _, c := range []string{"git", "awk", "sed", "sha256sum", "cut", "sort", "tr", "head", "tail", "wc", "grep", "cat", "cmp", "uniq", "printf", "test", "expr", "tee", "paste", "od", "comm", "join", "nl", "tac"} {
			if p, err := exec.LookPath(c); err == nil {
				if err := os.Symlink(p, filepath.Join(bin, c)); err != nil {
					t.Fatal(err)
				}
			}
		}
		g, a, h := movedBy(changelog).build(t)
		_, want := g.check(blocks[0], a, h)
		if got := g.checkBoth("PATH='"+bin+"'\n"+blocks[0], a, h).lines; !reflect.DeepEqual(got, want) {
			t.Errorf("lines %v, want those with every tool, %v", got, want)
		}
	})
}

func TestTheDocumentsTellWhenAGoHolds(t *testing.T) {
	kit := kitDir(t)
	holds := func(t *testing.T, where, text string) {
		t.Helper()
		says(t, where, text, "that the Go holds when the topic's entry in CHANGELOG.md is unchanged, under ## [Unreleased], and only its surroundings moved",
			`\bGo\b`, `\b(holds?|kept|keeps?)\b`, `CHANGELOG\.md`, `\bentry\b`, `\b(unchanged|same|not change|not changed)\b`,
			`\[Unreleased\]`, `\bsurround|\baround\b`)
	}
	t.Run("AC9 — squad/FLOW.md, rule 10", func(t *testing.T) {
		for _, r := range renderAll(t) {
			rule := block(r.flow, "10. **Release ships one topic at a time", "11. ", "#")
			holds(t, r.name+"/FLOW.md rule 10", rule)
		}
	})
	for _, b := range []string{"review", "gatekeeper", "release"} {
		t.Run("AC9 — docs/bots/"+b+".md", func(t *testing.T) {
			holds(t, "docs/bots/"+b+".md", read(t, kit, "docs", "bots", b+".md"))
		})
	}
	t.Run("AC9 — docs/bots/review.md: which changelog, and any other is compared strictly", func(t *testing.T) {
		doc := read(t, kit, "docs", "bots", "review.md")
		says(t, "docs/bots/review.md", doc, "that the changelog is the root CHANGELOG.md, with ## [Unreleased] and ## [x.y.z] headings",
			`\broot\b`, `CHANGELOG\.md`, `## \[Unreleased\]`, `## \[x\.y\.z\]`)
		says(t, "docs/bots/review.md", doc, "that any other changelog is compared strictly", `\b(other|else|otherwise)\b`, `\bstrict`)
	})
	t.Run("AC9 — CHANGELOG.md tells it to users", func(t *testing.T) {
		// The section keeps its text when a release puts it under a version.
		found := ""
		for _, sec := range strings.Split(read(t, kit, "CHANGELOG.md"), "\n## ") {
			if strings.Contains(sec, "/issues/111)") {
				found += sec + "\n\n"
			}
		}
		if found == "" {
			t.Fatal("CHANGELOG.md has no section that links /issues/111")
		}
		says(t, "the changelog section of #111", found, "that a release Go holds when only the surroundings of the changelog entry moved",
			`\bGo\b`, `\b(holds?|kept|keeps?)\b`, `\bchangelog\b`, `\bentry\b`, `\bsurround|\baround\b`)
	})
}
