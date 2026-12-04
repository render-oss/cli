package renderapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/render-oss/cli/internal/testids"
	"github.com/render-oss/cli/pkg/client"
	bptypes "github.com/render-oss/cli/pkg/client/blueprints"
	"github.com/render-oss/cli/pkg/pointers"
)

// BlueprintResource holds created Blueprints and queued create/update/approve/plan/validation responses.
type BlueprintResource struct {
	Resource[*bptypes.Blueprint]
	createResponses     []blueprintCreateResponse
	updateErrors        []blueprintUpdateError
	approveResponses    []blueprintApproveResponse
	planResponses       []blueprintPlanResponse
	validationResponses []blueprintValidationResponse
}

type blueprintApproveResponse struct {
	result  *bptypes.ApprovedSync
	status  int
	message string
}

type blueprintPlanResponse struct {
	result  *bptypes.CreateBlueprintSyncResponse
	status  int
	message string
}

type blueprintUpdateError struct {
	status  int
	message string
}

type blueprintCreateResponse struct {
	result  *bptypes.CreateBlueprintResponse
	status  int
	message string
}

type blueprintValidationResponse struct {
	result      *bptypes.ValidateBlueprintResponse
	contentType string
	body        []byte
}

// NewBlueprint returns a Blueprint with defaults for empty string fields.
// AutoSync is preserved, including an explicit false.
func NewBlueprint(b bptypes.Blueprint) *bptypes.Blueprint {
	if b.Id == "" {
		b.Id = testids.RandomBlueprintID()
	}
	if b.Name == "" {
		b.Name = "My Blueprint"
	}
	if b.Repo == "" {
		b.Repo = "https://github.com/example/app"
	}
	if b.Branch == "" {
		b.Branch = "main"
	}
	if b.Path == "" {
		b.Path = "render.yaml"
	}
	if b.Status == "" {
		b.Status = bptypes.StatusCreated
	}
	return &b
}

// RespondWithBodyForCreate queues the response body for the next Create Blueprint request.
// The server returns it as JSON with HTTP 201 Created and saves a new blueprint in Instances,
// including when planning failed. Planning is fixture-driven, not simulated.
// Queued responses override request validation after JSON decoding.
func (r *BlueprintResource) RespondWithBodyForCreate(result bptypes.CreateBlueprintResponse) {
	r.createResponses = append(r.createResponses, blueprintCreateResponse{result: &result})
}

// RespondWithErrorForCreate queues an HTTP error without creating a Blueprint.
// Queued responses override request validation after JSON decoding.
func (r *BlueprintResource) RespondWithErrorForCreate(status int, message string) {
	r.createResponses = append(r.createResponses, blueprintCreateResponse{status: status, message: message})
}

// RespondWithErrorForUpdate queues an HTTP error for the next Update Blueprint
// request, without updating the Blueprint.
func (r *BlueprintResource) RespondWithErrorForUpdate(status int, message string) {
	r.updateErrors = append(r.updateErrors, blueprintUpdateError{status: status, message: message})
}

// RespondWithBodyForApprove queues the response body for the next Approve Blueprint request.
// The server returns it as JSON with HTTP 200 OK, whether or not the Blueprint exists.
func (r *BlueprintResource) RespondWithBodyForApprove(result bptypes.ApprovedSync) {
	r.approveResponses = append(r.approveResponses, blueprintApproveResponse{result: &result})
}

// RespondWithErrorForApprove queues an HTTP error for the next Approve Blueprint request.
func (r *BlueprintResource) RespondWithErrorForApprove(status int, message string) {
	r.approveResponses = append(r.approveResponses, blueprintApproveResponse{status: status, message: message})
}

// RespondWithBodyForPlan queues the response body for the next Plan Blueprint
// sync request, whether or not the Blueprint exists. The server returns it as
// JSON with HTTP 201 Created when it includes a sync, and HTTP 200 OK otherwise.
func (r *BlueprintResource) RespondWithBodyForPlan(result bptypes.CreateBlueprintSyncResponse) {
	r.planResponses = append(r.planResponses, blueprintPlanResponse{result: &result})
}

// RespondWithErrorForPlan queues an HTTP error for the next Plan Blueprint sync request.
func (r *BlueprintResource) RespondWithErrorForPlan(status int, message string) {
	r.planResponses = append(r.planResponses, blueprintPlanResponse{status: status, message: message})
}

// RespondWithBodyForValidate queues the response body for the next Validate Blueprint request.
// The server returns it as JSON with HTTP 200 OK.
func (r *BlueprintResource) RespondWithBodyForValidate(result bptypes.ValidateBlueprintResponse) {
	r.validationResponses = append(r.validationResponses, blueprintValidationResponse{result: &result})
}

// RespondWithRawBytesForValidate queues raw response bytes for the next Validate Blueprint request.
// The server returns them with the supplied content type and HTTP 200 OK.
func (r *BlueprintResource) RespondWithRawBytesForValidate(contentType string, body []byte) {
	r.validationResponses = append(r.validationResponses, blueprintValidationResponse{
		contentType: contentType,
		body:        append([]byte(nil), body...),
	})
}

func (r *BlueprintResource) nextValidationResponse() blueprintValidationResponse {
	if len(r.validationResponses) == 0 {
		result := bptypes.ValidateBlueprintResponse{Valid: true}
		return blueprintValidationResponse{result: &result}
	}
	response := r.validationResponses[0]
	r.validationResponses = r.validationResponses[1:]
	return response
}

func (r *BlueprintResource) nextCreateResponse() (blueprintCreateResponse, bool) {
	if len(r.createResponses) == 0 {
		return blueprintCreateResponse{}, false
	}
	response := r.createResponses[0]
	r.createResponses = r.createResponses[1:]
	return response, true
}

func (r *BlueprintResource) nextUpdateError() (blueprintUpdateError, bool) {
	if len(r.updateErrors) == 0 {
		return blueprintUpdateError{}, false
	}
	response := r.updateErrors[0]
	r.updateErrors = r.updateErrors[1:]
	return response, true
}

func (r *BlueprintResource) nextApproveResponse() (blueprintApproveResponse, bool) {
	if len(r.approveResponses) == 0 {
		return blueprintApproveResponse{}, false
	}
	response := r.approveResponses[0]
	r.approveResponses = r.approveResponses[1:]
	return response, true
}

func (r *BlueprintResource) nextPlanResponse() (blueprintPlanResponse, bool) {
	if len(r.planResponses) == 0 {
		return blueprintPlanResponse{}, false
	}
	response := r.planResponses[0]
	r.planResponses = r.planResponses[1:]
	return response, true
}

func (r *BlueprintResource) has(id string) bool {
	return r.find(id) != nil
}

func (r *BlueprintResource) find(id string) *bptypes.Blueprint {
	for _, b := range r.Instances {
		if b.Id == id {
			return b
		}
	}
	return nil
}

func registerBlueprintRoutes(mux *http.ServeMux, s *Server, record func(*http.Request)) {
	mux.HandleFunc("GET /blueprints", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		ownerID, ok := s.ownerFromQuery(w, r)
		if !ok {
			return
		}
		items := []client.BlueprintWithCursor{}
		for _, bp := range s.Blueprints.Instances {
			if bp.OwnerId == ownerID && bp.Status != bptypes.StatusCreated {
				items = append(items, client.BlueprintWithCursor{Blueprint: *bp, Cursor: fmt.Sprintf("c%d", len(items))})
			}
		}
		writeJSON(w, http.StatusOK, pageOf(items, r, func(item client.BlueprintWithCursor) client.Cursor { return item.Cursor }))
	})

	mux.HandleFunc("POST /blueprints", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		s.handleCreateBlueprint(w, r)
	})

	mux.HandleFunc("PATCH /blueprints/{blueprintId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		s.handleUpdateBlueprint(w, r)
	})

	mux.HandleFunc("POST /blueprints/{blueprintId}/approve", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		s.handleApproveBlueprint(w, r)
	})

	mux.HandleFunc("POST /blueprints/{blueprintId}/syncs", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		s.handlePlanBlueprint(w, r)
	})

	mux.HandleFunc("POST /blueprints/validate", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		s.handleValidateBlueprint(w, r)
	})
}

func (s *Server) handleCreateBlueprint(w http.ResponseWriter, r *http.Request) {
	var body bptypes.CreateBlueprintRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid body", "")
		return
	}
	if response, queued := s.Blueprints.nextCreateResponse(); queued {
		if response.result != nil {
			s.Blueprints.Add(&response.result.Blueprint)
			writeJSON(w, http.StatusCreated, response.result)
		} else {
			writeAPIError(w, response.status, response.message, "")
		}
		return
	}
	if _, ok := s.ownerByID(body.OwnerId); !ok {
		writeAPIError(w, http.StatusNotFound, "workspace not found", "")
		return
	}
	if body.Name == "" {
		writeAPIError(w, http.StatusBadRequest, "name is required", "")
		return
	}
	if body.Source.Repo == "" {
		writeAPIError(w, http.StatusBadRequest, "source.repo is required", "")
		return
	}
	if body.ExistingResources != nil && !body.ExistingResources.Valid() {
		writeAPIError(w, http.StatusBadRequest, "existingResources must be adopt or create_new", "")
		return
	}
	blueprint := s.Blueprints.Add(NewBlueprint(bptypes.Blueprint{
		Name: body.Name, Repo: body.Source.Repo,
		Branch:   pointers.ValueOrDefault(body.Source.Branch, "main"),
		Path:     pointers.ValueOrDefault(body.Source.Path, "render.yaml"),
		AutoSync: pointers.ValueOrDefault(body.AutoSync, true),
	}))
	writeJSON(w, http.StatusCreated, bptypes.CreateBlueprintResponse{
		Blueprint:       *blueprint,
		PlanningOutcome: bptypes.PlanningOutcomePlanned,
		Notices:         []bptypes.BlueprintNotice{},
		Sync:            newSyncWithPlan(blueprint.Id),
	})
}

// handleUpdateBlueprint applies the supplied fields to a known Blueprint. It
// does not check that the branch or path holds a Blueprint file.
func (s *Server) handleUpdateBlueprint(w http.ResponseWriter, r *http.Request) {
	var body bptypes.BlueprintPATCH
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid body", "")
		return
	}
	if response, queued := s.Blueprints.nextUpdateError(); queued {
		writeAPIError(w, response.status, response.message, "")
		return
	}
	blueprint := s.Blueprints.find(r.PathValue("blueprintId"))
	if blueprint == nil {
		writeAPIError(w, http.StatusNotFound, "blueprint not found", "")
		return
	}
	if body.Name != nil {
		blueprint.Name = *body.Name
	}
	if body.Branch != nil {
		blueprint.Branch = *body.Branch
	}
	if body.Path != nil {
		blueprint.Path = *body.Path
	}
	if body.AutoSync != nil {
		blueprint.AutoSync = *body.AutoSync
	}
	writeJSON(w, http.StatusOK, blueprint)
}

// newSyncWithPlan returns a sync awaiting approval with an empty plan and no
// required manual env vars.
func newSyncWithPlan(blueprintID string) *bptypes.SyncWithPlan {
	syncID := testids.RandomSyncID()
	return &bptypes.SyncWithPlan{
		Id:                    syncID,
		State:                 bptypes.SyncStateCreated,
		Commit:                bptypes.CommitRef{Id: "fake-commit"},
		DashboardUrl:          fmt.Sprintf("https://dashboard.render.com/blueprint/%s/sync/%s", blueprintID, syncID),
		RawPlan:               new(map[string]interface{}{"actions": []interface{}{}}),
		RequiredManualEnvVars: []bptypes.RequiredManualEnvVar{},
	}
}

// handleApproveBlueprint does not simulate syncs. Without a queued response,
// it approves a new pending sync for any known Blueprint.
func (s *Server) handleApproveBlueprint(w http.ResponseWriter, r *http.Request) {
	var body bptypes.ApproveBlueprintRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeAPIError(w, http.StatusBadRequest, "invalid JSON", "")
		return
	}
	if response, queued := s.Blueprints.nextApproveResponse(); queued {
		if response.result != nil {
			writeJSON(w, http.StatusOK, response.result)
		} else {
			writeAPIError(w, response.status, response.message, "")
		}
		return
	}
	blueprintID := r.PathValue("blueprintId")
	if !s.Blueprints.has(blueprintID) {
		writeAPIError(w, http.StatusNotFound, "blueprint not found", "")
		return
	}
	syncID := testids.RandomSyncID()
	writeJSON(w, http.StatusOK, bptypes.ApprovedSync{
		Id:           syncID,
		State:        bptypes.SyncStatePending,
		Commit:       bptypes.CommitRef{Id: "fake-commit"},
		DashboardUrl: fmt.Sprintf("https://dashboard.render.com/blueprint/%s/sync/%s", blueprintID, syncID),
	})
}

func (s *Server) handleValidateBlueprint(w http.ResponseWriter, _ *http.Request) {
	response := s.Blueprints.nextValidationResponse()
	if response.result == nil {
		w.Header().Set("Content-Type", response.contentType)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(response.body)
		return
	}
	writeJSON(w, http.StatusOK, response.result)
}

// handlePlanBlueprint does not simulate planning. Without a queued response,
// it plans a sync with no required manual env vars for any known Blueprint.
func (s *Server) handlePlanBlueprint(w http.ResponseWriter, r *http.Request) {
	if response, queued := s.Blueprints.nextPlanResponse(); queued {
		switch {
		case response.result == nil:
			writeAPIError(w, response.status, response.message, "")
		case response.result.Sync != nil:
			writeJSON(w, http.StatusCreated, response.result)
		default:
			writeJSON(w, http.StatusOK, response.result)
		}
		return
	}
	blueprintID := r.PathValue("blueprintId")
	if !s.Blueprints.has(blueprintID) {
		writeAPIError(w, http.StatusNotFound, "blueprint not found", "")
		return
	}
	writeJSON(w, http.StatusCreated, bptypes.CreateBlueprintSyncResponse{
		PlanningOutcome: bptypes.PlanningOutcomePlanned,
		Notices:         []bptypes.BlueprintNotice{},
		Sync:            newSyncWithPlan(blueprintID),
	})
}
