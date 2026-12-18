package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/satoshiinu/ankent/internal/runtime"
)

// echoExecutor is a demo executor that returns the task payload as the result.
type echoExecutor struct{}

func (e *echoExecutor) Execute(ctx context.Context, task *runtime.Task) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	return append([]byte(nil), task.Payload...), nil
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// 1. Open (or create) the SQLite store. Tasks persist here across restarts.
	dbPath := os.Getenv("ANKENT_DB")
	if dbPath == "" {
		dbPath = "./data/ankent.db"
	}
	store, err := runtime.NewStore(dbPath)
	if err != nil {
		log.Error("failed to open store", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	// 2. Create the runtime and register an agent with an executor.
	rt := runtime.NewRuntime(store)
	agent := runtime.NewAgent("agent-1")
	agent.RegisterExecutor("echo", &echoExecutor{})
	rt.RegisterAgent(agent)

	// 3. Create a coordinator bound to the runtime.
	coord := runtime.NewCoordinator("coord-1", rt)

	ctx := context.Background()

	// 4. Coordinator creates a task and persists it.
	task, err := coord.CreateTask(ctx, "echo", 1, []byte("hello ankent"))
	if err != nil {
		log.Error("failed to create task", "error", err)
		os.Exit(1)
	}
	fmt.Printf("created task: id=%s type=%s status=%s\n", task.ID, task.Type, task.Status)

	// 5. The agent receives and executes the task; the result is persisted.
	updated, err := rt.RunTask(ctx, task)
	if err != nil {
		log.Error("failed to run task", "id", task.ID, "error", err)
		os.Exit(1)
	}
	fmt.Printf("executed task: id=%s status=%s result=%q\n", updated.ID, updated.Status, string(updated.Result))

	// 6. Confirm the task persisted through a "restart" by reopening the store.
	store.Close()
	store2, err := runtime.NewStore(dbPath)
	if err != nil {
		log.Error("failed to reopen store", "error", err)
		os.Exit(1)
	}
	defer store2.Close()

	recovered, err := store2.Get(task.ID)
	if err != nil {
		log.Error("failed to recover task after restart", "id", task.ID, "error", err)
		os.Exit(1)
	}
	fmt.Printf("recovered after restart: id=%s status=%s result=%q\n", recovered.ID, recovered.Status, string(recovered.Result))

	if recovered.Status != runtime.TaskStatusCompleted || string(recovered.Result) != "hello ankent" {
		log.Error("recovered task state does not match expected")
		os.Exit(1)
	}

	fmt.Println("ok: core runtime milestone complete")
}
