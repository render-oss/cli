package text

import (
	"github.com/jedib0t/go-pretty/table"

	sharedfilesystemsclient "github.com/render-oss/cli/pkg/client/sharedfilesystems"
	"github.com/render-oss/cli/pkg/utils"
)

func SharedFilesystemTable(filesystems []*sharedfilesystemsclient.SharedFilesystem) string {
	t := newTable()
	t.AppendHeader(table.Row{"ID", "Name", "Region", "Age"})
	for _, fs := range filesystems {
		t.AppendRow(table.Row{
			fs.Id,
			fs.Name,
			fs.Region,
			utils.FormatDuration(fs.CreatedAt),
		})
	}
	return FormatString(t.Render())
}
