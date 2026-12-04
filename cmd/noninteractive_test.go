package cmd

import (
	"bytes"
	"context"
	"fmt"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/internal/fakes/renderapi"
)

// Commands whose non-interactive path reaches outside the test sandbox.
var skipWithoutTTY = map[string]string{
	"render docs":           "opens a browser",
	"render skills install": "clones the skills repo from GitHub",
}

// The TUI stack is only in the context in interactive mode, so a command
// that pushes a view without checking command.IsInteractive panics under
// -o, a pipe, CI or an agent. Errors such as a missing argument are fine.
func TestEveryCommandRunsWithoutTTY(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := renderapi.NewServer(t)
	t.Setenv("RENDER_HOST", server.URL())
	t.Setenv("RENDER_API_KEY", "test-api-key")
	t.Setenv("RENDER_CLI_CONFIG_PATH", newTestConfigPath(t))
	_, err := setupCommands()
	require.NoError(t, err)
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})

	for _, c := range runnableCommands(rootCmd) {
		path := c.CommandPath()
		t.Run(path, func(t *testing.T) {
			if reason, ok := skipWithoutTTY[path]; ok {
				t.Skip(reason)
			}
			var out bytes.Buffer
			rootCmd.SetOut(&out)
			rootCmd.SetErr(&out)
			rootCmd.SetArgs(append(strings.Fields(path)[1:], "-o", "json"))

			done := make(chan string, 1)
			go func() {
				defer func() {
					if r := recover(); r != nil {
						done <- fmt.Sprintf("panic: %v\n%s", r, debug.Stack())
					}
				}()
				_ = rootCmd.ExecuteContext(context.Background())
				done <- ""
			}()
			select {
			case p := <-done:
				if p != "" {
					t.Fatalf("%s -o json panicked: %s", path, p)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("%s -o json did not return", path)
			}
		})
	}
}

func runnableCommands(c *cobra.Command) []*cobra.Command {
	var out []*cobra.Command
	if c.Runnable() {
		out = append(out, c)
	}
	for _, child := range c.Commands() {
		out = append(out, runnableCommands(child)...)
	}
	return out
}
