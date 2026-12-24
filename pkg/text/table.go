package text

import (
	"github.com/jedib0t/go-pretty/table"

	"github.com/render-oss/cli/pkg/client"
	clientjob "github.com/render-oss/cli/pkg/client/jobs"
	wfclient "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/deploy"
	"github.com/render-oss/cli/pkg/flowrun"
	"github.com/render-oss/cli/pkg/resource"
	"github.com/render-oss/cli/pkg/task"
	"github.com/render-oss/cli/pkg/taskrun"
	"github.com/render-oss/cli/pkg/utils"
	"github.com/render-oss/cli/pkg/version"
)

func ResourceTable(v []resource.Resource) string {
	return resourceTable(v, false)
}

// ResourceTableWithStatus includes the reported resource status when available.
func ResourceTableWithStatus(v []resource.Resource) string {
	return resourceTable(v, true)
}

func resourceTable(v []resource.Resource, includeStatus bool) string {
	t := newTable()
	header := table.Row{"Name", "Project", "Environment", "Type"}
	if includeStatus {
		header = append(header, "Status")
	}
	t.AppendHeader(append(header, "ID"))
	for _, r := range v {
		row := table.Row{r.Name(), r.ProjectName(), r.EnvironmentName(), r.Type()}
		if includeStatus {
			row = append(row, resource.DisplayStatus(r))
		}
		t.AppendRow(append(row, r.ID()))
	}
	return FormatString(t.Render())
}

func JobTable(v []*clientjob.Job) string {
	t := newTable()
	t.Style().Options.DrawBorder = false
	t.AppendHeader(table.Row{"Command", "Started", "Finished", "Plan", "ID"})
	for _, r := range v {
		t.AppendRow(table.Row{r.StartCommand, r.StartedAt, r.FinishedAt, r.PlanId, r.Id})
	}
	return FormatString(t.Render())
}

func DeployTable(v []*client.Deploy) string {
	t := newTable()
	t.AppendHeader(toRow(deploy.Header()))
	for _, r := range v {
		t.AppendRow(toRow(deploy.Row(r)))
	}
	return FormatString(t.Render())
}

func ProjectTable(v []*client.Project) string {
	t := newTable()
	t.AppendHeader(table.Row{"Name", "ID"})
	for _, r := range v {
		t.AppendRow(table.Row{r.Name, r.Id})
	}
	return FormatString(t.Render())
}

func EnvironmentTable(v []*client.Environment) string {
	t := newTable()
	t.AppendHeader(table.Row{"Name", "Protected", "ID"})
	for _, r := range v {
		t.AppendRow(table.Row{r.Name, r.ProtectedStatus, r.Id})
	}
	return FormatString(t.Render())
}

func InstanceTable(v []*client.ServiceInstance) string {
	t := newTable()
	t.AppendHeader(table.Row{"ID", "Age"})
	for _, r := range v {
		age := utils.FormatDuration(r.CreatedAt)
		t.AppendRow(table.Row{r.Id, age})
	}
	return FormatString(t.Render())
}

func VersionTable(v []*wfclient.WorkflowVersion) string {
	t := newTable()
	t.AppendHeader(toRow(version.Header()))
	for _, r := range v {
		t.AppendRow(toRow(version.Row(r)))
	}
	return FormatString(t.Render())
}

func TaskTable(v []*wfclient.Task) string {
	t := newTable()
	t.AppendHeader(toRow(task.Header()))
	for _, r := range v {
		t.AppendRow(toRow(task.Row(r)))
	}
	return FormatString(t.Render())
}

func TaskRunTable(v []*wfclient.TaskRun) string {
	t := newTable()
	t.AppendHeader(toRow(taskrun.Header()))
	for _, r := range v {
		t.AppendRow(toRow(taskrun.Row(r)))
	}
	return FormatString(t.Render())
}

func FlowTable(v []*wfclient.Flow) string {
	t := newTable()
	t.AppendHeader(toRow(flowrun.FlowHeader()))
	for _, r := range v {
		t.AppendRow(toRow(flowrun.FlowRow(r)))
	}
	return FormatString(t.Render())
}

func FlowRunTable(v []*wfclient.FlowRun) string {
	t := newTable()
	t.AppendHeader(toRow(flowrun.RunHeader()))
	for _, r := range v {
		t.AppendRow(toRow(flowrun.RunRow(r)))
	}
	return FormatString(t.Render())
}

func FlowRunStepTable(v []*wfclient.FlowRunStep) string {
	t := newTable()
	t.AppendHeader(toRow(flowrun.StepHeader()))
	for _, r := range v {
		t.AppendRow(toRow(flowrun.StepRow(r)))
	}
	return FormatString(t.Render())
}

func WorkspaceTable(v []*client.Owner) string {
	t := newTable()
	t.AppendHeader(table.Row{"Name", "Email", "ID"})
	for _, o := range v {
		t.AppendRow(table.Row{o.Name, o.Email, o.Id})
	}
	return FormatString(t.Render())
}

func newTable() table.Writer {
	t := table.NewWriter()
	t.Style().Options.DrawBorder = false
	t.Style().Options.SeparateColumns = false
	t.Style().Options.SeparateHeader = false
	t.Style().Box.PaddingRight = "    "
	t.Style().Box.PaddingLeft = ""
	return t
}

func toRow(r []string) table.Row {
	row := table.Row{}
	for _, r := range r {
		row = append(row, r)
	}

	return row
}
