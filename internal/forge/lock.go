package forge

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// Issue is an open issue as a list read gives it: its number and label names.
type Issue struct {
	N     int
	Names []string
}

// Forge is what one forge must offer. The compiler rejects an adapter that misses a method.
type Forge interface {
	// Kind is the forge.json type: "github" or "gitlab".
	Kind() string
	// Do runs every verb that is not a lock, stale-lock or release-queue verb: the exit code.
	Do(e *Env, verb, repo string, a Args) int
	// ClaimLocked is issue-claim, under claim.lock: 0 claimed, 4 not free, 1 on a failure.
	ClaimLocked(e *Env, repo string, a Args) int
	// Labelled lists the open issues carrying one label (not the search). On a failure it says
	// so on stderr and ok is false.
	Labelled(e *Env, verb, repo, label string) (issues []Issue, ok bool)
	// IssueState re-reads one issue: open, and its label names. On a failure ok is false; quiet
	// keeps the forge's own messages for a failed read off stderr.
	IssueState(e *Env, verb, repo string, n int, quiet bool) (open bool, names []string, ok bool)
	// SetLock adds (or removes) the lock label of one issue: false (said on stderr) on a failure.
	SetLock(e *Env, verb, repo string, n int, lock string, add bool) bool
}

// NotFree is the reason an issue is not free (the first that applies), or "" when it is free.
func NotFree(open bool, names []string, a Args) string {
	if !open {
		return "closed"
	}
	if contains(names, HumanOwned) {
		return "has " + HumanOwned
	}
	for _, name := range a.L("--with") {
		if !contains(names, name) {
			return "missing " + name
		}
	}
	if a.Has("--any") && !anyIn(a.L("--any"), names) {
		return "none of " + strings.Join(a.L("--any"), ",")
	}
	for _, name := range a.L("--without") {
		if contains(names, name) {
			return "has " + name
		}
	}
	if contains(names, a.S("--lock")) {
		return "locked by " + a.S("--lock")
	}
	return ""
}

func anyIn(want, names []string) bool {
	for _, x := range want {
		if contains(names, x) {
			return true
		}
	}
	return false
}

// AnyIn says whether names holds at least one of want.
func AnyIn(want, names []string) bool { return anyIn(want, names) }

// Lock is claim.lock, held.
type Lock struct{ f *os.File }

// OpenLock opens claim.lock (mode 0600), saying why on stderr when it cannot.
func (e *Env) OpenLock(verb string) *Lock {
	f, err := os.OpenFile(e.ClaimLock(), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		e.Errf("forge: %s: cannot open %s: %s\n", verb, e.ClaimLock(), Strerror(err))
		return nil
	}
	return &Lock{f}
}

// Hold takes the exclusive lock, waiting for it.
func (l *Lock) Hold() {
	for {
		if err := syscall.Flock(int(l.f.Fd()), syscall.LOCK_EX); err != syscall.EINTR {
			return
		}
	}
}

// Close releases the lock.
func (l *Lock) Close() { l.f.Close() }

// Claim is issue-claim: 0 claimed, 4 not free, 1 on any forge failure (never the forge's own code).
func Claim(e *Env, f Forge, repo string, a Args) int {
	l := e.OpenLock("issue-claim")
	if l == nil {
		return 1
	}
	defer l.Close()
	l.Hold()
	return f.ClaimLocked(e, repo, a)
}

// --- The queue: taken.json ------------------------------------------------------------------

type badQueue struct{}

func (badQueue) Error() string { return "bad queue" }

// queueKey is the queue's key for a list of --any labels: sorted and joined with ','.
func queueKey(anys []string) string {
	s := append([]string(nil), anys...)
	sort.Strings(s)
	return strings.Join(s, ",")
}

func (e *Env) loadQueue() (*pyjson.Object, error) {
	raw, err := os.ReadFile(e.Queue())
	if err != nil {
		if os.IsNotExist(err) {
			return pyjson.NewObject(), nil
		}
		return nil, badQueue{}
	}
	v, err, ok := pyjson.LoadsBytes(raw)
	if !ok || err != nil {
		return nil, badQueue{}
	}
	q, isObj := v.(*pyjson.Object)
	if !isObj {
		return nil, badQueue{}
	}
	for _, k := range q.Keys {
		list, isList := q.Vals[k].([]any)
		if !isList {
			return nil, badQueue{}
		}
		for _, x := range list {
			if !pyjson.IsInt(x) {
				return nil, badQueue{}
			}
		}
	}
	return q, nil
}

// saveQueue replaces taken.json atomically (a temporary file in the same folder, then a
// rename), mode 0600.
func (e *Env) saveQueue(q *pyjson.Object) error {
	tmp, err := os.CreateTemp(e.Home, ".taken.*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.WriteString(pyjson.DumpASCII(q) + "\n")
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, e.Queue())
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

func (e *Env) badQueue() int {
	e.Errf("forge: %s is not a valid queue\n", e.Queue())
	return 3
}

func ints(v any) []any { l, _ := v.([]any); return l }

func sameInt(x any, n int) bool { return pyjson.Equal(x, int64(n)) }

// took is issue-take, once #n is locked: record it in the queue under its --any key.
func (e *Env) took(verb string, q *pyjson.Object, anys []string, n int) int {
	out := pyjson.NewObject()
	for _, k := range q.Keys {
		kept := []any{}
		for _, x := range ints(q.Vals[k]) {
			if !sameInt(x, n) {
				kept = append(kept, x)
			}
		}
		out.Set(k, kept)
	}
	key := queueKey(anys)
	out.Set(key, append(ints(out.Get(key)), int64(n)))
	if err := e.saveQueue(out); err != nil {
		e.Errf("forge: %s: #%d is locked but %s cannot be written: %s\n", verb, n, e.Queue(), Strerror(err))
		return 1
	}
	e.Outf("claimed #%d\n", n)
	return 0
}

// Take is issue-take: 0 took the oldest free issue, 4 no free issue, 1 on any forge failure.
func Take(e *Env, f Forge, repo string, a Args) int {
	verb, anys, without, lock := "issue-take", a.L("--any"), a.L("--without"), a.S("--lock")
	if _, err := e.loadQueue(); err != nil {
		return e.badQueue()
	}
	// The list is read before the lock, to keep each hold short; the lock check is the re-read.
	cand := map[int]bool{}
	for _, label := range anys {
		issues, ok := f.Labelled(e, verb, repo, label)
		if !ok {
			return 1
		}
		for _, it := range issues {
			if anyIn(anys, it.Names) && !anyIn(without, it.Names) && !contains(it.Names, lock) {
				cand[it.N] = true
			}
		}
	}
	l := e.OpenLock(verb)
	if l == nil {
		return 1
	}
	defer l.Close()
	l.Hold()
	nums := make([]int, 0, len(cand))
	for n := range cand {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	free := Args{"--with": []string{}, "--any": anys, "--without": without, "--lock": lock}
	for _, n := range nums {
		open, names, ok := f.IssueState(e, verb, repo, n, false)
		if !ok {
			return 1
		}
		if NotFree(open, names, free) != "" {
			continue
		}
		q, err := e.loadQueue()
		if err != nil {
			return e.badQueue()
		}
		if !f.SetLock(e, verb, repo, n, lock, true) {
			return 1
		}
		return e.took(verb, q, anys, n)
	}
	e.Errf("forge: %s: no free issue with %s\n", verb, strings.Join(anys, ","))
	return 4
}

// takenElsewhere looks, for issue-taken, at the records of the other lists that share a label with
// the asked one: the keys, sorted, of those with a live topic (open, locked, with a label of that
// record's list), and whether a number could not be read. It changes nothing, on the forge or in
// the queue. A record is read up to its first live topic.
func takenElsewhere(e *Env, f Forge, repo string, q *pyjson.Object, a Args) (live []string, unreadable bool) {
	verb, anys, lock := "issue-taken", a.L("--any"), a.S("--lock")
	keys := append([]string(nil), q.Keys...)
	sort.Strings(keys)
	for _, key := range keys {
		labels := strings.Split(key, ",")
		if key == queueKey(anys) || !anyIn(anys, labels) {
			continue
		}
		for _, x := range ints(q.Vals[key]) {
			var open, ok bool
			var names []string
			if n, isInt := pyjson.Int(x); isInt {
				open, names, ok = f.IssueState(e, verb, repo, int(n), true)
			}
			if !ok {
				unreadable = true
				e.cannotRead(verb, x, key)
				continue
			}
			if open && contains(names, lock) && anyIn(labels, names) {
				live = append(live, key)
				break
			}
		}
	}
	return live, unreadable
}

// cannotRead says that a number of the queue's record key could not be read.
func (e *Env) cannotRead(verb string, x any, key string) {
	e.Errf("forge: %s: cannot read #%s; it stays in %s under \"%s\"\n", verb, pyjson.PyStr(x), e.Queue(), key)
}

// Taken is issue-taken: 0 the topic taken for the bot, 4 nothing taken, 1 when a number could
// not be read, 5 when nothing was taken under this list but a topic was under another one that
// shares a label with it (the message gives the command for each such list, never the topic).
func Taken(e *Env, f Forge, repo string, a Args) int {
	verb, anys, lock := "issue-taken", a.L("--any"), a.S("--lock")
	// A topic the owner took over after its precheck is never the bot's own: its lock is released.
	without := append(append([]string(nil), a.L("--without")...), HumanOwned)
	key := queueKey(anys)
	l := e.OpenLock(verb)
	if l == nil {
		return 1
	}
	defer l.Close()
	l.Hold()
	q, err := e.loadQueue()
	if err != nil {
		return e.badQueue()
	}
	tried := append([]any(nil), ints(q.Get(key))...)
	order := append([]any(nil), tried...)
	remove := func(x any) {
		for i, y := range order {
			if pyjson.Equal(x, y) {
				order = append(order[:i:i], order[i+1:]...)
				return
			}
		}
	}
	found, foundLabel, unreadable := -1, "", false
	for i := len(tried) - 1; i >= 0; i-- {
		x := tried[i]
		n64, isInt := pyjson.Int(x)
		n := int(n64)
		readable := false
		if isInt {
			open, names, ok := f.IssueState(e, verb, repo, n, true)
			if ok {
				readable = true
				mine := open && contains(names, lock) && anyIn(anys, names)
				if mine && !anyIn(without, names) {
					remove(x)
					found = n
					for _, y := range anys {
						if contains(names, y) {
							foundLabel = y
							break
						}
					}
					break
				}
				if mine {
					// Blocked or taken over after its precheck took it: release the lock it took.
					if !f.SetLock(e, verb, repo, n, lock, false) {
						readable = false
					}
				}
				if readable {
					remove(x)
					continue
				}
			}
		}
		unreadable = true
		remove(x)
		order = append([]any{x}, order...)
		e.cannotRead(verb, x, key)
	}
	if !pyjson.Equal(order, tried) {
		q.Set(key, order)
		if err := e.saveQueue(q); err != nil {
			e.Errf("forge: %s: %s cannot be written: %s\n", verb, e.Queue(), Strerror(err))
			return 1
		}
	}
	if found >= 0 {
		e.Outf("#%d %s\n", found, foundLabel)
		return 0
	}
	if unreadable {
		return 1
	}
	live, unreadable := takenElsewhere(e, f, repo, q, a)
	if len(live) > 0 {
		e.Errf("forge: %s: a topic was taken under another list than \"%s\": claim nothing, run %s again with your own input labels only\n", verb, key, verb)
		opts := " --lock " + lock
		if a.Has("--without") {
			opts = " --without " + strings.Join(a.L("--without"), ",") + opts
		}
		for _, k := range live {
			e.Errf("forge: %s: only if your input labels are %s: %s forge %s -R %s --any %s%s\n",
				verb, k, filepath.Join(e.Home, "bin", "squad"), verb, repo, k, opts)
		}
		return 5
	}
	if unreadable {
		return 1
	}
	e.Errf("forge: %s: nothing taken for %s\n", verb, key)
	return 4
}
