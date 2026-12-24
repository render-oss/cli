package tui

import (
	"testing"

	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/service"
	"github.com/stretchr/testify/assert"
)

func TestRowForResourceIncludesStatus(t *testing.T) {
	svc := &service.Model{Service: &client.Service{
		Id:        "srv-test",
		Name:      "web",
		Suspended: client.ServiceSuspendedSuspended,
		Type:      client.WebService,
	}}
	row := RowForResource(svc)
	assert.Equal(t, "suspended", row.Data["Status"])
	assert.Equal(t, svc, row.Data["resource"])
	columns := ColumnsForResourcesWithStatus()
	assert.Len(t, columns, len(ColumnsForResources())+1)
	assert.Equal(t, "Status", columns[len(columns)-2].Key())
	for _, col := range ColumnsForResources() {
		assert.NotEqual(t, "Status", col.Key())
	}
}
