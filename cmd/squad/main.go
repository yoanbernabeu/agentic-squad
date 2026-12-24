// Command squad is the agentic-squad kit's tooling, one binary.
//
//	squad forge <verb> -R <repo> [args]   the forge helper (the port of squad/forge.py)
//	squad render [<repo-clone>]           render the squad into its home (squad/render.sh)
//	squad render --project <clone> ...    render.py's modes: --out, --print-home, --claim, --print-agents
//	squad apply                           install the rendered squad (squad/apply.sh)
//	squad agents check|drift              check the agents the profile names (squad/agents.sh)
//	squad update [check|apply]            update the kit (squad/update.sh)
//	squad board-web install|refresh|status|remove   the web board (squad/board-web.sh)
//	squad version                         the kit version the binary was built for
//
// The forge helper reads forge.json and keeps claim.lock and taken.json in its home: the squad
// home whose bin/ holds the binary (<home>/bin/squad, as the bots call it), else the folder named
// by SQUAD_HOME, else the folder holding the binary. `squad render` renders from the
// kit holding the binary (<kit>/bin/squad), or from --source.
//
// The CLI is Cobra's; `squad forge` keeps its own hand-written argument parsing (no Cobra flag
// parsing), so its messages and exit codes stay forge.py's, byte for byte.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// version is the kit release the binary was built from, set at build time by the release
// workflow (-ldflags "-X main.version=vX.Y.Z"); "dev" for a local build.
var version = "dev"

func exe() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe
}

// home is the forge helper's home. A squad home's own binary, <home>/bin/squad next to the
// home's forge.json (what render installs, and what the bots and prechecks call), always serves
// that home, whatever SQUAD_HOME says: forge.py did the same with its own folder. Otherwise
// SQUAD_HOME, else the folder holding the binary.
func home() string {
	if e := exe(); e != "" {
		if dir := filepath.Dir(e); filepath.Base(dir) == "bin" {
			h := filepath.Dir(dir)
			if info, err := os.Stat(filepath.Join(h, "forge.json")); err == nil && info.Mode().IsRegular() {
				return h
			}
		}
	}
	if h := os.Getenv("SQUAD_HOME"); h != "" {
		if abs, err := filepath.Abs(h); err == nil {
			return abs
		}
		return h
	}
	if e := exe(); e != "" {
		return filepath.Dir(e)
	}
	return "."
}

// kitDir is the kit holding the binary: <kit>/bin/squad.
func kitDir() string {
	if e := exe(); e != "" {
		return filepath.Dir(filepath.Dir(e))
	}
	return "."
}

// exitError carries a command's exit code through Cobra.
type exitError struct{ code int }

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.code) }

func code(rc int) error {
	if rc == 0 {
		return nil
	}
	return &exitError{rc}
}

func newRoot(stdin io.Reader, stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "squad",
		Short:         "The agentic-squad kit's tooling",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return errors.New("a command is required")
		},
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
	}
	root.SetVersionTemplate("{{.Version}}\n")
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the kit version the binary was built for",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Fprintln(stdout, version)
			return nil
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "forge <verb> -R <repo> [args]",
		Short: "The forge helper (the port of squad/forge.py)",
		// forge.py's own parsing, messages and exit codes: Cobra passes the arguments as they are.
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			e := &forge.Env{
				Home:   home(),
				Stdin:  stdin,
				Stdout: stdout,
				Stderr: stderr,
				Run:    forge.Exec{},
				Now:    time.Now,
				Sleep:  time.Sleep,
			}
			return code(cli.Forge(e, args))
		},
	})

	var a cli.RenderArgs
	render := &cobra.Command{
		Use:   "render [<repo-clone>]",
		Short: "Render the squad of a repo into its home (the port of squad/render.sh and render.py)",
		Long: `Render the squad of a repo into its home.

With a repo clone (or the one named in <home>/clone): pull it, then render into SQUAD_HOME, or
else the profile's own home (~/.squad, ~/.squad-<bot_prefix>), as squad/render.sh does.
With --project: render.py's modes, on that clone, nothing pulled.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				if a.Project != "" {
					return errors.New("give a repo clone or --project, not both")
				}
				a.Clone = args[0]
			}
			if a.Source == "" {
				a.Source = kitDir()
			}
			return code(cli.Render(a, stdout, stderr))
		},
	}
	f := render.Flags()
	f.StringVar(&a.Project, "project", "", "clone of the target repo (render.py's modes)")
	f.StringVar(&a.Out, "out", "", "the folder to render into")
	f.BoolVar(&a.PrintHome, "print-home", false, "check the profile and print the squad's home")
	f.StringVar(&a.Claim, "claim", "", `print "absent" or "same" for a home, or refuse it`)
	f.BoolVar(&a.PrintAgents, "print-agents", false, "check the profile and print each bot's and workers' agent")
	f.StringVar(&a.Kit, "kit", "", "kit path, as the bots will see it (default: the kit rendered from)")
	f.StringVar(&a.CloneAs, "clone", "", "clone path, as the bots will see it (default: --project, resolved)")
	f.StringVar(&a.Source, "source", "", "the kit to render from (default: the kit holding this binary)")
	root.AddCommand(render)

	// apply, agents and update: the scripts' own arguments, as they are (each checks them as its
	// script did), after --kit, the kit the script belongs to.
	script := func(use, short, long string, runScript func(s *cli.Sys, kit string, args []string) int) {
		var kit string
		c := &cobra.Command{
			Use:   use,
			Short: short,
			Long:  long,
			Args:  cobra.ArbitraryArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				if kit == "" {
					kit = kitDir()
				}
				return code(runScript(cli.OS(stdout, stderr), kit, args))
			},
		}
		c.Flags().StringVar(&kit, "kit", "", "the installed kit (default: the kit holding this binary)")
		root.AddCommand(c)
	}
	script("apply", "Install the rendered squad: SOULs, labels, prefixed automations (the port of squad/apply.sh)",
		`Install the squad rendered in SQUAD_HOME (default ~/.squad): every existing bot gets its
SOUL.md, the repo gets its labels; a prefixed squad's automations get their prefixed names
first. Exit 2 when bots are still to create, 4 when Orca cannot be read.`,
		func(s *cli.Sys, kit string, args []string) int { return cli.Apply(s, kit) })
	script("agents check|drift", "Check the agents the squad's profile names (the port of squad/agents.sh)",
		`check: every agent the profile gives a bot or a worker is installed and signed in.
drift: every existing bot of the squad runs the agent the profile gives it.
Reads only. Exit 1 an agent missing or signed out, 2 usage, 4 Orca could not be read.`,
		cli.Agents)
	script("update [check|apply]", "Update the kit from its source repo (the port of squad/update.sh)",
		`check: compare the installed kit with the latest version; changes nothing.
apply: replace the installed kit with it, keeping a backup next to it, and fetch its binary.
Exit 3 (BLOCKED) when the new kit cannot render a squad of this server.`,
		cli.Update)
	script("board-web install|refresh|status|remove", "The squad's web board, read-only, tailnet only (the port of squad/board-web.sh)",
		`install: build the board from the kit and (re)start its service; prints its address.
refresh: the same, only when it is installed (apply runs it on every sync).
status: says whether it is installed, and where (the default). remove: stop it and delete it.
It listens on BOARD_HOST, else this server's Tailscale IPv4, never on every address.
On GitLab (the squad's forge.json) the board reads with this server's glab.
Exit 1 usage, no squad or a refused forge.json, 3 Node.js, Tailscale or (on GitLab) glab missing,
4 the build failed (board unchanged).`,
		cli.BoardWeb)
	return root
}

// run is the command: args without the program name, its exit code returned.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	root := newRoot(stdin, stdout, stderr)
	root.SetArgs(args)
	if args == nil {
		root.SetArgs([]string{})
	}
	cmd, err := root.ExecuteC()
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	fmt.Fprintf(stderr, "squad: %s\n%s", err, cmd.UsageString())
	return 2
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
