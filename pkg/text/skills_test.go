package text_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/render-oss/cli/pkg/skills"
	"github.com/render-oss/cli/pkg/text"
)

func TestSkillTables_ContainsHeadersAndRows(t *testing.T) {
	out := text.SkillTables(&skills.ListResult{
		Skills: []skills.ListedSkill{{Name: "render-deploy", Version: "1.2.0", Scope: skills.ScopeProject}},
		Tools:  []skills.ListedTool{{Name: "Claude Code", Detected: true, SkillsDir: "/home/u/.claude/skills"}},
	})
	for _, want := range []string{"NAME", "VERSION", "SCOPE", "TOOL", "DETECTED", "SKILLS DIR",
		"render-deploy", "1.2.0", "project", "Claude Code", "true", "/home/u/.claude/skills"} {
		assert.True(t, strings.Contains(out, want), "expected %q in output:\n%s", want, out)
	}
}

func TestSkillTables_EmptyCellsShowDash(t *testing.T) {
	out := text.SkillTables(&skills.ListResult{
		Skills: []skills.ListedSkill{{Name: "render-debug", Scope: skills.ScopeUser}},
		Tools:  []skills.ListedTool{{Name: "Cursor"}},
	})
	assert.True(t, strings.Contains(out, "false"), "undetected tool should render as false:\n%s", out)
	assert.Equal(t, 2, strings.Count(out, " - "), "missing version and skills dir should render as -:\n%s", out)
}
