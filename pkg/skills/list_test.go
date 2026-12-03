package skills

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFilterSkillsByScope(t *testing.T) {
	user := InstalledSkill{Name: "render-deploy", Scope: ScopeUser}
	legacy := InstalledSkill{Name: "render-debug"} // no scope recorded
	project := InstalledSkill{Name: "render-monitor", Scope: ScopeProject}
	installed := []InstalledSkill{user, legacy, project}

	t.Run("empty scope returns all", func(t *testing.T) {
		assert.Equal(t, installed, FilterSkillsByScope(installed, ""))
	})

	t.Run("user scope includes skills with no recorded scope", func(t *testing.T) {
		assert.Equal(t, []InstalledSkill{user, legacy}, FilterSkillsByScope(installed, ScopeUser))
	})

	t.Run("project scope", func(t *testing.T) {
		assert.Equal(t, []InstalledSkill{project}, FilterSkillsByScope(installed, ScopeProject))
	})

	t.Run("no match", func(t *testing.T) {
		assert.Empty(t, FilterSkillsByScope([]InstalledSkill{user}, ScopeProject))
	})
}
