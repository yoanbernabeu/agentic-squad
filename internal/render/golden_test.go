package render

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// go test ./internal/render -update rewrites the golden files from the kit as it is: review the
// diff, it is what every squad gets on its next sync.
var update = flag.Bool("update", false, "rewrite the golden files of testdata/golden")

// The paths the rendered files name, so that the goldens do not depend on the machine.
const (
	goldenHome  = "/home/orca/.squad"
	goldenClone = "/home/orca/projects/repo"
	goldenKit   = "/home/orca/agentic-squad"
)

// kitDir is this repo: the kit the tests render from.
func kitDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// project is a profile folder: testdata/profiles/<name>, or the kit's template for "default".
func project(t *testing.T, name string) string {
	if name == "default" {
		return filepath.Join(kitDir(t), "templates")
	}
	return filepath.Join("testdata", "profiles", name)
}

// renderInto renders a profile folder into a new home: the home, and render's summary line.
func renderInto(t *testing.T, proj string) (string, string) {
	t.Helper()
	kit := &Kit{Dir: kitDir(t)}
	p, err := Load(filepath.Join(proj, ".factory", "project.yaml"), kit)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "home")
	line, err := kit.Render(p, Options{Project: proj, Out: out, Kit: goldenKit, Clone: goldenClone, HomeAs: goldenHome})
	if err != nil {
		t.Fatal(err)
	}
	return out, line
}

// The reference profiles and the files each keeps a golden copy of: every bot for the default
// profile, and for the others the files their keys change (their other SOULs equal the default's
// but for the names and values the named tests check).
var goldens = map[string][]string{
	"default":  nil, // every SOUL, automations.yaml, labels.yaml, FLOW.md, forge.json
	"roles":    {"automations.yaml", "labels.yaml", "forge.json", "bots/foreman/SOUL.md", "bots/dev/SOUL.md", "bots/review/SOUL.md"},
	"gitlab":   {"automations.yaml", "labels.yaml", "forge.json", "bots/foreman/SOUL.md", "bots/dev/SOUL.md", "bots/review/SOUL.md"},
	"prefixed": {"automations.yaml", "labels.yaml", "forge.json", "bots/shop-foreman/SOUL.md", "bots/shop-po/SOUL.md", "bots/shop-dev/SOUL.md"},
}

func defaultGoldens(t *testing.T, out string) []string {
	files := []string{"automations.yaml", "labels.yaml", "FLOW.md", "forge.json"}
	bots, _ := filepath.Glob(filepath.Join(out, "bots", "*", "SOUL.md"))
	for _, b := range bots {
		rel, _ := filepath.Rel(out, b)
		files = append(files, filepath.ToSlash(rel))
	}
	sort.Strings(files)
	return files
}

func TestRenderMatchesTheGoldenFiles(t *testing.T) {
	for name, files := range goldens {
		t.Run(name, func(t *testing.T) {
			out, _ := renderInto(t, project(t, name))
			if files == nil {
				files = defaultGoldens(t, out)
			}
			dir := filepath.Join("testdata", "golden", name)
			if *update {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range files {
				raw, err := os.ReadFile(filepath.Join(out, f))
				if err != nil {
					t.Fatal(err)
				}
				got := string(raw)
				golden := filepath.Join(dir, filepath.FromSlash(f))
				if *update {
					if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatalf("%v (run go test ./internal/render -update)", err)
				}
				if got != string(want) {
					t.Errorf("%s differs from %s (run go test ./internal/render -update and review the diff)\n%s", f, golden, firstDiff(string(want), got))
				}
			}
		})
	}
}

// firstDiff is the first line that differs, with its number.
func firstDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return "line " + itoa(i+1) + ":\n  want: " + a + "\n  got:  " + b
		}
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
