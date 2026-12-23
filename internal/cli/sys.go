package cli

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/forge"
)

// Sys is what `squad apply`, `squad agents` and `squad update` reach outside the process: the
// environment, the programs they start (orca-ide, gh or glab through the forge helper, python3,
// bash, diff, board-web.sh, node, npx, systemctl, tailscale), the clock and HTTP. The tests give fakes; OS gives the real ones.
type Sys struct {
	Getenv func(string) string
	Run    forge.Runner
	Stdout io.Writer
	Stderr io.Writer
	Now    func() time.Time
	HTTP   *http.Client
	// API and Codeload are GitHub's API and archive hosts (update's download).
	API, Codeload string
	// Setenv sets a variable for the programs started next (board-web's XDG_RUNTIME_DIR); nil
	// sets nothing.
	Setenv func(key, value string) error
	// RunIn runs argv in a folder, its output to Stdout and Stderr (board-web's build); nil runs
	// the real program.
	RunIn func(dir string, argv []string) (int, error)
}

// OS is the real world.
func OS(stdout, stderr io.Writer) *Sys {
	return &Sys{
		Getenv:   os.Getenv,
		Run:      forge.Exec{},
		Stdout:   stdout,
		Stderr:   stderr,
		Now:      time.Now,
		HTTP:     &http.Client{Timeout: 10 * time.Minute},
		API:      "https://api.github.com",
		Codeload: "https://codeload.github.com",
		Setenv:   os.Setenv,
	}
}

// home is ${SQUAD_HOME:-$HOME/.squad}, as the scripts build it.
func (s *Sys) home() string {
	if h := s.Getenv("SQUAD_HOME"); h != "" {
		return h
	}
	return s.Getenv("HOME") + "/.squad"
}

// output runs argv: its stdout and its stderr apart, its exit code; err is set only when the
// program could not be started.
func (s *Sys) output(argv []string) (stdout, stderr []byte, rc int, err error) {
	var o, e bytes.Buffer
	rc, err = s.Run.Run(argv, nil, &o, &e)
	return o.Bytes(), e.Bytes(), rc, err
}

// notStarted is what bash prints on stderr for a command it could not start.
func notStarted(name string, err error) string {
	return name + ": " + forge.Strerror(err)
}

// head300 is `head -c 300 | tr '\n' ' '`.
func head300(b []byte) string {
	if len(b) > 300 {
		b = b[:300]
	}
	return strings.ReplaceAll(string(b), "\n", " ")
}

// chomp is what $(...) does to a command's output: every trailing newline goes.
func chomp(s string) string { return strings.TrimRight(s, "\n") }
