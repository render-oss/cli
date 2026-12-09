package renderapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	wfclient "github.com/render-oss/cli/pkg/client/workflows"
)

type WorkflowVersionResource struct {
	Resource[*wfclient.WorkflowVersion]
	CreateStatus int
	CreateBody   json.RawMessage
	GetBodies    map[string][]json.RawMessage
}

// NewWorkflow returns a Workflow with sensible defaults for any zero-value
// fields: a generated ID, a name, a region, and non-zero timestamps.
func NewWorkflow(w wfclient.Workflow) *wfclient.Workflow {
	if w.Id == "" {
		w.Id = testids.RandomWorkflowID()
	}
	if w.Name == "" {
		w.Name = "my-workflow"
	}
	if w.Region == "" {
		w.Region = "oregon"
	}
	now := time.Now()
	if w.CreatedAt.IsZero() {
		w.CreatedAt = now
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = now
	}
	return &w
}

// registerWorkflowRoutes wires GET /workflows and GET /workflows/{workflowId}
// on the shared mux. The list supports the ownerId and workflowID filters and
// returns every match on a single page.
func registerWorkflowRoutes(mux *http.ServeMux, s *Server, record func(*http.Request)) {
	mux.HandleFunc("POST /workflowversions", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		status := s.WorkflowVersions.CreateStatus
		if status == 0 {
			status = http.StatusCreated
		}
		if len(s.WorkflowVersions.CreateBody) == 0 {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(s.WorkflowVersions.CreateBody)
	})

	mux.HandleFunc("GET /workflowversions/{workflowVersionId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("workflowVersionId")
		bodies := s.WorkflowVersions.GetBodies[id]
		if len(bodies) > 0 {
			body := bodies[0]
			s.WorkflowVersions.GetBodies[id] = bodies[1:]
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(body)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("GET /workflowversions", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		result := make([]client.WorkflowVersionWithCursor, 0, len(s.WorkflowVersions.Instances))
		for i, version := range s.WorkflowVersions.Instances {
			result = append(result, client.WorkflowVersionWithCursor{
				Cursor:          client.Cursor(fmt.Sprintf("c%d", i)),
				WorkflowVersion: *version,
			})
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /workflows", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		var body client.CreateWorkflowJSONRequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		created := NewWorkflow(wfclient.Workflow{
			Name:              body.Name,
			OwnerId:           body.OwnerId,
			Region:            body.Region,
			RunCommand:        body.RunCommand,
			BuildConfig:       body.BuildConfig,
			AutoDeployTrigger: body.AutoDeployTrigger,
		})
		s.Workflows.Add(created)
		writeJSON(w, http.StatusCreated, created)
	})

	mux.HandleFunc("GET /workflows", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		ownerIDs := queryListValues(r, "ownerId")
		workflowIDs := queryListValues(r, "workflowID")
		result := make([]client.WorkflowWithCursor, 0, len(s.Workflows.Instances))
		for i, wf := range s.Workflows.Instances {
			if len(ownerIDs) > 0 && !slices.Contains(ownerIDs, wf.OwnerId) {
				continue
			}
			if len(workflowIDs) > 0 && !slices.Contains(workflowIDs, wf.Id) {
				continue
			}
			result = append(result, client.WorkflowWithCursor{
				Cursor:   client.Cursor(fmt.Sprintf("c%d", i)),
				Workflow: *wf,
			})
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("GET /workflows/{workflowId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("workflowId")
		for _, wf := range s.Workflows.Instances {
			if wf.Id == id {
				writeJSON(w, http.StatusOK, wf)
				return
			}
		}
		http.NotFound(w, r)
	})

}
