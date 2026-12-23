// Command squad is the agentic-squad kit's tooling, one binary.
//
//	squad forge <verb> -R <repo> [args]   the forge helper (the port of squad/forge.py)
//	squad render [<repo-clone>]           render the squad into its home (squad/render.sh)
//	squad render --project <clone> ...    render.py's modes: --out, --print-home, --claim, --print-agents
//	squad version                         the kit version the binary was built for
//
// The forge helper reads forge.json and keeps claim.lock and taken.json in its home: the folder
// named by SQUAD_HOME, or else the folder holding the binary. `squad render` renders from the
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

func home() string {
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
