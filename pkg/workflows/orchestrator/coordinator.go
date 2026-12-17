package orchestrator

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/render-oss/cli/pkg/pointers"
	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/render-oss/cli/pkg/workflows/taskserver"
)

type TaskNotFoundError struct {
	TaskSlug  string
	TaskRunID string
}

func (e *TaskNotFoundError) Error() string {
	if e.TaskRunID != "" {
		return fmt.Sprintf("task run not found: %s", e.TaskRunID)
	}
	return fmt.Sprintf("task not found: %s", e.TaskSlug)
}

type StatusReporter interface {
	TaskEnqueued(taskRun *store.TaskRun)
	TaskRunning(taskRun *store.TaskRun)
	TaskCompleted(taskRun *store.TaskRun)
	TaskFailed(taskRun *store.TaskRun)
	TaskCancelled(taskRun *store.TaskRun)
	TaskPaused(taskRun *store.TaskRun, reason string)
	TaskReplaying(taskRun *store.TaskRun)
	StepStarted(taskRun *store.TaskRun, step taskserver.StepRecord)
	StepRetrying(taskRun *store.TaskRun, step taskserver.StepRecord, attempt taskserver.StepAttemptRecord)
	StepCompleted(taskRun *store.TaskRun, step taskserver.StepRecord)
	TaskNotFound(taskSlug string)
}

type Coordinator struct {
	store       *store.TaskStore
	signalStore *store.SignalStore
	sdkExec     sdkExec

	callbackURL string

	socketTracker *SocketTracker
	serverFactory serverFactory

	topLevelContext context.Context
	statusReporter  StatusReporter

	activeRuns   map[string]*activeRunEntry
	activeRunsMu sync.Mutex

	// recoveryDelay is the pause before replaying a crashed workflow attempt.
	recoveryDelay time.Duration
	// sleepTimer schedules the wake of a workflow run paused on a sleep.
	sleepTimer func(d time.Duration, wake func())

	// waits holds what each paused workflow run waits on, by run ID.
	waits   map[string]suspendSignal
	waitsMu sync.Mutex
}

type CoordinatorOption func(*Coordinator)

// WithRecoveryDelay overrides the pause before a crashed workflow attempt is
// replayed.
func WithRecoveryDelay(d time.Duration) CoordinatorOption {
	return func(c *Coordinator) {
		c.recoveryDelay = d
	}
}

// WithSleepTimer overrides how a workflow run paused on a sleep schedules its
// wake. Tests use it to fire wakes without waiting out the sleep.
func WithSleepTimer(afterFunc func(d time.Duration, wake func())) CoordinatorOption {
	return func(c *Coordinator) {
		c.sleepTimer = afterFunc
	}
}

type activeRunEntry struct {
	cancel        context.CancelFunc
	rootTaskRunID string
}

type sdkExec interface {
	StartService(ctx context.Context, taskRunID string, socket string, mode Mode) (CleanupFunc, <-chan error, error)
}

type serverFactory interface {
	NewHandler(
		socket net.Listener,
		input taskserver.GetInput200JSONResponse,
		getSubtaskResultFunc taskserver.GetSubtaskResultFunc,
		startSubtaskFunc taskserver.StartSubtaskFunc,
		durable taskserver.DurableBackend,
	) *taskserver.ServerHandler
}

func NewCoordinator(ctx context.Context, taskStore *store.TaskStore, signalStore *store.SignalStore, sdkExec sdkExec, socketTracker *SocketTracker, serverFactory serverFactory, statusReporter StatusReporter, opts ...CoordinatorOption) *Coordinator {
	coordinator := &Coordinator{
		store:           taskStore,
		signalStore:     signalStore,
		sdkExec:         sdkExec,
		socketTracker:   socketTracker,
		serverFactory:   serverFactory,
		statusReporter:  statusReporter,
		topLevelContext: ctx,
		activeRuns:      make(map[string]*activeRunEntry),
		waits:           make(map[string]suspendSignal),
		recoveryDelay:   defaultRecoveryDelay,
		sleepTimer:      func(d time.Duration, wake func()) { time.AfterFunc(d, wake) },
	}
	for _, opt := range opts {
		opt(coordinator)
	}

	return coordinator
}

func (c *Coordinator) GetSubtaskResult(taskRunID string) (taskserver.PostGetSubtaskResultResponseObject, error) {
	taskRun := c.store.GetTaskRun(taskRunID)
	if taskRun == nil {
		return taskserver.PostGetSubtaskResult500Response{}, nil
	}

	complete, taskError, done := c.subtaskOutcome(taskRun)
	return taskserver.PostGetSubtaskResult200JSONResponse{
		Complete:     complete,
		StillRunning: !done,
		Error:        taskError,
	}, nil
}

// subtaskOutcome reports a subtask's result as its parent sees it. done is
// false while the subtask runs, waits for a retry, or is a paused workflow.
func (c *Coordinator) subtaskOutcome(taskRun *store.TaskRun) (*taskserver.TaskComplete, *taskserver.TaskError, bool) {
	switch taskRun.Status {
	case store.TaskRunStatusComplete:
		return &taskserver.TaskComplete{Output: taskRun.Output}, nil, true
	case store.TaskRunStatusFailed:
		// If retries remain, the subtask hasn't truly finished from the parent's
		// perspective — scheduleRetry will relaunch it. Tell the parent to keep
		// waiting so it doesn't fail before the retry has a chance to run.
		task := c.store.GetTaskByName(taskRun.TaskName)
		if task != nil && task.RetryConfig.ShouldRetry(len(taskRun.Attempts)) {
			return nil, nil, false
		}
		return nil, &taskserver.TaskError{Details: pointers.StringValue(taskRun.Error)}, true
	case store.TaskRunStatusCanceled:
		return nil, &taskserver.TaskError{Details: "task run was canceled"}, true
	}
	return nil, nil, false
}

// StartSubtaskFunc builds the taskserver.StartSubtaskFunc callback that
// the in-process task server invokes when a running task spawns a subtask.
// parent is the TaskRun doing the spawning; pass nil when no subtasks are
// expected (e.g. during task registration).
func (c *Coordinator) StartSubtaskFunc(parent *store.TaskRun) taskserver.StartSubtaskFunc {
	return func(req taskserver.RunSubtaskRequest) (taskserver.PostRunSubtaskResponseObject, error) {
		taskName := req.TaskName
		var input []byte
		if req.Input != nil {
			input = *req.Input
		}
		task := c.store.GetTaskByName(taskName)
		if task == nil {
			return taskserver.PostRunSubtask500Response{}, fmt.Errorf("subtask \"%s\" not found", taskName)
		}
		taskRun, err := c.StartTask(c.topLevelContext, task.ID, input, parent)
		if err != nil {
			return taskserver.PostRunSubtask500Response{}, fmt.Errorf("error running subtask: %w", err)
		}

		return taskserver.PostRunSubtask200JSONResponse{
			TaskRunId: taskRun.ID,
		}, nil
	}
}

func (c *Coordinator) StartTask(ctx context.Context, taskSlug string, input []byte, parent *store.TaskRun) (*store.TaskRun, error) {
	// Ensure tasks are up to date
	if _, err := c.PopulateTasks(ctx); err != nil {
		return nil, err
	}

	task := c.store.GetTask(taskSlug)
	if task == nil {
		c.statusReporter.TaskNotFound(taskSlug)
		return nil, &TaskNotFoundError{TaskSlug: taskSlug}
	}

	var parentTaskRunID *string
	if parent != nil {
		parentTaskRunID = &parent.ID
	}
	taskRun := c.store.StartTaskRun(task.Name, input, parentTaskRunID)
	return c.launchTask(taskRun)
}

// launchTask starts the process for a prepared task run and watches it.
// The task run must already exist in the store (created by StartTaskRun or
// reset by RetryTaskRun). The parent-active check uses taskRun.RootTaskRunID.
func (c *Coordinator) launchTask(taskRun *store.TaskRun) (*store.TaskRun, error) {
	socket, err := c.socketTracker.NewSocket()
	if err != nil {
		return nil, err
	}

	runCtx, cancelRun := context.WithCancel(context.Background())

	// Marking the run running under activeRunsMu keeps it atomic with
	// CancelTaskRun, which holds the same lock.
	c.activeRunsMu.Lock()
	if taskRun.ParentTaskRunID != nil && !c.isTaskActive(taskRun.RootTaskRunID) {
		c.activeRunsMu.Unlock()
		cancelRun()
		return nil, fmt.Errorf("root task run %s is not active (canceled or completed)", taskRun.RootTaskRunID)
	}
	if _, err := c.store.MarkRunningTaskRun(taskRun.ID); err != nil {
		c.activeRunsMu.Unlock()
		cancelRun()
		return nil, err
	}
	entry := &activeRunEntry{
		cancel:        cancelRun,
		rootTaskRunID: taskRun.RootTaskRunID,
	}
	c.activeRuns[taskRun.ID] = entry
	c.activeRunsMu.Unlock()

	c.statusReporter.TaskEnqueued(taskRun)

	input := taskserver.GetInput200JSONResponse{
		TaskName:        taskRun.TaskName,
		Input:           taskRun.Input,
		TaskRunId:       pointers.From(taskRun.ID),
		RootTaskRunId:   pointers.From(taskRun.RootTaskRunID),
		ParentTaskRunId: taskRun.ParentTaskRunID,
	}
	startSubtask := c.StartSubtaskFunc(taskRun)
	var attempt *workflowAttempt
	var durable taskserver.DurableBackend
	if taskRun.IsWorkflow {
		attempt = newWorkflowAttempt(c, taskRun)
		durable = attempt
		startSubtask = attempt.RunSubtask
		input.IsWorkflow = pointers.From(true)
		input.Attempt = pointers.From(attempt.attempt)
		history := taskserver.History{}
		if attempt.attempt > 0 {
			history = c.store.History(taskRun.ID)
		}
		input.History = &history
	}

	server := c.serverFactory.NewHandler(socket, input, c.GetSubtaskResult, startSubtask, durable)

	server.Start()

	cleanupFunc, processDone, err := c.sdkExec.StartService(runCtx, taskRun.ID, socket.Addr().String(), ModeRun)
	if err != nil {
		cancelRun()
		errMsg := fmt.Sprintf("failed to start task: %s", err)
		if updated, failErr := c.store.FailTaskRun(taskRun.ID, errMsg); failErr != nil {
			fmt.Println("error failing task", failErr)
		} else {
			c.statusReporter.TaskFailed(updated)
		}
		c.removeActiveRun(taskRun.ID, entry)
		c.wakeWaitingParent(taskRun)
		return nil, err
	}

	c.statusReporter.TaskRunning(taskRun)
	go c.watchAttempt(entry, taskRun, server, attempt, processDone, cleanupFunc)
	return taskRun, nil
}

// isTaskActive reports whether a run can still start subtasks: it has a live
// attempt, or it's a workflow between attempts. Callers hold activeRunsMu.
func (c *Coordinator) isTaskActive(taskRunID string) bool {
	if _, ok := c.activeRuns[taskRunID]; ok {
		return true
	}
	taskRun := c.store.GetTaskRun(taskRunID)
	return taskRun != nil && taskRun.IsWorkflow && !taskRun.Status.IsTerminal()
}

// removeActiveRun deletes the run's entry unless a newer attempt replaced it.
func (c *Coordinator) removeActiveRun(taskRunID string, entry *activeRunEntry) {
	c.activeRunsMu.Lock()
	defer c.activeRunsMu.Unlock()
	if c.activeRuns[taskRunID] == entry {
		delete(c.activeRuns, taskRunID)
	}
}

// watchAttempt monitors a single attempt. Caller must run it in a goroutine.
func (c *Coordinator) watchAttempt(
	entry *activeRunEntry,
	taskRun *store.TaskRun,
	server *taskserver.ServerHandler,
	attempt *workflowAttempt,
	processDone <-chan error,
	cleanupFunc CleanupFunc,
) {
	// stop kills this attempt's process and releases its entry. It's safe to
	// call more than once.
	stop := func() {
		c.removeActiveRun(taskRun.ID, entry)
		entry.cancel()
		_ = cleanupFunc()
	}
	defer stop()

	// suspend stays nil (blocks forever) for plain task runs.
	var suspend <-chan suspendSignal
	if attempt != nil {
		suspend = attempt.suspend
	}

	var suspended *suspendSignal

	select {
	case callback := <-server.Channels.PostCallback:
		if err := c.completeTask(callback.Body, taskRun.ID); err != nil {
			fmt.Println("error completing task", err)
		}
	case sig := <-suspend:
		suspended = &sig
	case err := <-processDone:
		// If a cancellation callsite has already transitioned this task
		// run to a terminal state, don't overwrite it with a failure.
		// Cancelling runCtx kills the underlying process, which fires
		// processDone in addition to runCtx.Done().
		if tr := c.store.GetTaskRun(taskRun.ID); tr != nil && tr.Status != store.TaskRunStatusRunning {
			return
		}
		if taskRun.IsWorkflow {
			c.recoverWorkflow(taskRun, err)
			return
		}
		errMsg := "start command exited before completing the task"
		if err != nil {
			errMsg = fmt.Sprintf("%s: %s", errMsg, err)
		}
		updated, failErr := c.store.FailTaskRun(taskRun.ID, errMsg)
		if failErr != nil {
			fmt.Println("error failing task", failErr)
			return
		}
		c.statusReporter.TaskFailed(updated)
		go c.scheduleRetry(updated)
	}

	if suspended != nil {
		// An attempt that answered "suspending" stays alive without a
		// callback, as on the platform: the orchestrator stops it. Pausing can
		// wake the run straight away when its child already finished, so the
		// old process must be stopped first.
		stop()
		c.pauseWorkflow(taskRun, *suspended)
	}
}

// scheduleRetry checks whether the task's RetryConfig permits another attempt,
// transitions the run back to pending, waits the configured backoff, then
// retries the same task run in place. It runs in its own goroutine (caller does go).
func (c *Coordinator) scheduleRetry(failedTaskRun *store.TaskRun) {
	task := c.store.GetTaskByName(failedTaskRun.TaskName)
	attemptCount := len(failedTaskRun.Attempts)

	if task == nil || !task.RetryConfig.ShouldRetry(attemptCount) {
		c.wakeWaitingParent(failedTaskRun)
		return
	}

	if _, err := c.store.RetryTaskRun(failedTaskRun.ID); err != nil {
		return
	}

	select {
	case <-time.After(task.RetryConfig.GetSleepDuration(attemptCount)):
	case <-c.topLevelContext.Done():
		return
	}

	// Check the task run state is still pending (could've been cancelled)
	if tr := c.store.GetTaskRun(failedTaskRun.ID); tr == nil || tr.Status != store.TaskRunStatusPending {
		return
	}

	if _, err := c.launchTask(failedTaskRun); err != nil {
		fmt.Printf("failed to launch retry: %s\n", err)
	}
}

func (c *Coordinator) PopulateTasks(ctx context.Context) ([]*store.Task, error) {
	socket, err := c.socketTracker.NewSocket()
	if err != nil {
		return nil, err
	}

	server := c.serverFactory.NewHandler(socket, taskserver.GetInput200JSONResponse{}, c.GetSubtaskResult, c.StartSubtaskFunc(nil), nil)

	server.Start()

	// we don't need to pass in a task run id here, because we don't need to
	// keep track of the logs for registration
	cleanupFunc, processDone, err := c.sdkExec.StartService(context.Background(), "", socket.Addr().String(), ModeRegister)
	if err != nil {
		return nil, err
	}
	defer cleanupFunc()

	// Wait until either the context is done, the process exits, or the server has received the tasks
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-processDone:
		if err != nil {
			return nil, fmt.Errorf("start command exited before registering tasks: %w\nRun with --debug to see process output", err)
		}
		return nil, fmt.Errorf("start command exited before registering tasks\nRun with --debug to see process output")
	case tasks := <-server.Channels.PostTasks:
		c.store.SetTasks(tasks.Body.Tasks)
		return c.store.GetTasks(), nil
	}
}

// CancelTaskRun cancels a root task run and all of its in-flight descendants.
// Subtasks cannot be canceled directly; cancel the root and the cascade will
// reach them.
//
// A root task run sitting in TaskRunStatusPending between retries has no
// activeRuns entry (the previous attempt's entry was removed when it failed
// and the next attempt hasn't launched yet). The same holds for a workflow
// that is paused on a child or a sleep. In those cases we mark the run
// canceled directly; scheduleRetry's post-sleep status check and
// launchTask's MarkRunningTaskRun will see this and skip the relaunch.
func (c *Coordinator) CancelTaskRun(taskRunID string) error {
	taskRun := c.store.GetTaskRun(taskRunID)
	if taskRun == nil {
		return &TaskNotFoundError{TaskRunID: taskRunID}
	}
	if taskRun.ParentTaskRunID != nil {
		return fmt.Errorf("task run %s is a subtask; cancel its root %s instead", taskRunID, taskRun.RootTaskRunID)
	}

	rootID := taskRun.ID

	c.activeRunsMu.Lock()
	defer c.activeRunsMu.Unlock()

	canceled := 0
	for id, entry := range c.activeRuns {
		if entry.rootTaskRunID != rootID {
			continue
		}
		entry.cancel()
		c.markCancelled(id)
		delete(c.activeRuns, id)
		canceled++
	}

	// No live attempt for the root; if it's between attempts, mark it
	// canceled so the next attempt never launches.
	if tr := c.store.GetTaskRun(rootID); tr != nil && betweenAttempts(tr.Status) {
		c.markCancelled(rootID)
		canceled++
	}
	if canceled > 0 {
		return nil
	}
	return fmt.Errorf("task run %s is not active", taskRunID)
}

func betweenAttempts(status store.TaskRunStatus) bool {
	return status == store.TaskRunStatusPending ||
		status == store.TaskRunStatusPaused
}

func (c *Coordinator) markCancelled(taskRunID string) {
	updated, err := c.store.CancelTaskRun(taskRunID)
	if err != nil {
		fmt.Println("error cancelling task", err)
		return
	}
	c.statusReporter.TaskCancelled(updated)
}

func (c *Coordinator) completeTask(completeBody *taskserver.CallbackRequest, taskRunID string) error {
	taskRun := c.store.GetTaskRun(taskRunID)
	if taskRun == nil {
		return fmt.Errorf("task run not found")
	}

	if completeBody.Complete != nil {
		updated, err := c.store.CompleteTaskRun(taskRun.ID, completeBody.Complete.Output)
		if err != nil {
			return err
		}
		c.statusReporter.TaskCompleted(updated)
		c.wakeWaitingParent(updated)
	} else if completeBody.Error != nil {
		// A system_error means Render caused the failure, so the workflow
		// replays like a crashed attempt. A task falls through to its retry
		// policy.
		if taskRun.IsWorkflow && isSystemError(completeBody.Error) {
			c.recoverWorkflow(taskRun, fmt.Errorf("system error: %s", completeBody.Error.Details))
			return nil
		}
		updated, err := c.store.FailTaskRun(taskRun.ID, failureDetails(completeBody.Error))
		if err != nil {
			return err
		}
		c.statusReporter.TaskFailed(updated)
		// A workflow's failure callback ends the run: workflows have no retry
		// policy, so scheduleRetry only wakes a paused parent.
		go c.scheduleRetry(updated)
	}

	return nil
}
