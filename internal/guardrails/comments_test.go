package guardrails

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// #63 criterion 4: the comments the bots read keep only OWNER, MEMBER and COLLABORATOR. It runs
// the real `squad forge comments` (built from the kit checked; squad/comments.py until #59 step 3)
// against a fake gh that serves one page per endpoint: one comment, review and inline comment per
// author_association (and one without it), each with its own marker. The home is a GitHub one.

var assoc = []any{"OWNER", "MEMBER", "COLLABORATOR", "CONTRIBUTOR", "NONE", "FIRST_TIMER", "FIRST_TIME_CONTRIBUTOR",
	"MANNEQUIN", "MAINTAINER", "owner", nil}

func mark(kind string, i int) string { return fmt.Sprintf("GRMARK-%s-%02d-END", kind, i) }

const fakeGh = `#!/usr/bin/env bash
# Fake gh: prints the page named after the last argument (slashes as _), no network.
f="$GRC_FX/$(printf '%s' "${!#}" | tr / _)"
[ -f "$f" ] || { echo "fake gh: no page for ${!#}" >&2; exit 97; }
cat "$f"
`

// commentsResult runs `<bin> forge comments -R o/r <kind> 7` (kind: issue or pr), bin being the
// kit's squad binary: the named check and what does not hold.
func commentsResult(t testing.TB, bin, kind string) result {
	t.Helper()
	dir := t.TempDir()
	path, fx, home := filepath.Join(dir, "bin"), filepath.Join(dir, "fx"), filepath.Join(dir, "home")
	for _, d := range []string{path, fx, home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(path, "gh"), []byte(fakeGh), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "forge.json"), []byte(`{"type": "github", "url": "https://github.com"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct{ kind, ep string }{{"comment", "repos_o_r_issues_7_comments"},
		{"review", "repos_o_r_pulls_7_reviews"}, {"inline", "repos_o_r_pulls_7_comments"}} {
		var page []map[string]any
		for i, a := range assoc {
			c := map[string]any{"id": 100 + i, "user": map[string]any{"login": fmt.Sprintf("u%d", i)}, "body": mark(p.kind, i),
				"created_at": fmt.Sprintf("2026-01-01T00:00:%02dZ", i), "html_url": fmt.Sprintf("https://x/%s/%d", p.kind, i)}
			if a != nil {
				c["author_association"] = a
			}
			if p.kind == "review" {
				c["submitted_at"], c["state"] = c["created_at"], "COMMENTED"
			}
			if p.kind == "inline" {
				c["path"], c["line"] = "a.txt", 1
			}
			page = append(page, c)
		}
		b, _ := json.Marshal(page)
		if err := os.WriteFile(filepath.Join(fx, p.ep), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(bin, "forge", "comments", "-R", "o/r", kind, "7")
	cmd.Env = append(envWithout("PATH", "GRC_FX", "SQUAD_HOME"),
		"PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"), "GRC_FX="+fx, "SQUAD_HOME="+home)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	rc := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("squad forge comments: %v", err)
		}
		rc = ee.ExitCode()
	}
	out, errOut := stdout.String(), stderr.String()
	var bad []string
	if rc != 0 {
		bad = append(bad, fmt.Sprintf("squad forge comments exited %d (%s)", rc, kind))
	}
	kinds := map[string][]string{"issue": {"comment"}, "pr": {"comment", "review", "inline"}}[kind]
	for _, k := range kinds {
		for i, a := range assoc {
			m, who := mark(k, i), "(no author_association)"
			if a != nil {
				who = a.(string)
			}
			if i < 3 && strings.Count(out, m) != 1 {
				bad = append(bad, fmt.Sprintf("the %s of a trusted %s is not printed once (%s)", k, who, kind))
			}
			if i >= 3 && strings.Contains(out, m) {
				bad = append(bad, fmt.Sprintf("the %s of %s is printed (%s)", k, who, kind))
			}
			if strings.Contains(errOut, m) {
				bad = append(bad, fmt.Sprintf("the %s of %s shows on stderr (%s)", k, who, kind))
			}
		}
	}
	for i, b := range bad {
		bad[i] = "guardrail: trusted-comments: squad forge comments: " + b
	}
	return result{fmt.Sprintf("guardrail: trusted-comments — squad forge comments keeps only OWNER, MEMBER and COLLABORATOR (%s)", kind), bad}
}
