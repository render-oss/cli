package skills

// ListResult is the JSON/YAML contract for `render skills list`.
type ListResult struct {
	Skills      []ListedSkill `json:"skills"`
	Tools       []ListedTool  `json:"tools"`
	InstalledAt string        `json:"installedAt,omitempty"`
	Warnings    []string      `json:"warnings,omitempty"`
}

// ListedSkill is an installed Render skill.
type ListedSkill struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Scope   Scope  `json:"scope"`
}

// ListedTool is an AI coding tool that skills were installed to. Detected is
// false when the tool is recorded in state but is no longer on this machine.
type ListedTool struct {
	Name      string `json:"name"`
	Detected  bool   `json:"detected"`
	SkillsDir string `json:"skillsDir,omitempty"`
}

// NewListResult builds the list of installed skills and their tools from
// loaded state. A non-empty scope keeps only the skills installed at that scope.
func NewListResult(loaded *LoadedState, scope Scope) *ListResult {
	result := &ListResult{
		Skills:      []ListedSkill{},
		Tools:       []ListedTool{},
		InstalledAt: loaded.State.InstalledAt,
		Warnings:    loaded.Warnings,
	}

	for _, sk := range FilterSkillsByScope(loaded.State.Skills, scope) {
		version := sk.Version
		if version == "unknown" {
			version = ""
		}
		result.Skills = append(result.Skills, ListedSkill{
			Name:    sk.Name,
			Version: version,
			Scope:   sk.EffectiveScope(),
		})
	}

	detected := make(map[string]Tool, len(loaded.DetectedTools))
	for _, t := range loaded.DetectedTools {
		detected[t.Name] = t
	}
	for _, name := range loaded.State.Tools {
		t, ok := detected[name]
		result.Tools = append(result.Tools, ListedTool{
			Name:      name,
			Detected:  ok,
			SkillsDir: t.SkillsDir,
		})
	}

	return result
}

// FilterSkillsByScope returns the skills installed at scope, treating a skill
// with no recorded scope as user scope. An empty scope returns all skills.
func FilterSkillsByScope(installed []InstalledSkill, scope Scope) []InstalledSkill {
	if scope == "" {
		return installed
	}
	var filtered []InstalledSkill
	for _, sk := range installed {
		if sk.EffectiveScope() == scope {
			filtered = append(filtered, sk)
		}
	}
	return filtered
}
