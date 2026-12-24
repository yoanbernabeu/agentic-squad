package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The foreman's web board line (#47): it names the forge the board reads and the CLI it reads it
// with, GitHub and `gh` on a GitHub squad, GitLab and `glab` on a GitLab one.
const (
	boardReadsGitHub = "It reads GitHub with this server's `gh`, the squad's own account."
	boardReadsGitLab = "It reads GitLab with this server's `glab`, the squad's own account."
)

// webBoardSection is the foreman's `## The web board` section, heading included.
func webBoardSection(t *testing.T, soul string) string {
	t.Helper()
	start := strings.Index(soul, "\n## The web board")
	if start < 0 {
		t.Fatal("the foreman's SOUL has no `## The web board` section")
	}
	section := soul[start+1:]
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end+1]
	}
	return section
}

func TestBoardGitLabForemanSoulOnGitHub(t *testing.T) {
	for _, c := range []struct{ profile, foreman string }{
		{"default", "foreman"}, {"roles", "foreman"}, {"prefixed", "shop-foreman"},
	} {
		t.Run("AC4 — the "+c.profile+" GitHub profile keeps the foreman's GitHub line, byte for byte", func(t *testing.T) {
			out, _ := renderInto(t, project(t, c.profile))
			soul := read(t, out, "bots", c.foreman, "SOUL.md")
			section := webBoardSection(t, soul)
			if !strings.Contains(section, boardReadsGitHub) {
				t.Errorf("the web board section does not say %q:\n%s", boardReadsGitHub, section)
			}
			if strings.Contains(section, "GitLab") || strings.Contains(section, "glab") {
				t.Errorf("a GitHub squad's web board section names GitLab:\n%s", section)
			}
			golden, err := os.ReadFile(filepath.Join("testdata", "golden", c.profile, "bots", c.foreman, "SOUL.md"))
			if err != nil {
				t.Fatal(err)
			}
			if soul != string(golden) {
				t.Errorf("the render differs from the golden file\n%s", firstDiff(string(golden), soul))
			}
		})
	}
}

func TestBoardGitLabForemanSoulOnGitLab(t *testing.T) {
	t.Run("AC22 — the GitLab foreman's web board paragraph names GitLab and glab", func(t *testing.T) {
		out, _ := renderInto(t, project(t, "gitlab"))
		section := webBoardSection(t, read(t, out, "bots", "foreman", "SOUL.md"))
		if !strings.Contains(section, boardReadsGitLab) {
			t.Errorf("the web board section does not say %q:\n%s", boardReadsGitLab, section)
		}
		if strings.Contains(section, "GitHub") || strings.Contains(section, "`gh`") {
			t.Errorf("the web board section names GitHub or gh:\n%s", section)
		}
	})
	t.Run("AC22 — the source line uses forge_name and forge_cli", func(t *testing.T) {
		section := webBoardSection(t, read(t, kitDir(t), "squad", "bots", "foreman", "SOUL.md"))
		want := "It reads {{forge_name}} with this server's `{{forge_cli}}`, the squad's own account."
		if !strings.Contains(section, want) {
			t.Errorf("squad/bots/foreman/SOUL.md does not say %q:\n%s", want, section)
		}
	})
}
