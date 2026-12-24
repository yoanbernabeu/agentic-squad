package split

import (
	"strings"
	"testing"
	"time"
)

// planBody is a valid plan; its hash is split.py's digest of the same value.
const planBody = "Plan:\n```factory-split\n{\"version\": 1, \"subtopics\": [{\"title\": \"One \u00e9\", \"problem\": \"p1\\nline\", \"criteria\": [\"c1\"], \"after\": [], \"inactive\": \"waits\"}, {\"title\": \"Two\", \"problem\": \"p2\", \"criteria\": [\"c2\", \"c3\"], \"after\": [1], \"inactive\": \"waits too\"}, {\"title\": \"Three\", \"problem\": \"p3\", \"criteria\": [\"c4\"], \"after\": [1, 2], \"activates\": \"all\"}]}\n```\n"

const planHash = "d6407c87c57e8a517c359c4f95e04bd6808d3e5e76b2c0229ae01b9fc48dc65d"

func TestDigestMatchesSplitPy(t *testing.T) {
	_, h, err := Check(planBody)
	if err != nil || h != planHash {
		t.Fatalf("Check = %s, %v; want %s", h, err, planHash)
	}
}

func TestCheckRefuses(t *testing.T) {
	block := func(s string) string { return "```factory-split\n" + s + "\n```" }
	cases := map[string]string{
		block(`{"version": 1, "version": 1}`):                   "the block is not valid JSON (duplicate key 'version')",
		block(`{"version": NaN}`):                               "the block is not valid JSON (NaN is not JSON)",
		block(`{"version": 2, "subtopics": []}`):                "version: must be the integer 1",
		block(`[1,`):                                            "the block is not valid JSON (Expecting value: line 1 column 4 (char 3))",
		"no block":                                              "no factory-split block",
		block("{}") + "\n" + block("{}"):                        "2 factory-split blocks, expected one",
		"```factory-split\n{}":                                  "the factory-split block is not closed by a ``` line",
		strings.Replace(planBody, `"c1"`, `"Depends on #4"`, 1): "subtopics[1].criteria[1]: a line that reads as a dependency (Depends on #n)",
		strings.Replace(planBody, `"c1"`, `"part of it"`, 1):    "subtopics[1].criteria[1]: a line that starts with 'part of'",
		strings.Replace(planBody, `[1, 2]`, `[1]`, 1):           "subtopics[3].after: misses 2 (the last sub-topic comes after every other)",
		strings.Replace(planBody, `[1, 2]`, `[1, 2.0]`, 1):      "subtopics[3].after: 2.0 is not an integer",
	}
	for body, want := range cases {
		if _, _, err := Check(body); err == nil || err.Error() != want {
			t.Errorf("Check(%q) = %v, want %q", body, err, want)
		}
	}
}

func TestPartOf(t *testing.T) {
	m := "<!-- factory:part parent=7 piece=2 of=3 plan=99 sha256=" + planHash + " -->"
	if p, ok := PartOf("x\n" + m + "\r\n"); !ok || p.Parent != 7 || p.Piece != 2 || p.Of != 3 || p.Plan != 99 {
		t.Errorf("PartOf = %+v %v", p, ok)
	}
	if _, ok := PartOf(m + "\n" + m); ok {
		t.Error("two markers must not count")
	}
	if _, ok := PartOf(strings.Replace(m, "piece=2 of=3", "piece=4 of=3", 1)); ok {
		t.Error("a piece past of must not count")
	}
}

func TestWhen(t *testing.T) {
	a, err1 := When("2026-12-01T10:00:00Z")
	b, err2 := When("2026-12-01T11:00:00.123+01:00")
	if err1 != nil || err2 != nil || !a.Equal(b.Add(-123*time.Millisecond)) {
		t.Errorf("When: %v %v %v %v", a, b, err1, err2)
	}
	if _, err := When(12); err == nil || err.Error() != "unexpected answer: a time is not a string" {
		t.Errorf("When(12) = %v", err)
	}
	if _, err := When("yesterday"); err == nil || err.Error() != "unexpected answer: 'yesterday' is not a time" {
		t.Errorf("When(yesterday) = %v", err)
	}
}
