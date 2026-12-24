package cli

import (
	"strings"
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// cr-merge at the approved commit (#110). Its cases are in the forge contract
// (internal/forge/forgetest/testdata/contract/cr-merge.json, "AC1" to "AC7"), byte for byte. Here
// is the one whose message the spec does not give word for word.
func TestCrMergeOfAPullRequestMergedAtAnotherCommit(t *testing.T) {
	approved, merged := strings.Repeat("a1b2c3d4", 5), strings.Repeat("0f1e2d3c", 5)
	for _, method := range []string{"squash", "merge", "rebase"} {
		t.Run("AC2 — "+method+": already merged at another commit is a failure that names both", func(t *testing.T) {
			env := forgetest.NewEnv(t, forgetest.GitHubJSON)
			env.Fake.On("gh api repos/o/r/pulls/3", forgetest.Answer{Out: `{"number": 3, "state": "closed", "merged": true, "commits": 1, "head": {"sha": "` + merged + `"},
				"base": {"ref": "main", "repo": {"allow_merge_commit": true, "allow_squash_merge": true, "allow_rebase_merge": true}}}`}).
				On("gh pr merge", forgetest.Answer{})
			expect(t, env, run(env, "cr-merge", "-R", "o/r", "3", "--method", method, "--match-head", approved), 1, "", "*")
			for _, want := range []string{"forge: cr-merge: ", merged, approved} {
				if !strings.Contains(env.ErrBuf.String(), want) {
					t.Errorf("stderr %q does not hold %q", env.ErrBuf.String(), want)
				}
			}
			if l := env.Fake.Lines(); len(l) != 1 || l[0] != "gh api repos/o/r/pulls/3" {
				t.Errorf("calls %q, want only the read of the pull request", l)
			}
		})
	}
}
