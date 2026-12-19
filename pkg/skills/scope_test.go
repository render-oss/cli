package skills

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScopeIsValid(t *testing.T) {
	tests := []struct {
		scope Scope
		want  bool
	}{
		{ScopeUser, true},
		{ScopeProject, true},
		{Scope("invalid"), false},
		{Scope(""), false},
	}

	for _, tt := range tests {
		t.Run(string(tt.scope), func(t *testing.T) {
			if got := tt.scope.IsValid(); got != tt.want {
				t.Errorf("Scope(%q).IsValid() = %v, want %v", tt.scope, got, tt.want)
			}
		})
	}
}

func TestParseScope(t *testing.T) {
	tests := []struct {
		input   string
		want    Scope
		wantErr bool
	}{
		{"user", ScopeUser, false},
		{"USER", ScopeUser, false},
		{"User", ScopeUser, false},
		{"project", ScopeProject, false},
		{"PROJECT", ScopeProject, false},
		{"invalid", "", true},
		{"", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseScope(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParseScope(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ParseScope(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestGetToolConfig(t *testing.T) {
	tests := []struct {
		name     string
		toolName string
		wantOK   bool
	}{
		{"Claude Code exists", "Claude Code", true},
		{"Cursor exists", "Cursor", true},
		{"Grok Build exists", "Grok Build", true},
		{"Unknown tool", "Unknown Tool", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := GetToolConfig(tt.toolName)
			if ok != tt.wantOK {
				t.Errorf("GetToolConfig(%q) ok = %v, want %v", tt.toolName, ok, tt.wantOK)
			}
		})
	}
}

func TestGetScopedSkillsDir(t *testing.T) {
	tool := Tool{
		Name:      "Claude Code",
		SkillsDir: "/home/user/.claude/skills",
	}
	repoRoot := t.TempDir()

	// User scope should return the tool's existing skills dir
	userDir := GetScopedSkillsDir(tool, ScopeUser, repoRoot)
	if userDir != tool.SkillsDir {
		t.Errorf("GetScopedSkillsDir(user) = %q, want %q", userDir, tool.SkillsDir)
	}

	// Project scope should return a path under the repo root
	projectDir := GetScopedSkillsDir(tool, ScopeProject, repoRoot)
	expected := filepath.Join(repoRoot, ".claude", "skills")
	if projectDir != expected {
		t.Errorf("GetScopedSkillsDir(project) = %q, want %q", projectDir, expected)
	}
}

func TestGetScopedSkillsDirGrokBuildProject(t *testing.T) {
	grokBuild := Tool{Name: "Grok Build", SkillsDir: "/home/user/.cursor/skills"}

	tests := []struct {
		name  string
		dirs  []string // directories to create in the repository
		files []string // files to create in the repository
		want  string   // skills directory, relative to the repository root
	}{
		{name: "no .cursor uses .grok", want: ".grok/skills"},
		{name: "existing .cursor stays in use", dirs: []string{".cursor"}, want: ".cursor/skills"},
		{
			name:  "Render skills already in .grok stay there",
			dirs:  []string{".cursor"},
			files: []string{".grok/skills/render-deploy/SKILL.md"},
			want:  ".grok/skills",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repoRoot := t.TempDir()
			for _, dir := range tt.dirs {
				require.NoError(t, os.MkdirAll(filepath.Join(repoRoot, dir), 0o755))
			}
			for _, file := range tt.files {
				path := filepath.Join(repoRoot, filepath.FromSlash(file))
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte("---\nname: render-deploy\n---\n"), 0o644))
			}

			got := GetScopedSkillsDir(grokBuild, ScopeProject, repoRoot)

			assert.Equal(t, filepath.Join(repoRoot, filepath.FromSlash(tt.want)), got)
		})
	}
}
