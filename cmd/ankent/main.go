package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/satoshiinu/ankent/internal/config"
	"github.com/satoshiinu/ankent/internal/nim"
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

	// Load .env file if present. Environment variables already set take
	// precedence over values in .env.
	_ = config.LoadEnvFile(".env")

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

	// 2. Create the runtime and register an agent with the selected executor.
	rt := runtime.NewRuntime(store)
	agent := runtime.NewAgent("agent-1")

	executorType := os.Getenv("ANKENT_EXECUTOR")
	if executorType == "" {
		executorType = "echo"
	}

	switch executorType {
	case "echo":
		agent.RegisterExecutor("echo", &echoExecutor{})
	case "nim":
		cfg := nim.LoadConfig()
		nimClient := nim.NewClient(cfg)
		if cfg.APIKey == "" {
			log.Error("NVIDIA_API_KEY is required when ANKENT_EXECUTOR=nim")
			os.Exit(1)
		}
		agent.RegisterExecutor("nim", nimClient)
	default:
		log.Error("unknown executor", "executor", executorType, "valid", "echo, nim")
		os.Exit(1)
	}
	rt.RegisterAgent(agent)

	// 3. Create a coordinator bound to the runtime.
	coord := runtime.NewCoordinator("coord-1", rt)

	ctx := context.Background()

	// 4. Coordinator creates a task and persists it.
	taskType := os.Getenv("ANKENT_TASK_TYPE")
	if taskType == "" {
		taskType = executorType
	}
	taskPayload := []byte(os.Getenv("ANKENT_TASK_PAYLOAD"))
	if len(taskPayload) == 0 {
		taskPayload = []byte("hello ankent")
	}
	taskPriority := 1
	task, err := coord.CreateTask(ctx, taskType, taskPriority, taskPayload)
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

	if recovered.Status != runtime.TaskStatusCompleted || string(recovered.Result) != string(taskPayload) {
		log.Error("recovered task state does not match expected")
		os.Exit(1)
	}

	fmt.Println("ok: core runtime milestone complete")
}
