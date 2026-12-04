package views

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/render-oss/cli/pkg/skills"
	renderstyle "github.com/render-oss/cli/pkg/style"
	"github.com/render-oss/cli/pkg/tui"
)

// ── List step state machine ─────────────────────────────────────────────────

type listStep int

const (
	listStepLoading listStep = iota
	listStepDone
)

// ── Messages ────────────────────────────────────────────────────────────────

type skillsListLoadedMsg struct {
	loaded *skills.LoadedState
}

// ── View ────────────────────────────────────────────────────────────────────

// SkillsListView displays installed skills and detected tools.
type SkillsListView struct {
	step listStep

	// Scope filter (Optional)
	scopeFilter skills.Scope

	// Rendered output
	output string

	// Sizing
	width  int
	height int
}

func NewSkillsListView(scopeFilter skills.Scope) *SkillsListView {
	return &SkillsListView{
		step:        listStepLoading,
		scopeFilter: scopeFilter,
	}
}

func (v *SkillsListView) Init() tea.Cmd {
	return v.loadCmd()
}

// ── Update ──────────────────────────────────────────────────────────────────

func (v *SkillsListView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tui.StackSizeMsg:
		v.width = msg.Width
		v.height = msg.Height
		return v, nil
	}

	switch v.step {
	case listStepLoading:
		return v.updateLoading(msg)
	case listStepDone:
		return v, nil
	}
	return v, nil
}

func (v *SkillsListView) updateLoading(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case skillsListLoadedMsg:
		v.output = RenderSkillsList(msg.loaded, v.scopeFilter)
		v.step = listStepDone
		return v, nil
	}
	return v, nil
}

// ── View ────────────────────────────────────────────────────────────────────

func (v *SkillsListView) View() string {
	if v.step == listStepDone {
		return v.output
	}
	return ""
}

// ── Commands ────────────────────────────────────────────────────────────────

func (v *SkillsListView) loadCmd() tea.Cmd {
	return func() tea.Msg {
		return tui.LoadingDataMsg{
			LoadingMsgTmpl: "%s Loading skills...",
			Cmd: tea.Sequence(
				func() tea.Msg {
					loaded, err := skills.LoadOrRebuildState()
					if err != nil {
						return tui.ErrorMsg{Err: err}
					}

					return skillsListLoadedMsg{loaded: loaded}
				},
				func() tea.Msg { return tui.DoneLoadingDataMsg{} },
			),
		}
	}
}

// ── Rendering ───────────────────────────────────────────────────────────────

// RenderSkillsList renders the installed skills at scope (all scopes when
// empty) and the tools they were installed to.
func RenderSkillsList(loaded *skills.LoadedState, scope skills.Scope) string {
	var sb strings.Builder
	state := loaded.State

	dim := lipgloss.NewStyle().Foreground(renderstyle.ColorDeprioritized)

	for _, w := range loaded.Warnings {
		fmt.Fprintf(&sb, "  %s %s\n", iconWarn(), w)
	}

	// No tools detected and no state.
	if len(loaded.DetectedTools) == 0 && (!state.HasSelections() || len(state.Skills) == 0) {
		fmt.Fprintf(&sb, "%s No supported AI coding tools detected\n", iconCross())
		return sb.String()
	}

	filteredSkills := state.SkillsInScope(scope)

	// No skills installed.
	if len(filteredSkills) == 0 {
		if scope != "" {
			fmt.Fprintf(&sb, "%s No Render skills installed at %s scope\n\n", iconInfo(), scope)
		} else {
			fmt.Fprintf(&sb, "%s No Render skills installed\n\n", iconInfo())
		}
		fmt.Fprintf(&sb, "  Run %s to get started.\n", renderstyle.Bold("render skills install"))
		return sb.String()
	}

	// ── Skills ──────────────────────────────────────────────────────────
	if scope != "" {
		fmt.Fprintf(&sb, "Installed skills (%s scope):\n\n", scope)
	} else {
		sb.WriteString("Installed skills:\n\n")
	}
	for _, sk := range filteredSkills {
		version := sk.Version
		if version == "" || version == "unknown" {
			version = "no version"
		}
		sl := scopeLabel(sk.EffectiveScope())
		fmt.Fprintf(&sb, "  %s %s  %s %s\n", iconCheck(), renderstyle.Bold(sk.Name), dim.Render(version), dim.Render("["+sl+"]"))
	}
	sb.WriteString("\n")

	// ── Tools ───────────────────────────────────────────────────────────
	detectedMap := make(map[string]skills.Tool, len(loaded.DetectedTools))
	for _, t := range loaded.DetectedTools {
		detectedMap[t.Name] = t
	}

	sb.WriteString("Tools:\n\n")
	for _, name := range state.Tools {
		if t, ok := detectedMap[name]; ok {
			fmt.Fprintf(&sb, "  %s %s  %s\n", iconCheck(), renderstyle.Bold(t.Name), dim.Render(skills.ShortenPath(t.SkillsDir)))
		} else {
			fmt.Fprintf(&sb, "  %s %s  %s\n", iconCross(), renderstyle.Bold(name), dim.Render("(not detected)"))
		}
	}
	sb.WriteString("\n")

	if state.InstalledAt != "" {
		fmt.Fprintf(&sb, "Last updated: %s\n", dim.Render(state.InstalledAt))
	}

	return sb.String()
}
