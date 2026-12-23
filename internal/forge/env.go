package forge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/yoanbernabeu/agentic-squad/internal/pyjson"
)

// Runner starts a forge command line tool (gh or glab). It is the one seam between the
// adapters and the outside world: the tests replace it with recorded answers.
type Runner interface {
	// Run runs argv to its end. stdin nil means /dev/null. err is set only when the command
	// could not be started; rc is then meaningless.
	Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (rc int, err error)
}

// Exec runs real processes.
type Exec struct{}

// Run implements Runner.
func (Exec) Run(argv []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil // Python's 128 - returncode
		}
		return exit.ExitCode(), nil
	}
	if err != nil {
		return 0, err
	}
	return 0, nil
}

// Strerror is the text Python gives for an OSError (e.strerror, or the type's name).
func Strerror(err error) string {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return "No such file or directory"
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.EACCES:
			return "Permission denied"
		case syscall.ENOEXEC:
			return "Exec format error"
		case syscall.EISDIR:
			return "Is a directory"
		case syscall.ENOTDIR:
			return "Not a directory"
		}
		s := errno.Error()
		return strings.ToUpper(s[:1]) + s[1:]
	}
	if errors.Is(err, exec.ErrDot) {
		return "Permission denied"
	}
	return "OSError"
}

// ErrType is Python's type(e).__name__ of an OSError.
func ErrType(err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch errno {
		case syscall.EACCES, syscall.EPERM:
			return "PermissionError"
		case syscall.EISDIR:
			return "IsADirectoryError"
		case syscall.ENOTDIR:
			return "NotADirectoryError"
		case syscall.ENOENT:
			return "FileNotFoundError"
		}
	}
	return "OSError"
}

// Env is one run of the helper: its home (the folder of forge.json, claim.lock and taken.json),
// its standard streams, the runner and the clock.
type Env struct {
	Home   string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Run    Runner
	Now    func() time.Time
	Sleep  func(time.Duration)
}

// Config is forge.json's path.
func (e *Env) Config() string { return filepath.Join(e.Home, "forge.json") }

// ClaimLock is claim.lock's path.
func (e *Env) ClaimLock() string { return filepath.Join(e.Home, "claim.lock") }

// Queue is taken.json's path.
func (e *Env) Queue() string { return filepath.Join(e.Home, "taken.json") }

// Errf writes one line (or more) on stderr.
func (e *Env) Errf(format string, a ...any) { fmt.Fprintf(e.Stderr, format, a...) }

// Outf writes on stdout.
func (e *Env) Outf(format string, a ...any) { fmt.Fprintf(e.Stdout, format, a...) }

// Output runs argv with stdout captured: its stdout, rc, and the start error.
func (e *Env) Output(argv []string, stdin io.Reader, stderr io.Writer) ([]byte, int, error) {
	var out bytes.Buffer
	rc, err := e.Run.Run(argv, stdin, &out, stderr)
	return out.Bytes(), rc, err
}

// ConfigError is a config error: exit 3, nothing is called.
type ConfigError struct{ Msg string }

func (e *ConfigError) Error() string { return e.Msg }

var gitlabURL = regexp.MustCompile(`^https://([A-Za-z0-9.-]+)(?::([1-9][0-9]{0,4}))?((?:/[A-Za-z0-9._~-]+)*)$`)

// GitLabURLOK says whether url is a GitLab instance url: https://<host>[:<port>][/<path>].
func GitLabURLOK(url any) bool {
	s, ok := url.(string)
	if !ok {
		return false
	}
	m := gitlabURL.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	if m[2] != "" {
		p, _ := strconv.Atoi(m[2])
		return p >= 1 && p <= 65535
	}
	return true
}

// Supported is the forge types forge.json may name.
var Supported = []string{"github", "gitlab"}

// LoadConfig reads forge.json: the forge's type and url. It never guesses.
func (e *Env) LoadConfig() (string, string, error) {
	path := e.Config()
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", "", &ConfigError{path + " not found: render the squad again (render.sh)"}
		}
		return "", "", &ConfigError{fmt.Sprintf("%s cannot be read (%s)", path, ErrType(err))}
	}
	v, err, ok := pyjson.LoadsBytes(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")))
	if !ok {
		return "", "", &ConfigError{fmt.Sprintf("%s cannot be read (UnicodeDecodeError)", path)}
	}
	if err != nil {
		return "", "", &ConfigError{path + " is not valid JSON"}
	}
	data, isObj := v.(*pyjson.Object)
	if !isObj {
		return "", "", &ConfigError{path + " must hold a JSON object"}
	}
	if !data.Has("type") {
		return "", "", &ConfigError{path + " has no type"}
	}
	kind, isStr := data.Get("type").(string)
	if !isStr || !contains(Supported, kind) {
		return "", "", &ConfigError{fmt.Sprintf("%s: unknown forge type %s; supported: %s", path,
			pyjson.DumpASCII(data.Get("type")), strings.Join(Supported, ", "))}
	}
	var extra []string
	for _, k := range data.Keys {
		if k != "type" && k != "url" {
			extra = append(extra, k)
		}
	}
	if len(extra) > 0 {
		sortStrings(extra)
		return "", "", &ConfigError{fmt.Sprintf("%s: unknown key %s", path, pyjson.DumpASCII(extra[0]))}
	}
	url := data.Get("url")
	if kind == "github" {
		if s, ok := url.(string); !ok || s != "https://github.com" {
			return "", "", &ConfigError{fmt.Sprintf("%s: url %s is not supported for %s; supported: https://github.com",
				path, pyjson.DumpASCII(url), kind)}
		}
	} else if !GitLabURLOK(url) {
		return "", "", &ConfigError{fmt.Sprintf("%s: url %s is not supported for %s; expected https://<host>[:<port>][/<path>], "+
			"with no trailing /, user, query or fragment", path, pyjson.DumpASCII(url), kind)}
	}
	return kind, url.(string), nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
