package flowrun

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/render-oss/cli/pkg/client"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
)

func TestStartFlowRunNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"not found"}`))
	}))
	defer server.Close()

	c, err := client.NewClientWithResponses(server.URL)
	require.NoError(t, err)

	_, err = NewRepo(c).StartFlowRun(context.Background(), workflows.StartFlowRun{Flow: "My Workflow/my-flow"})
	require.EqualError(t, err, `flow "My Workflow/my-flow" not found (received response code 404: not found)`)
	var notFound *NotFoundError
	require.ErrorAs(t, err, &notFound)
	require.Equal(t, "My Workflow/my-flow", notFound.Flow)
	require.EqualError(t, errors.Unwrap(err), "received response code 404: not found")
}

func TestListFlowsForManifest(t *testing.T) {
	tests := map[string]struct {
		omitLimit  bool
		status     int
		body       string
		wantCursor client.Cursor
		wantLen    int
		wantError  string
	}{
		"default limit full without cursor": {omitLimit: true, status: http.StatusOK, body: "[" + strings.Repeat(`{"flow":{}},`, 99) + `{"flow":{}}]`, wantError: "omitted the continuation cursor"},
		"empty array":                       {status: http.StatusOK, body: `[]`},
		"null":                              {status: http.StatusOK, body: `null`, wantError: "unexpected flow list response"},
		"no content":                        {status: http.StatusNoContent, wantError: "unexpected flow list response"},
		"full without cursor":               {status: http.StatusOK, body: `[{"flow":{"id":"flw-1","name":"one"}}]`, wantError: "omitted the continuation cursor"},
		"full with cursor":                  {status: http.StatusOK, body: `[{"flow":{"id":"flw-1","name":"one"},"cursor":"c1"}]`, wantCursor: "c1", wantLen: 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			params := &client.ListFlowsParams{}
			wantLimit := "100"
			if !test.omitLimit {
				params.Limit = new(1)
				wantLimit = "1"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, wantLimit, r.URL.Query().Get("limit"))
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			c, err := client.NewClientWithResponses(server.URL)
			require.NoError(t, err)

			cursor, flows, err := NewRepo(c).ListFlowsForManifest(context.Background(), params)

			if test.wantError != "" {
				require.ErrorContains(t, err, test.wantError)
				return
			}
			require.NoError(t, err)
			require.Equal(t, test.wantCursor, cursor)
			require.Len(t, flows, test.wantLen)
			require.NotNil(t, flows)
		})
	}
}
