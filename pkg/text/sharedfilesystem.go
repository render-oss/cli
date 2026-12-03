package text

import (
	"fmt"
	"strings"
	"time"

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

func SharedFilesystemDetail(fs *sharedfilesystemsclient.SharedFilesystem) string {
	lines := []string{
		fmt.Sprintf("ID:      %s", fs.Id),
		fmt.Sprintf("Name:    %s", fs.Name),
		fmt.Sprintf("Region:  %s", fs.Region),
		fmt.Sprintf("Created: %s", fs.CreatedAt.UTC().Format(time.RFC3339)),
	}
	return FormatString(strings.Join(lines, "\n"))
}
