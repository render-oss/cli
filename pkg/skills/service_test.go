package skills

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIntersectToolsByState(t *testing.T) {
	claude := Tool{Name: "Claude Code", SkillsDir: "/a"}

	t.Run("matches saved names", func(t *testing.T) {
		state := &SkillsState{Tools: []string{"Claude Code", "Windsurf"}}
		assert.Equal(t, []Tool{claude}, IntersectToolsByState([]Tool{claude}, state))
	})

	t.Run("Cursor matches Grok Build", func(t *testing.T) {
		grokBuild := Tool{Name: "Grok Build", SkillsDir: "/b"}
		state := &SkillsState{Tools: []string{"Cursor"}}
		assert.Equal(t, []Tool{grokBuild}, IntersectToolsByState([]Tool{claude, grokBuild}, state))
	})

	t.Run("both names match Grok Build once", func(t *testing.T) {
		grokBuild := Tool{Name: "Grok Build", SkillsDir: "/b"}
		state := &SkillsState{Tools: []string{"Cursor", "Grok Build"}}
		assert.Equal(t, []Tool{grokBuild}, IntersectToolsByState([]Tool{claude, grokBuild}, state))
	})

	t.Run("Grok Build matches Cursor", func(t *testing.T) {
		cursor := Tool{Name: "Cursor", SkillsDir: "/b"}
		state := &SkillsState{Tools: []string{"Grok Build"}}
		assert.Equal(t, []Tool{cursor}, IntersectToolsByState([]Tool{claude, cursor}, state))
	})
}

func TestSaveInstallStateReplacesCursorWithGrokBuild(t *testing.T) {
	dir := t.TempDir()
	origPath := defaultStatePath
	defaultStatePath = filepath.Join(dir, "skills.yaml")
	t.Cleanup(func() { defaultStatePath = origPath })

	require.NoError(t, (&SkillsState{Tools: []string{"Claude Code", "Cursor"}}).Save())

	SaveInstallStateWithScope(nil, []Tool{{Name: "Grok Build", SkillsDir: "/b"}}, dir, ScopeUser)

	loaded, err := LoadState()
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"Claude Code", "Grok Build"}, loaded.Tools)
}

func TestScopedTools(t *testing.T) {
	repoRoot := t.TempDir()
	tools := []Tool{
		{Name: "Claude Code", SkillsDir: "/home/me/.claude/skills"},
		{Name: "Grok Build", SkillsDir: "/home/me/.cursor/skills"},
	}

	assert.Equal(t, tools, ScopedTools(tools, ScopeUser, repoRoot))
	assert.Equal(t, []Tool{
		{Name: "Claude Code", SkillsDir: filepath.Join(repoRoot, ".claude", "skills")},
		{Name: "Grok Build", SkillsDir: filepath.Join(repoRoot, ".grok", "skills")},
	}, ScopedTools(tools, ScopeProject, repoRoot))
}
