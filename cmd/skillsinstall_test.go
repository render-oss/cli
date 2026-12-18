package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/pkg/skills"
)

func TestFormatInstallResult(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	repoRoot := t.TempDir()
	t.Chdir(repoRoot)

	twoSkills := []skills.SkillInfo{{Name: "render-deploy"}, {Name: "render-debug"}}
	userDir := filepath.Join(home, ".cursor", "skills")
	projectDir := filepath.Join(repoRoot, ".grok", "skills")
	shortUserDir := "~/.cursor/skills"
	if runtime.GOOS == "windows" {
		shortUserDir = userDir // ShortenPath leaves Windows paths unchanged
	}

	tests := []struct {
		name   string
		result skills.InstallResult
		scope  skills.Scope
		want   string
	}{
		{
			name:   "one tool, user scope",
			result: skills.InstallResult{Skills: twoSkills, Tools: []skills.Tool{{Name: "Grok Build", SkillsDir: userDir}}},
			scope:  skills.ScopeUser,
			want:   "Installed 2 skill(s) to " + shortUserDir + "\n",
		},
		{
			name:   "one tool, project scope",
			result: skills.InstallResult{Skills: twoSkills, Tools: []skills.Tool{{Name: "Grok Build", SkillsDir: projectDir}}},
			scope:  skills.ScopeProject,
			want:   "Installed 2 skill(s) to " + filepath.Join(".grok", "skills") + "\n",
		},
		{
			name:   "dry run",
			result: skills.InstallResult{Skills: twoSkills, Tools: []skills.Tool{{Name: "Grok Build", SkillsDir: projectDir}}, DryRun: true},
			scope:  skills.ScopeProject,
			want:   "Would install 2 skill(s) to " + filepath.Join(".grok", "skills") + "\n",
		},
		{
			name: "several tools",
			result: skills.InstallResult{Skills: twoSkills, Tools: []skills.Tool{
				{Name: "Claude Code", SkillsDir: filepath.Join(home, ".claude", "skills")},
				{Name: "Grok Build", SkillsDir: userDir},
			}},
			scope: skills.ScopeUser,
			want:  "Installed 2 skill(s) to 2 tool(s)\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, formatInstallResult(&tt.result, tt.scope))
		})
	}
}

// The repository root comes from git with symlinks resolved, so a current
// directory reached through a symlink must be resolved too.
func TestFormatInstallResult_SymlinkedWorkingDirectory(t *testing.T) {
	repoRoot, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(repoRoot, "sub"), 0o755))
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repoRoot, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Chdir(filepath.Join(link, "sub"))

	result := skills.InstallResult{
		Skills: []skills.SkillInfo{{Name: "render-deploy"}},
		Tools:  []skills.Tool{{Name: "Grok Build", SkillsDir: filepath.Join(repoRoot, ".grok", "skills")}},
	}

	got := formatInstallResult(&result, skills.ScopeProject)

	assert.Equal(t, "Installed 1 skill(s) to "+filepath.Join("..", ".grok", "skills")+"\n", got)
}
