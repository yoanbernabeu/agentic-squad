package cli

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The changelog leaves this repo (#134), criteria 12 to 14: `squad update` reads "What's new" from the
// GitHub Releases. GitHub is a local server (fromGitHub), never the network. Criterion 15, the released
// kits, is in internal/upgrade.

func TestTheChangelogIsGone(t *testing.T) {
	t.Run("AC12 — there is no CHANGELOG.md at the root", func(t *testing.T) {
		if exists(filepath.Join(kitRoot(t), "CHANGELOG.md")) {
			t.Error("CHANGELOG.md is still there")
		}
	})
	t.Run("AC12 — the README has no relative link to it", func(t *testing.T) {
		link := regexp.MustCompile(`(?im)\]\(\s*<?[^)\s]*CHANGELOG\.md|^\s*\[[^\]]+\]:\s*\S*CHANGELOG\.md|\b(?:href|src)\s*=\s*["']?[^"'\s>]*CHANGELOG\.md`)
		for _, l := range link.FindAllString(kitText(t, "README.md"), -1) {
			if !strings.Contains(l, "https://github.com/yoanbernabeu/agentic-squad/blob/v0.41.0/CHANGELOG.md") {
				t.Errorf("README.md links %q", l)
			}
		}
	})
	for what, link := range map[string]string{
		"the changelog at v0.41.0": `https://github\.com/yoanbernabeu/agentic-squad/blob/v0\.41\.0/CHANGELOG\.md`,
		"the releases":             `https://github\.com/yoanbernabeu/agentic-squad/releases/?(?:[^/\w]|$)`,
	} {
		t.Run("AC12 — the README links "+what, func(t *testing.T) {
			if !regexp.MustCompile(link).MatchString(kitText(t, "README.md")) {
				t.Errorf("README.md has no link %s", link)
			}
		})
	}
}

const (
	rnSoul  = "\n## The squad (bots, labels, automations): applied by a sync\n- changed squad/bots/dev/SOUL.md\n"
	rnTitle = "\n## What's new (release notes)\n"
	rnReady = "UPDATE AVAILABLE: run 'update.sh apply' to install it.\n"
)

func rnTop(src, installed, latest string) string {
	return "Kit source: " + src + " · installed: " + installed + " · latest: " + latest + "\n"
}

func rnLink(src, tag string) string {
	return "\nRelease notes: https://github.com/" + src + "/releases/tag/" + tag + "\n"
}

// rnRelease is a release as the API gives it.
func rnRelease(tag string, body any, more ...string) obj {
	r := obj{"tag_name": tag, "name": "The release " + tag, "draft": false, "prerelease": false, "body": body, "html_url": "https://x/" + tag}
	for _, k := range more {
		r[k] = true
	}
	return r
}

// rnWorld is an installed kit at a version, and a new one with one file of the squad changed, whose
// binary is released as version latest.
func rnWorld(t *testing.T, installed, latest string) (w *world, kit, newKit string) {
	t.Helper()
	w, kit, newKit = updateWorld(t)
	writeFile(t, kit+"/.kit-version", installed+"\n")
	writeFile(t, newKit+"/squad/bots/dev/SOUL.md", "changed\n")
	release := t.TempDir()
	fakeRelease(t, release, latest, false)
	t.Setenv("SQUAD_BIN_FROM", release)
	return w, kit, newKit
}

func rnRequests(src, latest string) string {
	return "GET /api/repos/" + src + "/releases/latest\nGET /code/" + src + "/tar.gz/" + latest + "\nGET /api/repos/" + src + "/releases?per_page=100"
}

func TestUpdateReadsWhatsNewFromTheReleases(t *testing.T) {
	const src = "yoanbernabeu/agentic-squad"
	// checks runs check with this list of releases: the output is this one, whole.
	checks := func(t *testing.T, installed, latest string, list []any, news string) {
		t.Helper()
		w, kit, newKit := rnWorld(t, installed, latest)
		s, served := fromGitHub(t, w, newKit, src, latest, cpJSON(obj{"tag_name": latest}), cpJSON(list))
		rc := Update(s, kit, []string{"check"})
		expectRun(t, w, rc, 0, rnTop(src, installed, latest)+rnSoul+rnTitle+news+rnLink(src, latest)+rnReady, "")
		if got := strings.Join(*served, "\n"); got != rnRequests(src, latest) {
			t.Errorf("requests:\n%s\nwant:\n%s", got, rnRequests(src, latest))
		}
	}
	list := []any{
		rnRelease("v0.9.0", "Nine."), rnRelease("v0.11.0", "Eleven."), rnRelease("v0.2.0", "Two: installed."), rnRelease("v0.10.0", "Ten.\n\n- a\n- b"),
		rnRelease("v0.1.0", "One: too old."), rnRelease("v0.9.5", "A draft.", "draft"), rnRelease("v0.9.6", "A pre-release.", "prerelease"),
		rnRelease("v0.9.7-rc1", "Not a version."), rnRelease("nightly", "Not a version."), rnRelease("x-v0.9.8", "Not a version."), rnRelease("v0.2.10", "Two ten."),
	}
	t.Run("AC13 — check: the releases after the installed one, the newest first, compared as numbers", func(t *testing.T) {
		checks(t, "v0.2.0", "v0.10.0", list, "### v0.10.0\nTen.\n\n- a\n- b\n\n### v0.9.0\nNine.\n\n### v0.2.10\nTwo ten.\n")
	})
	t.Run("AC13 — v0.9.0 is below v0.10.0", func(t *testing.T) {
		checks(t, "v0.9.0", "v0.11.0", list, "### v0.11.0\nEleven.\n\n### v0.10.0\nTen.\n\n- a\n- b\n")
	})
	for _, installed := range []string{"main", "local", "v0.2", "v0.2.0-rc1"} {
		t.Run("AC13 — installed "+installed+", not a version: only the new one", func(t *testing.T) {
			checks(t, installed, "v0.10.0", list, "### v0.10.0\nTen.\n\n- a\n- b\n")
		})
	}
	t.Run("AC13 — CRLF, blank lines around the notes, and empty notes", func(t *testing.T) {
		checks(t, "v0.1.0", "v0.5.0", []any{rnRelease("v0.5.0", "\r\n\r\n- a\r\n\r\n- b\r\n\r\n"), rnRelease("v0.4.0", ""), rnRelease("v0.3.0", nil), rnRelease("v0.2.0", "\r\n\n")},
			"### v0.5.0\n- a\n\n- b\n\n### v0.4.0\n(no notes)\n\n### v0.3.0\n(no notes)\n\n### v0.2.0\n(no notes)\n")
	})
	t.Run("AC13 — apply prints it too", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		s, served := fromGitHub(t, w, newKit, "o/r", "v0.2.0", `{"tag_name": "v0.2.0"}`, cpJSON([]any{rnRelease("v0.2.0", "- A new thing.")}))
		w.setenv("KIT_SOURCE", "o/r")
		rc := Update(s, kit, []string{"apply"})
		out := w.stdout.String()
		if want := rnTop("o/r", "v0.1.0", "v0.2.0") + rnSoul + rnTitle + "### v0.2.0\n- A new thing.\n"; rc != 0 || !strings.HasPrefix(out, want) || strings.Count(out, "What's new") != 1 || !strings.Contains(out, "\nUPDATED to v0.2.0.") {
			t.Errorf("rc %d, stderr %q, stdout:\n%s\nwant it to start with:\n%s", rc, w.stderr.String(), out, want)
		}
		if got := strings.Join(*served, "\n"); got != rnRequests("o/r", "v0.2.0") {
			t.Errorf("requests:\n%s\nwant:\n%s", got, rnRequests("o/r", "v0.2.0"))
		}
	})
	t.Run("AC13 — the profile's section names the release notes", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		writeFile(t, newKit+"/templates/.factory/project.yaml", "changed\n")
		s, _ := fromGitHub(t, w, newKit, src, "v0.2.0", `{"tag_name": "v0.2.0"}`, cpJSON([]any{rnRelease("v0.2.0", "- A new thing.")}))
		rc := Update(s, kit, []string{"check"})
		expectRun(t, w, rc, 0, rnTop(src, "v0.1.0", "v0.2.0")+rnSoul+"\n## Your profile: new or changed options, see the release notes\n- changed templates/.factory/project.yaml\n"+
			rnTitle+"### v0.2.0\n- A new thing.\n"+rnLink(src, "v0.2.0")+rnReady, "")
	})
	t.Run("AC13 — no CHANGELOG.md is read, in either kit", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		writeFile(t, kit+"/CHANGELOG.md", "the installed kit's changelog\n")
		writeFile(t, newKit+"/CHANGELOG.md", "the new kit's changelog\n")
		s, _ := fromGitHub(t, w, newKit, src, "v0.2.0", `{"tag_name": "v0.2.0"}`, cpJSON([]any{rnRelease("v0.2.0", "- A new thing.")}))
		rc := Update(s, kit, []string{"check"})
		out := w.stdout.String()
		if rc != 0 || !strings.Contains(out, rnTitle+"### v0.2.0\n- A new thing.\n\n") || strings.Contains(out, "changelog") {
			t.Errorf("rc %d, stderr %q, stdout:\n%s", rc, w.stderr.String(), out)
		}
		for _, c := range w.run.calls {
			if strings.Contains(c, "CHANGELOG.md") {
				t.Errorf("a program reads the changelog: %s", c)
			}
		}
	})
}

func TestUpdateGoesOnWithoutReleaseNotes(t *testing.T) {
	const src = "o/r"
	answers := func(code int, body string) func(*http.Request) (*http.Response, error) {
		return func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: code, Status: http.StatusText(code), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
		}
	}
	good := cpJSON([]any{rnRelease("v0.2.0", "- A new thing.")})
	for _, x := range []struct {
		name  string
		reply func(*http.Request) (*http.Response, error)
	}{
		{"the request fails", func(*http.Request) (*http.Response, error) { return nil, errors.New("no route to host") }},
		{"a 404", answers(404, `{"message": "Not Found"}`)},
		{"a 403, the rate limit", answers(403, `{"message": "API rate limit exceeded"}`)},
		{"a 500 with a list", answers(500, good)},
		{"an object", answers(200, `{"tag_name": "v0.2.0", "body": "- A new thing."}`)},
		{"no JSON", answers(200, "<html>")},
		{"nothing", answers(200, "")},
		{"null", answers(200, "null")},
		{"an empty list", answers(200, "[]")},
		{"a list without the new version", answers(200, cpJSON([]any{rnRelease("v0.1.5", "Before."), rnRelease("v0.3.0", "After.")}))},
	} {
		for _, mode := range []string{"check", "apply"} {
			t.Run("AC14 — "+mode+" goes on: "+x.name, func(t *testing.T) {
				w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
				s, _ := fromGitHub(t, w, newKit, src, "v0.2.0", `{"tag_name": "v0.2.0"}`)
				w.setenv("KIT_SOURCE", src)
				asked, inner := 0, s.HTTP.Transport
				s.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
					if strings.HasSuffix(r.URL.RequestURI(), "/releases?per_page=100") {
						asked++
						return x.reply(r)
					}
					return inner.RoundTrip(r)
				})
				rc := Update(s, kit, []string{mode})
				out := w.stdout.String()
				want := rnTop(src, "v0.1.0", "v0.2.0") + rnSoul + rnTitle + "The release notes could not be read: https://github.com/o/r/releases\n"
				if mode == "check" {
					expectRun(t, w, rc, 0, want+rnLink(src, "v0.2.0")+rnReady, "")
				} else if rc != 0 || !strings.HasPrefix(out, want+"squad-binary.sh: installed ") || !strings.Contains(out, "\nUPDATED to v0.2.0.") || w.stderr.Len() != 0 {
					t.Errorf("rc %d, stderr %q, stdout:\n%s\nwant it to start with:\n%s", rc, w.stderr.String(), out, want)
				}
				if asked != 1 {
					t.Errorf("the releases were asked %d times, want once", asked)
				}
			})
		}
	}

	// Without a release to name, no request and no section, with the new title or the old one.
	quiet := func(t *testing.T, w *world, rc int, served []string, last string) {
		t.Helper()
		out := w.stdout.String()
		if rc != 0 || !strings.HasSuffix(out, last) || strings.Contains(out, "What's new") || strings.Contains(out, "could not be read") {
			t.Errorf("rc %d, stderr %q, stdout:\n%s", rc, w.stderr.String(), out)
		}
		for _, r := range served {
			if strings.Contains(r, "per_page") {
				t.Errorf("a request for the notes: %s", r)
			}
		}
	}
	const notes = "\n## Your profile: new or changed options, see the release notes\n"
	profile := func(t *testing.T, newKit string) {
		writeFile(t, newKit+"/templates/.factory/project.yaml", "changed\n")
	}
	named := func(t *testing.T, w *world) {
		t.Helper()
		if !strings.Contains(w.stdout.String(), notes) {
			t.Errorf("the profile's section does not name the release notes:\n%s", w.stdout.String())
		}
	}
	t.Run("AC14 — KIT_FROM: no request, no section", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		profile(t, newKit)
		writeFile(t, newKit+"/CHANGELOG.md", "another changelog\n")
		s, served := fromGitHub(t, w, newKit, src, "v0.2.0", `{"tag_name": "v0.2.0"}`, good)
		w.setenv("KIT_FROM", newKit)
		w.setenv("KIT_VERSION", "v0.2.0")
		rc := Update(s, kit, []string{"check"})
		quiet(t, w, rc, *served, rnReady)
		named(t, w)
		if len(*served) != 0 {
			t.Errorf("requests: %q", *served)
		}
	})
	t.Run("AC14 — a source that is not owner/name: no request, no section", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		profile(t, newKit)
		writeFile(t, newKit+"/CHANGELOG.md", "another changelog\n")
		s, served := fromGitHub(t, w, newKit, "o/r/x", "v0.2.0", `{"tag_name": "v0.2.0"}`, good)
		w.setenv("KIT_SOURCE", "o/r/x")
		rc := Update(s, kit, []string{"check"})
		quiet(t, w, rc, *served, rnReady)
		named(t, w)
	})
	t.Run("AC14 — a new version that is not a vX.Y.Z: no request, no section", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		profile(t, newKit)
		writeFile(t, newKit+"/CHANGELOG.md", "another changelog\n")
		mustWrite(t, newKit+"/install/squad-binary.sh", "#!/usr/bin/env bash\nexit 0\n", 0o755) // it accepts any version
		s, served := fromGitHub(t, w, newKit, src, "v0.2.0-rc1", `{"tag_name": "v0.2.0-rc1"}`, good)
		w.setenv("KIT_SOURCE", src)
		rc := Update(s, kit, []string{"check"})
		quiet(t, w, rc, *served, rnReady)
		named(t, w)
	})
	// Green before the change too: nothing is new.
	t.Run("AC14 — UP TO DATE: no request, no section", func(t *testing.T) {
		w, kit, newKit := rnWorld(t, "v0.1.0", "v0.2.0")
		must(t, os.WriteFile(kit+"/squad/bots/dev/SOUL.md", []byte("changed\n"), 0o644))
		s, served := fromGitHub(t, w, newKit, src, "v0.2.0", `{"tag_name": "v0.2.0"}`, good)
		w.setenv("KIT_SOURCE", src)
		rc := Update(s, kit, []string{"check"})
		quiet(t, w, rc, *served, "UP TO DATE: nothing to update.\n")
	})
}
