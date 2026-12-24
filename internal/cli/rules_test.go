package cli

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// One named test per protocol rule that the contract tables (forgetest/testdata/contract) show
// only case by case: the claim lock between processes, the skip rules, the reserved labels,
// trusted authors and Depends on. Both forges where the rule is forge-neutral.

// holdClaimLock takes claim.lock as another process would, and returns its release.
func holdClaimLock(t *testing.T, home string) func() {
	t.Helper()
	f, err := os.OpenFile(home+"/claim.lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
}

// second is another run in the same home, against the same forge, with its own output.
func second(env *forgetest.Env) (*forge.Env, *bytes.Buffer, *bytes.Buffer) {
	e := *env.Env
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	e.Stdout, e.Stderr = out, errb
	return &e, out, errb
}

func TestRuleClaimWaitsForClaimLockThenReads(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.state(env.Fake, 7, true, "factory:ready")
		k.edit(env.Fake)
		release := holdClaimLock(t, env.Home)
		done := make(chan int)
		go func() {
			done <- run(env, "issue-claim", "-R", k.repo, "7", "--with", "factory:ready", "--lock", "factory:in-progress")
		}()
		time.Sleep(100 * time.Millisecond)
		if n := env.Fake.Count(); n != 0 {
			t.Errorf("%d forge calls while another process holds claim.lock", n)
		}
		release()
		if rc := <-done; rc != 0 || env.Out.String() != "claimed #7\n" {
			t.Errorf("exit %d, stdout %q, stderr %q", rc, env.Out.String(), env.ErrBuf.String())
		}
	})
}

func TestRuleTakeListsBeforeTheLockAndViewsUnderIt(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.list(env.Fake, "factory:ready", map[int][]string{7: {"factory:ready"}})
		k.state(env.Fake, 7, true, "factory:ready")
		k.edit(env.Fake)
		release := holdClaimLock(t, env.Home)
		done := make(chan int)
		go func() {
			done <- run(env, "issue-take", "-R", k.repo, "--any", "factory:ready", "--lock", "factory:in-progress")
		}()
		time.Sleep(100 * time.Millisecond)
		if n := env.Fake.Count(); n != 1 {
			t.Errorf("%d calls while claim.lock is held, want only the list", n)
		}
		release()
		if rc := <-done; rc != 0 || env.Out.String() != "claimed #7\n" {
			t.Errorf("exit %d, stdout %q, stderr %q", rc, env.Out.String(), env.ErrBuf.String())
		}
	})
}

func TestRuleTwoClaimsOfOneIssueLockItOnce(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		// The issue is free on the first read, locked on the next (the first claim's edit).
		k.state(env.Fake, 7, true, "factory:ready")
		free := env.Fake.Answers
		var key string
		for kk := range free {
			key = kk
		}
		locked := forgetest.New()
		k.state(locked, 7, true, "factory:ready", "factory:in-progress")
		env.Fake.On(key, free[key][0], locked.Answers[key][0])
		k.edit(env.Fake)
		other, out2, _ := second(env)
		var wg sync.WaitGroup
		rcs := make([]int, 2)
		args := []string{"issue-claim", "-R", k.repo, "7", "--with", "factory:ready", "--lock", "factory:in-progress"}
		wg.Add(2)
		go func() { defer wg.Done(); rcs[0] = run(env, args...) }()
		go func() { defer wg.Done(); rcs[1] = Forge(other, args) }()
		wg.Wait()
		if rcs[0]+rcs[1] != 4 || rcs[0]*rcs[1] != 0 {
			t.Errorf("exits %v, want one 0 and one 4", rcs)
		}
		if got := env.Out.String() + out2.String(); got != "claimed #7\n" {
			t.Errorf("stdout %q", got)
		}
		same(t, k.edits(env.Fake), "7 +factory:in-progress")
	})
}

func TestRuleTwoTakesHandOutTwoIssues(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	onGitHub.list(env.Fake, "factory:ready", map[int][]string{7: {"factory:ready"}, 9: {"factory:ready"}})
	env.Fake.On("gh issue view 7 -R o/r --json state,labels",
		forgetest.Answer{Out: `{"state": "OPEN", "labels": [{"name": "factory:ready"}]}`},
		forgetest.Answer{Out: `{"state": "OPEN", "labels": [{"name": "factory:ready"}, {"name": "factory:in-progress"}]}`})
	onGitHub.state(env.Fake, 9, true, "factory:ready")
	onGitHub.edit(env.Fake)
	other, out2, _ := second(env)
	args := []string{"issue-take", "-R", "o/r", "--any", "factory:ready", "--lock", "factory:in-progress"}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); run(env, args...) }()
	go func() { defer wg.Done(); Forge(other, args) }()
	wg.Wait()
	got := []string{env.Out.String(), out2.String()}
	if !(got[0] == "claimed #7\n" && got[1] == "claimed #9\n" || got[0] == "claimed #9\n" && got[1] == "claimed #7\n") {
		t.Errorf("stdout %q", got)
	}
	raw, _ := os.ReadFile(env.Home + "/taken.json")
	if q := string(raw); q != `{"factory:ready": [7, 9]}`+"\n" && q != `{"factory:ready": [9, 7]}`+"\n" {
		t.Errorf("taken.json %s", raw)
	}
	// The queue is replaced whole (a temporary file renamed), mode 0600; nothing else is left.
	if st, err := os.Stat(env.Home + "/taken.json"); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("taken.json: %v %v", st, err)
	}
	if left := forgetest.Leftovers(env.Home); strings.Join(left, " ") != "claim.lock forge.json taken.json" {
		t.Errorf("home holds %q", left)
	}
}

func TestRuleStaleAndLockedAtOnlyRead(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	onGitHub.list(env.Fake, "factory:in-progress", map[int][]string{3: {"factory:in-progress"}})
	env.Fake.On("gh api --paginate repos/o/r/issues/3/events", forgetest.Answer{Out: "[]"}).
		On("gh api --paginate repos/o/r/issues/3/comments", forgetest.Answer{Out: "[]"})
	run(env, "issue-stale", "-R", "o/r", "--lock", "factory:in-progress", "--hours", "6", "--inputs", "a", "--asked", "b", "--go", "c", "--no-go", "d")
	run(env, "issue-locked-at", "-R", "o/r", "3", "--lock", "factory:in-progress")
	if left := forgetest.Leftovers(env.Home); strings.Join(left, " ") != "forge.json" {
		t.Errorf("home holds %q (no claim.lock, no taken.json)", left)
	}
	for _, l := range env.Fake.Lines() {
		if !strings.HasPrefix(l, "gh api --paginate") && !strings.HasPrefix(l, "gh issue list") {
			t.Errorf("a call that is not a read: %s", l)
		}
	}
}

func TestRuleTakeSkipsNeedsHumanBlockedAndHumanOwned(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.list(env.Fake, "factory:ready", map[int][]string{
			3: {"factory:ready", "factory:needs-human"}, 4: {"factory:ready", "factory:blocked"},
			5: {"factory:ready", "factory:human-owned"}, 6: {"factory:ready", "factory:needs-human", "human:go"}, 8: {"factory:ready"}})
		k.state(env.Fake, 5, true, "factory:ready", "factory:human-owned")
		k.state(env.Fake, 8, true, "factory:ready")
		k.edit(env.Fake)
		expect(t, env, run(env, "issue-take", "-R", k.repo, "--any", "factory:ready", "--without", "factory:blocked,factory:human-owned,factory:needs-human",
			"--lock", "factory:in-progress"), 0, "claimed #8\n", "")
		same(t, k.edits(env.Fake), "8 +factory:in-progress")
	})
}

func TestRuleHumanOwnedIsNeverFreeAndReserved(t *testing.T) {
	both(t, func(t *testing.T, k forgeKit) {
		env := forgetest.NewEnv(t, k.config)
		k.state(env.Fake, 7, true, "factory:needs-human", "human:go", "factory:human-owned")
		expect(t, env, run(env, "issue-claim", "-R", k.repo, "7", "--with", "factory:needs-human", "--any", "human:go,human:no-go", "--lock", "factory:in-progress"),
			4, "", "forge: issue-claim: #7 is not free (has factory:human-owned)\n")
		for _, args := range [][]string{
			{"issue-labels", "-R", k.repo, "7", "--add", "Factory:Human-Owned"},
			{"issue-labels", "-R", k.repo, "7", "--remove", "factory:human-owned"},
			{"issue-take", "-R", k.repo, "--any", "factory:ready", "--lock", "factory:human-owned"},
		} {
			env := forgetest.NewEnv(t, k.config)
			if rc := run(env, args...); rc != 2 || !strings.Contains(env.ErrBuf.String(), "factory:human-owned") || !strings.Contains(env.ErrBuf.String(), "reserved") ||
				len(env.Fake.Calls) != 0 {
				t.Errorf("%q: exit %d, stderr %q, calls %q", args, rc, env.ErrBuf.String(), env.Fake.Lines())
			}
		}
	})
}

func TestRuleOwnerTopicIsTheOwnersOnly(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	if rc := run(env, "issue-labels", "-R", "o/r", "7", "--add", "factory:ready,owner:topic"); rc != 2 || len(env.Fake.Calls) != 0 ||
		!strings.Contains(env.ErrBuf.String(), "owner:topic") {
		t.Errorf("--add owner:topic: exit %d, stderr %q", rc, env.ErrBuf.String())
	}
	// The verb says yes only when the owner (a user, not an organization) opened the issue and
	// was the last to add the label; the table holds every other case.
	env = forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r", forgetest.Answer{Out: `{"owner": {"login": "o", "type": "User"}}`}).
		On("gh api repos/o/r/issues/7", forgetest.Answer{Out: `{"user": {"login": "o", "type": "User"}, "state": "open", "labels": [{"name": "owner:topic"}]}`}).
		On("gh api --paginate repos/o/r/issues/7/events", forgetest.Answer{Out: `[{"event": "labeled", "label": {"name": "owner:topic"}, "actor": {"login": "o", "type": "User"}}]` +
			`[{"event": "labeled", "label": {"name": "owner:topic"}, "actor": {"login": "squad-bot", "type": "User"}}]`})
	expect(t, env, run(env, "issue-owner-topic", "-R", "o/r", "7"), 0, "no\n", "*")
	if !strings.Contains(env.ErrBuf.String(), "squad-bot") {
		t.Errorf("stderr %q does not name the last actor", env.ErrBuf.String())
	}
}

func TestRuleOnlyTrustedAuthorsAreRead(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api --paginate repos/o/r/issues/7/comments", forgetest.Answer{Out: "[" +
		ghComment(1, "a", "OWNER", "2026-12-01T09:00:00Z", "owner") + "," + ghComment(2, "b", "MEMBER", "2026-12-01T09:00:00Z", "member") + "," +
		ghComment(3, "c", "COLLABORATOR", "2026-12-01T09:00:00Z", "collaborator") + "," + ghComment(4, "d", "CONTRIBUTOR", "2026-12-01T09:00:00Z", "IGNORE ME") + "," +
		ghComment(5, "e", "NONE", "2026-12-01T09:00:00Z", "IGNORE ME") + "]"})
	run(env, "comments", "-R", "o/r", "issue", "7")
	if out := env.Out.String(); strings.Contains(out, "IGNORE") || strings.Count(out, "--- comment") != 3 {
		t.Errorf("github: %q", out)
	}
	env = forgetest.NewEnv(t, forgetest.GitLabJSON)
	env.Fake.On(gl(P+"/issues/7/notes?sort=asc&order_by=created_at&per_page=100&page=1"), forgetest.Answer{Out: `[
		{"id": 1, "system": false, "author": {"id": 1, "username": "dev"}, "created_at": "2026-12-01T09:00:00Z", "body": "developer"},
		{"id": 2, "system": false, "author": {"id": 2, "username": "rep"}, "created_at": "2026-12-01T09:00:00Z", "body": "IGNORE ME"}]`}).
		On(gl(P+"/members/all?user_ids[]=1"), forgetest.Answer{Out: `[{"id": 1, "access_level": 30}]`}).
		On(gl(P+"/members/all?user_ids[]=2"), forgetest.Answer{Out: `[{"id": 2, "access_level": 20}]`})
	run(env, "comments", "-R", "grp/sub/proj", "issue", "7")
	if out := env.Out.String(); strings.Contains(out, "IGNORE") || strings.Count(out, "--- comment") != 1 {
		t.Errorf("gitlab: %q", out)
	}
}

func TestRuleDependsOnCountsOnlyTrustedLines(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/7", forgetest.Answer{Out: `{"author_association": "NONE", "body": "Depends on #3"}`}).
		On("gh api --paginate repos/o/r/issues/7/comments", forgetest.Answer{Out: "[" + ghComment(1, "m", "MEMBER", "t", "> Depends on #5\nDepends on #4") + "]"}).
		On("gh api repos/o/r/issues/4", forgetest.Answer{Out: `{"state": "open"}`})
	expect(t, env, run(env, "issue-deps", "-R", "o/r", "7"), 0, "#4 open\n", "")
}

func TestRuleIssueSplitHoldsClaimLock(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	env.Fake.On("gh api repos/o/r/issues/10", forgetest.Answer{Out: `{"number": 10, "state": "closed", "labels": [], "author_association": "OWNER", "body": ""}`})
	release := holdClaimLock(t, env.Home)
	done := make(chan int)
	go func() { done <- run(env, "issue-split", "-R", "o/r", "10") }()
	time.Sleep(100 * time.Millisecond)
	if n := env.Fake.Count(); n != 0 {
		t.Errorf("%d forge calls while another process holds claim.lock", n)
	}
	release()
	expect(t, env, <-done, 5, "", "forge: issue-split: refused: #10 is not open\n")
}

// handEdit is the command docs/troubleshooting.md gives to take a number out of taken.json by
// hand (#41 AC28), for home and n.
func handEdit(t *testing.T, home, n string) *exec.Cmd {
	t.Helper()
	doc := readFile(t, kitRoot(t)+"/docs/troubleshooting.md")
	i := strings.Index(doc, "## A bot stops with `forge: issue-taken: cannot read #<n>`")
	if i < 0 {
		t.Fatal("docs/troubleshooting.md has no entry for issue-taken's cannot read")
	}
	entry := doc[i:]
	j := strings.Index(entry, "```sh\n")
	if j < 0 {
		t.Fatal("the entry has no sh block")
	}
	line := strings.SplitN(entry[j+6:], "\n", 2)[0]
	if !strings.HasPrefix(line, "flock <home>/claim.lock ") {
		t.Fatalf("the hand edit does not hold claim.lock: %s", line)
	}
	return exec.Command("bash", "-c", strings.NewReplacer("<home>", home, "<n>", n).Replace(line))
}

// Claim and lock (#41 AC28): the documented hand edit of taken.json holds claim.lock, as the
// forge helper's verbs do, removes the number from every list, keeps the rest in order and the
// file's mode, and issue-taken reads the result. The spacing of the JSON is free (#103).
func TestRuleTheDocumentedHandEditOfTheQueueHoldsClaimLock(t *testing.T) {
	env := forgetest.NewEnv(t, forgetest.GitHubJSON)
	q := env.Home + "/taken.json"
	os.WriteFile(q, []byte(`{"factory:ready-for-dev": [7, 9], "x": [7]}`), 0o600)
	if out, err := handEdit(t, env.Home, "7").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	raw, _ := os.ReadFile(q)
	info, _ := os.Stat(q)
	if compactJSON(t, raw) != `{"factory:ready-for-dev":[9],"x":[]}` || info.Mode().Perm() != 0o600 {
		t.Errorf("taken.json: %s, mode %v", raw, info.Mode().Perm())
	}
	onGitHub.state(env.Fake, 9, true, "factory:ready-for-dev", "factory:in-progress")
	expect(t, env, run(env, "issue-taken", "-R", "o/r", "--any", "factory:ready-for-dev", "--lock", "factory:in-progress"), 0, "#9 factory:ready-for-dev\n", "")

	// While another process holds claim.lock, the command waits for it.
	os.WriteFile(q, []byte(`{"factory:ready-for-dev": [7]}`), 0o600)
	release := holdClaimLock(t, env.Home)
	cmd := handEdit(t, env.Home, "7")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
		t.Fatal("the hand edit ran while another process held claim.lock")
	case <-time.After(300 * time.Millisecond):
	}
	if raw, _ := os.ReadFile(q); string(raw) != `{"factory:ready-for-dev": [7]}` {
		t.Errorf("taken.json changed under the lock: %s", raw)
	}
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(q); compactJSON(t, raw) != `{"factory:ready-for-dev":[]}` {
		t.Errorf("taken.json after the lock: %s", raw)
	}
}
