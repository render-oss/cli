package renderapi

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// FlowRun is a flow run as the API returns it. Body holds the raw JSON so
// tests describe the wire format instead of the CLI's own types.
type FlowRun struct {
	Id   string
	Body json.RawMessage
}

// Flow is a flow definition as the API returns it. Body holds the raw JSON for
// the same reasons as FlowRun.
type Flow struct {
	Id   string
	Body json.RawMessage
}

// FlowRunStep is a flow run step record. FlowRunID and Seq identify it on both
// the list and the get endpoint.
type FlowRunStep struct {
	FlowRunID string
	Seq       int
	Key       string
	Body      json.RawMessage
}

type FlowRunStepAttempt struct {
	FlowRunID string
	Seq       int
	Key       string
	Attempt   int64
	Body      json.RawMessage
}

// FlowResource bundles flow definitions and the list of calls made against the
// list endpoint. Tests inspect ListCalls to assert on filter wiring.
type FlowResource struct {
	Resource[*Flow]
	ListCalls    []FlowListCall
	ListStatuses []int
}

// FlowListCall captures the query parameters the fake saw for one list call.
type FlowListCall struct {
	OwnerIds          []string
	FlowSlugs         []string
	WorkflowIds       []string
	WorkflowVersionId []string
	Limit             string
	Cursor            string
}

// FlowRunResource bundles flow run records and list-call capture for assertions.
type FlowRunResource struct {
	Resource[*FlowRun]
	Steps         []*FlowRunStep
	StepAttempts  []*FlowRunStepAttempt
	ListCalls     []FlowRunListCall
	StepListCalls []FlowRunStepListCall
	StepGetCalls  []FlowRunStepGetCall
	StartedRuns   []json.RawMessage
	StartResults  []*FlowRun
	// nextStartRun, when non-nil, is returned verbatim as the 202 response body
	// of the next POST /flow-runs. The default is a stub echoing the request's
	// flow slug.
	nextStartRun json.RawMessage
	startErrors  []int
	// cancelErrors queues HTTP status codes for subsequent cancel calls.
	cancelErrors []int
	SignalCalls  []FlowRunSignalCall
	// signalErrors queues HTTP status codes for subsequent signal calls.
	signalErrors []int
}

// FlowRunSignalCall captures one POST /flow-runs/{id}/signals/{channel} call.
// Channel is the decoded path value; EscapedPath is the path as sent.
type FlowRunSignalCall struct {
	FlowRunID   string
	Channel     string
	EscapedPath string
	Body        json.RawMessage
}

// FlowRunListCall captures the query parameters the fake saw for one list call.
type FlowRunListCall struct {
	OwnerIds          []string
	FlowSlugs         []string
	FlowIds           []string
	Statuses          []string
	WorkflowIds       []string
	WorkflowVersionId []string
	Limit             string
	Cursor            string
}

// FlowRunStepListCall captures the query parameters the fake saw for one steps
// list call.
type FlowRunStepListCall struct {
	FlowRunID string
	Limit     string
	Cursor    string
}

// FlowRunStepGetCall captures the path parameters the fake saw for one steps
// get call.
type FlowRunStepGetCall struct {
	FlowRunID string
	Seq       int
}

// RespondWithBodyForStart queues the raw JSON body for the next POST
// /flow-runs. The body is returned exactly as given with status 202.
func (fr *FlowRunResource) RespondWithBodyForStart(body json.RawMessage) {
	fr.nextStartRun = body
}

// RespondWithErrorForStart queues an HTTP status code for the next POST /flow-runs.
func (fr *FlowRunResource) RespondWithErrorForStart(status int) {
	fr.startErrors = append(fr.startErrors, status)
}

// RespondWithErrorForCancel queues an HTTP status code for the next
// DELETE /flow-runs/{id}.
func (fr *FlowRunResource) RespondWithErrorForCancel(status int) {
	fr.cancelErrors = append(fr.cancelErrors, status)
}

func (fr *FlowRunResource) nextCancelError() (int, bool) {
	if len(fr.cancelErrors) == 0 {
		return 0, false
	}
	status := fr.cancelErrors[0]
	fr.cancelErrors = fr.cancelErrors[1:]
	return status, true
}

// RespondWithErrorForSignal queues an HTTP status code for the next
// POST /flow-runs/{id}/signals/{channel}.
func (fr *FlowRunResource) RespondWithErrorForSignal(status int) {
	fr.signalErrors = append(fr.signalErrors, status)
}

// AddStep records a step the fake can return on list/get.
func (fr *FlowRunResource) AddStep(step *FlowRunStep) *FlowRunStep {
	fr.Steps = append(fr.Steps, step)
	return step
}

// registerFlowRunRoutes wires the flow-related endpoints on the shared mux.
func registerFlowRunRoutes(mux *http.ServeMux, s *Server, record func(*http.Request)) {
	registerFlowRoutes(mux, s, record)

	mux.HandleFunc("GET /flow-runs", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		call := FlowRunListCall{
			OwnerIds:          queryListValues(r, "ownerId"),
			FlowSlugs:         queryListValues(r, "flowSlug"),
			FlowIds:           queryListValues(r, "flowId"),
			Statuses:          queryListValues(r, "status"),
			WorkflowIds:       queryListValues(r, "workflowId"),
			WorkflowVersionId: queryListValues(r, "workflowVersionId"),
			Limit:             r.URL.Query().Get("limit"),
			Cursor:            r.URL.Query().Get("cursor"),
		}
		s.FlowRuns.ListCalls = append(s.FlowRuns.ListCalls, call)

		result := make([]map[string]json.RawMessage, 0, len(s.FlowRuns.Instances))
		for i, run := range s.FlowRuns.Instances {
			result = append(result, map[string]json.RawMessage{
				"flowRun": run.Body,
				"cursor":  json.RawMessage(strconv.Quote("c" + strconv.Itoa(i))),
			})
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /flow-runs", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		body, _ := requestBodyBytes(r)
		s.FlowRuns.StartedRuns = append(s.FlowRuns.StartedRuns, body)
		if len(s.FlowRuns.startErrors) > 0 {
			status := s.FlowRuns.startErrors[0]
			s.FlowRuns.startErrors = s.FlowRuns.startErrors[1:]
			writeJSON(w, status, map[string]string{"message": http.StatusText(status)})
			return
		}

		response := s.FlowRuns.nextStartRun
		if response == nil {
			var parsed struct {
				Flow string `json:"flow"`
			}
			_ = json.Unmarshal(body, &parsed)
			stub := map[string]any{
				"id":     "frn-stub",
				"flowId": "flw-" + parsed.Flow,
				"status": "pending",
			}
			encoded, _ := json.Marshal(stub)
			response = encoded
		} else {
			s.FlowRuns.nextStartRun = nil
		}
		s.FlowRuns.StartResults = append(s.FlowRuns.StartResults, &FlowRun{Body: response})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(response)
	})

	mux.HandleFunc("GET /flow-runs/{flowRunId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("flowRunId")
		for _, run := range s.FlowRuns.Instances {
			if run.Id == id {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(run.Body)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "flow run not found"})
	})

	mux.HandleFunc("DELETE /flow-runs/{flowRunId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		if status, ok := s.FlowRuns.nextCancelError(); ok {
			message := http.StatusText(status)
			writeJSON(w, status, map[string]string{"message": message})
			return
		}
		id := r.PathValue("flowRunId")
		idx := slices.IndexFunc(s.FlowRuns.Instances, func(fr *FlowRun) bool { return fr.Id == id })
		if idx == -1 {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "flow run not found"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /flow-runs/{flowRunId}/signals/{channelName}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("flowRunId")
		channel := r.PathValue("channelName")
		body, _ := requestBodyBytes(r)
		s.FlowRuns.SignalCalls = append(s.FlowRuns.SignalCalls, FlowRunSignalCall{
			FlowRunID:   id,
			Channel:     channel,
			EscapedPath: r.URL.EscapedPath(),
			Body:        body,
		})
		if len(s.FlowRuns.signalErrors) > 0 {
			status := s.FlowRuns.signalErrors[0]
			s.FlowRuns.signalErrors = s.FlowRuns.signalErrors[1:]
			writeJSON(w, status, map[string]string{"message": http.StatusText(status)})
			return
		}
		if !slices.ContainsFunc(s.FlowRuns.Instances, func(fr *FlowRun) bool { return fr.Id == id }) {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "flow run not found"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{
			"id":          "sig-" + strconv.Itoa(len(s.FlowRuns.SignalCalls)),
			"flowRunId":   id,
			"channelName": channel,
		})
	})

	mux.HandleFunc("GET /flow-runs/{flowRunId}/steps", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("flowRunId")
		s.FlowRuns.StepListCalls = append(s.FlowRuns.StepListCalls, FlowRunStepListCall{
			FlowRunID: id,
			Limit:     r.URL.Query().Get("limit"),
			Cursor:    r.URL.Query().Get("cursor"),
		})
		steps := make([]json.RawMessage, 0)
		for _, step := range s.FlowRuns.Steps {
			if step.FlowRunID == id {
				steps = append(steps, step.Body)
			}
		}
		page := map[string]any{
			"steps":   steps,
			"hasMore": true,
		}
		if len(steps) > 0 {
			page["cursor"] = "c" + strconv.Itoa(len(steps)-1)
		}
		writeJSON(w, http.StatusOK, page)
	})

	mux.HandleFunc("GET /flow-runs/{flowRunId}/steps/{stepSeq}/attempts/{attempt}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		seq, err := strconv.Atoi(r.PathValue("stepSeq"))
		if err != nil {
			writeJSON(w, 400, map[string]string{"message": "invalid step sequence"})
			return
		}
		attempt, err := strconv.ParseInt(r.PathValue("attempt"), 10, 64)
		if err != nil {
			writeJSON(w, 400, map[string]string{"message": "invalid attempt"})
			return
		}
		for _, row := range s.FlowRuns.StepAttempts {
			if row.FlowRunID == r.PathValue("flowRunId") && row.Seq == seq && row.Key == r.URL.Query().Get("stepKey") && row.Attempt == attempt {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(row.Body)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "step attempt not found"})
	})

	mux.HandleFunc("GET /flow-runs/{flowRunId}/steps/{stepSeq}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("flowRunId")
		seq, err := strconv.Atoi(r.PathValue("stepSeq"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "invalid step sequence"})
			return
		}
		s.FlowRuns.StepGetCalls = append(s.FlowRuns.StepGetCalls, FlowRunStepGetCall{
			FlowRunID: id,
			Seq:       seq,
		})
		for _, step := range s.FlowRuns.Steps {
			if step.FlowRunID == id && step.Seq == seq && step.Key == r.URL.Query().Get("stepKey") {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(step.Body)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "step not found"})
	})
}

func registerFlowRoutes(mux *http.ServeMux, s *Server, record func(*http.Request)) {
	mux.HandleFunc("GET /flows", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		call := FlowListCall{
			OwnerIds:          queryListValues(r, "ownerId"),
			FlowSlugs:         queryListValues(r, "flowSlug"),
			WorkflowIds:       queryListValues(r, "workflowId"),
			WorkflowVersionId: queryListValues(r, "workflowVersionId"),
			Limit:             r.URL.Query().Get("limit"),
			Cursor:            r.URL.Query().Get("cursor"),
		}
		s.Flows.ListCalls = append(s.Flows.ListCalls, call)
		if len(s.Flows.ListStatuses) > 0 {
			status := s.Flows.ListStatuses[0]
			s.Flows.ListStatuses = s.Flows.ListStatuses[1:]
			if status >= 400 {
				writeJSON(w, status, map[string]string{"message": http.StatusText(status)})
				return
			}
		}

		start := 0
		if strings.HasPrefix(call.Cursor, "c") {
			if index, err := strconv.Atoi(strings.TrimPrefix(call.Cursor, "c")); err == nil {
				start = index + 1
			}
		}
		limit := len(s.Flows.Instances)
		if call.Limit != "" {
			if parsed, err := strconv.Atoi(call.Limit); err == nil {
				limit = parsed
			}
		}
		result := make([]map[string]json.RawMessage, 0, limit)
		for i, flow := range s.Flows.Instances {
			if i < start {
				continue
			}
			if len(call.WorkflowVersionId) > 0 && !slices.Contains(call.WorkflowVersionId, flowWorkflowVersionID(flow)) {
				continue
			}
			result = append(result, map[string]json.RawMessage{
				"flow":   flow.Body,
				"cursor": json.RawMessage(strconv.Quote("c" + strconv.Itoa(i))),
			})
			if len(result) == limit {
				break
			}
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("GET /flows/{flowId}", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		id := r.PathValue("flowId")
		for _, flow := range s.Flows.Instances {
			if flow.Id == id {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(flow.Body)
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "flow not found"})
	})
}

// requestBodyBytes returns the request body as a byte slice, draining the
// reader. Returns an empty slice when the body is empty. The caller doesn't
// need to restore the body because the record wrapper already does so.
// flowWorkflowVersionID reads the workflowVersionId from a flow's raw body.
func flowWorkflowVersionID(flow *Flow) string {
	var body struct {
		WorkflowVersionID string `json:"workflowVersionId"`
	}
	_ = json.Unmarshal(flow.Body, &body)
	return body.WorkflowVersionID
}

func requestBodyBytes(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return []byte{}, nil
	}
	return io.ReadAll(r.Body)
}
