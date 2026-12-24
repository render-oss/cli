package resource

import (
	"testing"

	"github.com/render-oss/cli/pkg/client"
	"github.com/render-oss/cli/pkg/keyvalue"
	"github.com/render-oss/cli/pkg/postgres"
	"github.com/render-oss/cli/pkg/service"
	"github.com/render-oss/cli/pkg/workflow"
	"github.com/stretchr/testify/assert"
)

func TestDisplayStatus(t *testing.T) {
	tests := []struct {
		name     string
		resource Resource
		want     string
	}{
		{"suspended service", &service.Model{Service: &client.Service{Suspended: client.ServiceSuspendedSuspended}}, "suspended"},
		{"not suspended service", &service.Model{Service: &client.Service{Suspended: client.ServiceSuspendedNotSuspended}}, "not suspended"},
		{"available Postgres", &postgres.Model{Postgres: &client.Postgres{Status: client.DatabaseStatusAvailable}}, "available"},
		{"Key Value maintenance", &keyvalue.Model{KeyValue: &client.KeyValue{Status: client.DatabaseStatusMaintenanceInProgress}}, "maintenance in progress"},
		{"missing status", &service.Model{Service: &client.Service{}}, "-"},
		{"workflow without status", &workflow.Model{}, "-"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, DisplayStatus(tc.resource))
		})
	}
}
