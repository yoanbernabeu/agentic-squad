// Command squad is the agentic-squad kit's tooling, one binary.
//
//	squad forge <verb> -R <repo> [args]   the forge helper (the port of squad/forge.py)
//	squad version                         the kit version the binary was built for
//
// The forge helper reads forge.json and keeps claim.lock and taken.json in its home: the folder
// named by SQUAD_HOME, or else the folder holding the binary.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// version is the kit release the binary was built from, set at build time by the release
// workflow (-ldflags "-X main.version=vX.Y.Z"); "dev" for a local build.
var version = "dev"

const usage = "usage: squad forge <verb> -R <repo> [args]\n       squad version"

func home() string {
	if h := os.Getenv("SQUAD_HOME"); h != "" {
		if abs, err := filepath.Abs(h); err == nil {
			return abs
		}
		return h
	}
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe)
}

// run is the command: args without the program name, its exit code returned.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		fmt.Fprintln(stdout, version)
		return 0
	}
	if len(args) < 1 || args[0] != "forge" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	e := &forge.Env{
		Home:   home(),
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
		Run:    forge.Exec{},
		Now:    time.Now,
		Sleep:  time.Sleep,
	}
	return cli.Forge(e, args[1:])
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
