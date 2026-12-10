package cmd

import (
	"testing"

	"github.com/stretchr/testify/require"

	renderapi "github.com/render-oss/cli/internal/fakes/renderapi"
)

func TestBlueprintHelp(t *testing.T) {
	t.Run("early access help hides blueprints", func(t *testing.T) {
		server := renderapi.NewServer(t)

		result, output := executeBlueprintCommand(t, server, []string{"ea", "--help"})

		require.Equal(t, 0, result.ExitCode)
		require.NotRegexp(t, `(?m)^[ \t]+blueprints[ \t]+`, output.Stdout)
		require.Empty(t, server.Requests)
	})

	t.Run("ea blueprints help lists its subcommands", func(t *testing.T) {
		server := renderapi.NewServer(t)

		result, output := executeBlueprintCommand(t, server, []string{"ea", "blueprints", "--help"})

		require.Zero(t, result.ExitCode, output.Stderr)
		for _, name := range []string{"list", "create", "update", "plan", "approve"} {
			require.Regexp(t, `(?m)^[ \t]+`+name+`[ \t]+`, output.Stdout)
		}
		require.Empty(t, server.Requests)
	})

	t.Run("blueprints help identifies public alpha commands", func(t *testing.T) {
		server := renderapi.NewServer(t)

		result, output := executeBlueprintCommand(t, server, []string{"blueprints", "--help"})

		require.Equal(t, 0, result.ExitCode)
		require.Regexp(t, `(?m)^[ \t]+validate[ \t]+`, output.Stdout)
		for _, name := range []string{"list", "create", "update", "plan", "approve"} {
			require.Regexp(t, `(?m)^[ \t]+`+name+`[ \t]+.*\(public alpha\)`, output.Stdout)
		}
		require.Empty(t, server.Requests)
	})
}
