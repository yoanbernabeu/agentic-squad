package cli

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The web board with the look, the activity and the language of the Orca panel
// (specs/142-web-board-look.md): its criteria marked [Go]. What `squad board-web` installs, and
// what the page, the sources and the docs say, read as text. Offline. The criteria marked [TS] are
// in orca-board/src/*.test.ts.
//
// A subtest whose name ends with "(guard)" checks something that already held before the change.

// ---------- reading the sources ----------

var (
	trailingComment = regexp.MustCompile(`(?m)\s//(?:\s.*)?$`)
	blockComment    = regexp.MustCompile(`(?s)(^|\s)/\*.*?\*/`)
	htmlComment     = regexp.MustCompile(`(?s)<!--.*?-->`)
	cssComment      = regexp.MustCompile(`(?s)/\*.*?\*/`)
)

// bare is a TypeScript source without its comments, those at the end of a code line included.
func bare(src string) string {
	return trailingComment.ReplaceAllString(code(blockComment.ReplaceAllString(src, "$1")), "")
}

// closing is the index of the bracket that closes the one at open, brackets in strings apart; -1
// when there is none.
func closing(src string, open int) int {
	depth, quote := 0, byte(0)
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
				return i
			}
		}
	}
	return -1
}

// webFiles is every file of orca-board/web/, by its path in the kit.
func webFiles(t *testing.T) map[string]string {
	t.Helper()
	root := kitRoot(t)
	out := map[string]string{}
	for p, text := range filesUnder(t, filepath.Join(root, "orca-board", "web")) {
		if strings.HasSuffix(p, "/") {
			continue
		}
		rel, err := filepath.Rel(root, p)
		must(t, err)
		out[filepath.ToSlash(rel)] = text
	}
	if len(out) < 5 {
		t.Fatalf("orca-board/web/ holds %d files only", len(out))
	}
	return out
}

// imported is the values (not the types) a source imports from a module: their exported names, or
// "*" for all of them.
func imported(src, module string) map[string]bool {
	out := map[string]bool{}
	from := regexp.MustCompile(`\bimport\s+([^;'"]*?)\s*from\s*['"]` + regexp.QuoteMeta(module) + `(?:\.ts)?['"]`)
	for _, m := range from.FindAllStringSubmatch(src, -1) {
		clause := m[1]
		if regexp.MustCompile(`^type\s+[\w{*]`).MatchString(clause) {
			continue
		}
		if strings.Contains(clause, "*") {
			out["*"] = true
		}
		open, end := strings.Index(clause, "{"), strings.LastIndex(clause, "}")
		if open < 0 || end < open {
			continue
		}
		for _, name := range strings.Split(clause[open+1:end], ",") {
			if f := strings.Fields(name); len(f) > 0 && (f[0] != "type" || len(f) == 1) {
				out[f[0]] = true
			}
		}
	}
	return out
}

// ---------- reading the page ----------

// attr is the value of an attribute of an HTML tag, "" when it has none.
func attr(tag, name string) string {
	m := regexp.MustCompile(`(?i)\s` + name + `\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`).FindStringSubmatch(tag)
	if m == nil {
		return ""
	}
	return m[1] + m[2] + m[3]
}

func tagsOf(html, name string) []string {
	return regexp.MustCompile(`(?i)<`+name+`\b[^>]*>`).FindAllString(htmlComment.ReplaceAllString(html, ""), -1)
}

// metas is the content of each <meta> of that name.
func metas(html, name string) []string {
	var out []string
	for _, m := range tagsOf(html, "meta") {
		if strings.EqualFold(attr(m, "name"), name) {
			out = append(out, attr(m, "content"))
		}
	}
	return out
}

// cssRule is a rule of a style sheet: the at-rules it is in, its selectors (`:is()` and `:where()`
// written out), its declarations.
type cssRule struct {
	in    []string
	sels  []string
	decls map[string]string
}

// splitTop cuts a text at a separator, brackets and strings apart.
func splitTop(text string, sep byte) []string {
	var out []string
	depth, from, quote := 0, 0, byte(0)
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == sep && depth == 0:
			out, from = append(out, text[from:i]), i+1
		}
	}
	return append(out, text[from:])
}

// selectors is a selector list, one selector each, written one way.
func selectors(list string) []string {
	var out []string
	for _, s := range splitTop(list, ',') {
		s = strings.Join(strings.Fields(regexp.MustCompile(`\s*([>+~])\s*`).ReplaceAllString(s, " $1 ")), " ")
		s = regexp.MustCompile(`\[\s*([\w-]+)\s*=\s*["']?([\w-]+)["']?\s*\]`).ReplaceAllString(s, `[$1="$2"]`)
		if at := regexp.MustCompile(`:(?:is|where)\(`).FindStringIndex(s); at != nil {
			if end := closing(s, at[1]-1); end > 0 {
				for _, one := range splitTop(s[at[1]:end], ',') {
					out = append(out, selectors(s[:at[0]]+strings.TrimSpace(one)+s[end+1:])...)
				}
				continue
			}
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// cssRules reads a style sheet, nested rules included.
func cssRules(css string) []cssRule {
	var out []cssRule
	var read func(text string, in, parents []string) map[string]string
	read = func(text string, in, parents []string) map[string]string {
		decls := map[string]string{}
		declare := func(d string) {
			if k, v, ok := strings.Cut(d, ":"); ok {
				decls[strings.ToLower(strings.TrimSpace(k))] = strings.Join(strings.Fields(v), " ")
			}
		}
		from, quote := 0, byte(0)
		for i := 0; i < len(text); i++ {
			c := text[i]
			switch {
			case quote != 0:
				if c == '\\' {
					i++
				} else if c == quote {
					quote = 0
				}
			case c == '\'' || c == '"':
				quote = c
			case c == ';':
				declare(text[from:i])
				from = i + 1
			case c == '{':
				end := closing(text, i)
				if end < 0 {
					return decls
				}
				head, body := strings.Join(strings.Fields(text[from:i]), " "), text[i+1:end]
				i, from = end, end+1
				if strings.HasPrefix(head, "@") {
					inner := read(body, append(append([]string{}, in...), strings.ToLower(head)), parents)
					if len(parents) > 0 && len(inner) > 0 { // an at-rule nested in a rule
						out = append(out, cssRule{append(append([]string{}, in...), strings.ToLower(head)), parents, inner})
					}
					continue
				}
				sels := selectors(head)
				if len(parents) > 0 {
					var nested []string
					for _, p := range parents {
						for _, s := range sels {
							if strings.Contains(s, "&") {
								nested = append(nested, strings.ReplaceAll(s, "&", p))
							} else {
								nested = append(nested, p+" "+s)
							}
						}
					}
					sels = nested
				}
				at := len(out)
				out = append(out, cssRule{in: in, sels: sels})
				out[at].decls = read(body, in, sels)
			}
		}
		declare(text[from:])
		return decls
	}
	read(cssComment.ReplaceAllString(css, ""), nil, nil)
	return out
}

// pageRules is the rules of the <style> of index.html.
func pageRules(t *testing.T) []cssRule {
	t.Helper()
	html := htmlComment.ReplaceAllString(kitText(t, "orca-board/web/index.html"), "")
	var css strings.Builder
	for _, m := range regexp.MustCompile(`(?is)<style\b[^>]*>(.*?)</style>`).FindAllStringSubmatch(html, -1) {
		css.WriteString(m[1] + "\n")
	}
	rules := cssRules(css.String())
	if len(rules) == 0 {
		t.Fatal("index.html has no <style> with a rule")
	}
	return rules
}

// value is a declaration's value without `!important`, and whether it had it.
func (r cssRule) value(property string) (string, bool) {
	v := strings.ToLower(r.decls[property])
	plain := strings.TrimSpace(regexp.MustCompile(`!\s*important`).ReplaceAllString(v, ""))
	return plain, plain != strings.TrimSpace(v)
}

var wholePage = regexp.MustCompile(`^(?:html|body|main|:root)?(?:\.pixel|#board)*$`)

// inPage is a selector without what only names the page around: `html.pixel .btn` is `.btn`.
func inPage(sel string) string {
	parts := strings.Fields(sel)
	for len(parts) > 1 && (parts[0] == ">" || wholePage.MatchString(parts[0])) {
		parts = parts[1:]
	}
	return strings.Join(parts, " ")
}

// covers says whether one of the rule's selectors is the target, anywhere in the page.
func (r cssRule) covers(target string) bool {
	for _, s := range r.sels {
		if inPage(s) == target {
			return true
		}
	}
	return false
}

// ---------- criterion 1 ----------

// noPixel is a board installed before pixel.css was part of it.
func (b *boardWorld) noPixel() {
	b.t.Helper()
	b.mustRun("install")
	path := filepath.Join(b.shop, "board-web", "board", "pixel.css")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		b.t.Fatal(err)
	}
}

func TestBoardLookInstall(t *testing.T) {
	sameAsKit := func(t *testing.T, b *boardWorld, name, src string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(b.shop, "board-web", "board", name))
		if err != nil {
			t.Errorf("board-web/board/%s is missing", name)
			return
		}
		if string(raw) != kitText(t, src) {
			t.Errorf("board-web/board/%s is not %s byte for byte", name, src)
		}
	}
	for _, c := range []struct {
		name string
		do   func(b *boardWorld)
	}{
		{"install", func(b *boardWorld) { b.mustRun("install") }},
		{"refresh of a board installed without pixel.css", func(b *boardWorld) { b.noPixel(); b.mustRun("refresh") }},
	} {
		t.Run("AC1 — "+c.name+" copies pixel.css byte for byte", func(t *testing.T) {
			b := newBoardWorld(t)
			c.do(b)
			sameAsKit(t, b, "pixel.css", "orca-board/src/pixel.css")
		})
		t.Run("AC1 — "+c.name+" puts nothing else new beside the files of today", func(t *testing.T) {
			b := newBoardWorld(t)
			c.do(b)
			entries, err := os.ReadDir(filepath.Join(b.shop, "board-web", "board"))
			must(t, err)
			var got []string
			for _, e := range entries {
				got = append(got, e.Name())
			}
			if want := []string{"app.webmanifest", "client.js", "index.html", "panel.css", "pixel.css"}; !reflect.DeepEqual(got, want) {
				t.Errorf("board-web/board holds %q, want %q", got, want)
			}
		})
		t.Run("AC1 — "+c.name+" still copies the files of today (guard)", func(t *testing.T) {
			b := newBoardWorld(t)
			c.do(b)
			sameAsKit(t, b, "index.html", "orca-board/web/index.html")
			sameAsKit(t, b, "app.webmanifest", "orca-board/web/app.webmanifest")
			sameAsKit(t, b, "panel.css", "orca-board/src/panel.css")
			bots := func(root string) map[string]string {
				out := map[string]string{}
				for p, text := range filesUnder(t, root) {
					out[strings.TrimPrefix(p, root)] = text
				}
				return out
			}
			sameFiles(t, bots(filepath.Join(b.kit, "orca-board", "assets", "bots")), bots(filepath.Join(b.shop, "board-web", "assets", "bots")))
		})
	}
	t.Run("AC1 — refresh replaces an older pixel.css", func(t *testing.T) {
		b := newBoardWorld(t)
		b.mustRun("install")
		writeFile(t, filepath.Join(b.shop, "board-web", "board", "pixel.css"), "/* older */\n")
		b.mustRun("refresh")
		sameAsKit(t, b, "pixel.css", "orca-board/src/pixel.css")
	})

	t.Run("AC1 — index.html has the class pixel on <html>", func(t *testing.T) {
		tags := tagsOf(kitText(t, "orca-board/web/index.html"), "html")
		if len(tags) != 1 {
			t.Fatalf("index.html has %d <html> tags", len(tags))
		}
		if !contains(strings.Fields(attr(tags[0], "class")), "pixel") {
			t.Errorf(`%s has no class="pixel"`, tags[0])
		}
	})
	t.Run("AC1 — index.html links ./panel.css, then ./pixel.css", func(t *testing.T) {
		var got []string
		for _, l := range tagsOf(kitText(t, "orca-board/web/index.html"), "link") {
			if contains(strings.Fields(strings.ToLower(attr(l, "rel"))), "stylesheet") {
				got = append(got, attr(l, "href"))
			}
		}
		if want := []string{"./panel.css", "./pixel.css"}; !reflect.DeepEqual(got, want) {
			t.Errorf("stylesheets %q, want %q", got, want)
		}
	})
	for _, f := range []string{"orca-board/src/panel.css", "orca-board/src/pixel.css"} {
		t.Run("AC1 — "+f+" asks for no other file (guard)", func(t *testing.T) {
			if m := regexp.MustCompile(`(?i)@import|@font-face|url\(`).FindAllString(kitText(t, f), -1); len(m) != 0 {
				t.Errorf("%s holds %q", f, m)
			}
		})
	}

	t.Run("AC1 — with no prefix, the calls, the unit, status and remove are those of today (guard)", func(t *testing.T) {
		b := newBoardWorld(t)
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
		started := "🌐 web board of acme/shop: http://100.101.102.103:8787/board/ (tailnet only, service squad-board-web)\n"
		for _, step := range []struct {
			mode, stdout string
			calls        []string
		}{
			{"install", started, append([]string{node, "tailscale ip -4"}, build...)},
			{"refresh", started, append([]string{node}, build...)},
			{"status", "Installed: http://100.101.102.103:8787/board/ (service squad-board-web, active)\n", []string{"systemctl --user is-active squad-board-web"}},
			{"remove", "Removed the web board of acme/shop.\n", []string{"systemctl --user disable --now squad-board-web", "systemctl --user daemon-reload"}},
		} {
			b.mustRun(step.mode)
			if got := b.stdout.String(); got != step.stdout || b.stderr.Len() != 0 {
				t.Errorf("%s: stdout %q, stderr %q; want %q and nothing", step.mode, got, b.stderr.String(), step.stdout)
			}
			if got := b.calls(); !reflect.DeepEqual(got, step.calls) {
				t.Errorf("%s: calls:\n%s\nwant:\n%s", step.mode, strings.Join(got, "\n"), strings.Join(step.calls, "\n"))
			}
			if step.mode == "remove" {
				b.wantUnit("")
			} else {
				b.wantUnit(b.boardUnit("acme/shop", ""))
			}
		}
		if exists(web) {
			t.Errorf("remove left board-web")
		}
	})
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// ---------- criterion 5 ----------

func TestBoardLookSharedPage(t *testing.T) {
	const page = "orca-board/src/page.ts"
	t.Run("AC5 — client.ts and panel.ts import the same code from src/page.ts", func(t *testing.T) {
		client := imported(bare(kitText(t, "orca-board/web/client.ts")), "../src/page")
		panel := imported(bare(kitText(t, "orca-board/src/panel.ts")), "./page")
		if len(client) == 0 {
			t.Errorf("web/client.ts imports no code from ../src/page")
		}
		if len(panel) == 0 {
			t.Errorf("src/panel.ts imports no code from ./page")
		}
		shared := client["*"] || panel["*"]
		for name := range client {
			shared = shared || panel[name]
		}
		if len(client) > 0 && len(panel) > 0 && !shared {
			t.Errorf("web/client.ts and src/panel.ts share nothing of src/page.ts: %v and %v", client, panel)
		}
	})
	// view.ts marks the building's place with `data-stage`, and the stage gives the open floor's
	// as its `drawer`: the code that puts both in place names them.
	t.Run("AC5 — src/page.ts puts the building and the open floor in place", func(t *testing.T) {
		src := bare(kitText(t, page))
		for _, name := range []string{"data-stage", "drawer"} {
			if !strings.Contains(src, name) {
				t.Errorf("%s does not name %s", page, name)
			}
		}
	})
	t.Run("AC5 — client.ts and panel.ts do not put the building in place themselves", func(t *testing.T) {
		for _, f := range []string{"orca-board/web/client.ts", "orca-board/src/panel.ts"} {
			if strings.Contains(bare(kitText(t, f)), "data-stage") {
				t.Errorf("%s puts the building in place itself (data-stage)", f)
			}
		}
	})
	t.Run("AC5 — no file of orca-board/web/ holds <button or <form (guard)", func(t *testing.T) {
		for f, text := range webFiles(t) {
			for i, l := range strings.Split(text, "\n") {
				if regexp.MustCompile(`(?i)<(?:button|form)`).MatchString(l) {
					t.Errorf("%s:%d: %s", f, i+1, strings.TrimSpace(l))
				}
			}
		}
	})
	t.Run("AC5 — orca-plugin.json keeps version 0.6.0 and its capabilities (guard)", func(t *testing.T) {
		var manifest struct {
			Version      string
			Capabilities []map[string]any
		}
		must(t, json.Unmarshal([]byte(kitText(t, "orca-board/orca-plugin.json")), &manifest))
		if manifest.Version != "0.6.0" {
			t.Errorf("version %q, want 0.6.0", manifest.Version)
		}
		if want := []map[string]any{{"kind": "storage:own"}, {"kind": "notifications:show"}}; !reflect.DeepEqual(manifest.Capabilities, want) {
			t.Errorf("capabilities %v, want %v", manifest.Capabilities, want)
		}
	})
	t.Run("AC5 — orca-board/ has no package.json (guard)", func(t *testing.T) {
		must(t, filepath.WalkDir(filepath.Join(kitRoot(t), "orca-board"), func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			if err == nil && d.Name() == "package.json" {
				t.Errorf("%s exists", p)
			}
			return err
		}))
	})
}

// ---------- criterion 7 ----------

func TestBoardLookPhoneStyles(t *testing.T) {
	t.Run("AC7 — one rule gives what is pressed a height of 44px", func(t *testing.T) {
		targets := []string{".btn", ".tabs button", ".icon", ".row", ".link", ".dep", "summary"}
		best := targets
		for _, r := range pageRules(t) {
			if v, _ := r.value("min-height"); v != "44px" || len(r.in) != 0 {
				continue
			}
			var missing []string
			for _, target := range targets {
				if !r.covers(target) {
					missing = append(missing, target)
				}
			}
			if len(missing) < len(best) {
				best = missing
			}
		}
		if len(best) != 0 {
			t.Errorf("no rule, outside any @media, sets min-height: 44px for all of them; missing at best: %q", best)
		}
	})
	t.Run("AC7 — .icon is 44px wide too", func(t *testing.T) {
		for _, r := range pageRules(t) {
			if v, _ := r.value("min-width"); v == "44px" && len(r.in) == 0 && r.covers(".icon") {
				return
			}
		}
		t.Errorf("no rule, outside any @media, sets min-width: 44px for .icon")
	})
	for _, side := range []string{"top", "right", "bottom", "left"} {
		name := "AC7 — the page keeps clear of the screen's " + side + " edge"
		if side == "top" {
			name += " (guard)"
		}
		t.Run(name, func(t *testing.T) {
			inset := regexp.MustCompile(`env\(\s*safe-area-inset-` + side + `\s*[,)]`)
			for _, r := range pageRules(t) {
				for _, v := range r.decls {
					if inset.MatchString(v) {
						return
					}
				}
			}
			t.Errorf("no rule uses env(safe-area-inset-%s)", side)
		})
	}
	t.Run("AC7 — viewport-fit=cover is kept (guard)", func(t *testing.T) {
		got := metas(kitText(t, "orca-board/web/index.html"), "viewport")
		if len(got) != 1 || !regexp.MustCompile(`(?:^|[,;\s])viewport-fit\s*=\s*cover(?:$|[,;\s])`).MatchString(got[0]) {
			t.Errorf("viewport %q has no viewport-fit=cover", got)
		}
	})

	// panel.css writes "Show" after the title of a folded section, "Hide" when it is open.
	french := func(t *testing.T, word string, open bool) {
		t.Helper()
		for _, r := range pageRules(t) {
			if v := strings.Trim(r.decls["content"], `"' `); v != word || len(r.in) != 0 {
				continue
			}
			for _, s := range r.sels {
				if regexp.MustCompile(`^html[^ ]*\[lang="fr"\]`).MatchString(s) && regexp.MustCompile(`\bh2::?after$`).MatchString(s) &&
					strings.Contains(strings.ReplaceAll(s, ":not([open])", ""), "[open]") == open {
					return
				}
			}
		}
		t.Errorf(`no html[lang="fr"] rule writes %q after the section's title (open: %v)`, word, open)
	}
	t.Run(`AC7 — in French, a folded section says Voir`, func(t *testing.T) { french(t, "Voir", false) })
	t.Run(`AC7 — in French, an open section says Masquer`, func(t *testing.T) { french(t, "Masquer", true) })
	t.Run("AC7 — panel.css still writes Show and Hide there (guard)", func(t *testing.T) {
		found := map[string]bool{}
		for _, r := range cssRules(kitText(t, "orca-board/src/panel.css")) {
			for _, s := range r.sels {
				if strings.HasSuffix(s, "summary h2::after") {
					found[strings.Trim(r.decls["content"], `"'`)+" "+strconv.FormatBool(strings.Contains(s, "[open]"))] = true
				}
			}
		}
		if !found["Show false"] || !found["Hide true"] {
			t.Errorf("panel.css writes %v", found)
		}
	})

	t.Run("AC7 — no rule hides a sideways overflow on html, body or main (guard)", func(t *testing.T) {
		page := regexp.MustCompile(`^(?:html|body|main|:root|\*|#board|\.pixel)(?:[.#\[:].*)?$`)
		for _, r := range pageRules(t) {
			x := []string{r.decls["overflow-x"], r.decls["overflow-inline"]}
			if f := strings.Fields(r.decls["overflow"]); len(f) > 0 {
				x = append(x, f[0]) // `overflow: x y`, or one value for both
			}
			if !regexp.MustCompile(`(?i)\b(?:hidden|clip)\b`).MatchString(strings.Join(x, " ")) {
				continue
			}
			for _, s := range r.sels {
				parts := strings.Fields(s)
				if last := parts[len(parts)-1]; page.MatchString(last) && !strings.Contains(last, "::") {
					t.Errorf("%s hides a sideways overflow", s)
				}
			}
		}
	})

	const night = "#141a33"
	t.Run("AC7 — theme-color is "+night, func(t *testing.T) {
		got := metas(kitText(t, "orca-board/web/index.html"), "theme-color")
		if len(got) == 0 {
			t.Errorf("index.html has no theme-color")
		}
		for _, c := range got {
			if !strings.EqualFold(c, night) {
				t.Errorf("theme-color %q, want %s", c, night)
			}
		}
	})
	for _, key := range []string{"theme_color", "background_color"} {
		t.Run("AC7 — "+key+" of app.webmanifest is "+night, func(t *testing.T) {
			var manifest map[string]any
			must(t, json.Unmarshal([]byte(kitText(t, "orca-board/web/app.webmanifest")), &manifest))
			if got, _ := manifest[key].(string); !strings.EqualFold(got, night) {
				t.Errorf("%s %q, want %s", key, got, night)
			}
		})
	}
}

// ---------- criterion 8 ----------

// stops says whether a rule stops what it applies to: `animation: none`, a duration of 0, or one
// too short to see, run once. It must be `!important`, or the rules of the style sheets win.
func (r cssRule) stops(what string) bool {
	if v, important := r.value(what); important && regexp.MustCompile(`\bnone\b`).MatchString(v) {
		return true
	}
	part := map[string]string{"animation": "animation-name", "transition": "transition-property"}[what]
	if v, important := r.value(part); important && v == "none" {
		return true
	}
	v, important := r.value(what + "-duration")
	m := regexp.MustCompile(`^([\d.]+)(ms|s)$`).FindStringSubmatch(v)
	if !important || m == nil {
		return false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if m[2] == "s" {
		n *= 1000
	}
	if err != nil || n > 1 {
		return false
	}
	count, once := r.value("animation-iteration-count")
	return n == 0 || what == "transition" || once && count == "1"
}

func TestBoardLookReducedMotion(t *testing.T) {
	for _, what := range []string{"animation", "transition"} {
		t.Run("AC8 — with reduced motion, the page's <style> stops every "+what, func(t *testing.T) {
			for _, r := range pageRules(t) {
				if len(r.in) == 1 && strings.ReplaceAll(r.in[0], " ", "") == "@media(prefers-reduced-motion:reduce)" && r.covers("*") && r.stops(what) {
					return
				}
			}
			t.Errorf("no rule on * under @media (prefers-reduced-motion: reduce) stops every %s, with !important", what)
		})
	}
	t.Run("AC8 — client.ts asks for no smooth scrolling (guard)", func(t *testing.T) {
		if regexp.MustCompile(`(?i)\bsmooth\b`).MatchString(bare(kitText(t, "orca-board/web/client.ts"))) {
			t.Errorf("web/client.ts asks for a smooth scrolling")
		}
	})
	t.Run("AC8 — stage.ts draws from requestAnimationFrame, with no timer (guard)", func(t *testing.T) {
		stage := bare(kitText(t, "orca-board/src/stage.ts"))
		if !regexp.MustCompile(`\brequestAnimationFrame\(`).MatchString(stage) {
			t.Errorf("stage.ts does not call requestAnimationFrame")
		}
		if m := regexp.MustCompile(`\b(?:setInterval|setTimeout|setImmediate|queueMicrotask)\b`).FindAllString(stage, -1); len(m) != 0 {
			t.Errorf("stage.ts uses %q, which run while the page is hidden", m)
		}
	})
	t.Run("AC8 — client.ts listens to visibilitychange", func(t *testing.T) {
		if !regexp.MustCompile("addEventListener\\(\\s*['\"`]visibilitychange['\"`]|\\bonvisibilitychange\\s*=").MatchString(bare(kitText(t, "orca-board/web/client.ts"))) {
			t.Errorf("web/client.ts does not listen to visibilitychange")
		}
	})
}

// ---------- criterion 12 ----------

func TestBoardLookPrefixInTheUnit(t *testing.T) {
	const line = "Environment=BOARD_BOT_PREFIX=shop\n"
	const service = "squad-board-web-shop"
	for _, c := range []struct{ name, repo, forge, lines string }{
		{"GitHub", "acme/shop", "", ""},
		{"GitLab", "acme/sub/shop", gitlabForgeJSON, forgeLines(gitlabInstance)},
	} {
		prefixed := func(t *testing.T) *boardWorld {
			b := newBoardWorld(t)
			if c.forge != "" {
				b.addGlab()
				b.forgeJSON(c.forge)
			}
			writeFile(t, filepath.Join(b.shop, "project.yaml"), "repo: "+c.repo+"\nbot_prefix: shop\n")
			return b
		}
		check := func(b *boardWorld) {
			b.t.Helper()
			if got, want := b.unit(service), b.boardUnit(c.repo, c.lines+line); got != want {
				b.t.Errorf("unit:\n%s\nwant:\n%s", got, want)
			}
		}
		t.Run("AC12 — "+c.name+": install writes BOARD_BOT_PREFIX right after the repo and the forge", func(t *testing.T) {
			b := prefixed(t)
			b.mustRun("install")
			check(b)
		})
		t.Run("AC12 — "+c.name+": refresh adds BOARD_BOT_PREFIX to a unit written without it", func(t *testing.T) {
			b := prefixed(t)
			b.mustRun("install")
			writeFile(t, filepath.Join(b.units, service+".service"), b.boardUnit(c.repo, c.lines))
			b.mustRun("refresh")
			check(b)
		})
	}
	for _, c := range []struct{ name, profile string }{
		{"no bot_prefix", "repo: acme/shop\n"},
		{"an empty bot_prefix", "repo: acme/shop\nbot_prefix: \"\"\n"},
		{"a bot_prefix with no value", "repo: acme/shop\nbot_prefix:\nlanguage: fr\n"},
	} {
		t.Run("AC12 — "+c.name+": no BOARD_BOT_PREFIX line (guard)", func(t *testing.T) {
			b := newBoardWorld(t)
			writeFile(t, filepath.Join(b.shop, "project.yaml"), c.profile)
			for _, mode := range []string{"install", "refresh"} {
				b.mustRun(mode)
				b.wantUnit(b.boardUnit("acme/shop", ""))
			}
		})
	}
}

// ---------- criterion 17 ----------

// handlerOf is the body of the server's request handler, without comments.
func handlerOf(t *testing.T) string {
	t.Helper()
	server := bare(kitText(t, "orca-board/web/server.ts"))
	at := regexp.MustCompile(`\bcreateServer\(\s*(?:async\s*)?\([^)]*\)\s*=>\s*\{`).FindStringIndex(server)
	if at == nil {
		t.Fatal("server.ts has no createServer((req, res) => { … })")
	}
	end := closing(server, at[1]-1)
	if end < 0 {
		t.Fatal("cannot find the end of the request handler of server.ts")
	}
	return server[at[1]:end]
}

func TestBoardLookRoutes(t *testing.T) {
	t.Run("AC17 — the routes are still /, /board.json, /events and the static files (guard)", func(t *testing.T) {
		body := handlerOf(t)
		// Each path the handler names; /board/ and its index.html are the page, a static file.
		found := map[string]bool{}
		for _, m := range regexp.MustCompile("['\"`](/[^'\"`\\s]*)['\"`]").FindAllStringSubmatch(body, -1) {
			found[m[1]] = true
		}
		allowed := []string{"/", "/board.json", "/events", "/board/", "/board/index.html"}
		var extra []string
		for p := range found {
			if !contains(allowed, p) {
				extra = append(extra, p)
			}
		}
		sort.Strings(extra)
		if len(extra) != 0 {
			t.Errorf("the handler names other paths: %q", extra)
		}
		for _, p := range allowed[:3] {
			if !regexp.MustCompile(`\bpathname\s*===?\s*['"]` + regexp.QuoteMeta(p) + `['"]`).MatchString(body) {
				t.Errorf("the handler has no route %s", p)
			}
		}
		if m := regexp.MustCompile(`\.(?:test|exec)\([^)]*\b(?:pathname|url)\b|\bpathname\.(?:match|search)\(`).FindString(body); m != "" {
			t.Errorf("the handler takes a route by a pattern: %s", m)
		}
	})
	t.Run("AC17 — one server only, and it checks the tailnet first, then GET (guard)", func(t *testing.T) {
		servers := 0
		for f, text := range webFiles(t) {
			if strings.HasSuffix(f, ".ts") {
				servers += len(regexp.MustCompile(`\bcreateServer\(`).FindAllString(bare(text), -1))
			}
		}
		if servers != 1 {
			t.Errorf("orca-board/web/ makes %d servers, want 1", servers)
		}
		body := handlerOf(t)
		first := regexp.MustCompile(`^\s*if\s*\(\s*!\s*fromTailnet\(\s*req\.socket\.remoteAddress\s*\)\s*\)\s*\{`).FindStringIndex(body)
		if first == nil {
			t.Fatal("the handler does not start with the tailnet check")
		}
		end := closing(body, first[1]-1)
		if refusal := body[first[1]:end]; !strings.Contains(refusal, "writeHead(403)") || !strings.Contains(refusal, "return") {
			t.Errorf("a client outside the tailnet does not get 403 and nothing more: %s", refusal)
		}
		rest := body[end+1:]
		get := regexp.MustCompile(`if\s*\(\s*req\.method\s*!==?\s*['"]GET['"]\s*\)\s*\{[^}]*\b405\b[^}]*\breturn\b`).FindStringIndex(rest)
		if get == nil {
			t.Fatal("anything but GET does not get 405")
		}
		if m := regexp.MustCompile(`\bres\.(?:writeHead|write|end)\(|\bpathname\b`).FindString(rest[:get[0]]); m != "" {
			t.Errorf("before the GET check, the handler already does %s", m)
		}
	})
	t.Run("AC17 — no code line of orca-board/web/ names what changes the forge or opens Orca (guard)", func(t *testing.T) {
		names := regexp.MustCompile(`\bdecide\b|\bshowBot\b|\bfollowLink\b|--add-label\b|\badd_labels\b|--method\b`)
		for f, text := range webFiles(t) {
			switch filepath.Ext(f) {
			case ".ts":
				text = bare(text)
			case ".css":
				text = cssComment.ReplaceAllString(text, "")
			case ".html":
				text = cssComment.ReplaceAllString(htmlComment.ReplaceAllString(text, ""), "")
			}
			for _, l := range strings.Split(text, "\n") {
				if names.MatchString(l) {
					t.Errorf("%s: %s", f, strings.TrimSpace(l))
				}
			}
		}
	})
	t.Run("AC17 — static files are sent with Cache-Control: no-cache", func(t *testing.T) {
		server := bare(kitText(t, "orca-board/web/server.ts"))
		// What is left once the routes are out sends the static files.
		route := regexp.MustCompile(`\bif\s*\([^{};]*\bpathname\b[^{};]*\)\s*\{`)
		for at := route.FindStringIndex(server); at != nil; at = route.FindStringIndex(server) {
			end := closing(server, at[1]-1)
			if end < 0 {
				t.Fatal("cannot find the end of a route of server.ts")
			}
			server = server[:at[0]] + server[end+1:]
		}
		if !regexp.MustCompile("(?i)['\"`]Cache-Control['\"`]\\s*[:,]\\s*['\"`]no-cache['\"`]").MatchString(server) {
			t.Errorf("server.ts sends no Cache-Control: no-cache with the static files")
		}
	})
	t.Run("AC17 — the board and the events are still not stored (guard)", func(t *testing.T) {
		body := handlerOf(t)
		for _, p := range []string{"/board.json", "/events"} {
			at := regexp.MustCompile(`\bif\s*\([^{};]*\bpathname\s*===?\s*['"]` + regexp.QuoteMeta(p) + `['"][^{};]*\)\s*\{`).FindStringIndex(body)
			if at == nil {
				t.Errorf("the handler has no route %s", p)
				continue
			}
			if end := closing(body, at[1]-1); end < 0 || !strings.Contains(body[at[1]:end], "no-store") {
				t.Errorf("%s is not sent with no-store", p)
			}
		}
	})
}

// ---------- criterion 19 ----------

const (
	boardDoc   = "docs/squad-board.md"
	webHeading = "## On your phone: the web board"
)

var (
	webBoard  = regexp.MustCompile(`(?i)\bweb (?:board|page|server)\b|\bon the web\b`)
	readOnly  = regexp.MustCompile(`(?i)\bread[- ]only\b`)
	notOnly   = regexp.MustCompile(`(?i)(?:\bnot|n't|\bno longer)(?: \w+){0,2} (?:only|just|alone)\b`)
	phraseEnd = regexp.MustCompile(`[.!?:;][)"']*(?: |$)`)
)

// phrases is the sentences of a Markdown text, each bullet, row and paragraph apart.
func phrases(path, text string) []string {
	var out []string
	for _, b := range blocks(path, text) {
		b, from := prose(b), 0
		for _, end := range append(phraseEnd.FindAllStringIndex(b, -1), []int{len(b), len(b)}) {
			if s := strings.TrimSpace(b[from:end[0]]); s != "" {
				out = append(out, s)
			}
			from = end[1]
		}
	}
	return out
}

// oldWebClaims is what a text still says of the web board as it was before this change.
var oldWebClaims = []struct {
	name    string
	says    *regexp.Regexp
	but     *regexp.Regexp // the sentence is fine when it says this too
	inPaths []string       // where the sentence is today
}{
	{"has the list only", regexp.MustCompile(`(?i)\blist(?: view)? (?:only|alone)\b|\bonly (?:has |shows |draws |serves |gives )?(?:the |a |one )?(?:\w+ )?list\b|\bonly (?:one )?view\b|\b(?:no|without the|not the) building\b`), nil, []string{boardDoc, "orca-board/README.md"}},
	{"is in English", regexp.MustCompile(`(?i)\bEnglish\b`), regexp.MustCompile(`(?i)\bFrench\b|\blanguages?\b|owner_language|\botherwise\b`), []string{boardDoc}},
	{"uses panel.css alone", regexp.MustCompile(`(?i)\bpanel\.css (?:alone|only)\b|\bonly (?:\w+ )?(?:src/)?panel\.css\b`), nil, []string{"orca-board/README.md"}},
}

func TestBoardLookDocs(t *testing.T) {
	for _, f := range []string{boardDoc, "orca-board/README.md"} {
		for _, c := range oldWebClaims {
			name := "AC19 — " + f + " does not say that the web board " + c.name
			if !contains(c.inPaths, f) {
				name += " (guard)"
			}
			t.Run(name, func(t *testing.T) {
				check := func(s string) {
					s = notOnly.ReplaceAllString(readOnly.ReplaceAllString(s, ""), "")
					if c.says.MatchString(s) && (c.but == nil || !c.but.MatchString(s)) {
						t.Errorf("%s: %q", f, s)
					}
				}
				for _, s := range phrases(f, kitText(t, f)) {
					if webBoard.MatchString(s) {
						check(s)
					}
				}
				if f == boardDoc { // all of this section is about the web board
					for _, s := range phrases(f, section(t, f, webHeading)) {
						if !webBoard.MatchString(s) {
							check(s)
						}
					}
				}
			})
		}
	}

	for _, c := range []struct{ says, re string }{
		{"it has the building", `(?i)\bbuilding\b`},
		{"it has the list", `(?i)\blist\b`},
		{"it has the live activity", `(?i)\bactivity\b|\bwhat (?:the|its|each|every) bots? (?:do|does|is|are)\b|\bwhich bots? (?:works?|is|are)\b`},
		{"it speaks the owner's language", `(?i)\blanguage\b|\bowner_language\b|\bFrench\b`},
		{"it has the full questions", `(?i)\b(?:full|whole|entire|complete)\b[^.;]*\bquestions?\b|\bquestions?\b[^.;]*\b(?:in full|full|whole|entire|complete)\b`},
		{"it changes nothing", `(?i)\bchang(?:e|es|ing) nothing\b|\bnothing (?:is|can be|gets) changed\b|\b(?:cannot|can't|never|does not|doesn't) changes? (?:any(?:thing)?|the|your|a|GitHub)\b`},
	} {
		t.Run("AC19 — the section on the web board says that "+c.says, func(t *testing.T) {
			if !regexp.MustCompile(c.re).MatchString(prose(section(t, boardDoc, webHeading))) {
				t.Errorf("%q does not say that %s", webHeading, c.says)
			}
		})
	}
	t.Run("AC19 — the section says that it reads activity and questions only while a page is open", func(t *testing.T) {
		open := regexp.MustCompile(`(?i)\bonly\b.*\b(?:while|when|as long as|if)\b.*\bopen\b|\b(?:while|when|as long as|if)\b.*\bopen\b.*\bonly\b|\b(?:no|without a|without an open) (?:page|phone|browser|device)\b.*\b(?:nothing|no|not|stops?|never)\b|\b(?:nothing|not|stops?|never)\b.*\b(?:no page|page is closed|last page closes)\b`)
		all := phrases(boardDoc, section(t, boardDoc, webHeading))
		for i, s := range all {
			// The sentence before, or after a colon, may name what "both" or "them" are.
			about := strings.Join(all[max(0, i-1):min(len(all), i+2)], " ")
			if open.MatchString(readOnly.ReplaceAllString(s, "")) && regexp.MustCompile(`(?i)\bactivity\b|\bbots?\b`).MatchString(about) && regexp.MustCompile(`(?i)\bquestions?\b`).MatchString(about) {
				return
			}
		}
		t.Errorf("%q does not say that activity and questions are read only while a page is open", webHeading)
	})
	t.Run("AC19 — the section says that you answer in Orca or with the labels", func(t *testing.T) {
		for _, s := range phrases(boardDoc, section(t, boardDoc, webHeading)) {
			if regexp.MustCompile(`(?i)\banswer\w*\b`).MatchString(s) && regexp.MustCompile(`\bOrca\b`).MatchString(s) && regexp.MustCompile(`(?i)\blabels?\b|\bhuman:(?:no-)?go\b`).MatchString(s) {
				return
			}
		}
		t.Errorf("%q does not say that you answer in Orca or with the labels", webHeading)
	})

	t.Run("AC19 — the README names src/page.ts", func(t *testing.T) {
		if !regexp.MustCompile(`\bsrc/page\.ts\b`).MatchString(kitText(t, "orca-board/README.md")) {
			t.Errorf("orca-board/README.md does not name src/page.ts")
		}
	})
	t.Run("AC19 — the README says what the web board's server reads from Orca", func(t *testing.T) {
		// A paragraph that ends with ":" goes with the list under it.
		text := regexp.MustCompile(`:\s*\n\s*\n`).ReplaceAllString(kitText(t, "orca-board/README.md"), ":\n")
		for _, p := range strings.Split(text, "\n\n") {
			p = prose(p)
			if regexp.MustCompile(`(?i)\bweb (?:board|page|server)\b|\bweb/`).MatchString(p) && regexp.MustCompile(`(?i)\bserver\b`).MatchString(p) && regexp.MustCompile(`(?i)\borca\b`).MatchString(p) &&
				regexp.MustCompile(`(?i)\bactivity\b|\bworktree ps\b|\bwhat (?:the|its|each) bots? (?:do|does)\b`).MatchString(p) &&
				regexp.MustCompile(`(?i)\bquestions?\b|\bbot item list\b`).MatchString(p) {
				return
			}
		}
		t.Errorf("no paragraph of orca-board/README.md says that the web board's server reads the activity and the questions from Orca")
	})
}
