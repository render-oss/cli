package text

import (
	"fmt"
	"strings"

	"github.com/jedib0t/go-pretty/table"

	sandboxclient "github.com/render-oss/cli/pkg/client/sandboxes"
	"github.com/render-oss/cli/pkg/utils"
)

func SandboxTable(sandboxes []*sandboxclient.Sandbox) string {
	t := newTable()
	t.AppendHeader(table.Row{"ID", "Name", "Status", "Plan", "Region", "Network", "Allowed", "Age"})
	for _, s := range sandboxes {
		t.AppendRow(table.Row{
			s.Id,
			sandboxName(s),
			s.Status,
			s.Plan,
			s.Region,
			s.NetworkPolicy.Type,
			allowedDestinations(s.NetworkPolicy),
			utils.FormatDuration(s.CreatedAt),
		})
	}
	return FormatString(t.Render())
}

// sandboxName returns the sandbox's name, or "-" when it has none.
func sandboxName(s *sandboxclient.Sandbox) string {
	if s.Name == nil || *s.Name == "" {
		return "-"
	}
	return *s.Name
}

// allowedDestinations summarizes an allow-list policy's rules in a single
// line for easy readability.
func allowedDestinations(policy sandboxclient.SandboxNetworkPolicy) string {
	if policy.Rules == nil || len(*policy.Rules) == 0 {
		return "-"
	}
	rules := *policy.Rules
	if len(rules) == 1 {
		return rules[0].Domain
	}
	return fmt.Sprintf("%d domains", len(rules))
}

func SandboxPortTable(ports []sandboxclient.SandboxExposedPort) string {
	t := newTable()
	t.AppendHeader(table.Row{"Port", "URL"})
	for _, p := range ports {
		t.AppendRow(table.Row{p.Port, p.Url})
	}
	return FormatString(t.Render())
}

func SandboxPortDetail(p *sandboxclient.SandboxExposedPort) string {
	return FormatStringF("Port: %d\nURL:  %s", p.Port, p.Url)
}

// SandboxDetailWithPorts adds each exposed port and its URL to SandboxDetail.
func SandboxDetailWithPorts(sandbox *sandboxclient.Sandbox, ports []sandboxclient.SandboxExposedPort) string {
	out := SandboxDetail(sandbox)
	for i, p := range ports {
		label := "Ports:  "
		if i > 0 {
			label = "        "
		}
		out += FormatStringF("%s %d %s", label, p.Port, p.Url)
	}
	return out
}

func SandboxDetail(sandbox *sandboxclient.Sandbox) string {
	var lines []string
	lines = append(lines, fmt.Sprintf("ID:      %s", sandbox.Id))
	if sandbox.Name != nil && *sandbox.Name != "" {
		lines = append(lines, fmt.Sprintf("Name:    %s", *sandbox.Name))
	}
	lines = append(lines, fmt.Sprintf("Status:  %s", sandbox.Status))
	lines = append(lines, fmt.Sprintf("Plan:    %s", sandbox.Plan))
	lines = append(lines, fmt.Sprintf("Region:  %s", sandbox.Region))
	lines = append(lines, fmt.Sprintf("Network: %s", sandbox.NetworkPolicy.Type))
	if sandbox.NetworkPolicy.Rules != nil {
		for i, rule := range *sandbox.NetworkPolicy.Rules {
			label := "Allowed:"
			if i > 0 {
				label = "        "
			}
			lines = append(lines, fmt.Sprintf("%s %s", label, egressRuleString(rule)))
		}
	}

	if sandbox.SharedFilesystems != nil {
		for i, fs := range *sandbox.SharedFilesystems {
			label := "Shared FS:"
			if i > 0 {
				label = "          "
			}
			lines = append(lines, fmt.Sprintf("%s %s at %s", label, fs.Name, fs.MountPath))
		}
	}

	if sandbox.TimeoutSeconds == 0 {
		lines = append(lines, "Timeout: disabled")
	} else {
		lines = append(lines, fmt.Sprintf("Timeout: %ds", sandbox.TimeoutSeconds))
	}
	if sandbox.IdleTimeoutSeconds == 0 {
		lines = append(lines, "Idle timeout: disabled")
	} else {
		lines = append(lines, fmt.Sprintf("Idle timeout: %ds", sandbox.IdleTimeoutSeconds))
	}

	return FormatString(strings.Join(lines, "\n"))
}

// egressRuleString renders a rule as protocol://domain, matching how users
// think of an allowed destination.
func egressRuleString(rule sandboxclient.SandboxEgressRule) string {
	if rule.Protocol == nil {
		return rule.Domain
	}
	return fmt.Sprintf("%s://%s", *rule.Protocol, rule.Domain)
}

func SandboxTerminated(id string) string {
	return FormatStringF("Sandbox %s terminated", id)
}
