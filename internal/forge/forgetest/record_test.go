package forgetest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// Recording the contract: every spec of specs_test.go is run through the reference,
// squad/forge.py, with fake gh and glab commands that serve the spec's answers and log every
// call, at the fixed time 2026-12-23T12:00:00Z. The result is written to testdata/contract.
//
//	go test ./internal/forge/forgetest -run TestRecordContract -record
var (
	record = flag.Bool("record", false, "record the contract tables from squad/forge.py")
	only   = flag.String("verbs", "", "with -record: record only the verbs matching this regexp")
)

// Spec is a case before its recording. Derive adds, for a happy path, a failure of each of its
// first calls (not found, permission denied, rate limit, an auth error exiting 4, a bad shape,
// not JSON) and the usage and config errors of the verb.
type Spec struct {
	Verb    string
	Case    Case
	Derive  bool
	Answers []KeyAnswer
}

// KeyAnswer is one key of Fake, in the order written.
type KeyAnswer struct {
	Key     string
	Answers []Answer
}

func on(key string, answers ...Answer) KeyAnswer { return KeyAnswer{key, answers} }

func ok(out string) Answer { return Answer{Out: out} }

// Failures by forge: the answer a call gets in each derived case.
var failures = map[string][]struct {
	kind string
	a    Answer
}{
	"github": {
		{"not-found", Answer{Out: `{"message":"Not Found","documentation_url":"https://docs.github.com/rest","status":"404"}`, Err: "gh: Not Found (HTTP 404)\n", RC: 1}},
		{"permission-denied", Answer{Out: `{"message":"Resource not accessible by integration","status":"403"}`, Err: "gh: Resource not accessible by integration (HTTP 403)\n", RC: 1}},
		{"rate-limit", Answer{Out: `{"message":"API rate limit exceeded for installation ID 1.","status":"403"}`, Err: "gh: API rate limit exceeded for installation ID 1. (HTTP 403)\n", RC: 1}},
		{"auth-exit-4", Answer{Err: "To get started with GitHub CLI, please run:  gh auth login\n", RC: 4}},
		{"bad-shape", Answer{Out: `{"unexpected": [1, "two", null]}`}},
		{"not-json", Answer{Out: "<html>502 Bad Gateway</html>\n"}},
	},
	"gitlab": {
		{"not-found", Answer{Out: `{"message":"404 Not Found"}`, Err: "glab: 404 Not Found (HTTP 404)\n", RC: 1}},
		{"permission-denied", Answer{Out: `{"message":"403 Forbidden"}`, Err: "glab: 403 Forbidden (HTTP 403)\n", RC: 1}},
		{"rate-limit", Answer{Out: "Retry later\n", Err: "glab: 429 Too Many Requests (HTTP 429)\n", RC: 1}},
		{"auth-exit-4", Answer{Err: "glab: 401 Unauthorized (HTTP 401)\n", RC: 4}},
		{"bad-shape", Answer{Out: `{"unexpected": [1, "two", null]}`}},
		{"not-json", Answer{Out: "<html>502 Bad Gateway</html>\n"}},
	},
}

const derivedCalls = 3

func TestRecordContract(t *testing.T) {
	if !*record {
		t.Skip("records the contract from squad/forge.py; run with -record")
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	kit := filepath.Join(filepath.Dir(file), "..", "..", "..", "squad")
	byVerb := map[string][]Case{}
	var verbs []string
	add := func(verb string, c Case) {
		if _, ok := byVerb[verb]; !ok {
			verbs = append(verbs, verb)
		}
		byVerb[verb] = append(byVerb[verb], c)
	}
	seen := map[string]bool{}
	keep := regexp.MustCompile(*only)
	for _, s := range Specs() {
		if !keep.MatchString(s.Verb) {
			continue
		}
		c := s.Case
		c.Answers = map[string][]Answer{}
		for _, ka := range s.Answers {
			c.Answers[ka.Key] = ka.Answers
		}
		key := s.Verb + "/" + c.Forge + "/" + c.Name
		if seen[key] {
			t.Fatalf("two specs named %s", key)
		}
		seen[key] = true
		c.Want = reference(t, py, kit, c)
		add(s.Verb, c)
		if !s.Derive {
			continue
		}
		// One failure at each of the first calls, the calls before it answered as usual.
		served := map[string]int{}
		for i, call := range c.Want.Calls {
			if i >= derivedCalls {
				break
			}
			k, found := Match(c.Answers, call.Line)
			if !found {
				break
			}
			turn := served[k]
			served[k]++
			for _, f := range failures[c.Forge] {
				d := c
				d.Name = fmt.Sprintf("%s/call-%d-%s", c.Name, i+1, f.kind)
				d.Answers = map[string][]Answer{}
				for kk, v := range c.Answers {
					d.Answers[kk] = v
				}
				list := append([]Answer(nil), c.Answers[k]...)
				for len(list) <= turn+1 {
					list = append(list, list[len(list)-1])
				}
				list[turn] = f.a
				d.Answers[k] = list
				d.Want = reference(t, py, kit, d)
				add(s.Verb, d)
			}
		}
		// The usage and config errors of the verb: no gh or glab call.
		for _, u := range []struct {
			name   string
			args   []string
			config string
		}{
			{"usage-unknown-option", append(append([]string(nil), c.Args...), "--bogus", "1"), c.Config},
			{"usage-no-repo", dropRepo(c.Args), c.Config},
			{"usage-extra-argument", append(append([]string(nil), c.Args...), "extra"), c.Config},
			{"config-missing", c.Args, "-"},
			{"config-invalid", c.Args, "{\"type\": \"github\",\n"},
			{"config-unknown-type", c.Args, `{"type": "forgejo", "url": "https://codeberg.org"}`},
		} {
			d := c
			d.Name = c.Name + "/" + u.name
			d.Args, d.Config = u.args, u.config
			d.Want = reference(t, py, kit, d)
			add(s.Verb, d)
		}
	}
	dir := Dir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if *only == "" {
		old, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, p := range old {
			os.Remove(p)
		}
	}
	sort.Strings(verbs)
	total := 0
	for _, v := range verbs {
		var b bytes.Buffer
		fmt.Fprintf(&b, "{\"verb\": %q, \"cases\": [\n", v)
		for i, c := range byVerb[v] {
			raw, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(raw)
			if i < len(byVerb[v])-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString("]}\n")
		name := v
		if name == "" {
			name = "_usage"
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		total += len(byVerb[v])
	}
	t.Logf("recorded %d cases for %d verbs", total, len(verbs))
}

func dropRepo(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == "-R" {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

// The fake gh and glab of the reference run: the same matching as Fake.
const shim = `import json, os, sys
tool = os.path.basename(sys.argv[0])
argv = [tool] + sys.argv[1:]
d = os.environ["FAKE_DIR"]
inp = None
norm = list(argv)
for i, a in enumerate(argv):
    if i + 1 < len(argv) and (a == "--input" or a == "--body-file" and os.path.basename(argv[i + 1]).startswith("forge-split-")):
        try:
            with open(argv[i + 1], "rb") as f:
                inp = f.read().decode("utf-8", "replace")
        except OSError:
            inp = None
        norm[i + 1] = "<input>"
line = " ".join(norm)
with open(os.path.join(d, "calls.jsonl"), "a", encoding="utf-8") as f:
    f.write(json.dumps({"line": line, "input": inp or ""}) + "\n")
with open(os.path.join(d, "answers.json"), encoding="utf-8") as f:
    answers = json.load(f)
best = None
for k in answers:
    hit = line.startswith(k[:-1]) if k.endswith("*") else (line == k or line.startswith(k + " "))
    if hit and (best is None or len(k) > len(best)):
        best = k
if best is None:
    sys.stderr.write("fake: no answer for " + line + "\n")
    sys.exit(1)
sp = os.path.join(d, "served.json")
served = {}
if os.path.exists(sp):
    with open(sp, encoding="utf-8") as f:
        served = json.load(f)
i = served.get(best, 0)
served[best] = i + 1
with open(sp, "w", encoding="utf-8") as f:
    json.dump(served, f)
lst = answers[best]
a = lst[min(i, len(lst) - 1)]
out = a.get("out", "")
if out.startswith("base64:"):
    import base64
    sys.stdout.buffer.write(base64.b64decode(out[7:]))
else:
    sys.stdout.buffer.write(out.encode("utf-8"))
sys.stdout.flush()
sys.stderr.buffer.write(a.get("err", "").encode("utf-8"))
sys.stderr.flush()
sys.exit(a.get("rc", 0))
`

// The reference runs at the contract's fixed time, and never sleeps.
const prelude = `import datetime, runpy, sys, time
_D = datetime.datetime
class _Now(_D):
    @classmethod
    def now(cls, tz=None):
        t = _D(2026, 12, 23, 12, 0, 0, tzinfo=datetime.timezone.utc)
        return t.astimezone(tz) if tz else t.replace(tzinfo=None)
    @classmethod
    def utcnow(cls):
        return _D(2026, 12, 23, 12, 0, 0)
datetime.datetime = _Now
time.sleep = lambda s: None
path = sys.argv[1]
sys.argv = sys.argv[1:]
runpy.run_path(path, run_name="__main__")
`

func reference(t *testing.T, py, kit string, c Case) Want {
	t.Helper()
	root := t.TempDir()
	home, tmp, bin, fake := filepath.Join(root, "home"), filepath.Join(root, "tmp"), filepath.Join(root, "bin"), filepath.Join(root, "fake")
	for _, d := range []string{home, tmp, bin, fake} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pys, _ := filepath.Glob(filepath.Join(kit, "*.py"))
	for _, p := range pys {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(home, filepath.Base(p)), raw, 0o755)
	}
	if cfg := ConfigText(c.Config); cfg != "" {
		os.WriteFile(filepath.Join(home, "forge.json"), []byte(cfg), 0o644)
	}
	for name, body := range c.Files {
		os.WriteFile(filepath.Join(home, name), FileBytes(body, home), 0o600)
	}
	expanded := map[string][]Answer{}
	for k, v := range c.Answers {
		expanded[Expand(k, home)] = v
	}
	answers, _ := json.Marshal(expanded)
	os.WriteFile(filepath.Join(fake, "answers.json"), answers, 0o644)
	os.WriteFile(filepath.Join(fake, "shim.py"), []byte(shim), 0o644)
	for _, tool := range []string{"gh", "glab"} {
		missing := false
		for _, m := range c.Missing {
			missing = missing || m == tool
		}
		if !missing {
			shimPath := filepath.Join(fake, "shim.py")
			script := fmt.Sprintf("#!%s\nimport sys\nsys.argv[0] = %q\nexec(compile(open(%q).read(), %q, \"exec\"))\n", py, tool, shimPath, shimPath)
			os.WriteFile(filepath.Join(bin, tool), []byte(script), 0o755)
		}
	}
	os.Symlink(py, filepath.Join(bin, "python3"))
	var args []string
	for _, a := range c.Args {
		args = append(args, Expand(a, home))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, py, append([]string{"-c", prelude, filepath.Join(home, "forge.py")}, args...)...)
	cmd.Dir = home
	cmd.Env = []string{"PATH=" + bin, "FAKE_DIR=" + fake, "TMPDIR=" + tmp, "HOME=" + root, "TZ=UTC",
		"LANG=C.UTF-8", "PYTHONDONTWRITEBYTECODE=1", "PYTHONIOENCODING=utf-8"}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	rc := 0
	if err != nil {
		ee, isExit := err.(*exec.ExitError)
		if !isExit || ctx.Err() != nil {
			t.Fatalf("%s %s: %v\n%s", c.Forge, c.Name, err, errb.String())
		}
		rc = ee.ExitCode()
	}
	w := Want{RC: rc, Stdout: Fold(out.String(), home, tmp), Stderr: Fold(errb.String(), home, tmp), Taken: "-"}
	if f, err := os.Open(filepath.Join(fake, "calls.jsonl")); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			var call WantCall
			if err := json.Unmarshal(sc.Bytes(), &call); err != nil {
				t.Fatal(err)
			}
			call.Line, call.Input = Fold(call.Line, home, tmp), Fold(call.Input, home, tmp)
			w.Calls = append(w.Calls, call)
		}
		f.Close()
	}
	if raw, err := os.ReadFile(filepath.Join(home, "taken.json")); err == nil {
		w.Taken = string(raw)
	}
	w.TmpLeft = Leftovers(tmp)
	if strings.Contains(w.Stderr, "Traceback") {
		t.Errorf("%s %s: the reference crashed:\n%s", c.Forge, c.Name, w.Stderr)
	}
	return w
}
