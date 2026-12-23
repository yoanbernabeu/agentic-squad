package github_test

import (
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// The shared contract (internal/forge/forgetest/testdata/contract), every github case: argv and
// recorded gh answers in, the reference's exit code, output and calls out.
func TestContract(t *testing.T) { forgetest.Replay(t, "github", cli.Forge) }
