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
// Each command runs with no arguments and again with placeholder arguments,
// so a push that comes after argument checks is also reached.
func TestEveryCommandRunsWithoutTTY(t *testing.T) {
	// Placeholder arguments name files such as <event-file>; keep them out
	// of the repo.
	t.Chdir(t.TempDir())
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
			cmdArgs := strings.Fields(path)[1:]
			runWithoutTTY(t, path, cmdArgs)
			if placeholders := placeholderArgs(c.Use); len(placeholders) > 0 {
				runWithoutTTY(t, path+" "+strings.Join(placeholders, " "), append(cmdArgs, placeholders...))
			}
		})
	}
}

func runWithoutTTY(t *testing.T, label string, args []string) {
	t.Helper()
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(append(args, "-o", "json"))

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
			t.Fatalf("%s -o json panicked: %s", label, p)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%s -o json did not return", label)
	}
}

// placeholderArgs turns the positional arguments in a Use line, such as
// "cancel <serviceID> [deployID]", into ["serviceID", "deployID"]. Flags and
// anything after "--" are left out.
func placeholderArgs(use string) []string {
	var args []string
	for _, field := range strings.Fields(use)[1:] {
		if field == "--" {
			break
		}
		name := strings.Trim(field, "<>[]")
		if strings.HasPrefix(name, "-") {
			continue
		}
		args = append(args, strings.TrimSuffix(name, "..."))
	}
	return args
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
