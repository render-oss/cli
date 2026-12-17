package apiserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/render-oss/cli/pkg/client"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/apiserver/internal"
	"github.com/render-oss/cli/pkg/workflows/apiserver/internal/serversideevents"
	"github.com/render-oss/cli/pkg/workflows/logs"
	"github.com/render-oss/cli/pkg/workflows/orchestrator"
	"github.com/render-oss/cli/pkg/workflows/store"
)

type ServerHandler struct {
	coordinator *orchestrator.Coordinator
	taskStore   *store.TaskStore
	signalStore *store.SignalStore
	logStore    *logs.LogStore
	upgrader    *websocket.Upgrader
}

func handleError(w http.ResponseWriter, err error, statusCode int) {
	w.WriteHeader(statusCode)
	errJSON, err := json.Marshal(client.Error{
		Message: pointers.From(err.Error()),
	})
	if err != nil {
		log.Println("error marshalling error", err)
		return
	}
	_, _ = w.Write(errJSON)
}

func Start(handler *ServerHandler, port int) (*http.Server, error) {
	mux := chi.NewMux()

	mux.Route("/v1", func(r chi.Router) {
		r.Route("/tasks", func(r chi.Router) {
			r.Get("/", handler.ListTasks)
			r.Route("/{taskID}", func(r chi.Router) {
				r.Get("/", handler.GetTask)
			})
		})
		r.Get("/flows", handler.ListFlows)
		r.Route("/task-runs", func(r chi.Router) {
			r.Post("/", handler.RunTask)
			r.Route("/{taskRunID}", func(r chi.Router) {
				r.Get("/", handler.GetTaskRun)
				r.Delete("/", handler.CancelTaskRun)
			})
			r.Get("/", handler.ListTaskRuns)
			r.Route("/events", func(r chi.Router) {
				r.Get("/", handler.TaskEvents)
			})
		})
		r.Post("/flow-runs/{flowRunID}/signals/{channelName}", handler.DeliverFlowRunSignal)
		r.Route("/logs", func(r chi.Router) {
			r.Route("/subscribe", func(r chi.Router) {
				r.Get("/", handler.SubscribeLogs)
			})
			r.Get("/", handler.GetLogs)
		})
	})

	listener, err := net.Listen("tcp", fmt.Sprintf("localhost:%d", port))
	if err != nil {
		return nil, err
	}

	server := &http.Server{
		Addr:        listener.Addr().String(),
		Handler:     localRequestsOnly(mux, listener.Addr().(*net.TCPAddr).Port),
		ReadTimeout: 5 * time.Second,
	}

	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Println("api server error:", err)
		}
	}()

	return server, nil
}

func NewHandler(coordinator *orchestrator.Coordinator, taskStore *store.TaskStore, signalStore *store.SignalStore, logStore *logs.LogStore, upgrader *websocket.Upgrader) *ServerHandler {
	return &ServerHandler{coordinator: coordinator, taskStore: taskStore, signalStore: signalStore, logStore: logStore, upgrader: upgrader}
}

func (h *ServerHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	_, err := h.coordinator.PopulateTasks(r.Context())
	if err != nil {
		handleError(w, err, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(internal.ListTasks(h.taskStore))
}

func (h *ServerHandler) ListFlows(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	query := r.URL.Query()
	var limit int
	if v := query.Get("limit"); v != "" {
		var err error
		if limit, err = strconv.Atoi(v); err != nil || limit < 0 {
			handleError(w, fmt.Errorf("invalid limit %q", v), http.StatusBadRequest)
			return
		}
	}

	_, err := h.coordinator.PopulateTasks(r.Context())
	if err != nil {
		handleError(w, err, http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(internal.ListFlows(h.taskStore, query["flowSlug"], limit, query.Get("cursor")))
}

func (h *ServerHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	taskID := chi.URLParam(r, "taskID")

	task := internal.GetTask(h.taskStore, taskID)

	if task == nil {
		handleError(w, fmt.Errorf("task not found"), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(task)
}

func (h *ServerHandler) TaskEvents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	queryParams := r.URL.Query()
	taskRunIDs := strings.Split(queryParams.Get("taskRunIds"), ",")

	ch, err := internal.GetTaskRunEvents(ctx, h.taskStore, taskRunIDs)
	if err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	serversideevents.ServerSideEvents(ch)(w, r)
}

func (h *ServerHandler) RunTask(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var input workflows.RunTask

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	inputJSON, err := json.Marshal(input.Input)
	if err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	run, err := h.coordinator.StartTask(r.Context(), input.Task, inputJSON, nil)
	if err != nil {
		if _, ok := err.(*orchestrator.TaskNotFoundError); ok {
			handleError(w, err, http.StatusNotFound)
			return
		}

		handleError(w, err, http.StatusInternalServerError)
		return
	}

	taskRun := internal.MapTaskRun(h.taskStore, run)

	if taskRun == nil {
		handleError(w, fmt.Errorf("task run not found"), http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(taskRun)
}

func (h *ServerHandler) ListTaskRuns(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	taskName := r.URL.Query().Get("taskSlug")
	json.NewEncoder(w).Encode(internal.ListTaskRuns(h.taskStore, taskName))
}

func (h *ServerHandler) CancelTaskRun(w http.ResponseWriter, r *http.Request) {
	taskRunID := chi.URLParam(r, "taskRunID")

	if err := h.coordinator.CancelTaskRun(taskRunID); err != nil {
		if _, ok := err.(*orchestrator.TaskNotFoundError); ok {
			handleError(w, err, http.StatusNotFound)
			return
		}

		handleError(w, err, http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ServerHandler) GetTaskRun(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	taskRunID := chi.URLParam(r, "taskRunID")
	taskRun := internal.GetTaskRun(h.taskStore, taskRunID)

	if taskRun == nil {
		handleError(w, fmt.Errorf("task run not found"), http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(taskRun)
}

// DeliverFlowRunSignal queues a signal for an unfinished workflow run,
// mirroring the platform's POST /flow-runs/{id}/signals/{channel}.
func (h *ServerHandler) DeliverFlowRunSignal(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	flowRunID := chi.URLParam(r, "flowRunID")
	channel := chi.URLParam(r, "channelName")

	var input workflows.DeliverFlowRunSignal
	// An empty body is a signal with no payload.
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil && !errors.Is(err, io.EOF) {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	var payload json.RawMessage
	if input.Payload != nil {
		payload = *input.Payload
	}
	// Like the platform, reject a bad request before looking up the run.
	if err := store.ValidateSignal(channel, payload); err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	// Only workflow runs are flow runs; plain task runs can't receive signals.
	run := h.taskStore.GetTaskRun(flowRunID)
	if run == nil || !run.IsWorkflow {
		handleError(w, fmt.Errorf("flow run %s not found", flowRunID), http.StatusNotFound)
		return
	}
	if run.Status.IsTerminal() {
		handleError(w, fmt.Errorf("flow run %s is %s; signals can only be delivered to active flow runs", flowRunID, internal.MapTaskRun(h.taskStore, run).Status), http.StatusConflict)
		return
	}

	sig, err := h.signalStore.Deliver(flowRunID, channel, payload)
	if err != nil {
		handleError(w, err, http.StatusInternalServerError)
		return
	}

	// Wake the run if it's paused waiting on this channel.
	if h.coordinator != nil {
		h.coordinator.SignalDelivered(flowRunID, channel)
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(workflows.FlowRunSignal{Id: sig.ID, ChannelName: sig.Channel, FlowRunId: flowRunID})
}

func (h *ServerHandler) SubscribeLogs(w http.ResponseWriter, r *http.Request) {
	input, err := internal.ParseLogSearchQueryParams(r)
	if err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	conn, err := h.upgrader.Upgrade(w, r, nil)
	if err != nil {
		handleError(w, err, http.StatusInternalServerError)
		return
	}

	readCh, writeCh := internal.WebsocketChannelWrapper(conn)

	logCh := h.logStore.LogChan(internal.MapLogSearchParams(input))
	defer close(writeCh)
	defer func() {
		_ = conn.Close()
		h.logStore.RemoveLogChan(logCh)
	}()

	internal.ForwardLogsToWebsocket(logCh, readCh, writeCh)
}

func (h *ServerHandler) GetLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	input, err := internal.ParseLogSearchQueryParams(r)
	if err != nil {
		handleError(w, err, http.StatusBadRequest)
		return
	}

	logs := internal.ListLogs(h.logStore, input)

	json.NewEncoder(w).Encode(client.Logs200Response{
		Logs:    logs,
		HasMore: false,
	})
}
