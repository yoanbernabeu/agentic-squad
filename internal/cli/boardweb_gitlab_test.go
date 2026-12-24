package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// The squad's web board on GitLab (specs/47-board-gitlab.md): what `squad board-web` does with the
// home's forge.json, and what the board's sources, the docs and the install skill say. Offline:
// glab is a stub that logs its calls, and no test expects one. The board's own behaviour is
// tested in orca-board/src/*.test.ts.
//
// The Orca panel on GitLab (specs/104-orca-panel-gitlab.md) is at the end: its manifest, the
// timeout of its requests, and what the docs say of it.

const (
	gitlabInstance  = "https://gitlab.example.com:8443/gitlab"
	gitlabForgeJSON = `{"type": "gitlab", "url": "` + gitlabInstance + `"}` + "\n"
	githubForgeJSON = `{"type": "github", "url": "https://github.com"}` + "\n"
	needsGlab       = "board-web.sh: the GitLab CLI (glab) is needed on the server (install/glab-install.sh)\n"
)

// addGlab puts a stub glab in the PATH, which logs its calls as the other stubs do.
func (b *boardWorld) addGlab() {
	b.t.Helper()
	mustWrite(b.t, filepath.Join(b.stubs, "glab"), "#!/usr/bin/env bash\necho \"glab $*\" >> \"$BW_LOG\"\n", 0o755)
}

// forgeJSON writes the forge.json of the squad in ~/.squad.
func (b *boardWorld) forgeJSON(text string) {
	b.t.Helper()
	writeFile(b.t, filepath.Join(b.shop, "forge.json"), text)
}

// gitlabSquad makes ~/.squad the squad of a GitLab project, with a stub glab on the server.
func gitlabSquad(t *testing.T) *boardWorld {
	t.Helper()
	b := newBoardWorld(t)
	b.addGlab()
	writeFile(t, filepath.Join(b.shop, "project.yaml"), "repo: acme/sub/shop\n")
	b.forgeJSON(gitlabForgeJSON)
	return b
}

// boardUnit is the unit of the board of ~/.squad: main's, with the lines forge right after
// BOARD_REPO ("" on GitHub).
func (b *boardWorld) boardUnit(repo, forge string) string {
	web := filepath.Join(b.shop, "board-web")
	return `[Unit]
Description=Squad board of ` + repo + ` (web, read-only, tailnet only)
After=network-online.target

[Service]
Environment=BOARD_REPO=` + repo + `
` + forge + `Environment=BOARD_HOST=100.101.102.103
Environment=BOARD_PORT=8787
Environment=BOARD_ROOT=` + web + `
WorkingDirectory=` + web + `
ExecStart=` + b.stubs + `/node ` + web + `/server.mjs
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`
}

func forgeLines(url string) string {
	return "Environment=BOARD_FORGE=gitlab\nEnvironment=BOARD_FORGE_URL=" + url + "\n"
}

func (b *boardWorld) wantUnit(want string) {
	b.t.Helper()
	if got := b.unit("squad-board-web"); got != want {
		b.t.Errorf("unit:\n%s\nwant:\n%s", got, want)
	}
}

// mustRun runs board-web for ~/.squad, which must exit 0.
func (b *boardWorld) mustRun(args ...string) {
	b.t.Helper()
	if rc := b.run(b.shop, nil, args...); rc != 0 {
		b.t.Fatalf("%s: rc %d, stderr %q", strings.Join(args, " "), rc, b.stderr.String())
	}
}

// ran is the logged calls of the named programs.
func (b *boardWorld) ran(names ...string) []string {
	var out []string
	for _, c := range b.calls() {
		for _, n := range names {
			if c == n || strings.HasPrefix(c, n+" ") {
				out = append(out, c)
			}
		}
	}
	return out
}

// markInstalled changes the installed board's server and unit, so that writing them again, even
// with the same text, shows.
func (b *boardWorld) markInstalled() {
	b.t.Helper()
	writeFile(b.t, filepath.Join(b.shop, "board-web", "server.mjs"), "// running\n")
	unit := filepath.Join(b.units, "squad-board-web.service")
	writeFile(b.t, unit, readFile(b.t, unit)+"# in place\n")
}

// filesUnder is every file and folder under dir, with the files' text.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[p+"/"] = ""
			return nil
		}
		raw, err := os.ReadFile(p)
		out[p] = string(raw)
		return err
	}))
	return out
}

func sameFiles(t *testing.T, before, after map[string]string) {
	t.Helper()
	for p, text := range before {
		if got, ok := after[p]; !ok {
			t.Errorf("%s is gone", p)
		} else if got != text {
			t.Errorf("%s changed: %q, was %q", p, got, text)
		}
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			t.Errorf("%s is new", p)
		}
	}
}

func TestBoardWebGitLabLeavesGitHubAsItIs(t *testing.T) {
	for _, c := range []struct{ name, forge string }{{"no forge.json", ""}, {"a GitHub forge.json", githubForgeJSON}} {
		for _, glab := range []string{"without glab", "with glab"} {
			t.Run("AC3 — "+c.name+", "+glab+": the unit and the calls are those of main", func(t *testing.T) {
				b := newBoardWorld(t)
				if c.forge != "" {
					b.forgeJSON(c.forge)
				}
				if glab == "with glab" {
					b.addGlab()
				}
				web, src := filepath.Join(b.shop, "board-web"), filepath.Join(b.kit, "orca-board")
				build := []string{
					"npx --yes esbuild@0.25.0 web/server.ts --bundle --platform=node --format=esm --tsconfig-raw={} --outfile=" + web + ".new/server.mjs --log-level=warning",
					"npx in " + src,
					"npx --yes esbuild@0.25.0 web/client.ts --bundle --platform=browser --format=esm --tsconfig-raw={} --outfile=" + web + ".new/board/client.js --log-level=warning",
					"npx in " + src,
					"systemctl --user daemon-reload",
					"systemctl --user enable squad-board-web",
					"systemctl --user restart squad-board-web",
				}
				node := "node -p process.versions.node.split(\".\")[0]"
				for _, step := range []struct {
					mode string
					want []string
				}{
					{"install", append([]string{node, "tailscale ip -4"}, build...)},
					{"refresh", append([]string{node}, build...)},
				} {
					b.mustRun(step.mode)
					b.wantUnit(b.boardUnit("acme/shop", ""))
					if strings.Contains(b.unit("squad-board-web"), "BOARD_FORGE") {
						t.Errorf("%s: the unit of a GitHub squad holds BOARD_FORGE", step.mode)
					}
					if got := strings.Join(b.calls(), "\n"); got != strings.Join(step.want, "\n") {
						t.Errorf("%s: calls:\n%s\nwant:\n%s", step.mode, got, strings.Join(step.want, "\n"))
					}
					if b.stderr.Len() != 0 {
						t.Errorf("%s: stderr %q", step.mode, b.stderr.String())
					}
				}
			})
		}
	}
}

func TestBoardWebGitLabUnit(t *testing.T) {
	t.Run("AC15 — the GitLab unit holds BOARD_FORGE and BOARD_FORGE_URL right after BOARD_REPO", func(t *testing.T) {
		b := gitlabSquad(t)
		b.mustRun("install")
		b.wantUnit(b.boardUnit("acme/sub/shop", forgeLines(gitlabInstance)))
	})
	t.Run("AC15 — refresh writes the changed url of forge.json in the unit", func(t *testing.T) {
		b := gitlabSquad(t)
		b.mustRun("install")
		b.forgeJSON(`{"type": "gitlab", "url": "https://gitlab.com"}` + "\n")
		b.mustRun("refresh")
		b.wantUnit(b.boardUnit("acme/sub/shop", forgeLines("https://gitlab.com")))
	})
	t.Run("AC15 — refresh writes the unit from forge.json when the squad's forge changes", func(t *testing.T) {
		b := gitlabSquad(t)
		b.forgeJSON(githubForgeJSON)
		b.mustRun("install")
		b.wantUnit(b.boardUnit("acme/sub/shop", ""))
		b.forgeJSON(gitlabForgeJSON)
		b.mustRun("refresh")
		b.wantUnit(b.boardUnit("acme/sub/shop", forgeLines(gitlabInstance)))
		b.forgeJSON(githubForgeJSON)
		b.mustRun("refresh")
		b.wantUnit(b.boardUnit("acme/sub/shop", ""))
	})
	t.Run("AC15 — board-web looks for glab and never runs it", func(t *testing.T) {
		b := gitlabSquad(t)
		for _, mode := range []string{"install", "refresh", "status", "remove"} {
			b.mustRun(mode)
			if c := b.ran("glab"); len(c) != 0 {
				t.Errorf("%s ran %q", mode, c)
			}
		}
		// It does look for it: without glab the same install is refused.
		must(t, os.Remove(filepath.Join(b.stubs, "glab")))
		if rc := b.run(b.shop, nil, "install"); rc != 3 {
			t.Errorf("install without glab: rc %d, want 3", rc)
		}
	})
}

// refusedForges are the forge.json that LoadConfig refuses, with its error after the file's path.
var refusedForges = []struct{ name, text, err string }{
	{"not valid JSON", "{", " is not valid JSON"},
	{"empty", "", " is not valid JSON"},
	{"not an object", "[]\n", " must hold a JSON object"},
	{"no type", `{"url": "https://github.com"}`, " has no type"},
	{"an unknown type", `{"type": "gitea", "url": "https://gitea.example.com"}`, `: unknown forge type "gitea"; supported: github, gitlab`},
	{"an unknown key", `{"type": "gitlab", "url": "https://gitlab.com", "token": "x"}`, `: unknown key "token"`},
	{"GitHub with another url", `{"type": "github", "url": "https://github.example.com"}`,
		`: url "https://github.example.com" is not supported for github; supported: https://github.com`},
	{"GitLab over http", `{"type": "gitlab", "url": "http://gitlab.example.com"}`,
		`: url "http://gitlab.example.com" is not supported for gitlab; expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment`},
	{"GitLab with a trailing slash", `{"type": "gitlab", "url": "https://gitlab.example.com/"}`,
		`: url "https://gitlab.example.com/" is not supported for gitlab; expected https://<host>[:<port>][/<path>], with no trailing /, user, query or fragment`},
}

// refused runs board-web, which must exit rc with exactly stderr, build and start nothing, run no
// glab and leave everything under HOME as it was.
func (b *boardWorld) refused(mode string, rc int, stderr string) {
	b.t.Helper()
	before := filesUnder(b.t, b.home)
	if got := b.run(b.shop, nil, mode); got != rc {
		b.t.Errorf("%s: rc %d, want %d", mode, got, rc)
	}
	if got := b.stderr.String(); got != stderr {
		b.t.Errorf("%s: stderr %q, want %q", mode, got, stderr)
	}
	if c := b.ran("npx", "systemctl", "glab"); len(c) != 0 {
		b.t.Errorf("%s ran %q", mode, c)
	}
	sameFiles(b.t, before, filesUnder(b.t, b.home))
}

func TestBoardWebGitLabRefusesABadForge(t *testing.T) {
	for _, c := range refusedForges {
		t.Run("AC16 — forge.json refused, "+c.name+": exit 1 and nothing changes", func(t *testing.T) {
			b := newBoardWorld(t)
			b.addGlab()
			want := "board-web.sh: " + filepath.Join(b.shop, "forge.json") + c.err + "\n"
			b.forgeJSON(c.text)
			b.refused("install", 1, want)

			// The same on a board already installed, from a good forge.json.
			b.forgeJSON(githubForgeJSON)
			b.mustRun("install")
			b.markInstalled()
			b.forgeJSON(c.text)
			b.refused("refresh", 1, want)
			b.refused("install", 1, want)
		})
	}
	t.Run("AC16 — a forge.json that is there but cannot be read is refused, not taken for GitHub", func(t *testing.T) {
		b := newBoardWorld(t)
		path := filepath.Join(b.shop, "forge.json")
		mustMkdir(t, path)
		b.refused("install", 1, "board-web.sh: "+path+" cannot be read (IsADirectoryError)\n")
	})
	t.Run("AC16 — GitLab with no glab in PATH: exit 3 and nothing changes", func(t *testing.T) {
		b := gitlabSquad(t)
		glab := filepath.Join(b.stubs, "glab")
		must(t, os.Remove(glab))
		b.refused("install", 3, needsGlab)

		b.addGlab()
		b.mustRun("install")
		b.markInstalled()
		must(t, os.Remove(glab))
		b.refused("refresh", 3, needsGlab)
		b.refused("install", 3, needsGlab)
	})
	for _, c := range []struct{ name, forge string }{{"a refused forge.json", "{"}, {"GitLab and no glab", gitlabForgeJSON}} {
		t.Run("AC16 — status, remove and a refresh with no board do not read forge.json: "+c.name, func(t *testing.T) {
			b := newBoardWorld(t)
			quiet := func(mode, stdout, calls string) {
				t.Helper()
				if rc := b.run(b.shop, nil, mode); rc != 0 || b.stdout.String() != stdout || b.stderr.Len() != 0 {
					t.Errorf("%s: rc %d, stdout %q, stderr %q; want 0 and %q", mode, rc, b.stdout.String(), b.stderr.String(), stdout)
				}
				if got := strings.Join(b.calls(), "\n"); got != calls {
					t.Errorf("%s: calls %q, want %q", mode, got, calls)
				}
			}
			removed := "systemctl --user disable --now squad-board-web\nsystemctl --user daemon-reload"

			// Nothing installed.
			b.forgeJSON(c.forge)
			before := filesUnder(t, b.home)
			quiet("refresh", "", "")
			quiet("status", "Not installed. Install it with: SQUAD_HOME="+b.shop+" "+b.kit+"/squad/board-web.sh install\n", "")
			quiet("remove", "Removed the web board of acme/shop.\n", removed)
			sameFiles(t, before, filesUnder(t, b.home))

			// Installed.
			b.forgeJSON(githubForgeJSON)
			b.mustRun("install")
			b.forgeJSON(c.forge)
			quiet("status", "Installed: http://100.101.102.103:8787/board/ (service squad-board-web, active)\n", "systemctl --user is-active squad-board-web")
			quiet("remove", "Removed the web board of acme/shop.\n", removed)
			if exists(filepath.Join(b.shop, "board-web")) || b.unit("squad-board-web") != "" {
				t.Errorf("remove left the board or its unit")
			}
		})
	}
}

// kitText is a file of the kit; one that dev has yet to write is a plain failure.
func kitText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(kitRoot(t), filepath.FromSlash(path)))
	if os.IsNotExist(err) {
		t.Fatalf("%s does not exist yet", path)
	}
	must(t, err)
	return string(raw)
}

// code is a TypeScript source without its comment lines.
func code(src string) string {
	return regexp.MustCompile(`(?m)^\s*(?://|/?\*).*$`).ReplaceAllString(src, "")
}

func TestBoardGitLabSources(t *testing.T) {
	t.Run("AC2 — server.ts still reads GitHub with the gh call of main", func(t *testing.T) {
		server := kitText(t, "orca-board/web/server.ts")
		call := "gh(['api', 'graphql', '-f', `query=${QUERY}`, '-f', `owner=${owner}`, '-f', `name=${name}`, '-f', `support=${supportLabel}`])"
		if !strings.Contains(code(server), call) {
			t.Errorf("server.ts no longer calls %s", call)
		}
		if !regexp.MustCompile(`import \{[^}]*\bQUERY\b[^}]*\} from '\.\./src/worker'`).MatchString(server) {
			t.Errorf("server.ts no longer takes QUERY from ../src/worker")
		}
	})
	t.Run("AC14 — view.ts exports openableUrl, which replaces safeUrl", func(t *testing.T) {
		view := code(kitText(t, "orca-board/src/view.ts"))
		if !regexp.MustCompile(`export\s+(?:const|function)\s+openableUrl\b|export\s*\{[^}]*\bopenableUrl\b`).MatchString(view) {
			t.Errorf("view.ts does not export openableUrl")
		}
		if len(regexp.MustCompile(`\bopenableUrl\b`).FindAllString(view, -1)) < 2 {
			t.Errorf("view.ts does not use openableUrl for its links")
		}
		if regexp.MustCompile(`\bsafeUrl\b`).MatchString(view) {
			t.Errorf("view.ts still has safeUrl")
		}
	})
	t.Run("AC14 — panel.ts opens a link by the rule of view.ts, with the answer's forge", func(t *testing.T) {
		panel := code(kitText(t, "orca-board/src/panel.ts"))
		if !regexp.MustCompile(`import\s*\{[^}]*\bopenableUrl\b[^}]*\}\s*from\s*'\./view'`).MatchString(panel) {
			t.Errorf("panel.ts does not import openableUrl from ./view")
		}
		rule, open := strings.Index(panel, "openableUrl("), strings.Index(panel, "openExternal(")
		if rule < 0 || open < 0 || rule > open {
			t.Errorf("panel.ts does not ask openableUrl before openExternal")
		}
		if !regexp.MustCompile(`\bforge\b`).MatchString(panel) {
			t.Errorf("panel.ts does not pass the answer's forge")
		}
		if strings.Contains(panel, "https://github.com/") {
			t.Errorf("panel.ts still has its hard-coded https://github.com/ test")
		}
	})
}

// section is the part of a Markdown text under a heading, up to the next heading of its level or
// above. A `#` line in a code block is not a heading.
func section(t *testing.T, path, heading string) string {
	t.Helper()
	level := strings.Index(heading, " ")
	var out []string
	in, fence := false, false
	for _, l := range strings.Split(kitText(t, path), "\n") {
		if strings.HasPrefix(l, "```") {
			fence = !fence
		}
		if m := regexp.MustCompile(`^(#+) `).FindStringSubmatch(l); m != nil && !fence {
			if in && len(m[1]) <= level {
				break
			}
			if l == heading {
				in = true
				continue
			}
		}
		if in {
			out = append(out, l)
		}
	}
	if !in {
		t.Fatalf("%s has no section %q", path, heading)
	}
	return strings.Join(out, "\n")
}

var mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

// prose is a Markdown text on one line, its links as their words, without emphasis or code marks.
func prose(text string) string {
	text = strings.NewReplacer("*", "", "`", "").Replace(mdLink.ReplaceAllString(text, "$1"))
	return strings.Join(strings.Fields(text), " ")
}

var (
	boardSubject = regexp.MustCompile(`(?i)\b(web|squad) board\b(?: \([^()]*\))?\)?`)
	clauseEnd    = regexp.MustCompile(`(?i)[.;:,](?: |$)| \(|\b(?:but|while|whereas|panel)\b`)
	boardLimit   = regexp.MustCompile(`(?i)GitHub[- ]only|\bonly (?:\w+ )?(?:on|for|with) GitHub|\bnot\b|n't\b|\bcannot\b|\bunavailable\b`)
	boardWorks   = regexp.MustCompile(`(?i)\b(?:works?|runs?|available|reads?)\b`)
)

// boardClaims reads what a text says of the web board and of the whole squad board: whether it
// says that the web board works, and each clause that says that one of them is limited to GitHub.
func boardClaims(text string) (works bool, limited []string) {
	text = prose(text)
	for _, m := range boardSubject.FindAllStringSubmatchIndex(text, -1) {
		rest := text[m[1]:]
		if end := clauseEnd.FindStringIndex(rest); end != nil {
			rest = rest[:end[0]]
		}
		if boardLimit.MatchString(rest) {
			limited = append(limited, text[m[0]:m[1]]+rest)
		} else if strings.EqualFold(text[m[2]:m[3]], "web") && boardWorks.MatchString(rest) {
			works = true
		}
	}
	return works, limited
}

// saysAll checks that a text says each thing, in any of the wordings its pattern takes.
func saysAll(t *testing.T, name, text string, says [][2]string) {
	t.Helper()
	for _, s := range says {
		if !regexp.MustCompile(s[1]).MatchString(text) {
			t.Errorf("%s does not say: %s", name, s[0])
		}
	}
}

func TestBoardGitLabDocs(t *testing.T) {
	const doc = "docs/squad-board.md"
	t.Run("AC19 — squad-board.md has a section On GitLab for the web board", func(t *testing.T) {
		raw := section(t, doc, "## On GitLab")
		text := prose(raw)
		if works, limited := boardClaims(raw); !works && !bothWork.MatchString(text) || len(limited) != 0 {
			t.Errorf("the section does not say that the web board works on GitLab (limits: %q)", limited)
		}
		saysAll(t, "the section On GitLab", text, [][2]string{
			{"gitlab.com", `(?i)\bgitlab\.com\b`},
			{"self-hosted", `(?i)\bself-hosted\b`},
			{"installed with the same command", `(?i)same (?:\S+ ){0,2}command|board-web\.sh install`},
			{"it reads with the server's glab", `\bglab\b`},
			{"signed in by glab-login.sh", `\bglab-login\.sh\b`},
			{"the squad's token", `(?i)\btoken\b`},
			{"read-only", `(?i)\bread-only\b`},
			{"from the squad's forge.json", `\bforge\.json\b`},
			{"nothing more to set", `(?i)\bnothing (?:more|else)\b|\bno (?:\w+ )?(?:setting|setup|configuration)\b`},
			{"the status bar", `(?i)\bstatus bar\b`},
			{"the notifications", `(?i)\bnotifications?\b`},
			{"still experimental", `(?i)\bexperimental\b`},
		})
	})
	t.Run("AC19 — squad-board.md keeps its GitHub text", func(t *testing.T) {
		text := prose(kitText(t, doc))
		for _, want := range []string{
			"You need the GitHub CLI on your computer, signed in with an account that can see the repo (gh auth login).",
			"It changes one thing on GitHub, and only when you press a button: the label that brings an issue outside the squad in, with your account.",
			"and type the repo your squad works on, as owner/name.",
			"It updates live, and has no buttons that change GitHub.",
			"SQUAD_HOME=~/.squad ~/agentic-squad/squad/board-web.sh install",
			"It reads GitHub with the server's gh, the squad's own account, not yours.",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lost %q", doc, want)
			}
		}
	})

	for _, c := range []struct{ path, heading string }{
		{"docs/manual-setup.md", "### What differs from GitHub"},
		{"docs/quick-start.md", "## On GitLab"},
		{"README.md", "## On GitLab"},
	} {
		t.Run("AC20 — "+c.path+" says that the web board and the Orca panel work on GitLab", func(t *testing.T) {
			raw := section(t, c.path, c.heading)
			if works, _ := boardClaims(raw); !works && !bothWork.MatchString(prose(raw)) {
				t.Errorf("%q does not say that the web board works on GitLab", c.heading)
			}
			wantPanelWorks(t, c.path, c.heading+"\n\n"+raw)
			if _, limited := boardClaims(kitText(t, c.path)); len(limited) != 0 {
				t.Errorf("%s still says that the board is GitHub only or not available: %q", c.path, limited)
			}
		})
	}
	t.Run("AC20 — the manual-setup bullet links squad-board.md#on-gitlab", func(t *testing.T) {
		found := false
		for _, bullet := range strings.Split("\n"+section(t, "docs/manual-setup.md", "### What differs from GitHub"), "\n- ") {
			found = found || strings.Contains(prose(bullet), "web board") && strings.Contains(bullet, "](squad-board.md#on-gitlab)")
		}
		if !found {
			t.Errorf("no bullet on the web board links squad-board.md#on-gitlab")
		}
	})
	t.Run("AC20 — orca-board/README.md: the web board reads GitLab with glab, the panel reads with gh", func(t *testing.T) {
		readme := kitText(t, "orca-board/README.md")
		found := false
		for _, p := range strings.Split(readme, "\n\n") {
			p = prose(p)
			found = found || regexp.MustCompile(`(?i)\bweb (?:board|page)\b`).MatchString(p) &&
				strings.Contains(p, "GitLab") && regexp.MustCompile(`\bglab\b`).MatchString(p) && strings.Contains(p, "server")
		}
		if !found {
			t.Errorf("no paragraph says that the web board reads a GitLab project with the server's glab")
		}
		if want := "The worker reads the repo with the GitHub CLI signed in on your computer (gh api graphql)"; !strings.Contains(prose(readme), want) {
			t.Errorf("it lost %q", want)
		}
	})
}

func TestBoardGitLabInstallSkill(t *testing.T) {
	const skill = ".claude/skills/install-squad/SKILL.md"
	// step8 is the skill's step 8 as two parts: the GitHub text, and the GitLab part.
	step8 := func(t *testing.T) (github, gitlab string) {
		t.Helper()
		text := kitText(t, skill)
		start := strings.Index(text, "\n## 8. ")
		if start < 0 {
			t.Fatalf("%s has no step 8", skill)
		}
		text = text[start+1:]
		if end := strings.Index(text, "\n## 9. "); end >= 0 {
			text = text[:end+1]
		}
		cut := strings.Index(text, "**GitLab.**")
		if cut < 0 {
			t.Fatal("step 8 has no **GitLab.** part")
		}
		return text[:cut], text[cut:]
	}
	t.Run("AC21 — the GitLab part of step 8 offers the web board", func(t *testing.T) {
		_, raw := step8(t)
		text := prose(raw)
		if _, limited := boardClaims(raw); len(limited) != 0 || strings.Contains(text, "skip this step") {
			t.Errorf("the GitLab part does not offer the web board: %s", text)
		}
		saysAll(t, "the GitLab part of step 8", text, [][2]string{
			{"the web board", `(?i)\bweb board\b`},
			{"the same board-web.sh install command", `(?i)same (?:\S+ ){0,3}command|board-web\.sh install`},
			{"the server's glab", `\bglab\b`},
			{"step 5", `(?i)\bstep 5\b`},
		})
		wantPanelWorks(t, "the GitLab part of step 8", raw)
	})
	t.Run("AC21 — the GitHub text of step 8 is word for word the one of main at 2ac27c1", func(t *testing.T) {
		got, _ := step8(t)
		if want := readFile(t, filepath.Join("testdata", "install-skill-step-8-github.md")); got != want {
			t.Errorf("step 8 for GitHub:\n%s\nwant:\n%s", got, want)
		}
	})
}

// changedFiles are the files this change adds or edits outside specs/ and the tests lane, from the
// spec's "Technical impact".
var changedFiles = []string{
	"orca-board/src/gitlab.ts",
	"orca-board/src/glab.ts",
	"orca-board/web/gitlab.ts",
	"orca-board/web/server.ts",
	"orca-board/src/protocol.ts",
	"orca-board/src/view.ts",
	"orca-board/src/panel.ts",
	"orca-board/src/gitlab.test.ts",
	"orca-board/src/gitlab-fixtures.ts",
	"orca-board/src/view.test.ts",
	"orca-board/README.md",
	"internal/cli/boardweb.go",
	"cmd/squad/main.go",
	"docs/squad-board.md",
	"docs/manual-setup.md",
	"docs/quick-start.md",
	"README.md",
	".claude/skills/install-squad/SKILL.md",
	"squad/bots/foreman/SOUL.md",
	"CHANGELOG.md",
}

func TestBoardGitLabChangedFiles(t *testing.T) {
	dependency := regexp.MustCompile(`(?i)^\s*(?:(?:[-*+•]|\d+[.)])\s*)?depends on`)
	for _, f := range changedFiles {
		t.Run("AC23 — no dependency line and no GitLab token in "+f, func(t *testing.T) {
			for i, l := range strings.Split(kitText(t, f), "\n") {
				if dependency.MatchString(l) {
					t.Errorf("%s:%d reads as a dependency: %s", f, i+1, l)
				}
				if strings.Contains(l, "glpat-") {
					t.Errorf("%s:%d holds a GitLab token", f, i+1)
				}
			}
		})
	}
}

// bothWork is one claim for the two boards, which boardClaims cuts at the word "panel".
var bothWork = regexp.MustCompile(`(?i)\bweb board and (?:the |its )?(?:Orca )?panel (?:both |now |also )*(?:works?|runs?|reads?|follows?|are available)\b`)

// claim is a sentence, or a part of one, that speaks of the Orca panel. onGitLab: it names GitLab,
// or a title above it does; near: GitLab is named earlier in its paragraph only; panel: it is about
// the panel itself, by name or as "it".
type claim struct {
	text                  string
	onGitLab, near, panel bool
}

var (
	panelSubject = regexp.MustCompile(`(?i)\b(?:panel|plugin|status[- ]bar|notifications?)\b`)
	panelWord    = regexp.MustCompile(`(?i)\bpanel\b`)
	gitlabWord   = regexp.MustCompile(`(?i)\bGitLab\b`)
	sentenceEnd  = regexp.MustCompile(`[.!?][)"']*(?: |$)|;|(?i:\b(?:but|while|whereas|though|although)\b)`)
	// sameSubject starts a part that goes on about the panel without naming it.
	sameSubject = regexp.MustCompile(`(?i)^(?:it|they|this|only|not|does|do|is|are|cannot|on|for)\b`)
	webSubject  = regexp.MustCompile(`(?i)\bweb (?:board|page|server)\b`)
	blockStart  = regexp.MustCompile(`^\s*(?:[-*+] |\d+[.)] |\||#+ |>?\s*$)`)
	heading     = regexp.MustCompile(`^#+ `)
	tag         = regexp.MustCompile(`<[^<>]*>`)
	lineComment = regexp.MustCompile(`^\s*(?://|/?\*+/?|#)\s?`)
)

// blocks cuts a file into its paragraphs, bullets, table rows and headings. In a source, a run of
// comment lines is a paragraph and each line of code is a block of its own.
func blocks(path, text string) []string {
	source := false
	switch filepath.Ext(path) {
	case ".ts", ".mjs", ".js", ".css", ".py", ".json":
		source = true
	}
	var out []string
	open := false
	for _, l := range strings.Split(text, "\n") {
		if source {
			if m := lineComment.FindString(l); m != "" {
				l = l[len(m):]
			} else {
				out, open = append(out, l), false
				continue
			}
		}
		if !open || blockStart.MatchString(l) {
			out = append(out, l)
		} else {
			out[len(out)-1] += "\n" + l
		}
		open = strings.TrimSpace(l) != "" && !heading.MatchString(l)
	}
	return out
}

// panelClaims is what a file says of the Orca panel, its status bar and its notifications.
func panelClaims(path, text string) []claim {
	var out []claim
	title, level, titled := false, 0, false // titled: the title just above names the panel
	for _, b := range blocks(path, text) {
		words := prose(tag.ReplaceAllString(b, " "))
		if words == "" {
			continue
		}
		if m := heading.FindString(b); m != "" {
			if named := gitlabWord.MatchString(words); named || len(m) <= level {
				title, level = named, len(m)
			}
			titled = panelWord.MatchString(words)
			if !titled {
				continue
			}
		}
		near, panel, itself := false, titled, titled
		for _, part := range sentences(words) {
			named := gitlabWord.MatchString(part)
			if panelSubject.MatchString(part) || panel && sameSubject.MatchString(part) && !webSubject.MatchString(part) {
				itself = panelWord.MatchString(part) || panel && itself
				out = append(out, claim{part, named || title, near, itself})
				panel = true
			} else {
				panel, itself = false, false
			}
			near = near || named
		}
		titled = titled && heading.MatchString(b)
	}
	return out
}

func sentences(text string) []string {
	var out []string
	from := 0
	for _, end := range append(sentenceEnd.FindAllStringIndex(text, -1), []int{len(text), len(text)}) {
		if s := strings.TrimSpace(text[from:end[0]]); s != "" {
			out = append(out, s)
		}
		from = end[1]
	}
	return out
}

const (
	negation = `(?:\bnot|n't|\bcannot|\bnever)\b`
	supports = `(?:work|support|read|run|follow|show|know|speak|handle|cover|available|possible|compatible)\w*`
)

var (
	// aCondition, before a refusal, makes it a case: "when the panel cannot read it".
	aCondition = regexp.MustCompile(`(?i)\b(?:when|if|whenever|why|unless|until|as long as|says?|tells?)\b[^,]*$`)
	// notGitHubOnly says the opposite of a limit.
	notGitHubOnly = regexp.MustCompile(`(?i)(?:\bnot|n't|\bno longer)\b(?: longer| just)? (?:(?:limited|restricted) to GitHub|only (?:\w+ ){0,2}GitHub|GitHub[- ]only)\b`)
	gitHubOnly    = regexp.MustCompile(`(?i)\bGitHub(?:'s)?(?:[- ](?:repos?|repositories|projects?|squads?))?[- ](?:only|alone)\b(?: (\w+))?`)
	onlyGitHub    = regexp.MustCompile(`(?i)\bonly (?:\w+ ){0,3}GitHub\b(?:'s)?(?: (\w+))?`)
	gitHubLimit   = regexp.MustCompile(`(?i)\b(?:limited|restricted) to GitHub\b|\bGitHub is (?:still |currently )?the only\b`)
	noGitLab      = regexp.MustCompile(`(?i)` + negation + `(?: \w+){0,2}? ` + supports + `(?: \w+){0,4} GitLab\b(.*)`)
	ignoresGitLab = regexp.MustCompile(`(?i)\b(?:ignores|lacks|has no|without) (?:\w+ )?GitLab\b|\bno GitLab support\b`)
	// notYet is a refusal with nothing after it: "the panel does not yet".
	notYet     = regexp.MustCompile(`(?i)` + negation + `(?: (?:yet|either|for|now|today|there|so|far|on|it|` + supports + `))*(?:$|[,:)])`)
	notInPanel = regexp.MustCompile(`(?i)\bGitLab\b[^,:]*` + negation + `(?: \w+){0,2}? ` + supports + `(?: yet)? (?:by|in|from|for|with|on) (?:the |its )?(?:Orca )?panel\b`)
	notReady   = regexp.MustCompile(`(?i)\b(?:unavailable|unsupported)\b|\b(?:comes?|coming|arrives?) (?:\w+ )?(?:later|soon)\b|\b(?:is|are) (?:still )?(?:planned|to come)\b`)
	// aDetail follows a refusal that is about how, or about one project, not about GitLab.
	aDetail = regexp.MustCompile(`(?i)^(?: projects?| instances?)? (?:whose|that|which|without|when|if|unless|with|through|from|on|under|outside)\b`)
	// webOnly limits the panel without naming it.
	webOnly = regexp.MustCompile(`(?i)\bonly the web board (?:works?|runs?|reads?|supports?|follows?|is)\b|\bweb board only\b|\b(?:no|without the|not the) (?:Orca )?panel\b`)
	works   = regexp.MustCompile(`(?i)\b(?:works?|runs?|reads?|follows?|shows?|supports?|available)\b|\bgoes for\b|\b(?:so|as) (?:does|do|is)\b|\b(?:does|do|is) (?:too|as well|so)\b`)
	tooWord = regexp.MustCompile(`(?i)\b(?:too|also|as well|both|same|so does|as does|so do|as do)\b`)
)

// limited says whether a claim limits the panel to GitHub, or says it does not work on GitLab.
func (c claim) limited() bool {
	text := notGitHubOnly.ReplaceAllString(c.text, "on both")
	for _, m := range gitHubOnly.FindAllStringSubmatch(text, -1) {
		switch strings.ToLower(m[1]) {
		case "needs", "need", "the", "a", "if", "when", "has":
		default:
			return true
		}
	}
	for _, m := range onlyGitHub.FindAllStringSubmatch(text, -1) {
		switch strings.ToLower(m[1]) {
		case "cli", "token", "account":
		default:
			return true
		}
	}
	if gitHubLimit.MatchString(text) || ignoresGitLab.MatchString(text) || notInPanel.MatchString(text) {
		return true
	}
	conditional := func(at int) bool { return aCondition.MatchString(text[:at]) }
	if m := noGitLab.FindStringSubmatchIndex(text); m != nil && !conditional(m[0]) && !aDetail.MatchString(text[m[2]:m[3]]) {
		return true
	}
	if !c.onGitLab && !c.near {
		return false
	}
	if m := notYet.FindStringIndex(text); m != nil && !conditional(m[0]) {
		return true
	}
	return notReady.MatchString(text)
}

// panelLimits is each sentence of a file that says that the panel is GitHub only, or that it does
// not work on GitLab.
func panelLimits(path, text string) []string {
	var out []string
	for _, c := range panelClaims(path, text) {
		if c.limited() {
			out = append(out, c.text)
		}
	}
	for _, b := range blocks(path, text) {
		words := prose(tag.ReplaceAllString(b, " "))
		if !gitlabWord.MatchString(words) {
			continue
		}
		for _, part := range sentences(words) {
			if webOnly.MatchString(part) {
				out = append(out, part)
			}
		}
	}
	return out
}

// panelWorks says whether a Markdown text says that the panel works on GitLab.
func panelWorks(text string) bool {
	for _, c := range panelClaims("x.md", text) {
		if c.panel && works.MatchString(c.text) && !c.limited() &&
			(gitlabWord.MatchString(c.text) || (c.onGitLab || c.near) && tooWord.MatchString(c.text)) {
			return true
		}
	}
	return false
}

func wantPanelWorks(t *testing.T, name, text string) {
	t.Helper()
	if !panelWorks(text) {
		t.Errorf("%s does not say that the Orca panel works on GitLab", name)
	}
	for _, l := range panelLimits("x.md", text) {
		t.Errorf("%s still limits the Orca panel: %q", name, l)
	}
}

// The checks below read free wording: this holds what they must take, and what they must refuse.
func TestOrcaPanelWordingReader(t *testing.T) {
	const at = "## On GitLab\n\n"
	for _, text := range []string{
		"The web board works on GitLab too, and so does the Orca panel.",
		"The web board and the Orca panel both work on GitLab.",
		"The web board works on GitLab too; the Orca panel does too.",
		"The squad board works on GitLab: the web board with the server's `glab`, the Orca panel with yours.",
		"The Orca panel also follows a GitLab project, on gitlab.com or self-hosted. It is no longer GitHub only.",
		"The Orca panel works on GitLab too. It shows a project only when its `forge` key names the same instance.",
		"The Orca panel reads a GitLab project with your `glab`, not with the server's. It does not use the bots' token.",
		"The Orca panel works on GitLab. When the panel cannot read the GitLab project, it shows glab's message.",
		"The panel works on GitLab. It does not show a GitLab project whose profile names another instance.",
		"The panel works on GitLab. For a GitHub repo it needs only the GitHub CLI.",
		"### The Orca panel\n\nIt works too: paste the project's address.",
	} {
		t.Run("AC14 — accepted: "+text, func(t *testing.T) {
			wantPanelWorks(t, "the text", at+text)
		})
	}
	for _, text := range []string{
		"The Orca panel, with its status bar and its notifications, is still GitHub only for now.",
		"The panel\nreads GitHub only.",
		"The web board works on GitLab too; the Orca panel does not yet.",
		"The web board works on GitLab, but the Orca panel doesn't.",
		"The Orca panel does not work on GitLab.",
		"The Orca panel cannot read a GitLab project yet.",
		"The panel only works with GitHub.",
		"The Orca panel works, but only on GitHub.",
		"The panel is limited to GitHub.",
		"The Orca panel is not available on GitLab.",
		"GitLab is not supported by the Orca panel.",
		"The Orca panel on GitLab comes later.",
		"On GitLab, only the web board works.",
		"The status bar and the notifications are for GitHub repos only.",
	} {
		t.Run("AC14 — refused: "+text, func(t *testing.T) {
			if len(panelLimits("x.md", at+text)) == 0 {
				t.Errorf("not read as a limit of the panel")
			}
			if panelWorks(at + text) {
				t.Errorf("read as: the panel works on GitLab")
			}
		})
	}
}

func TestOrcaPanelGitLabDocs(t *testing.T) {
	t.Run("AC14 — squad-board.md, On GitLab, says how the Orca panel follows a GitLab project", func(t *testing.T) {
		const doc, title = "docs/squad-board.md", "## On GitLab"
		raw := section(t, doc, title)
		text := prose(raw)
		wantPanelWorks(t, "the section On GitLab", title+"\n\n"+raw)
		saysAll(t, "the section On GitLab", text, [][2]string{
			{"paste the project's address", `(?i)\b(?:paste|type|enter|give|write|copy)\b[^.;]*\b(?:address|URL)\b|\b(?:address|URL)\b[^.;]*\b(?:pasted?|typed?|enter|copy)\b`},
			{"gitlab.com", `(?i)\bgitlab\.com\b`},
			{"self-hosted", `(?i)\bself-hosted\b`},
			{"subgroups", `(?i)\bsub-?groups?\b`},
			{"an instance under a path", `(?i)\b(?:sub-?)?path\b`},
			{"signed in with glab auth login --hostname <host>", `\bglab auth login --hostname\b`},
			{"on the owner's computer", `(?i)\b(?:computer|machine|laptop)\b`},
			{"an account that can see the project", `(?i)\baccount\b[^.;]*\b(?:see|sees|read|reads|view|access)\b|\b(?:see|read|view|access)\b[^.;]*\baccount\b`},
			{"for the bring-in buttons, an account that can set its labels", `(?i)\b(?:set|sets|add|adds|change|edit)\b[^.;]*\blabels?\b|\blabels?\b[^.;]*\b(?:set|added|add)\b`},
			{"the profile .factory/project.yaml", `\.factory/project\.yaml\b`},
			{"the status bar", `(?i)\bstatus bar\b`},
			{"the notifications", `(?i)\bnotifications?\b`},
			{"experimental", `(?i)\bexperimental\b`},
		})
		only := regexp.MustCompile(`(?i)\b(?:only|must|unless|otherwise|refuses?|needs?|if|when|no board)\b`)
		found := false
		for _, b := range blocks(doc, raw) {
			b = prose(b)
			found = found || strings.Contains(b, ".factory/project.yaml") && regexp.MustCompile(`\bforge\b`).MatchString(b) &&
				regexp.MustCompile(`(?i)\b(?:instance|address|url)\b`).MatchString(b) && only.MatchString(b)
		}
		if !found {
			t.Errorf("no paragraph says that a project shows only when the forge key of its .factory/project.yaml names the same instance")
		}
		if regexp.MustCompile(`issues/104\b|#104\b`).MatchString(raw) {
			t.Errorf("the section On GitLab still links issue 104")
		}
	})
	t.Run("AC14 — orca-board/README.md says that the Orca panel works on GitLab", func(t *testing.T) {
		wantPanelWorks(t, "orca-board/README.md", kitText(t, "orca-board/README.md"))
	})
	t.Run("AC14 — the released entry of CHANGELOG.md stays", func(t *testing.T) {
		if !strings.Contains(prose(kitText(t, "CHANGELOG.md")), "The Orca panel still reads GitHub only.") {
			t.Errorf("the entry of 0.32.0 on the Orca panel changed")
		}
	})
	t.Run("AC14 — no file says that the Orca panel is GitHub only or does not work on GitLab", func(t *testing.T) {
		root := kitRoot(t)
		read := 0
		sweep := func(p string) {
			raw, err := os.ReadFile(p)
			must(t, err)
			rel, err := filepath.Rel(root, p)
			must(t, err)
			read++
			for _, l := range panelLimits(rel, string(raw)) {
				t.Errorf("%s: %q", filepath.ToSlash(rel), l)
			}
		}
		sweep(filepath.Join(root, "README.md"))
		for _, dir := range []string{"docs", "site/src", "orca-board", ".claude/skills"} {
			must(t, filepath.WalkDir(filepath.Join(root, filepath.FromSlash(dir)), func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					// Installed or generated, never in the repo.
					if n := d.Name(); n == "node_modules" || n == ".orca" || n == "dist" {
						return filepath.SkipDir
					}
					return nil
				}
				switch filepath.Ext(p) {
				case ".md", ".mdx", ".astro", ".html", ".ts", ".mjs", ".js", ".css", ".json", ".py", ".svg", ".txt", ".yaml", ".yml":
					if d.Type().IsRegular() {
						sweep(p)
					}
				}
				return nil
			}))
		}
		if read < 50 {
			t.Errorf("the sweep read %d files only", read)
		}
	})
}

// panelChangedFiles are the files that specs/104-orca-panel-gitlab.md adds or edits outside
// specs/ and the tests lane, from its "Technical impact".
var panelChangedFiles = []string{
	"orca-board/src/address.ts",
	"orca-board/src/address.test.ts",
	"orca-board/src/worker.ts",
	"orca-board/src/worker.test.ts",
	"orca-board/src/view.ts",
	"orca-board/src/view.test.ts",
	"orca-board/src/panel.ts",
	"orca-board/src/protocol.ts",
	"orca-board/src/gitlab-fixtures.ts",
	"orca-board/web/gitlab.ts",
	"orca-board/orca-plugin.json",
	"orca-board/README.md",
	"docs/squad-board.md",
	"docs/manual-setup.md",
	"docs/quick-start.md",
	"README.md",
	".claude/skills/install-squad/SKILL.md",
	"CHANGELOG.md",
}

func TestOrcaPanelGitLabChangedFiles(t *testing.T) {
	dependency := regexp.MustCompile(`(?i)^\s*(?:(?:[-*+•]|\d+[.)])\s*)?depends on`)
	for _, f := range panelChangedFiles {
		t.Run("AC14 — no dependency line and no GitLab token in "+f, func(t *testing.T) {
			for i, l := range strings.Split(kitText(t, f), "\n") {
				if dependency.MatchString(l) {
					t.Errorf("%s:%d reads as a dependency: %s", f, i+1, l)
				}
				if strings.Contains(l, "glpat-") {
					t.Errorf("%s:%d holds a GitLab token", f, i+1)
				}
			}
		})
	}
}

func TestOrcaPanelManifest(t *testing.T) {
	var manifest struct {
		Name, Version, Description, Execution string
		Capabilities                          []map[string]any
	}
	must(t, json.Unmarshal([]byte(kitText(t, "orca-board/orca-plugin.json")), &manifest))
	t.Run("AC13 — the description names the GitHub CLI and the GitLab CLI", func(t *testing.T) {
		// "the GitHub or GitLab CLI" names both.
		both := regexp.MustCompile(`(?i)\bGit(?:Hub|Lab)(?:'s)? (?:or|and) (?:the |with the )?Git(?:Hub|Lab)(?:'s)? CLIs?\b`).MatchString(manifest.Description)
		if !both && !regexp.MustCompile(`(?i)\bGitHub(?:'s)? CLI\b`).MatchString(manifest.Description) {
			t.Errorf("no GitHub CLI in %q", manifest.Description)
		}
		if !both && !regexp.MustCompile(`(?i)\bGitLab(?:'s)? CLI\b`).MatchString(manifest.Description) {
			t.Errorf("no GitLab CLI in %q", manifest.Description)
		}
	})
	t.Run("AC13 — the version is 0.4.0", func(t *testing.T) {
		if manifest.Version != "0.4.0" {
			t.Errorf("version %q, want 0.4.0", manifest.Version)
		}
	})
	t.Run("AC13 — the name keeps (experimental)", func(t *testing.T) {
		if !strings.Contains(manifest.Name, "(experimental)") {
			t.Errorf("name %q", manifest.Name)
		}
	})
	t.Run("AC13 — execution and capabilities are unchanged", func(t *testing.T) {
		if manifest.Execution != "trusted-worker" {
			t.Errorf("execution %q, want trusted-worker", manifest.Execution)
		}
		want := []map[string]any{{"kind": "storage:own"}, {"kind": "notifications:show"}}
		if !reflect.DeepEqual(manifest.Capabilities, want) {
			t.Errorf("capabilities %v, want %v", manifest.Capabilities, want)
		}
	})
}

// callArgs is the arguments of the call whose "(" is at open, cut at its top-level commas.
func callArgs(src string, open int) []string {
	var args []string
	depth, from, quote := 0, open+1, byte(0)
	for i := open; i < len(src); i++ {
		c := src[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case strings.IndexByte("([{", c) >= 0:
			depth++
		case strings.IndexByte(")]}", c) >= 0:
			if depth--; depth == 0 {
				return append(args, src[from:i])
			}
		case c == ',' && depth == 1:
			args, from = append(args, src[from:i]), i+1
		}
	}
	return args
}

func TestOrcaPanelRequestTimeout(t *testing.T) {
	t.Run("AC10 — panel.ts passes timeoutMs 120_000 with each of its requests", func(t *testing.T) {
		panel := code(kitText(t, "orca-board/src/panel.ts"))
		for _, name := range []string{"board.get", "repo.set", "issues.bringIn"} {
			if !strings.Contains(panel, "'"+name+"'") {
				t.Errorf("panel.ts no longer asks %s", name)
			}
		}
		// The options may be a constant, and the calls may go through one function.
		consts := map[string]string{}
		for _, m := range regexp.MustCompile(`(?m)^\s*(?:export )?const (\w+)(?:: [^=\n]+)? = ([^\n]+(?:\n  [^\n]*)*)`).FindAllStringSubmatch(panel, -1) {
			consts[m[1]] = m[2]
		}
		calls := regexp.MustCompile(`\bplugin\s*\.\s*request\b(?:<[^(]*>)?\(`).FindAllStringIndex(panel, -1)
		if len(calls) == 0 {
			t.Fatalf("panel.ts has no orca.plugin.request call")
		}
		if n := len(regexp.MustCompile(`\bplugin\s*\.\s*request\b`).FindAllString(panel, -1)); n != len(calls) {
			t.Errorf("panel.ts uses plugin.request %d times and calls it %d times: this test cannot follow the others", n, len(calls))
		}
		for _, c := range calls {
			args := callArgs(panel, c[1]-1)
			options := ""
			if len(args) > 2 { // the name, the message, then the options
				options = strings.Join(args[2:], ",")
			}
			// A name alone is a constant that holds the options.
			if v, ok := consts[strings.TrimSpace(options)]; ok {
				options = v
			}
			value := ""
			if m := regexp.MustCompile(`\btimeoutMs\b(?:\s*:\s*(\w+))?`).FindStringSubmatch(options); m != nil {
				if value = m[1]; value == "" { // { timeoutMs }
					value = "timeoutMs"
				}
			}
			if v, ok := consts[value]; ok {
				value = v
			}
			if !regexp.MustCompile(`^120_?000\b`).MatchString(value) {
				t.Errorf("no timeoutMs: 120_000 in the options of request(%s)", strings.Join(args, ","))
			}
		}
	})
}
