package tui

import (
	"github.com/evertras/bubble-table/table"

	"github.com/render-oss/cli/pkg/resource"
)

func ColumnsForResources() []table.Column {
	return columnsForResources(false)
}

// ColumnsForResourcesWithStatus includes the API-reported status column.
func ColumnsForResourcesWithStatus() []table.Column {
	return columnsForResources(true)
}

func columnsForResources(includeStatus bool) []table.Column {
	columns := []table.Column{
		table.NewFlexColumn("Name", "Name", 8).WithFiltered(true),
		table.NewFlexColumn("Project", "Project", 4).WithFiltered(true),
		table.NewFlexColumn("Environment", "Environment", 4).WithFiltered(true),
		table.NewFlexColumn("Type", "Type", 3).WithFiltered(true),
	}
	if includeStatus {
		columns = append(columns, table.NewFlexColumn("Status", "Status", 3).WithFiltered(true))
	}
	return append(columns, table.NewColumn("ID", "ID", 30).WithFiltered(true))
}

func RowForResource(r resource.Resource) table.Row {
	return table.NewRow(table.RowData{
		"ID":          r.ID(),
		"Type":        r.Type(),
		"Project":     r.ProjectName(),
		"Environment": r.EnvironmentName(),
		"Name":        r.Name(),
		"Status":      resource.DisplayStatus(r),
		"resource":    r, // this will be hidden in the UI, but will be used to get the resource when selected
	})
}
