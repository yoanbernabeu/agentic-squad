package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/render"
)

// Agents is squad/agents.sh: `check` (every agent the profile gives a bot or a worker is
// installed and signed in) or `drift` (every existing role bot runs the agent the profile gives
// it). The squad is ${SQUAD_HOME:-~/.squad}, its profile the clone named in <home>/clone, read
// from kit. Exit codes: 0 fine, 1 an agent missing or signed out (or no profile), 2 usage, 4
// Orca could not be read (nothing was checked). It only reads: never a bot created, removed or
// edited, never a forge call.
func Agents(s *Sys, kit string, args []string) int {
	if len(args) != 1 || (args[0] != "check" && args[0] != "drift") {
		fmt.Fprintln(s.Stderr, "usage: agents.sh check|drift")
		return 2
	}
	mode := args[0]
	out := s.home()
	if !isFile(out + "/clone") {
		fmt.Fprintf(s.Stderr, "agents.sh: no %s/clone: render the squad first (render.sh)\n", out)
		return 1
	}
	b, err := os.ReadFile(out + "/clone")
	if err != nil {
		fmt.Fprintf(s.Stderr, "agents.sh: %s\n", err)
		return 1
	}
	clone := chomp(string(b))
	k := &render.Kit{Dir: kit}
	p, err := render.Load(projectFile(clone), k)
	if err != nil {
		return reportRender(err, s.Stderr)
	}
	listing, err := k.Agents(p)
	if err != nil {
		return reportRender(err, s.Stderr)
	}
	var lines [][3]string
	for _, l := range strings.Split(listing, "\n") {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			lines = append(lines, [3]string{f[0], f[1], f[2]})
		}
	}

	// read runs orca-ide ARGS: its JSON, or ok false once the exit-4 message is printed.
	read := func(what string, args ...string) (any, bool) {
		o, e, rc, err := s.output(append([]string{"orca-ide"}, args...))
		if err != nil {
			e = []byte(notStarted("orca-ide", err) + "\n")
		}
		if err != nil || rc != 0 {
			fmt.Fprintf(s.Stderr, "agents.sh: cannot read the %s from Orca (orca-ide %s %s: %s). Nothing was checked.\n", what, args[0], args[1], head300(e))
			return nil, false
		}
		v, jerr, utf := pyjson.LoadsBytes(o)
		if jerr != nil || !utf {
			return nil, true // read, but not JSON: the caller says so
		}
		return v, true
	}
	unexpected := func(what, command string) int {
		fmt.Fprintf(s.Stderr, "agents.sh: cannot read the %s from Orca (orca-ide %s: unexpected JSON). Nothing was checked.\n", what, command)
		return 4
	}

	if mode == "check" {
		const what = "agents or accounts"
		inst, ok := read(what, "agent", "installed", "--json")
		if !ok {
			return 4
		}
		acc, ok := read(what, "account", "list", "--json")
		if !ok {
			return 4
		}
		found, ok := field(field(inst, "result"), "agents").([]any)
		if !ok {
			return unexpected(what, "agent installed")
		}
		installed := map[string]bool{}
		for _, a := range found {
			if o, ok := a.(*pyjson.Object); ok {
				if id, ok := o.Get("id").(string); ok {
					installed[id] = true
				}
			}
		}
		accounts, ok := field(acc, "result").(*pyjson.Object)
		if !ok {
			return unexpected(what, "account list")
		}
		set := map[string]bool{}
		for _, l := range lines {
			set[l[2]] = true
		}
		agents := make([]string, 0, len(set))
		for a := range set {
			agents = append(agents, a)
		}
		sort.Strings(agents)
		var bad []string
		for _, a := range agents {
			entry, isObj := accounts.Get(a).(*pyjson.Object)
			_, hasList := field(entry, "accounts").([]any)
			switch {
			case !installed[a]:
				fmt.Fprintf(s.Stdout, "❌ agent %s: not installed on this server (orca-ide agent installed does not list it)\n", a)
				bad = append(bad, a)
			case isObj && hasList:
				active, _ := entry.Get("activeAccountId").(string)
				system, _ := entry.Get("systemDefault").(*pyjson.Object)
				auth, _ := field(system, "hasAuth").(bool)
				if active != "" || auth {
					fmt.Fprintf(s.Stdout, "✅ agent %s: installed and signed in\n", a)
				} else {
					fmt.Fprintf(s.Stdout, "❌ agent %s: installed but not signed in (orca-ide account add --agent %s, then orca-ide account select --agent %s)\n", a, a, a)
					bad = append(bad, a)
				}
			default:
				fmt.Fprintf(s.Stdout, "⚠️  agent %s: installed; Orca cannot tell whether it is signed in: check it by hand\n", a)
			}
		}
		if len(bad) > 0 {
			fmt.Fprintf(s.Stderr, "agents.sh: missing or signed out: %s\n", strings.Join(bad, ", "))
			return 1
		}
		return 0
	}

	v, ok := read("bots", "bot", "list", "--json")
	if !ok {
		return 4
	}
	found, ok := field(field(v, "result"), "bots").([]any)
	if !ok {
		return unexpected("bots", "bot list")
	}
	running := map[string]any{}
	for _, b := range found {
		o, ok := b.(*pyjson.Object)
		if !ok || !o.Has("name") {
			continue
		}
		switch n := o.Get("name").(type) {
		case []any, *pyjson.Object:
			return unexpected("bots", "bot list") // unhashable: the Python check failed on it
		case string:
			running[n] = o.Get("agent")
		}
	}
	// Only the role bots (those that start workers): the foreman is created by hand, never by a sync.
	roles := map[string]bool{}
	for _, l := range lines {
		if l[0] == "worker" {
			roles[l[1]] = true
		}
	}
	var drift []string
	for _, l := range lines {
		kind, name, agent := l[0], l[1], l[2]
		now, there := running[name]
		if kind != "bot" || !roles[name] || !there {
			continue
		}
		if n, ok := now.(string); ok && n == agent {
			continue
		}
		ns := pyjson.PyStr(now)
		drift = append(drift, fmt.Sprintf("⚠️  bot %s runs %s, the profile says %s: it keeps %s. The kit never re-creates "+
			"a bot (its conversation history would be lost); to switch, remove it in Orca, then sync.", name, ns, agent, ns))
	}
	if len(drift) > 0 {
		fmt.Fprintln(s.Stdout, strings.Join(drift, "\n"))
	} else {
		fmt.Fprintln(s.Stdout, "✅ every bot runs the agent the profile gives it")
	}
	return 0
}
