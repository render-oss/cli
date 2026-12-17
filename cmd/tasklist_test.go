package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/pkg/client"
	wfclient "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
)

func TestTaskListStructuredOutputIncludesEveryPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/tasks", r.URL.Path)
		assert.Equal(t, "wfv-123", r.URL.Query().Get("workflowVersionId"))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cursor") {
		case "":
			fmt.Fprint(w, `[{"cursor":"page-one","task":{"id":"tsk-first","name":"first"}}]`)
		case "page-one":
			fmt.Fprint(w, `[{"cursor":"page-two","task":{"id":"tsk-second","name":"second"}}]`)
		case "page-two":
			fmt.Fprint(w, `[]`)
		default:
			t.Errorf("unexpected cursor on %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	c, err := client.NewClientWithResponses(server.URL)
	require.NoError(t, err)
	cmd := NewTaskListCmd(dependencies.New(c))
	cmd.Flags().Bool("local", false, "")
	cmd.Flags().Int("port", defaultTaskAPIPort, "")
	cmd.SetArgs([]string{"wfv-123"})
	format := command.JSON
	cmd.SetContext(command.SetFormatInContext(context.Background(), &format))
	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	require.NoError(t, cmd.Execute())

	var result []wfclient.Task
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.Len(t, result, 2)
	assert.Equal(t, "tsk-first", result[0].Id)
	assert.Equal(t, "tsk-second", result[1].Id)
}
