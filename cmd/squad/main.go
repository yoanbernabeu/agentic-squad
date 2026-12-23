// Command squad is the agentic-squad kit's tooling, one binary.
//
//	squad forge <verb> -R <repo> [args]   the forge helper (the port of squad/forge.py)
//
// The forge helper reads forge.json and keeps claim.lock and taken.json in its home: the folder
// named by SQUAD_HOME, or else the folder holding the binary.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

const usage = "usage: squad forge <verb> -R <repo> [args]"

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

func main() {
	if len(os.Args) < 2 || os.Args[1] != "forge" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	e := &forge.Env{
		Home:   home(),
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Run:    forge.Exec{},
		Now:    time.Now,
		Sleep:  time.Sleep,
	}
	os.Exit(cli.Forge(e, os.Args[2:]))
}
