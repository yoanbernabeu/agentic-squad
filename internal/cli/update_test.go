package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// smallKit is a kit with a file in each part update.sh reports on, plus the real
// install/squad-binary.sh (the new kit's binary fetch).
func smallKit(t *testing.T, dir string) string {
	t.Helper()
	for path, text := range map[string]string{
		"squad/bots/dev/SOUL.md":                        "dev\n",
		"squad/FLOW.md":                                 "flow\n",
		"templates/.github/workflows/factory-guard.yml": "guard: github\n",
		"templates/.gitlab/factory-guard.gitlab-ci.yml": "guard: gitlab\n",
		"templates/.factory/project.yaml":               "repo: a/b\n",
		"install/bootstrap.sh":                          "x\n",
		"docs/a.md":                                     "doc\n",
		"CHANGELOG.md":                                  "# Changelog\n\n## v0.1.0\n\n- First.\n",
	} {
		writeFile(t, filepath.Join(dir, path), text)
	}
	mustWrite(t, filepath.Join(dir, "install", "squad-binary.sh"), readFile(t, filepath.Join(kitRoot(t), "install", "squad-binary.sh")), 0o755)
	return dir
}

// tree is every file and link under dir with its content and mode: a snapshot to compare.
func tree(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		info, _ := d.Info()
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			l, _ := os.Readlink(p)
			lines = append(lines, rel+" -> "+l)
		case d.IsDir():
			lines = append(lines, rel+"/ "+info.Mode().Perm().String())
		default:
			b, _ := os.ReadFile(p)
			lines = append(lines, fmt.Sprintf("%s %s %x", rel, info.Mode().Perm(), sha256.Sum256(b)))
		}
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// updateWorld: an installed kit (root/kit, v0.1.0), a new kit (root/new, same files) of release
// v0.2.0 whose binary comes from a fake release (SQUAD_BIN_FROM), an empty HOME; diff, bash,
// squad-binary.sh and the fetched binary really run. That binary renders every clone, except
// those named in $FAKE_SQUAD_FAIL (see fakeRelease), and logs its renders in $FAKE_SQUAD_LOG.
func updateWorld(t *testing.T) (w *world, kit, newKit string) {
	t.Helper()
	w = newWorld(t)
	root := t.TempDir()
	kit, newKit = smallKit(t, root+"/kit"), smallKit(t, root+"/new")
	writeFile(t, kit+"/.kit-version", "v0.1.0\n")
	w.setenv("KIT_FROM", newKit)
	w.setenv("KIT_VERSION", "v0.2.0")
	aside := t.TempDir() // never under root, whose tree the tests compare
	fakeRelease(t, aside+"/release", "v0.2.0", false)
	t.Setenv("SQUAD_BIN_FROM", aside+"/release")
	t.Setenv("FAKE_SQUAD_LOG", aside+"/renders.log")
	t.Setenv("FAKE_SQUAD_FAIL", aside+"/fail")
	w.run.real = true
	return w, kit, newKit
}

// failRender makes the fake binary refuse the clone: what it prints on stdout and stderr.
func failRender(t *testing.T, clone, stdout, stderr string) {
	t.Helper()
	base := filepath.Join(os.Getenv("FAKE_SQUAD_FAIL"), strings.ReplaceAll(clone, "/", "_"))
	writeFile(t, base+".out", stdout)
	writeFile(t, base+".err", stderr)
}

func TestUpdateUpToDate(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	// Never compared: the fetched binary, the new kit's .git and any .kit-version.
	writeFile(t, kit+"/bin/squad", "old binary\n")
	writeFile(t, newKit+"/.git/HEAD", "ref\n")
	writeFile(t, newKit+"/squad/.kit-version", "v9\n")
	for _, mode := range []string{"check", "apply"} {
		before := tree(t, filepath.Dir(kit))
		rc := Update(w.sys(), kit, []string{mode})
		if rc != 0 || w.stdout.String() != "Kit source: yoanbernabeu/agentic-squad · installed: v0.1.0 · latest: v0.2.0\nUP TO DATE: nothing to update.\n" {
			t.Errorf("%s: rc %d, stdout %q, stderr %q", mode, rc, w.stdout.String(), w.stderr.String())
		}
		if tree(t, filepath.Dir(kit)) != before {
			t.Errorf("%s changed something", mode)
		}
	}
}

// Python left squad/__pycache__/*.pyc in the kits that ran it (an installed kit from before the
// update may hold them): check still says UP TO DATE, whatever a cache holds and where.
func TestUpdateCheckIgnoresPythonCaches(t *testing.T) {
	const up = "Kit source: yoanbernabeu/agentic-squad · installed: v0.1.0 · latest: v0.2.0\nUP TO DATE: nothing to update.\n"
	w, kit, newKit := updateWorld(t)
	writeFile(t, kit+"/squad/__pycache__/forge.cpython-312.pyc", "compiled\n")
	writeFile(t, kit+"/squad/__pycache__/render.cpython-312.pyc", "compiled\n")
	writeFile(t, kit+"/tests/guardrails/__pycache__/check.cpython-312.pyc", "compiled\n")
	writeFile(t, newKit+"/squad/__pycache__/forge.cpython-311.pyc", "other\n")
	if rc := Update(w.sys(), kit, []string{"check"}); rc != 0 || w.stdout.String() != up {
		t.Errorf("squad update: rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
	// A real change next to a cache is still reported.
	writeFile(t, newKit+"/squad/FLOW.md", "flow 2\n")
	if rc := Update(w.sys(), kit, []string{"check"}); rc != 0 || !strings.Contains(w.stdout.String(), "- changed squad/FLOW.md") || strings.Contains(w.stdout.String(), "pycache") {
		t.Errorf("a change: rc %d, stdout %q", rc, w.stdout.String())
	}
}

func TestUpdateUsage(t *testing.T) {
	w, kit, _ := updateWorld(t)
	if rc := Update(w.sys(), kit, []string{"bogus"}); rc != 1 || w.stderr.String() != "usage: update.sh check|apply\n" || w.stdout.Len() != 0 {
		t.Errorf("rc %d, stderr %q", rc, w.stderr.String())
	}
}

// check lists every change in its section (added, removed, changed; byte order), counts the
// other files, and changes nothing. With KIT_FROM no release notes are read, nor the changelogs.
func TestUpdateCheckReportsAndChangesNothing(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	w.setenv("KIT_SOURCE", "me/fork")
	w.setenv("KIT_VERSION", "v0.2.0")
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "dev, changed\n")
	writeFile(t, newKit+"/squad/new.md", "x\n")
	must(t, os.Remove(newKit+"/squad/FLOW.md"))
	writeFile(t, newKit+"/templates/.github/workflows/factory-guard.yml", "changed\n")
	writeFile(t, newKit+"/templates/.gitlab/issue_templates/feedback.md", "x\n")
	writeFile(t, newKit+"/templates/.factory/project.yaml", "changed\n")
	writeFile(t, newKit+"/install/bootstrap.sh", "changed\n")
	writeFile(t, newKit+"/docs/a.md", "changed\n")
	writeFile(t, newKit+"/docs/b.md", "new\n")
	writeFile(t, newKit+"/templates/README", "neither a section nor other\n")
	must(t, os.Symlink("squad/new.md", newKit+"/a-link")) // a link is not a file of the kit
	writeFile(t, newKit+"/CHANGELOG.md", "# Changelog\n\n## v0.2.0\n\n- A new thing.\n\n## v0.1.0\n\n- First.\n")
	before := tree(t, filepath.Dir(kit))
	rc := Update(w.sys(), kit, []string{"check"})
	want := `Kit source: me/fork · installed: v0.1.0 · latest: v0.2.0

## The squad (bots, labels, automations): applied by a sync
- added   squad/new.md
- removed squad/FLOW.md
- changed squad/bots/dev/SOUL.md

## Your repo: copy these by hand, from templates/ to the root of the repo
- changed templates/.github/workflows/factory-guard.yml

## Your repo, GitLab projects only: copy these by hand, from templates/ to the root of the project
- added   templates/.gitlab/issue_templates/feedback.md

## Your profile: new or changed options, see the release notes
- changed templates/.factory/project.yaml

## The server: run by hand, as root (install/bootstrap.sh is safe to run again)
- changed install/bootstrap.sh

## Other files (docs, website, skill): 3

Release notes: https://github.com/me/fork/releases/tag/v0.2.0
UPDATE AVAILABLE: run 'update.sh apply' to install it.
`
	if rc != 0 || w.stdout.String() != want || w.stderr.Len() != 0 {
		t.Errorf("rc %d, stderr %q, stdout:\n%s", rc, w.stderr.String(), w.stdout.String())
	}
	if tree(t, filepath.Dir(kit)) != before {
		t.Error("check changed something")
	}
}

// Only templates/.github/ changed: that section alone, no GitLab heading, no other count.
func TestUpdateCheckGitHubTemplatesOnly(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	writeFile(t, newKit+"/templates/.github/workflows/factory-guard.yml", "changed\n")
	rc := Update(w.sys(), kit, []string{"check"})
	want := "Kit source: yoanbernabeu/agentic-squad · installed: v0.1.0 · latest: v0.2.0\n\n" +
		"## Your repo: copy these by hand, from templates/ to the root of the repo\n- changed templates/.github/workflows/factory-guard.yml\n\n" +
		"Release notes: https://github.com/yoanbernabeu/agentic-squad/releases/tag/v0.2.0\n" +
		"UPDATE AVAILABLE: run 'update.sh apply' to install it.\n"
	if rc != 0 || w.stdout.String() != want {
		t.Errorf("rc %d, stdout:\n%s", rc, w.stdout.String())
	}
}

// squadsWorld adds squads to the HOME: ~/.squad, ~/.squad-shop and ~/.squad-a-b (each a
// rendered project.yaml and a clone file), plus folders that are not squads.
func squadsWorld(t *testing.T, w *world) {
	t.Helper()
	h := w.home()
	for name, text := range map[string]string{".squad": "repo: acme/one\n", ".squad-shop": "repo: acme/shop\nbot_prefix: shop\n", ".squad-a-b": "repo: acme/ab\nbot_prefix: a-b\n"} {
		writeFile(t, filepath.Join(h, name, "project.yaml"), text)
		writeFile(t, filepath.Join(h, name, "clone"), "/clones/"+name+"\n")
	}
	for _, name := range []string{".squad-Bad", ".squad-x.bak-1"} { // not a bot_prefix
		writeFile(t, filepath.Join(h, name, "clone"), "/clones/"+name+"\n")
	}
	mustMkdir(t, filepath.Join(h, ".squad-noclone"))
	must(t, os.Symlink(filepath.Join(h, ".squad-shop"), filepath.Join(h, ".squad-link")))
}

// Every squad of the server is rendered with the new kit (its own binary, from its release,
// on the staged kit, the installed kit's path as --kit), each once: ~/.squad, the ~/.squad-<prefix> folders in order, SQUAD_HOME.
func TestUpdateRendersEverySquadWithTheNewKit(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	squadsWorld(t, w)
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
	w.setenv("SQUAD_HOME", filepath.Join(w.home(), ".squad-link")) // the shop squad again, through a link
	rc := Update(w.sys(), kit, []string{"check"})
	var got []string
	for _, c := range strings.Split(strings.TrimSpace(readFile(t, os.Getenv("FAKE_SQUAD_LOG"))), "\n") {
		f := strings.Fields(c) // render --source <staged> --project <clone> --out <dir> --kit <kit>
		if len(f) != 9 || f[0] != "render" || f[1] != "--source" || filepath.Base(f[2]) != "stage" || f[3] != "--project" || f[5] != "--out" || f[7] != "--kit" {
			t.Fatalf("not the render the update runs: %q", c)
		}
		got = append(got, f[4]+" "+f[8])
	}
	want := []string{
		"/clones/.squad " + kit,
		"/clones/.squad-a-b " + kit,
		"/clones/.squad-shop " + kit,
	}
	if rc != 0 || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rc %d, renders:\n%s", rc, strings.Join(got, "\n"))
	}
	// apply names every foreman; SQUAD_HOME, a new squad, comes last.
	other := filepath.Join(w.home(), "other")
	writeFile(t, other+"/clone", "\n")
	w.setenv("SQUAD_HOME", other)
	rc = Update(w.sys(), kit, []string{"apply"})
	lines := w.lines()
	if rc != 0 || !strings.HasSuffix(lines[len(lines)-1], "Next: sync every squad on this server: foreman, a-b-foreman, shop-foreman, the foreman of "+other+".") {
		t.Errorf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
}

// A new kit that cannot render a squad's profile is BLOCKED (exit 3), its error shown, with the
// squad's repo ("?" when its project.yaml cannot be read): check and apply change nothing.
func TestUpdateBlocksAKitThatCannotRenderASquad(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	squadsWorld(t, w)
	writeFile(t, filepath.Join(w.home(), ".squad-a-b", "project.yaml"), "repo: [1\n")
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
	failRender(t, "/clones/.squad-shop", "", "render: a_new_field is required\n\n")
	failRender(t, "/clones/.squad-a-b", "ignored\n", "")
	for _, mode := range []string{"check", "apply"} {
		before := tree(t, filepath.Dir(kit))
		rc := Update(w.sys(), kit, []string{mode})
		out := w.stdout.String()
		want := "\nBLOCKED: the new kit cannot render the squad in " + w.home() + "/.squad-a-b (?). Fix its .factory/ first:\n\n" +
			"\nBLOCKED: the new kit cannot render the squad in " + w.home() + "/.squad-shop (acme/shop). Fix its .factory/ first:\nrender: a_new_field is required\n"
		if rc != 3 || !strings.HasSuffix(out, want) {
			t.Errorf("%s: rc %d, stdout:\n%s", mode, rc, out)
		}
		if tree(t, filepath.Dir(kit)) != before {
			t.Errorf("%s: a blocked update changed something", mode)
		}
	}
}

// apply: the new kit replaces the installed one, which is kept whole next to it (its binary
// included); .kit-version says the new release; the new kit's bin/ is never copied: its binary
// is its release's.
func TestUpdateApplyKeepsABackup(t *testing.T) {
	w, kit, newKit := updateWorld(t)
	w.setenv("KIT_VERSION", "v0.2.0")
	writeFile(t, kit+"/bin/squad", "old binary\n")
	writeFile(t, newKit+"/bin/squad", "not from a release\n")
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
	mustWrite(t, newKit+"/squad/run.sh", "#!/bin/sh\n", 0o755)
	must(t, os.Symlink("run.sh", newKit+"/squad/link.sh"))
	writeFile(t, kit+".new/leftover", "from a failed run\n")
	old := tree(t, kit)
	rc := Update(w.sys(), kit, []string{"apply"})
	backup := kit + ".bak-20261223-101112"
	lines := w.lines()
	if rc != 0 || lines[len(lines)-1] != "UPDATED to v0.2.0. Previous kit kept in "+backup+". Next: sync every squad on this server: every foreman." {
		t.Fatalf("rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
	if tree(t, backup) != old {
		t.Error("the backup is not the installed kit")
	}
	if readFile(t, kit+"/squad/bots/dev/SOUL.md") != "changed\n" || readFile(t, kit+"/.kit-version") != "v0.2.0\n" || !strings.Contains(readFile(t, kit+"/bin/squad"), "echo v0.2.0") || exists(kit+"/leftover") || exists(kit+".new") {
		t.Errorf("the new kit is not installed as it should be:\n%s", tree(t, kit))
	}
	if info, err := os.Stat(kit + "/squad/run.sh"); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Error("modes not kept")
	}
	if l, err := os.Readlink(kit + "/squad/link.sh"); err != nil || l != "run.sh" {
		t.Error("links not kept")
	}
}

// fakeRelease is a release of version in dir: SHA256SUMS and this platform's archive, whose
// squad prints version, and renders as updateWorld says (tampered: the archive no longer matches
// its checksum).
func fakeRelease(t *testing.T, dir, version string, tampered bool) {
	t.Helper()
	archive := fmt.Sprintf("squad_%s_%s_%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	script := "#!/bin/sh\ncase \"$1\" in\nversion) echo " + version + " ;;\n" +
		"render) echo \"$@\" >> \"${FAKE_SQUAD_LOG:-/dev/null}\"\n" +
		"  f=\"${FAKE_SQUAD_FAIL:-/nonexistent}/$(printf %s \"$5\" | tr / _)\"\n" +
		"  if [ -f \"$f.err\" ]; then cat \"$f.out\"; cat \"$f.err\" >&2; exit 1; fi ;;\n" +
		"esac\n"
	must(t, tw.WriteHeader(&tar.Header{Name: "squad", Mode: 0o755, Size: int64(len(script)), Typeflag: tar.TypeReg}))
	_, _ = tw.Write([]byte(script))
	must(t, tw.Close())
	must(t, gz.Close())
	sum := sha256.Sum256(buf.Bytes())
	if tampered {
		buf.WriteString("tampered")
	}
	mustWrite(t, filepath.Join(dir, archive), buf.String(), 0o644)
	writeFile(t, filepath.Join(dir, "SHA256SUMS"), fmt.Sprintf("%x  %s\n", sum, archive))
}

// The new kit's binary comes from its release, checked against SHA256SUMS: installed with the
// kit; an archive that does not match refuses the whole update, nothing changed.
func TestUpdateFetchesTheNewKitsBinary(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("squad-binary.sh: linux and darwin")
	}
	w, kit, newKit := updateWorld(t)
	w.setenv("KIT_VERSION", "v0.2.0")
	writeFile(t, kit+"/bin/squad", "old binary\n")
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")

	bad := t.TempDir()
	fakeRelease(t, bad, "v0.2.0", true)
	t.Setenv("SQUAD_BIN_FROM", bad)
	before := tree(t, filepath.Dir(kit))
	rc := Update(w.sys(), kit, []string{"apply"})
	if rc != 1 || !strings.HasSuffix(w.stderr.String(), "update.sh: the squad binary of v0.2.0 was refused: nothing changed.\n") || !strings.Contains(w.stderr.String(), "does not match SHA256SUMS") {
		t.Errorf("rc %d, stderr %q", rc, w.stderr.String())
	}
	if tree(t, filepath.Dir(kit)) != before {
		t.Error("a refused binary changed something")
	}

	good := t.TempDir()
	fakeRelease(t, good, "v0.2.0", false)
	t.Setenv("SQUAD_BIN_FROM", good)
	if rc := Update(w.sys(), kit, []string{"apply"}); rc != 0 {
		t.Fatalf("rc %d, stderr %q", rc, w.stderr.String())
	}
	if !strings.Contains(readFile(t, kit+"/bin/squad"), "echo v0.2.0") || readFile(t, kit+".bak-20261223-101112/bin/squad") != "old binary\n" {
		t.Error("the new binary is not installed, or the old one not kept")
	}
}

// Without KIT_FROM: the latest release's tag (main when there is none), its archive extracted
// with its top folder stripped; a member that would land outside the new kit is not written.
func TestUpdateDownloadsTheLatestRelease(t *testing.T) {
	archive := func(files map[string]string, links map[string]string) []byte {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": "abc"}})
		_ = tw.WriteHeader(&tar.Header{Name: "kit-abc/", Mode: 0o755, Typeflag: tar.TypeDir})
		for n, l := range links {
			_ = tw.WriteHeader(&tar.Header{Name: n, Linkname: l, Typeflag: tar.TypeSymlink})
		}
		names := make([]string, 0, len(files))
		for n := range files {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg})
			_, _ = tw.Write([]byte(files[n]))
		}
		_ = tw.Close()
		_ = gz.Close()
		return buf.Bytes()
	}
	binScript := readFile(t, filepath.Join(kitRoot(t), "install", "squad-binary.sh"))
	rel := t.TempDir()
	fakeRelease(t, rel, "v0.2.0", false)
	t.Setenv("SQUAD_BIN_FROM", rel)
	escape := t.TempDir()
	var served []string
	latest := `{"tag_name": "v0.2.0", "name": "v0.2.0"}`
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		served = append(served, r.URL.Path)
		switch r.URL.Path {
		case "/api/repos/o/r/releases/latest":
			if latest == "" {
				http.NotFound(rw, r)
				return
			}
			_, _ = rw.Write([]byte(latest))
		case "/code/o/r/tar.gz/v0.2.0", "/code/o/r/tar.gz/main":
			_, _ = rw.Write(archive(map[string]string{
				"kit-abc/squad/bots/dev/SOUL.md":  "downloaded\n",
				"kit-abc/CHANGELOG.md":            "# Changelog\n\n## v0.1.0\n\n- First.\n",
				"kit-abc/install/squad-binary.sh": binScript,
				"kit-abc/../escaped":              "no\n",
				"kit-abc/out/x":                   "no\n",
			}, map[string]string{"kit-abc/out": escape}))
		default:
			http.Error(rw, "no", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	w := newWorld(t)
	kit := smallKit(t, t.TempDir()+"/kit")
	w.setenv("KIT_SOURCE", "o/r")
	w.run.real = true
	s := w.sys()
	s.HTTP, s.API, s.Codeload = srv.Client(), srv.URL+"/api", srv.URL+"/code"
	rc := Update(s, kit, []string{"check"})
	out := w.stdout.String()
	if rc != 0 || !strings.HasPrefix(out, "Kit source: o/r · installed: unknown · latest: v0.2.0\n") || !strings.Contains(out, "- changed squad/bots/dev/SOUL.md\n") {
		t.Errorf("rc %d, stdout %q, stderr %q", rc, out, w.stderr.String())
	}
	if entries, _ := os.ReadDir(escape); len(entries) != 0 || exists(filepath.Join(filepath.Dir(kit), "escaped")) {
		t.Error("a member was written outside the new kit")
	}
	latest = ""
	s = w.sys()
	s.HTTP, s.API, s.Codeload = srv.Client(), srv.URL+"/api", srv.URL+"/code"
	// No release: main has no binary to fetch, so it cannot be installed (nor checked).
	if rc := Update(s, kit, nil); rc != 1 || !strings.Contains(w.stdout.String(), "latest: main\n") ||
		!strings.HasSuffix(w.stderr.String(), "update.sh: the squad binary of main was refused: nothing changed.\n") {
		t.Errorf("no release: rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
	latest = `{"tag_name": "v9.9.9"}`
	s = w.sys()
	s.HTTP, s.API, s.Codeload = srv.Client(), srv.URL+"/api", srv.URL+"/code"
	if rc := Update(s, kit, []string{"check"}); rc != 1 || w.stderr.String() != "update.sh: could not download o/r@v9.9.9\n" || w.stdout.Len() != 0 {
		t.Errorf("download fails: rc %d, stdout %q, stderr %q", rc, w.stdout.String(), w.stderr.String())
	}
}

// The kit needs its binary: a new kit with none to fetch (a local folder without a release
// version, a release without binaries) is refused by check and by apply, with squad-binary.sh's
// reason, and nothing changes. A render is never tried without it.
func TestUpdateRefusesANewKitWithoutItsBinary(t *testing.T) {
	for _, c := range []struct{ name, version, release, why string }{
		{"local", "", "", "no release version for this kit (local)"},
		{"no binaries", "v0.2.0", "empty", "the release v0.2.0 has no squad binary (SHA256SUMS)"},
	} {
		w, kit, newKit := updateWorld(t)
		squadsWorld(t, w)
		w.setenv("KIT_VERSION", c.version)
		if c.release == "empty" {
			t.Setenv("SQUAD_BIN_FROM", t.TempDir())
		}
		writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
		ref := c.version
		if ref == "" {
			ref = "local"
		}
		for _, mode := range []string{"check", "apply"} {
			before := tree(t, filepath.Dir(kit))
			rc := Update(w.sys(), kit, []string{mode})
			errs := w.stderr.String()
			if rc != 1 || !strings.Contains(errs, "squad-binary.sh: "+c.why+": no squad binary installed.") ||
				!strings.HasSuffix(errs, "update.sh: the squad binary of "+ref+" was refused: nothing changed.\n") ||
				strings.Contains(w.stdout.String(), "UPDATE AVAILABLE") || strings.Contains(w.stdout.String(), "UPDATED") {
				t.Errorf("%s, %s: rc %d, stdout %q, stderr %q", c.name, mode, rc, w.stdout.String(), errs)
			}
			if tree(t, filepath.Dir(kit)) != before {
				t.Errorf("%s, %s: changed something", c.name, mode)
			}
			if exists(os.Getenv("FAKE_SQUAD_LOG")) {
				t.Errorf("%s, %s: a render ran without the new kit's binary", c.name, mode)
			}
		}
	}
}

// packKit is the kit in dir as GitHub serves it: a tar.gz with one top folder.
func packKit(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range kitFiles(dir) {
		text := readFile(t, filepath.Join(dir, f))
		must(t, tw.WriteHeader(&tar.Header{Name: "kit-abc/" + f, Mode: 0o644, Size: int64(len(text)), Typeflag: tar.TypeReg}))
		_, err := tw.Write([]byte(text))
		must(t, err)
	}
	must(t, tw.Close())
	must(t, gz.Close())
	return buf.Bytes()
}

// roundTrip is an http.RoundTripper made of a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fromGitHub makes w's updates download the kit in newKit from a test server in place of GitHub,
// as the archive of src at ref; latest is the answer about src's latest release ("": 404), releases
// the one about its list of releases (none: 404). It gives the Sys to run and the requests the server got. A request to any other host is an error
// and never leaves the machine.
func fromGitHub(t *testing.T, w *world, newKit, src, ref, latest string, releases ...string) (*Sys, *[]string) {
	t.Helper()
	delete(w.env, "KIT_FROM")
	delete(w.env, "KIT_VERSION")
	archive := packKit(t, newKit)
	served := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		*served = append(*served, r.Method+" "+r.RequestURI)
		switch {
		case r.URL.Path == "/api/repos/"+src+"/releases/latest" && latest != "":
			_, _ = rw.Write([]byte(latest))
		case r.RequestURI == "/api/repos/"+src+"/releases?per_page=100" && len(releases) > 0:
			_, _ = rw.Write([]byte(releases[0]))
		case r.URL.Path == "/code/"+src+"/tar.gz/"+ref:
			_, _ = rw.Write(archive)
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(srv.Close)
	base, err := url.Parse(srv.URL)
	must(t, err)
	client := srv.Client()
	inner := client.Transport
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != base.Host {
			t.Errorf("a request outside the test server: %s %s", r.Method, r.URL)
			return nil, fmt.Errorf("no network in tests: %s", r.URL)
		}
		return inner.RoundTrip(r)
	})
	s := w.sys()
	s.HTTP, s.API, s.Codeload = client, srv.URL+"/api", srv.URL+"/code"
	return s, served
}

// expectRun compares everything a run gave: exit code, stdout and stderr, byte for byte.
func expectRun(t *testing.T, w *world, rc, wantRC int, wantOut, wantErr string) {
	t.Helper()
	if rc != wantRC {
		t.Errorf("exit code %d, want %d", rc, wantRC)
	}
	if got := w.stdout.String(); got != wantOut {
		t.Errorf("stdout:\n%s\nwant:\n%s", got, wantOut)
	}
	if got := w.stderr.String(); got != wantErr {
		t.Errorf("stderr:\n%s\nwant:\n%s", got, wantErr)
	}
}

// The release notes of the new version (#99), one subtest per acceptance criterion of
// specs/99-update-release-notes-link.md. Every output is written out whole: where no line is
// expected, the output is the one from before the line existed.
func TestUpdateCheckReleaseNotes(t *testing.T) {
	const (
		soulChanged = "\n## The squad (bots, labels, automations): applied by a sync\n- changed squad/bots/dev/SOUL.md\n"
		available   = "UPDATE AVAILABLE: run 'update.sh apply' to install it.\n"
		latestV020  = `{"tag_name": "v0.2.0"}`
		listV020    = `[{"tag_name": "v0.2.0", "draft": false, "prerelease": false, "body": "- A new thing."}]`
		news        = "\n## What's new (release notes)\n### v0.2.0\n- A new thing.\n" // #134, for a download only
	)
	header := func(src, latest string) string {
		return "Kit source: " + src + " · installed: v0.1.0 · latest: " + latest + "\n"
	}
	// different is updateWorld with one file of the squad changed in the new kit.
	different := func(t *testing.T) (*world, string, string) {
		t.Helper()
		w, kit, newKit := updateWorld(t)
		writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
		return w, kit, newKit
	}

	t.Run("AC1 — the line is printed, just before UPDATE AVAILABLE", func(t *testing.T) {
		top := header("yoanbernabeu/agentic-squad", "v0.2.0") + soulChanged
		want := "\nRelease notes: https://github.com/yoanbernabeu/agentic-squad/releases/tag/v0.2.0\n" + available
		for _, c := range []struct {
			name         string
			empty, local bool
		}{
			{"KIT_SOURCE unset, latest release", false, false},
			{"KIT_SOURCE empty, latest release", true, false},
			{"KIT_SOURCE unset, local folder", false, true},
			{"KIT_SOURCE empty, local folder", true, true},
		} {
			t.Run(c.name, func(t *testing.T) {
				want := want
				w, kit, newKit := different(t)
				if c.empty {
					w.setenv("KIT_SOURCE", "")
				}
				s := w.sys()
				if !c.local {
					s, _ = fromGitHub(t, w, newKit, "yoanbernabeu/agentic-squad", "v0.2.0", latestV020, listV020)
					want = news + want
				}
				expectRun(t, w, Update(s, kit, []string{"check"}), 0, top+want, "")
			})
		}
	})

	t.Run("AC2 — the line follows KIT_SOURCE, with no network call of its own", func(t *testing.T) {
		w, kit, newKit := different(t)
		w.setenv("KIT_SOURCE", "o/r")
		s, served := fromGitHub(t, w, newKit, "o/r", "v0.2.0", latestV020, listV020)
		rc := Update(s, kit, []string{"check"})
		expectRun(t, w, rc, 0, header("o/r", "v0.2.0")+soulChanged+news+
			"\nRelease notes: https://github.com/o/r/releases/tag/v0.2.0\n"+available, "")
		want := "GET /api/repos/o/r/releases/latest\nGET /code/o/r/tar.gz/v0.2.0\nGET /api/repos/o/r/releases?per_page=100"
		if got := strings.Join(*served, "\n"); got != want {
			t.Errorf("requests:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("AC3 — no line without a release version", func(t *testing.T) {
		// A new kit whose squad-binary.sh accepts any version, without a binary (v0.28.0 to v0.29.x).
		lenient := func(t *testing.T) (*world, string, string) {
			t.Helper()
			w, kit, newKit := updateWorld(t)
			mustWrite(t, newKit+"/install/squad-binary.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755)
			return w, kit, newKit
		}
		want := func(latest string) string {
			return header("yoanbernabeu/agentic-squad", latest) +
				"\n## The server: run by hand, as root (install/bootstrap.sh is safe to run again)\n- changed install/squad-binary.sh\n\n" + available
		}
		t.Run("KIT_VERSION unset", func(t *testing.T) {
			w, kit, _ := lenient(t)
			delete(w.env, "KIT_VERSION")
			expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 0, want("local"), "")
		})
		for _, version := range []string{"main", "0.2.0", "v0.2", "v0.2.0-rc1", " v0.2.0"} {
			t.Run(fmt.Sprintf("KIT_VERSION=%q", version), func(t *testing.T) {
				w, kit, _ := lenient(t)
				w.setenv("KIT_VERSION", version)
				expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 0, want(version), "")
			})
		}
		t.Run("latest release unreadable, fallback to main", func(t *testing.T) {
			w, kit, newKit := lenient(t)
			s, _ := fromGitHub(t, w, newKit, "yoanbernabeu/agentic-squad", "main", "")
			expectRun(t, w, Update(s, kit, []string{"check"}), 0, want("main"), "")
		})
	})

	t.Run("AC4 — no line when KIT_SOURCE is not a GitHub source", func(t *testing.T) {
		for _, src := range []string{"https://github.com/o/r", "/srv/kit", "o/r/", "o"} {
			t.Run(fmt.Sprintf("KIT_SOURCE=%q", src), func(t *testing.T) {
				w, kit, _ := different(t)
				w.setenv("KIT_SOURCE", src)
				expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 0, header(src, "v0.2.0")+soulChanged+"\n"+available, "")
			})
		}
	})

	t.Run("AC5 — no line without UPDATE AVAILABLE, and none from apply", func(t *testing.T) {
		top := header("yoanbernabeu/agentic-squad", "v0.2.0")
		t.Run("check, identical kits: UP TO DATE", func(t *testing.T) {
			w, kit, _ := updateWorld(t)
			expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 0, top+"UP TO DATE: nothing to update.\n", "")
		})
		t.Run("check, a squad that cannot be rendered: BLOCKED", func(t *testing.T) {
			w, kit, _ := different(t)
			home := filepath.Join(w.home(), ".squad")
			writeFile(t, home+"/project.yaml", "repo: acme/one\n")
			writeFile(t, home+"/clone", "/clones/one\n")
			failRender(t, "/clones/one", "", "render: a_new_field is required\n")
			expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 3, top+soulChanged+
				"\nBLOCKED: the new kit cannot render the squad in "+home+" (acme/one). Fix its .factory/ first:\nrender: a_new_field is required\n", "")
		})
		t.Run("check, a refused binary", func(t *testing.T) {
			w, kit, _ := different(t)
			bad := t.TempDir()
			fakeRelease(t, bad, "v0.2.0", true)
			t.Setenv("SQUAD_BIN_FROM", bad)
			sum, archive, _ := strings.Cut(strings.TrimSpace(readFile(t, bad+"/SHA256SUMS")), "  ")
			got := sha256.Sum256([]byte(readFile(t, filepath.Join(bad, archive))))
			expectRun(t, w, Update(w.sys(), kit, []string{"check"}), 1, top+soulChanged,
				fmt.Sprintf("squad-binary.sh: %s does not match SHA256SUMS (sha256 %x, expected %s): refused, nothing installed.\n", archive, got, sum)+
					"update.sh: the squad binary of v0.2.0 was refused: nothing changed.\n")
		})
		t.Run("apply, a different kit", func(t *testing.T) {
			w, kit, _ := different(t)
			expectRun(t, w, Update(w.sys(), kit, []string{"apply"}), 0, top+soulChanged+
				fmt.Sprintf("squad-binary.sh: installed squad v0.2.0 (%s/%s) in %s.new/bin/squad. It reaches each squad's home on its next sync.\n", runtime.GOOS, runtime.GOARCH, kit)+
				"\nUPDATED to v0.2.0. Previous kit kept in "+kit+".bak-20261223-101112. Next: sync every squad on this server: every foreman.\n", "")
		})
	})
}
