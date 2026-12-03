package skills

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// skills.yaml from before the rename lists Cursor; once Cursor is detected as
// Grok Build, `render skills list -o text|json|yaml` still reports it as found.
func TestNewListResultFindsSavedCursorAsGrokBuild(t *testing.T) {
	loaded := &LoadedState{
		State:         &SkillsState{Tools: []string{"Cursor", "Windsurf"}},
		DetectedTools: []Tool{{Name: "Grok Build", SkillsDir: "/home/me/.cursor/skills"}},
	}

	result := NewListResult(loaded, "")

	assert.Equal(t, []ListedTool{
		{Name: "Grok Build", SkillsDir: "/home/me/.cursor/skills", Detected: true},
		{Name: "Windsurf", Detected: false},
	}, result.Tools)
}
