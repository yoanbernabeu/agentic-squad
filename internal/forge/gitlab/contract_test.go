package gitlab_test

import (
	"testing"

	"github.com/yoanbernabeu/agentic-squad/internal/cli"
	"github.com/yoanbernabeu/agentic-squad/internal/forge/forgetest"
)

// The shared contract (internal/forge/forgetest/testdata/contract), every gitlab case: argv and
// recorded glab answers in, the reference's exit code, output and calls out.
func TestContract(t *testing.T) { forgetest.Replay(t, "gitlab", cli.Forge) }
