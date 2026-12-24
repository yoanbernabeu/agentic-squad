package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/render"
)

// RenderArgs is `squad render`'s arguments: render.sh's (Clone) or render.py's (Project and one
// of Out, PrintHome, Claim, PrintAgents).
type RenderArgs struct {
	Clone string // render.sh's <repo-clone> (empty: the one named in <home>/clone)

	Project     string
	Out         string
	PrintHome   bool
	Claim       string
	PrintAgents bool
	Kit         string // the kit path, as the bots will see it (default: Source)
	CloneAs     string // render.py's --clone

	Source string // the kit to render from: its squad/ and templates/
	Now    func() time.Time
}

func reportRender(err error, stderr io.Writer) int {
	var re *render.Error
	if errors.As(err, &re) {
		fmt.Fprintln(stderr, re.Error())
	} else {
		fmt.Fprintf(stderr, "render: %s\n", err)
	}
	return 1
}

// projectFile is str(Path(project) / ".factory" / "project.yaml").
func projectFile(project string) string {
	base := render.PurePath(project)
	if base == "." {
		return ".factory/project.yaml"
	}
	if strings.HasSuffix(base, "/") {
		return base + ".factory/project.yaml"
	}
	return base + "/.factory/project.yaml"
}

// Render runs `squad render`: the exit code.
func Render(a RenderArgs, stdout, stderr io.Writer) int {
	kit := &render.Kit{Dir: a.Source}
	if a.Kit == "" {
		a.Kit = a.Source
	}
	if a.Project == "" {
		return renderScript(kit, a, stdout, stderr)
	}
	p, err := render.Load(projectFile(a.Project), kit)
	if err != nil {
		return reportRender(err, stderr)
	}
	switch {
	case a.PrintHome:
		home, err := render.Home(p)
		if err != nil {
			return reportRender(err, stderr)
		}
		fmt.Fprintln(stdout, home)
		return 0
	case a.PrintAgents:
		out, err := kit.Agents(p)
		if err != nil {
			return reportRender(err, stderr)
		}
		fmt.Fprint(stdout, out)
		return 0
	case a.Claim != "":
		state, err := render.Guard(render.PurePath(a.Claim), p, true)
		if err != nil {
			return reportRender(err, stderr)
		}
		if state != "same" {
			state = "absent"
		}
		fmt.Fprintln(stdout, state)
		return 0
	case a.Out == "":
		fmt.Fprintln(stderr, "render: --out is required")
		return 2
	}
	line, err := kit.Render(p, render.Options{Project: a.Project, Out: a.Out, Kit: a.Kit, Clone: a.CloneAs})
	if err != nil {
		return reportRender(err, stderr)
	}
	fmt.Fprintln(stdout, line)
	return 0
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(b), "\n")
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func realpath(p string) string { return render.Resolve(p) }

// renderScript is squad/render.sh: refresh the reference clone, find the squad's home (moving a
// prefixed squad an older kit rendered into ~/.squad to its own), render into it.
func renderScript(kit *render.Kit, a RenderArgs, stdout, stderr io.Writer) int {
	out, clone := os.Getenv("SQUAD_HOME"), a.Clone
	if out != "" {
		if clone == "" {
			clone = readTrimmed(filepath.Join(out, "clone"))
		}
	} else if clone == "" {
		clone = readTrimmed(os.Getenv("HOME") + "/.squad/clone")
	}
	if clone == "" || !isDir(clone+"/.git") {
		fmt.Fprintln(stderr, "render.sh: give the path of the repo clone")
		return 1
	}
	pull := exec.Command("git", "-C", clone, "pull", "--ff-only", "--quiet")
	pull.Stdout, pull.Stderr = stdout, stderr
	if err := pull.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode()
		}
		fmt.Fprintf(stderr, "render.sh: git: %s\n", err)
		return 127
	}
	file := projectFile(clone)
	if out == "" {
		// The profile is checked before any path is built, created or moved.
		p, err := render.Load(file, kit)
		if err != nil {
			return reportRender(err, stderr)
		}
		if out, err = render.Home(p); err != nil {
			return reportRender(err, stderr)
		}
		old := render.PurePath(os.Getenv("HOME") + "/.squad")
		claim := func(dir string) (string, error) {
			state, err := render.Guard(render.PurePath(dir), p, true)
			if state != "same" {
				state = "absent"
			}
			return state, err
		}
		if out == old {
			// An unprefixed squad needs the folder itself: a link left by a migration goes (never its target).
			if isLink(old) {
				if err := os.Remove(old); err != nil {
					fmt.Fprintf(stderr, "render.sh: %s\n", err)
					return 1
				}
			}
		} else if isDir(old) && !isLink(old) && realpath(out) != realpath(old) {
			if state, err := claim(old); err == nil && state == "same" {
				// This prefixed squad still lives in ~/.squad: move it to its own home.
				target, err := claim(out)
				if err != nil {
					return reportRender(err, stderr)
				}
				var msg, dest string
				if target == "absent" {
					if isDir(out) {
						if err := os.Remove(out); err != nil {
							fmt.Fprintf(stderr, "render.sh: %s\n", err)
							return 1
						}
					}
					dest, msg = out, fmt.Sprintf("Moved %s to %s (this squad's own home).", old, out)
				} else {
					now := time.Now
					if a.Now != nil {
						now = a.Now
					}
					dest = old + ".bak-" + now().Format("20060102-150405")
					msg = fmt.Sprintf("Moved %s to %s: this squad's own home %s already exists.", old, dest, out)
				}
				if err := os.Rename(old, dest); err != nil {
					fmt.Fprintf(stderr, "render.sh: %s\n", err)
					return 1
				}
				if err := os.Symlink(out, old); err != nil {
					fmt.Fprintf(stderr, "render.sh: %s\n", err)
					return 1
				}
				fmt.Fprintln(stdout, msg)
			}
		}
	}
	p, err := render.Load(file, kit)
	if err != nil {
		return reportRender(err, stderr)
	}
	line, err := kit.Render(p, render.Options{Project: clone, Out: out, Kit: a.Kit})
	if err != nil {
		return reportRender(err, stderr)
	}
	fmt.Fprintln(stdout, line)
	if err := os.WriteFile(filepath.Join(out, "clone"), []byte(clone+"\n"), 0o666); err != nil {
		fmt.Fprintf(stderr, "render.sh: %s\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Next: SQUAD_HOME=%s %s/squad/apply.sh\n", out, a.Kit)
	return 0
}
