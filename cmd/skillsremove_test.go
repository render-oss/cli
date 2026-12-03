package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Regression test for https://github.com/render-oss/cli/issues/79: without
// --all or --skill, `render skills remove` pushed its TUI view, and outside
// interactive mode there is no stack to push onto.
func TestSkillsRemove_NonInteractiveRequiresAllOrSkill(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "no TTY", args: nil},
		{name: "text", args: []string{"-o", "text"}},
		{name: "json", args: []string{"-o", "json"}},
		{name: "tool and scope", args: []string{"--confirm", "--tool", "grok", "--scope", "project", "-o", "text"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := executeSkillsCommand(t, newSkillsRemoveCmd(), tc.args...)

			assert.EqualError(t, err, "--all or --skill is required in non-interactive mode")
		})
	}
}
