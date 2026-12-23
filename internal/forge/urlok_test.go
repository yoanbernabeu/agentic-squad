package forge

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The GitLab url rule of install/glab-login.sh is the binary's: for every <url> of
// tests/gitlab_install.sh criteria 15 and 16 (and a few edges), the script's url_ok accepts it,
// trailing / removed, exactly when GitLabURLOK does (#76 AC16, which compared with forge.py's
// gitlab_url_ok before #59 step 1b).
func TestRuleGlabLoginURLCheckIsTheBinarys(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Fatal("bash is needed")
	}
	script, err := os.ReadFile("../../install/glab-login.sh")
	if err != nil {
		t.Fatal(err)
	}
	fn := regexp.MustCompile(`(?ms)^url_ok\(\) \{\n.*?^\}\n`).Find(script)
	if fn == nil {
		t.Fatal("install/glab-login.sh has no url_ok() { ... } function")
	}
	cases := []struct {
		url  string
		want bool
	}{
		// Criterion 15: accepted.
		{"https://gitlab.com", true},
		{"https://gitlab.example.com/", true},
		{"https://gitlab.example.com//", true},
		{"https://gitlab.example.com:8443", true},
		{"https://example.com/gitlab/", true},
		// Criterion 16: refused.
		{"http://gitlab.example.com", false},
		{"gitlab.example.com", false},
		{"https://", false},
		{"https:///", false},
		{"https://user@gitlab.example.com", false},
		{"https://gitlab.example.com?x=1", false},
		{"https://gitlab.example.com#x", false},
		{"https://gitlab.example.com:0", false},
		{"https://gitlab.example.com:65536", false},
		{"https://gitlab example.com", false},
		{"-https://gitlab.com", false},
		// Edges.
		{"https://gitlab.example.com:1", true},
		{"https://gitlab.example.com:65535", true},
		{"https://gitlab.example.com:08443", false},
		{"https://gitlab.example.com:123456", false},
		{"https://h/a.b/c_d/e~f-g", true},
		{"https://h/a b", false},
		{"https://gitlåb.example.com", false},
		{"https://h\n", false},
	}
	for _, c := range cases {
		url := strings.TrimRight(c.url, "/")
		if got := GitLabURLOK(url); got != c.want {
			t.Errorf("GitLabURLOK(%q) = %v, want %v", url, got, c.want)
		}
		cmd := exec.Command("bash", "-c", string(fn)+`url_ok "$1"`, "url_ok", url)
		err := cmd.Run()
		if _, isExit := err.(*exec.ExitError); err != nil && !isExit {
			t.Fatal(err)
		}
		if got := err == nil; got != c.want {
			t.Errorf("glab-login.sh url_ok %q = %v, want %v", url, got, c.want)
		}
	}
}
