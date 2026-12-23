package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// Apply is squad/apply.sh: install the rendered squad in ${SQUAD_HOME:-~/.squad} (every
// existing bot gets its SOUL.md, the repo gets its labels), rename a prefixed squad's
// automations in Orca first, refresh the web board. kit is the kit holding squad/board-web.sh.
// Exit codes: 0 applied, 1 nothing rendered (or an error), 2 bots to create first, 4 Orca could
// not be read (nothing changed); a failing orca-ide or forge call passes its own code through.
func Apply(s *Sys, kit string) int {
	out := s.home()
	bots := s.Getenv("ORCA_BOTS_DIR")
	if bots == "" {
		bots = s.Getenv("HOME") + "/.orca/bots"
	}
	if !isDir(out + "/bots") {
		fmt.Fprintf(s.Stderr, "apply.sh: nothing rendered in %s, run render.sh first\n", out)
		return 1
	}
	if !isFile(out + "/forge.py") {
		fmt.Fprintf(s.Stderr, "apply.sh: no forge.py in %s (the forge helper), run render.sh first\n", out)
		return 1
	}
	project, err := loadYAML(out + "/project.yaml")
	if err != nil {
		fmt.Fprintf(s.Stderr, "apply.sh: %s\n", err)
		return 1
	}
	profile := func(key string) string {
		m, ok := project.(*pyyaml.Map)
		if !ok {
			return ""
		}
		return pyyaml.Str(pyyaml.Or(m.Get(key), ""))
	}
	repo, prefix := profile("repo"), profile("bot_prefix")
	if _, ok := project.(*pyyaml.Map); !ok {
		fmt.Fprintf(s.Stderr, "apply.sh: %s/project.yaml is not a mapping\n", out)
		return 1
	}

	if prefix != "" {
		if rc := renameAutomations(s, out, prefix); rc != 0 {
			return rc
		}
	}

	// The SOULs: every bot of the render that exists in Orca (bots/<name>/ in its folder).
	entries, err := os.ReadDir(out + "/bots")
	if err != nil {
		fmt.Fprintf(s.Stderr, "apply.sh: %s\n", err)
		return 1
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names) // as bots/* lists them: spec before spec-review
	var missing []string
	for _, name := range names {
		dir := out + "/bots/" + name
		if !isDir(dir) {
			continue
		}
		if !isDir(bots + "/" + name) {
			missing = append(missing, name)
			continue
		}
		if err := copyFile(dir+"/SOUL.md", bots+"/"+name+"/SOUL.md"); err != nil {
			fmt.Fprintf(s.Stderr, "cp: %s\n", err)
			return 1
		}
		fmt.Fprintf(s.Stdout, "✅ SOUL installed: %s\n", name)
	}

	// The labels, through the forge helper of the home (forge.json there), as forge.py would.
	labels, err := readLabels(out + "/labels.yaml")
	if err != nil {
		fmt.Fprintf(s.Stderr, "apply.sh: %s\n", err)
		return 1
	}
	fe := &forge.Env{Home: out, Stdin: nil, Stdout: io.Discard, Stderr: s.Stderr, Run: s.Run, Now: s.Now, Sleep: time.Sleep}
	for _, l := range labels {
		if rc := Forge(fe, []string{"label-create", "-R", repo, l[0], "--color", l[1], "--description", l[2]}); rc != 0 {
			return rc
		}
		fmt.Fprintf(s.Stdout, "🏷️  label: %s\n", l[0])
	}

	// The web board, when the owner installed it: rebuilt from the kit, so an update reaches it too.
	if rc, err := s.Run.Run([]string{kit + "/squad/board-web.sh", "refresh"}, nil, s.Stdout, s.Stderr); err != nil || rc != 0 {
		if err != nil {
			fmt.Fprintf(s.Stderr, "%s\n", notStarted(kit+"/squad/board-web.sh", err))
		}
		fmt.Fprintln(s.Stdout, "⚠️  the web board was not refreshed (see above); the squad itself is applied")
	}

	if len(missing) > 0 {
		fmt.Fprintf(s.Stdout, "⏳ bots to create first: %s\n", strings.Join(missing, " "))
		return 2
	}
	fmt.Fprintf(s.Stdout, "Squad applied to %s.\n", repo)
	return 0
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func loadYAML(path string) (any, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %s", path, forge.Strerror(err))
	}
	v, err := pyyaml.Load(string(b))
	if err != nil {
		return nil, fmt.Errorf("%s does not parse: %s", path, err)
	}
	return v, nil
}

// readLabels is labels.yaml's labels: name, color, description of each (str() of each value).
func readLabels(path string) ([][3]string, error) {
	v, err := loadYAML(path)
	if err != nil {
		return nil, err
	}
	bad := fmt.Errorf("%s: no list of labels with name, color and description", path)
	m, ok := v.(*pyyaml.Map)
	if !ok {
		return nil, bad
	}
	list, ok := m.Get("labels").([]any)
	if !ok {
		return nil, bad
	}
	var out [][3]string
	for _, e := range list {
		l, ok := e.(*pyyaml.Map)
		if !ok || !l.Has("name") || !l.Has("color") || !l.Has("description") {
			return nil, bad
		}
		out = append(out, [3]string{pyyaml.Str(l.Get("name")), pyyaml.Str(l.Get("color")), pyyaml.Str(l.Get("description"))})
	}
	return out, nil
}

// copyFile is cp SRC DST: DST keeps its mode when it exists, else gets SRC's.
func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot stat '%s': No such file or directory", src)
		}
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(src); err == nil {
		mode = info.Mode().Perm()
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("cannot create regular file '%s': %s", dst, forge.Strerror(err))
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// renameAutomations gives a prefixed squad's automations their prefixed names: those still
// under the kit's base name are renamed (same id, same runs), same-bot duplicates removed. Only
// this squad's bots are looked at. 0, or the exit code to stop with.
func renameAutomations(s *Sys, out, prefix string) int {
	fail := func(why string) int {
		fmt.Fprintf(s.Stderr, "apply.sh: cannot read the bots or automations from Orca (%s). Nothing was changed.\n", why)
		return 4
	}
	read := func(args ...string) ([]byte, int) {
		o, e, rc, err := s.output(append([]string{"orca-ide"}, args...))
		if err != nil {
			e = []byte(notStarted("orca-ide", err) + "\n")
		}
		if err != nil || rc != 0 {
			return nil, fail("orca-ide " + strings.Join(args[:2], " ") + ": " + head300(e))
		}
		return o, 0
	}
	botsJSON, rc := read("bot", "list", "--json")
	if rc != 0 {
		return rc
	}
	autosJSON, rc := read("automations", "list", "--json")
	if rc != 0 {
		return rc
	}
	rendered, err := loadYAML(out + "/automations.yaml")
	if err != nil {
		fmt.Fprintf(s.Stderr, "apply.sh: %s\n", err)
		return fail("unexpected JSON")
	}
	plan, ok := renamePlan(rendered, prefix, botsJSON, autosJSON)
	if !ok {
		return fail("unexpected JSON")
	}
	for _, p := range plan {
		var argv []string
		if p.edit {
			argv = []string{"orca-ide", "automations", "edit", p.id, "--name", p.newName}
		} else {
			argv = []string{"orca-ide", "automations", "remove", p.id}
		}
		rc, err := s.Run.Run(argv, nil, io.Discard, s.Stderr)
		if err != nil {
			fmt.Fprintln(s.Stderr, notStarted("orca-ide", err))
			return 127
		}
		if rc != 0 {
			return rc
		}
		if p.edit {
			fmt.Fprintf(s.Stdout, "🔁 automation renamed: %s \"%s\" → \"%s\"\n", p.bot, p.base, p.newName)
		} else {
			fmt.Fprintf(s.Stdout, "🗑️  duplicate automation removed: %s \"%s\" (%s)\n", p.bot, p.base, p.id)
		}
	}
	return 0
}

type renameStep struct {
	edit                   bool
	id, bot, base, newName string
}

type automation struct {
	id, name, created, botID any
}

// renamePlan is apply.sh's plan: false when Orca's JSON is not what it should be (any shape
// the Python plan would have failed on).
func renamePlan(rendered any, prefix string, botsJSON, autosJSON []byte) (plan []renameStep, ok bool) {
	bots := map[string]any{}
	v, err, utf := pyjson.LoadsBytes(botsJSON)
	if err != nil || !utf {
		return nil, false
	}
	list, ok := pyIter(field(field(v, "result"), "bots"))
	if !ok {
		return nil, false
	}
	for _, e := range list {
		o, ok := e.(*pyjson.Object)
		if !ok || !o.Has("name") || !o.Has("id") {
			return nil, false
		}
		switch n := o.Get("name").(type) {
		case []any, *pyjson.Object:
			return nil, false // unhashable
		case string:
			bots[n] = o.Get("id")
		}
	}
	v, err, utf = pyjson.LoadsBytes(autosJSON)
	if err != nil || !utf {
		return nil, false
	}
	list, ok = pyIter(field(field(v, "result"), "automations"))
	if !ok {
		return nil, false
	}
	var autos []automation
	for _, e := range list {
		o, ok := e.(*pyjson.Object)
		if !ok || !o.Has("id") || !o.Has("name") || !o.Has("bot") {
			return nil, false
		}
		b, ok := o.Get("bot").(*pyjson.Object)
		if !ok || !b.Has("botId") {
			return nil, false
		}
		autos = append(autos, automation{o.Get("id"), o.Get("name"), o.Get("createdAt"), b.Get("botId")})
	}

	m, isMap := rendered.(*pyyaml.Map)
	if !isMap {
		return nil, false
	}
	entries, isList := m.Get("automations").([]any)
	if !isList {
		return nil, false
	}
	head := prefix + ": "
	for _, e := range entries {
		em, isMap := e.(*pyyaml.Map)
		if !isMap {
			return nil, false
		}
		if !em.Has("bot") || !em.Has("name") {
			return nil, false
		}
		bot, _ := em.Get("bot").(string)
		newName, _ := em.Get("name").(string)
		botID, known := bots[bot]
		if !known || !strings.HasPrefix(newName, head) {
			continue
		}
		base := newName[len(head):]
		var mine, old []automation
		for _, a := range autos {
			if pyjson.Equal(a.botID, botID) {
				mine = append(mine, a)
			}
		}
		for _, a := range mine {
			if n, ok := a.name.(string); ok && n == base {
				old = append(old, a)
			}
		}
		sort.SliceStable(old, func(i, j int) bool { return createdLess(old[i].created, old[j].created) })
		if len(old) == 0 {
			continue
		}
		renamed := false
		for _, a := range mine {
			if n, ok := a.name.(string); ok && n == newName {
				renamed = true
			}
		}
		if !renamed {
			id, ok := old[0].id.(string)
			if !ok {
				return nil, false // "\t".join of a non-string
			}
			plan = append(plan, renameStep{true, id, bot, base, newName})
			old = old[1:]
		}
		for _, a := range old {
			id, ok := a.id.(string)
			if !ok {
				return nil, false
			}
			plan = append(plan, renameStep{false, id, bot, base, ""})
		}
	}
	return plan, true
}

// pyIter is what a Python `for` loop over v sees, for the plan's loops: a list's items; an
// empty object or string gives nothing; anything else (a non-empty object or string, whose
// items are strings the plan then indexes) is not iterable for it: ok false.
func pyIter(v any) ([]any, bool) {
	switch x := v.(type) {
	case []any:
		return x, true
	case *pyjson.Object:
		return nil, x != nil && len(x.Keys) == 0
	case string:
		return nil, x == ""
	}
	return nil, false
}

// field is v[key] for an object, nil otherwise (the caller's type check then fails).
func field(v any, key string) any {
	o, ok := v.(*pyjson.Object)
	if !ok || o == nil || !o.Has(key) {
		return nil
	}
	return o.Get(key)
}

// createdLess orders automations as the Python plan's key does: numbers (oldest first), then
// everything else by its str().
func createdLess(a, b any) bool {
	na, aNum := jsonNum(a)
	nb, bNum := jsonNum(b)
	switch {
	case aNum && bNum:
		return na.Cmp(nb) < 0
	case aNum != bNum:
		return aNum
	}
	return pyjson.PyStr(a) < pyjson.PyStr(b)
}

func jsonNum(v any) (*big.Float, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return big.NewFloat(1), true
		}
		return big.NewFloat(0), true
	case int64:
		return new(big.Float).SetInt64(x), true
	case pyjson.BigInt:
		f, _, err := big.ParseFloat(string(x), 10, 256, big.ToNearestEven)
		return f, err == nil
	case float64:
		if x != x {
			return nil, false
		}
		return big.NewFloat(x), true
	}
	return nil, false
}
