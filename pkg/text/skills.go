package text

import (
	"github.com/jedib0t/go-pretty/table"

	"github.com/render-oss/cli/pkg/skills"
)

// SkillTables renders installed skills and the tools they were installed to
// as two tables.
func SkillTables(r *skills.ListResult) string {
	skillTable := newTable()
	skillTable.AppendHeader(table.Row{"Name", "Version", "Scope"})
	for _, sk := range r.Skills {
		version := sk.Version
		if version == "" {
			version = "-"
		}
		skillTable.AppendRow(table.Row{sk.Name, version, sk.Scope})
	}

	toolTable := newTable()
	toolTable.AppendHeader(table.Row{"Tool", "Detected", "Skills Dir"})
	for _, t := range r.Tools {
		dir := t.SkillsDir
		if dir == "" {
			dir = "-"
		}
		toolTable.AppendRow(table.Row{t.Name, t.Detected, dir})
	}

	return FormatString(skillTable.Render() + "\n\n" + toolTable.Render())
}
