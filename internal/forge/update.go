package forge

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// cr-update (#134): bring an approved branch up to date with its base branch, prove that only clean
// merges of that branch came in since the owner's release Go, and wait for the checks. The merge is
// computed by `git merge-tree` and written by `git commit-tree`: nothing is checked out, and the
// clone's branches, index and files are never touched. Exit codes: 0 `ready`, 5 `back` (a refusal),
// 1 anything it cannot tell, with nothing on stdout: release merges on `ready`.

const (
	updateMax       = 3 // merges of the base since the Go
	updateTick      = 30 * time.Second
	updateWait      = time.Hour // on one commit
	updateUnread    = 10        // unreadable reads in a row
	updateOverReads = 2         // reads in a row that find every check over
)

// Update is the cr-update verb. covered is the commits the owner's Go covers, none without one.
func Update(e *Env, f ProtectedForge, repo string, a Args, covered func(*Env) ([]string, error)) int {
	// What the forge's tools say goes in the error, on its line.
	var said bytes.Buffer
	quiet := *e
	quiet.Stderr = &said
	u := update{e: &quiet, f: f, repo: repo, n: a.S("n"), topic: a.S("--issue"), base: a.S("--base"), covered: covered, said: &said}
	u.g = gitClone{e: &quiet, dir: a.S("--clone"), noHooks: true}
	out, err := u.run()
	return answer(e, "cr-update", out, err)
}

type update struct {
	e                    *Env
	f                    ProtectedForge
	g                    gitClone
	repo, n, topic, base string
	covered              func(*Env) ([]string, error)
	said                 *bytes.Buffer
	pr                   Change // its Head follows what is pushed
}

// forgeError is an error of the forge, with what its tool said since the last call.
func (u *update) forgeError(what string, err error) error {
	return fmt.Errorf("%s: %w %.300s", what, err, pyjson.OneLine(u.said.String()))
}

func (u *update) run() (string, error) {
	var err error
	if u.pr, err = u.f.Change(u.e, u.repo, u.n); err != nil {
		return "", u.forgeError("could not read #"+u.n, err)
	}
	switch {
	case !u.pr.Open || !u.pr.SameRepo || !strings.HasPrefix(u.pr.Branch, "factory/"+u.topic+"-"):
		return "", errors.New("not an open PR of this repo on a factory/" + u.topic + "- branch")
	case u.pr.Base != u.base:
		return "", fmt.Errorf("the PR's base is %s, not %s", shown(u.pr.Base), shown(u.base))
	}
	// In a shallow clone, git answers about commits it does not have.
	if shallow, err := u.g.run("rev-parse", "--is-shallow-repository"); err != nil {
		return "", err
	} else if shallow != "false\n" {
		return "", errors.New("the clone is shallow: the branch's history cannot be told")
	}
	for waited := false; ; waited = true {
		main, err := u.g.fetch(u.pr) // the branch must still be at the head
		if err != nil {
			return "", err
		}
		k, inBranch, err := u.turn(main)
		if err != nil {
			return u.line("back", main, k), err // answer prints the line for a refusal only
		}
		if inBranch && waited {
			return u.line("ready", main, k), nil
		}
		if err := u.wait(); err != nil {
			return "", err
		}
	}
}

func (u *update) line(word, main string, k int) string {
	return fmt.Sprintf("%s %s %s %d\n", word, u.pr.Head, main, k)
}

// turn checks that the Go covers the head and, when main is not in the branch, merges and pushes it:
// the number of merges since the covered commit before that, and whether main was already in.
func (u *update) turn(main string) (k int, inBranch bool, err error) {
	u.said.Reset()
	covered, err := u.covered(u.e)
	if err != nil {
		return 0, false, u.forgeError("no answer", err)
	}
	if len(covered) > 0 {
		if k, err = u.carried(covered, main); err != nil {
			return 0, false, err
		}
	}
	if inBranch, err = u.g.isAncestor(main, u.pr.Head); err != nil || inBranch {
		return k, inBranch, err
	}
	base := shown(u.base)
	if len(covered) == 0 {
		return 0, false, refusal{"no release Go names a commit"}
	}
	if k >= updateMax {
		return k, false, refusal{fmt.Sprintf("%s was already merged %d times since the Go", base, updateMax)}
	}
	m, err := u.g.merge(u.pr.Head, main)
	switch {
	case err != nil:
		return k, false, err
	case !m.clean && len(m.conflicts) == 0: // two renames of one folder, for example
		return k, false, refusal{base + " conflicts with the branch, and git names no file"}
	case !m.clean:
		return k, false, refusal{base + " conflicts with the branch in " + shownPaths(m.conflicts)}
	case len(m.combined) > 0:
		return k, false, refusal{"merging " + base + " combines two versions of " + shownPaths(m.combined) + ": check where the entry lands"}
	}
	out, err := u.g.run("commit-tree", "-p", u.pr.Head, "-p", main,
		"-m", "merge: bring "+u.base+" "+main[:7]+" into #"+u.topic, "-m", "Refs #"+u.topic, "-m", "Factory-Role: dev", m.tree)
	if err != nil {
		return k, false, err
	}
	commit := strings.TrimSuffix(out, "\n")
	if !IsCommit(commit) {
		return k, false, errors.New("unexpected answer: git commit-tree")
	}
	// Never forced: a branch that moved is refused. The clone's settings add no tag and no submodule.
	if _, err := u.g.run("push", "--quiet", "--no-follow-tags", "--recurse-submodules=no", "origin", commit+":refs/heads/"+u.pr.Branch); err != nil {
		return k, false, err
	}
	u.pr.Head = commit
	return k, false, nil
}

// carried follows the first parents from the head to a covered commit: how many there are, every
// one a carried merge, or a refusal that names the first that is not.
func (u *update) carried(covered []string, main string) (int, error) {
	at := u.pr.Head
	for k := 0; ; k++ {
		if contains(covered, at) {
			return k, nil
		}
		first, ok, err := u.g.carriedMerge(at, main)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, refusal{fmt.Sprintf("%s is not a clean merge of %s: the Go does not cover %s", at[:7], shown(u.base), u.pr.Head[:7])}
		}
		at = first
	}
}

// wait returns once the checks of the head are over. A read that cannot be told, or that finds no
// check, never counts as one.
func (u *update) wait() error {
	start, over, unread := u.e.Now(), 0, 0
	for {
		u.said.Reset()
		checks, err := u.f.ChangeChecks(u.e, u.repo, u.n, u.pr)
		if err == nil && len(checks) == 0 {
			err = errors.New("no check")
		}
		if err != nil {
			over = 0
			if unread++; unread == updateUnread {
				return u.forgeError(fmt.Sprintf("could not read the checks of %s, %d times in a row", u.pr.Head, unread), err)
			}
		} else if unread = 0; allOver(checks) {
			if over++; over == updateOverReads {
				return nil
			}
		} else {
			over = 0
		}
		if u.e.Now().Sub(start) >= updateWait {
			return fmt.Errorf("the checks of %s are not over after %d minutes", u.pr.Head, int(updateWait.Minutes()))
		}
		u.e.Sleep(updateTick)
	}
}

func allOver(checks []Check) bool {
	for _, c := range checks {
		switch c.State {
		case CheckPassed, CheckFailed, CheckCancelled, CheckSkipped:
		default:
			return false
		}
	}
	return true
}

// shownPaths is the paths on one line, sorted by their bytes.
func shownPaths(paths []string) string {
	sort.Strings(paths)
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = shown(p)
	}
	return strings.Join(out, ", ")
}

// --- What git says of a merge ---------------------------------------------------------------

// gitMerge is git's own merge of two commits.
type gitMerge struct {
	clean     bool
	tree      string   // of a clean merge
	conflicts []string // the files in conflict
	combined  []string // of a clean merge: the changelogs that are neither parent's
}

func (g gitClone) merge(ours, theirs string) (m gitMerge, err error) {
	out, clean, err := g.ask(true, "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", ours, theirs)
	if err != nil {
		return m, err
	}
	list, err := records(out)
	if err != nil {
		return m, err
	}
	if len(list) == 0 || !IsCommit(list[0]) || clean && len(list) > 1 {
		return m, errors.New("unexpected answer: git merge-tree")
	}
	if m.clean, m.tree = clean, list[0]; !clean {
		m.conflicts = list[1:]
		return m, nil
	}
	var trees [3]map[string]entry
	for i, id := range []string{m.tree, ours, theirs} {
		if trees[i], err = g.tree(id); err != nil {
			return m, err
		}
	}
	for p, x := range trees[0] {
		if x.mode != folderMode && isChangelog(p) && x.id != trees[1][p].id && x.id != trees[2][p].id {
			m.combined = append(m.combined, p)
		}
	}
	return m, nil
}

func isChangelog(p string) bool {
	name := path.Base(p)
	switch strings.ToUpper(strings.TrimSuffix(name, path.Ext(name))) {
	case "CHANGELOG", "CHANGES", "HISTORY":
		return true
	}
	return false
}

func (g gitClone) isAncestor(a, b string) (bool, error) {
	_, yes, err := g.ask(true, "merge-base", "--is-ancestor", a, b)
	return yes, err
}

// carriedMerge says whether a commit is exactly git's clean merge of main, or of a commit main
// holds, in its first parent; no changelog is combined.
func (g gitClone) carriedMerge(commit, main string) (first string, ok bool, err error) {
	out, err := g.run("log", "-1", "--format=%T %P", commit)
	if err != nil {
		return "", false, err
	}
	ids := strings.Fields(out)
	for _, id := range ids {
		if !IsCommit(id) {
			return "", false, errors.New("unexpected answer: git log")
		}
	}
	if len(ids) == 0 {
		return "", false, errors.New("unexpected answer: git log")
	}
	if len(ids) != 3 {
		return "", false, nil
	}
	if ok, err = g.isAncestor(ids[2], main); err != nil || !ok {
		return "", false, err
	}
	m, err := g.merge(ids[1], ids[2])
	return ids[1], err == nil && m.clean && m.tree == ids[0] && len(m.combined) == 0, err
}
