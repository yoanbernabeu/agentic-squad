package cli

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
	"github.com/yoanbernabeu/agentic-squad/internal/pyyaml"
)

// The two conditions of check's "Release notes:" line and of "What's new": a source that is a GitHub owner/repo, and
// a release version (the rule of install/squad-binary.sh). Anything else has no release page.
var (
	githubSource   = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
)

// Update is squad/update.sh: `check` compares the installed kit (kit) with the latest version
// and changes nothing; `apply` replaces the installed kit with it, keeping a backup next to it,
// and fetches the new kit's binary with the new kit's own install/squad-binary.sh. Both refuse
// (BLOCKED, exit 3) a new kit that cannot render the profile of a squad of this server.
//
// KIT_SOURCE  the kit's GitHub repo (default yoanbernabeu/agentic-squad)
// KIT_FROM    a folder holding the new kit, instead of downloading it
// KIT_VERSION with KIT_FROM, the release that folder holds (default: local)
//
// The new kit is reached only through its install/squad-binary.sh (its binary, from its release)
// and that binary's `render --source <kit> --project <clone> --out <dir> --kit <kit>`: later kits
// keep both. (Kits v0.28.0 to v0.29.x reach a new kit through its squad/render.py instead, which
// hands over to the same binary.) No Python is run. The running binary is never written: the
// installed kit, this binary included, is moved aside whole (the backup), so it keeps running
// until it exits.
func Update(s *Sys, kit string, args []string) int {
	mode := "check"
	if len(args) > 0 {
		mode = args[0]
	}
	if mode != "check" && mode != "apply" {
		fmt.Fprintln(s.Stderr, "usage: update.sh check|apply")
		return 1
	}
	tmp, err := os.MkdirTemp("", "tmp.")
	if err != nil {
		fmt.Fprintf(s.Stderr, "update.sh: %s\n", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	src := s.Getenv("KIT_SOURCE")
	if src == "" {
		src = "yoanbernabeu/agentic-squad"
	}

	// 1. Get the new kit.
	var newKit, ref string
	if from := s.Getenv("KIT_FROM"); from != "" {
		newKit, ref = from, s.Getenv("KIT_VERSION")
		if ref == "" {
			ref = "local"
		}
	} else {
		ref = s.latestRelease(src)
		newKit = tmp + "/new"
		if err := os.MkdirAll(newKit, 0o777); err != nil {
			fmt.Fprintf(s.Stderr, "update.sh: %s\n", err)
			return 1
		}
		if err := s.download(src, ref, newKit); err != nil {
			fmt.Fprintf(s.Stderr, "update.sh: could not download %s@%s\n", src, ref)
			return 1
		}
	}
	installed := "unknown"
	if b, err := os.ReadFile(kit + "/.kit-version"); err == nil {
		installed = chomp(string(b))
	}

	// 2. Compare, file by file. bin/ holds the fetched binary, never a file of the kit's repo.
	diff := kitDiff(kit, newKit)
	fmt.Fprintf(s.Stdout, "Kit source: %s · installed: %s · latest: %s\n", src, installed, ref)
	if len(diff) == 0 {
		fmt.Fprintln(s.Stdout, "UP TO DATE: nothing to update.")
		return 0
	}
	section := func(title string, prefix string) {
		var lines []string
		for _, d := range diff {
			if strings.HasPrefix(d.path, prefix) {
				lines = append(lines, "- "+d.String())
			}
		}
		if len(lines) > 0 {
			fmt.Fprintf(s.Stdout, "\n## %s\n%s\n", title, strings.Join(lines, "\n"))
		}
	}
	section("The squad (bots, labels, automations): applied by a sync", "squad/")
	section("Your repo: copy these by hand, from templates/ to the root of the repo", "templates/.github/")
	section("Your repo, GitLab projects only: copy these by hand, from templates/ to the root of the project", "templates/.gitlab/")
	section("Your profile: new or changed options, see the release notes", "templates/.factory/")
	section("The server: run by hand, as root (install/bootstrap.sh is safe to run again)", "install/")
	others := 0
	for _, d := range diff {
		if !strings.HasPrefix(d.path, "squad/") && !strings.HasPrefix(d.path, "templates/") && !strings.HasPrefix(d.path, "install/") {
			others++
		}
	}
	if others > 0 {
		fmt.Fprintf(s.Stdout, "\n## Other files (docs, website, skill): %d\n", others)
	}
	hasNotes := githubSource.MatchString(src) && releaseVersion.MatchString(ref)
	if s.Getenv("KIT_FROM") == "" && hasNotes {
		if news := s.releaseNews(src, installed, ref); news != "" {
			fmt.Fprintf(s.Stdout, "\n## What's new (release notes)\n%s\n", news)
		}
	}

	// 3. The new kit, staged: kit.new for apply, a temporary copy for check. Its bin/ is never
	//    taken from the new kit's folder: the binary comes from the new kit's release, through its
	//    own install/squad-binary.sh, checked against SHA256SUMS. A refused archive, or no binary
	//    (no release version, a release without one, an unsupported platform, a failed
	//    download), stops here: nothing changed.
	staged := tmp + "/stage"
	if mode == "apply" {
		staged = kit + ".new"
	}
	if err := os.RemoveAll(staged); err != nil {
		fmt.Fprintf(s.Stderr, "update.sh: %s\n", err)
		return 1
	}
	if err := copyTree(newKit, staged); err != nil {
		os.RemoveAll(staged)
		fmt.Fprintf(s.Stderr, "update.sh: cannot copy the new kit: %s\n", err)
		return 1
	}
	if err := os.RemoveAll(staged + "/bin"); err != nil {
		fmt.Fprintf(s.Stderr, "update.sh: %s\n", err)
		return 1
	}
	fetchOut := s.Stdout
	if mode == "check" {
		fetchOut = io.Discard // where a check put the binary is of no interest
	}
	rc, err := s.Run.Run([]string{"bash", staged + "/install/squad-binary.sh", ref}, nil, fetchOut, s.Stderr)
	if err != nil || rc != 0 {
		if err != nil {
			fmt.Fprintln(s.Stderr, notStarted("bash", err))
		}
		os.RemoveAll(staged)
		fmt.Fprintf(s.Stderr, "update.sh: the squad binary of %s was refused: nothing changed.\n", ref)
		return 1
	}

	// 4. The new kit must render the profile of every squad on this server, or one would break
	//    on its next sync: its own binary renders each squad's clone, as a render would.
	blocked := false
	var foremen []string
	for i, home := range s.squads() {
		foremen = append(foremen, squadInfo(home, "foreman"))
		b, _ := os.ReadFile(home + "/clone")
		clone := chomp(string(b))
		if clone == "" {
			continue
		}
		var errb bytes.Buffer
		argv := []string{staged + "/bin/squad", "render", "--source", staged, "--project", clone, "--out", fmt.Sprintf("%s/render-%d", tmp, i+1), "--kit", kit}
		rc, err := s.Run.Run(argv, nil, io.Discard, &errb)
		if err != nil {
			errb.WriteString(notStarted(staged+"/bin/squad", err) + "\n")
		}
		if err != nil || rc != 0 {
			fmt.Fprintf(s.Stdout, "\nBLOCKED: the new kit cannot render the squad in %s (%s). Fix its .factory/ first:\n%s\n", home, squadInfo(home, "repo"), chomp(errb.String()))
			blocked = true
		}
	}
	if blocked {
		os.RemoveAll(staged)
		return 3
	}
	if mode == "check" {
		fmt.Fprintln(s.Stdout)
		if hasNotes {
			fmt.Fprintf(s.Stdout, "Release notes: https://github.com/%s/releases/tag/%s\n", src, ref)
		}
		fmt.Fprintln(s.Stdout, "UPDATE AVAILABLE: run 'update.sh apply' to install it.")
		return 0
	}

	// 5. Apply: the old kit is kept, so going back is one move.
	backup := kit + ".bak-" + s.Now().Format("20060102-150405")
	if err := os.Rename(kit, backup); err != nil {
		fmt.Fprintf(s.Stderr, "mv: %s\n", err)
		return 1
	}
	if err := os.Rename(staged, kit); err != nil {
		fmt.Fprintf(s.Stderr, "mv: %s\n", err)
		_ = os.Rename(backup, kit) // the installed kit back in its place
		return 1
	}
	if err := os.WriteFile(kit+"/.kit-version", []byte(ref+"\n"), 0o666); err != nil {
		fmt.Fprintf(s.Stderr, "update.sh: %s\n", err)
		return 1
	}
	every := strings.Join(foremen, ", ")
	if every == "" {
		every = "every foreman"
	}
	fmt.Fprintf(s.Stdout, "\nUPDATED to %s. Previous kit kept in %s. Next: sync every squad on this server: %s.\n", ref, backup, every)
	return 0
}

// latestRelease is the tag of the kit's latest GitHub release, or main when there is none (or
// it cannot be read).
func (s *Sys) latestRelease(src string) string {
	resp, err := s.HTTP.Get(s.API + "/repos/" + src + "/releases/latest")
	if err != nil {
		return "main"
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode >= 400 {
		return "main"
	}
	v, err, utf := pyjson.LoadsBytes(body)
	if err != nil || !utf {
		return "main"
	}
	o, ok := v.(*pyjson.Object)
	if !ok || !o.Has("tag_name") {
		return "main"
	}
	return pyjson.PyStr(o.Get("tag_name"))
}

// download extracts the kit's archive at ref into dir, its top folder stripped.
func (s *Sys) download(src, ref, dir string) error {
	resp, err := s.HTTP.Get(s.Codeload + "/" + src + "/tar.gz/" + ref)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return untar(resp.Body, dir)
}

// untar is `tar -xz -C dir --strip-components=1`, refusing any member that would land outside
// dir (an absolute path, .., or a path through a link it created).
func untar(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	links := map[string]bool{}
	inside := func(name string) (string, bool) {
		name = strings.TrimPrefix(path.Clean("/"+name), "/")
		parts := strings.SplitN(name, "/", 2)
		if len(parts) < 2 || parts[1] == "" {
			return "", false
		}
		rel := parts[1]
		for p := path.Dir(rel); p != "."; p = path.Dir(p) {
			if links[p] {
				return "", false
			}
		}
		return rel, true
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if strings.Contains("/"+h.Name+"/", "/../") {
			continue
		}
		rel, ok := inside(h.Name)
		if !ok {
			continue
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		mode := fs.FileMode(h.Mode).Perm()
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, mode|0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
				return err
			}
			_ = os.Remove(target)
			f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o777); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(h.Linkname, target); err != nil {
				return err
			}
			links[rel] = true
		}
	}
}

// diffLine is one line of the comparison: added, removed or changed, and the path.
type diffLine struct{ kind, path string }

func (d diffLine) String() string {
	return map[string]string{"added": "added   ", "removed": "removed ", "changed": "changed "}[d.kind] + d.path
}

// kitFiles is the kit's files, as update.sh's `find` lists them: regular files (no link
// followed), without .git/ and bin/ at the top, any __pycache__ folder (what Python compiled when
// the kit ran) and any .kit-version, in byte order.
func kitFiles(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == ".git" || rel == "bin" || d.Name() == "__pycache__" {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && d.Name() != ".kit-version" {
			out = append(out, rel)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// kitDiff is the comparison of two kits: added files, then removed ones, then changed ones.
func kitDiff(oldKit, newKit string) []diffLine {
	oldFiles, newFiles := kitFiles(oldKit), kitFiles(newKit)
	inOld, inNew := map[string]bool{}, map[string]bool{}
	for _, f := range oldFiles {
		inOld[f] = true
	}
	for _, f := range newFiles {
		inNew[f] = true
	}
	var out []diffLine
	for _, f := range newFiles {
		if !inOld[f] {
			out = append(out, diffLine{"added", f})
		}
	}
	for _, f := range oldFiles {
		if !inNew[f] {
			out = append(out, diffLine{"removed", f})
		}
	}
	for _, f := range oldFiles {
		if inNew[f] && !sameFile(oldKit+"/"+f, newKit+"/"+f) {
			out = append(out, diffLine{"changed", f})
		}
	}
	return out
}

func sameFile(a, b string) bool {
	x, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	y, err := os.ReadFile(b)
	return err == nil && bytes.Equal(x, y)
}

// releaseNews is the notes of the releases above the installed version, up to latest, the newest
// first (latest alone when the installed version is no release), or a line that says they could not
// be read: an update never stops for them.
func (s *Sys) releaseNews(src, installed, latest string) string {
	unread := "The release notes could not be read: https://github.com/" + src + "/releases"
	resp, err := s.HTTP.Get(s.API + "/repos/" + src + "/releases?per_page=100")
	if err != nil {
		return unread
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode >= 400 {
		return unread
	}
	v, err, utf := pyjson.LoadsBytes(body)
	list, isList := v.([]any)
	if err != nil || !utf || !isList {
		return unread
	}
	notes, tags := map[string]string{}, []string{}
	for _, x := range list {
		o, ok := x.(*pyjson.Object)
		if !ok {
			continue
		}
		tag, _ := o.Get("tag_name").(string)
		if _, twice := notes[tag]; twice || !releaseVersion.MatchString(tag) || o.Get("draft") == true || o.Get("prerelease") == true {
			continue
		}
		text, _ := o.Get("body").(string)
		notes[tag] = trimNotes(text)
		if tag == latest || releaseVersion.MatchString(installed) && compareVersions(tag, installed) > 0 && compareVersions(tag, latest) < 0 {
			tags = append(tags, tag)
		}
	}
	if _, listed := notes[latest]; !listed {
		return unread
	}
	if releaseVersion.MatchString(installed) && compareVersions(latest, installed) <= 0 {
		return "" // the same version, or an older one: nothing is new
	}
	sort.Slice(tags, func(i, j int) bool { return compareVersions(tags[i], tags[j]) > 0 })
	for i, tag := range tags {
		tags[i] = "### " + tag + "\n" + notes[tag]
	}
	return strings.Join(tags, "\n\n")
}

// trimNotes is a release's notes with LF line ends and no blank line around them.
func trimNotes(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	blank := func(l string) bool { return strings.TrimSpace(l) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "(no notes)"
	}
	return strings.Join(lines, "\n")
}

// compareVersions compares two vX.Y.Z as numbers: below 0 when a comes first.
func compareVersions(a, b string) int {
	x, y := strings.Split(a[1:], "."), strings.Split(b[1:], ".")
	for i := range x {
		p, q := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		if c := cmp.Or(cmp.Compare(len(p), len(q)), cmp.Compare(p, q)); c != 0 {
			return c
		}
	}
	return 0
}

var squadSuffix = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// squads is every squad of this server, each once: ~/.squad when it is a real folder with a
// clone file, every real folder ~/.squad-<bot_prefix> with a clone file, then SQUAD_HOME.
func (s *Sys) squads() []string {
	home := s.Getenv("HOME")
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		real := dir
		if abs, err := filepath.Abs(dir); err == nil {
			if r, err := filepath.EvalSymlinks(abs); err == nil {
				if info, err := os.Stat(r); err == nil && info.IsDir() {
					real = r
				}
			}
		}
		if !seen[real] {
			seen[real] = true
			out = append(out, dir)
		}
	}
	squad := func(dir string) bool { return isDir(dir) && !isLink(dir) && isFile(dir+"/clone") }
	if squad(home + "/.squad") {
		add(home + "/.squad")
	}
	if entries, err := os.ReadDir(home + "/"); err == nil {
		var names []string
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".squad-") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			dir := home + "/" + n
			if squad(dir) && squadSuffix.MatchString(strings.TrimPrefix(n, ".squad-")) {
				add(dir)
			}
		}
	}
	if h := s.Getenv("SQUAD_HOME"); h != "" {
		add(h)
	}
	return out
}

// squadInfo is the repo or the foreman of a squad, from its rendered project.yaml ("?", or "the
// foreman of <home>", when it cannot be read).
func squadInfo(home, what string) string {
	fallback := "the foreman of " + home
	if what == "repo" {
		fallback = "?"
	}
	v, err := loadYAML(home + "/project.yaml")
	if err != nil {
		return fallback
	}
	m, ok := v.(*pyyaml.Map)
	if !ok {
		return fallback
	}
	if what == "repo" {
		repo, ok := m.Lookup("repo")
		if !ok {
			return fallback
		}
		return pyyaml.Str(repo)
	}
	if prefix := pyyaml.Str(pyyaml.Or(m.Get("bot_prefix"), "")); prefix != "" {
		return prefix + "-foreman"
	}
	return "foreman"
}

// copyTree is `cp -R src dst` for a dst that does not exist: links copied as links, modes kept
// (less the umask).
func copyTree(src, dst string) error {
	if r, err := filepath.EvalSymlinks(src); err == nil {
		src = r
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		case d.Type()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		case d.Type().IsRegular():
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, in); err != nil {
				out.Close()
				return err
			}
			return out.Close()
		}
		return nil // sockets, devices: not part of a kit
	})
}
