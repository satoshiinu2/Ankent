package main

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/satoshiinu/ankent/internal/cognitive"
	"github.com/satoshiinu/ankent/internal/config"
	"github.com/satoshiinu/ankent/internal/identity"
	"github.com/satoshiinu/ankent/internal/llm"
	"github.com/satoshiinu/ankent/internal/nim"
	"github.com/satoshiinu/ankent/internal/runtime"
	"github.com/satoshiinu/ankent/internal/session"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	// 1. Load .env file if present.
	_ = config.LoadEnvFile(".env")

	// 2. Open (or create) the SQLite store.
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

	// 3. Initialize LLM provider (NVIDIA NIM).
	nimCfg := nim.LoadConfig()
	nimClient := nim.NewClient(nimCfg)
	var provider llm.Provider = nim.NewLLMAdapter(nimClient)

	// 4. Initialize identity manager.
	identityPath := os.Getenv("ANKENT_IDENTITY_FILE")
	if identityPath == "" {
		identityPath = "./identity.md"
	}
	idMgr := identity.NewManager(store, identityPath)
	if _, err := idMgr.Load(); err != nil {
		log.Error("failed to load identity", "error", err)
		os.Exit(1)
	}

	// 5. Initialize session manager.
	sessMgr := session.NewManager(store)

	// 6. Initialize cognitive core.
	core := cognitive.NewCore(store, provider, idMgr, sessMgr)

	// 7. Initialize budget limits (from env or defaults).
	if err := initBudget(store); err != nil {
		log.Error("failed to init budget", "error", err)
		os.Exit(1)
	}

	// 8. Create or resume a session.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sessID := os.Getenv("ANKENT_SESSION_ID")
	var sess *runtime.Session
	if sessID != "" {
		var err error
		sess, err = sessMgr.Get(sessID)
		if err != nil {
			log.Warn("session not found, creating new", "id", sessID, "error", err)
			sess = nil
		}
	}
	if sess == nil {
		title := os.Getenv("ANKENT_SESSION_TITLE")
		if title == "" {
			title = fmt.Sprintf("Session %s", timeNowStr())
		}
		sess, err = sessMgr.Create(runtime.NextID(), title)
		if err != nil {
			log.Error("failed to create session", "error", err)
			os.Exit(1)
		}
		sessID = sess.ID
	}
	fmt.Printf("Ankent session started (id: %s)\n", sess.ID)
	fmt.Printf("Title: %s\n", sess.Title)
	fmt.Println("Type your message and press Enter. Commands: /exit, /help, /session, /goal, /identity, /budget, /activity, /plan, /execution, /cancel, /approve")
	fmt.Println("Press Ctrl+C to exit.")
	fmt.Println()

	// 9. Show unread autonomous activity notifications at startup.
	unreadCount, err := core.GetUnreadActivityCount()
	if err != nil {
		log.Warn("failed to check unread activities", "error", err)
	}
	if unreadCount > 0 {
		activities, err := core.ListUnreadActivities(5)
		if err != nil {
			log.Warn("failed to list activities", "error", err)
		} else {
			fmt.Printf("*** %d unread autonomous activity notification(s) ***\n", unreadCount)
			for _, a := range activities {
				fmt.Printf("  [%s] %s (trigger: %s)\n", a.CreatedAt.Format("2006-01-02 15:04"), a.Summary, a.TriggerType)
			}
			fmt.Println()
		}
	}

	// 10. Interactive REPL loop.
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)

	for {
		fmt.Print("ankent> ")
		if !scanner.Scan() {
			break // EOF
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		// Handle special commands.
		if strings.HasPrefix(input, "/") {
			handled, shouldExit, err := handleCommand(input, core, sessMgr, idMgr, store, sessID, log)
			if err != nil {
				log.Error("command error", "error", err)
			}
			if shouldExit {
				break
			}
			if handled {
				continue
			}
			// Unknown command: fall through to normal processing.
		}

		// Check budget before LLM call.
		ok, err := core.CheckBudget("cycle", "api_calls")
		if err != nil {
			log.Warn("budget check failed", "error", err)
		} else if !ok {
			fmt.Println("Budget limit reached for this cycle. LLM autonomous activity is paused.")
			fmt.Println("You can still chat, but autonomous tasks are suspended until the budget resets.")
			fmt.Println()
			continue
		}

		// Process user input through cognitive core.
		response, err := core.HandleInput(ctx, sessID, input)
		if err != nil {
			if ctx.Err() != nil {
				fmt.Println("Session interrupted.")
				break
			}
			log.Error("failed to process input", "error", err)
			fmt.Printf("Error: %v\n", err)
			continue
		}

		// Consume budget for the LLM call.
		_ = core.ConsumeBudget("cycle", "api_calls", 1)

		fmt.Println(response)
		fmt.Println()
	}

	fmt.Println("Ankent session ended. Goodbye!")
}

// handleCommand processes special commands starting with /.
// Returns (handled, shouldExit, error).
func handleCommand(input string, core *cognitive.Core, sessMgr *session.Manager, idMgr *identity.Manager, store *runtime.Store, sessID string, log *slog.Logger) (bool, bool, error) {
	parts := strings.Fields(input)
	cmd := strings.ToLower(parts[0])

	switch cmd {
	case "/exit", "/quit":
		return true, true, nil

	case "/help":
		fmt.Println("Available commands:")
		fmt.Println("  /exit, /quit    - Exit the session")
		fmt.Println("  /help           - Show this help")
		fmt.Println("  /session        - Show current session info")
		fmt.Println("  /session <id>   - Switch to another session")
		fmt.Println("  /sessions       - List all sessions")
		fmt.Println("  /goal           - List active goals")
		fmt.Println("  /goal <text>    - Create a new goal")
		fmt.Println("  /identity       - Show current identity")
		fmt.Println("  /budget         - Show budget status")
		fmt.Println("  /activity       - Show unread autonomous activities")
		fmt.Println("  /activity read <id> - Mark an activity as read")
		fmt.Println("  /plan               - List all plans")
		fmt.Println("  /plan <id>          - Show plan details and steps")
		fmt.Println("  /execution          - List all executions")
		fmt.Println("  /execution <id>     - Show execution details")
		fmt.Println("  /cancel <id>        - Cancel a running execution")
		fmt.Println("  /approve <id>       - Approve a pending execution")
		return true, false, nil

	case "/session":
		if len(parts) > 1 {
			// Switch session.
			newSess, err := sessMgr.Get(parts[1])
			if err != nil {
				return true, false, fmt.Errorf("session not found: %s", parts[1])
			}
			sessID = newSess.ID
			fmt.Printf("Switched to session: %s (id: %s)\n", newSess.Title, newSess.ID)
		} else {
			s, err := sessMgr.Get(sessID)
			if err != nil {
				return true, false, fmt.Errorf("failed to get session: %w", err)
			}
			fmt.Printf("Current session: %s (id: %s)\n", s.Title, s.ID)
			fmt.Printf("Status: %s, Last active: %s\n", s.Status, s.LastActiveAt.Format("2006-01-02 15:04"))
			if s.Summary != "" {
				fmt.Printf("Summary: %s\n", s.Summary)
			}
		}
		return true, false, nil

	case "/sessions":
		sessions, err := sessMgr.List()
		if err != nil {
			return true, false, fmt.Errorf("failed to list sessions: %w", err)
		}
		fmt.Println("Sessions:")
		for _, s := range sessions {
			marker := ""
			if s.ID == sessID {
				marker = " (current)"
			}
			fmt.Printf("  %s - %s%s\n", s.ID, s.Title, marker)
		}
		return true, false, nil

	case "/goal":
		if len(parts) > 1 {
			goalText := strings.Join(parts[1:], " ")
			goal, err := core.MotivationCreateGoal(goalText, "user_request", 1)
			if err != nil {
				return true, false, fmt.Errorf("failed to create goal: %w", err)
			}
			fmt.Printf("Goal created: %s (id: %s)\n", goal.Description, goal.ID)
		} else {
			goals, err := core.MotivationListActiveGoals()
			if err != nil {
				return true, false, fmt.Errorf("failed to list goals: %w", err)
			}
			if len(goals) == 0 {
				fmt.Println("No active goals.")
			} else {
				fmt.Println("Active goals:")
				for _, g := range goals {
					fmt.Printf("  %s - %s (priority: %d)\n", g.ID, g.Description, g.Priority)
				}
			}
		}
		return true, false, nil

	case "/identity":
		id := idMgr.Get()
		if id == nil {
			return true, false, fmt.Errorf("identity not loaded")
		}
		fmt.Println("Identity:")
		fmt.Printf("  Name: %s\n", id.Name)
		fmt.Printf("  Self-awareness: %s\n", id.SelfAwareness)
		fmt.Println("  Principles:")
		for _, p := range id.Principles {
			fmt.Printf("    - %s\n", p)
		}
		fmt.Println("  Values:")
		for _, v := range id.Values {
			fmt.Printf("    - %s\n", v)
		}
		fmt.Println("  Interests:")
		for _, i := range id.Interests {
			fmt.Printf("    - %s\n", i)
		}
		return true, false, nil

	case "/budget":
		limits, err := store.ListBudgetLimits()
		if err != nil {
			return true, false, fmt.Errorf("failed to list budgets: %w", err)
		}
		fmt.Println("Budget status:")
		for _, b := range limits {
			pct := 0
			if b.LimitValue > 0 {
				pct = b.CurrentValue * 100 / b.LimitValue
			}
			status := "OK"
			if b.CurrentValue >= b.LimitValue {
				status = "LIMIT REACHED"
			}
			fmt.Printf("  %s/%s: %d/%d (%d%%) - %s, resets at %s\n",
				b.Scope, b.Metric, b.CurrentValue, b.LimitValue, pct, status, b.ResetAt.Format("2006-01-02 15:04"))
		}
		return true, false, nil

	case "/activity":
		if len(parts) > 2 && parts[1] == "read" {
			if err := core.MarkActivityRead(parts[2]); err != nil {
				return true, false, fmt.Errorf("failed to mark activity as read: %w", err)
			}
			fmt.Printf("Activity %s marked as read.\n", parts[2])
		} else {
			count, err := core.GetUnreadActivityCount()
			if err != nil {
				return true, false, fmt.Errorf("failed to count activities: %w", err)
			}
			fmt.Printf("Unread activities: %d\n", count)
			if count > 0 {
				activities, err := core.ListUnreadActivities(10)
				if err != nil {
					return true, false, fmt.Errorf("failed to list activities: %w", err)
				}
				for _, a := range activities {
					fmt.Printf("  %s [%s] %s (trigger: %s)\n", a.ID[:8], a.CreatedAt.Format("2006-01-02 15:04"), a.Summary, a.TriggerType)
				}
			}
		}
		return true, false, nil

	case "/plan":
		if len(parts) > 1 {
			// Show plan details with steps.
			planID := parts[1]
			plan, err := core.GetPlan(planID)
			if err != nil {
				return true, false, fmt.Errorf("failed to get plan: %w", err)
			}
			fmt.Printf("Plan: %s (id: %s)\n", plan.Description, plan.ID)
			fmt.Printf("  Status: %s, Priority: %d\n", plan.Status, plan.Priority)
			fmt.Printf("  Project: %s, Session: %s\n", plan.ProjectID, plan.SessionID)
			fmt.Printf("  Created: %s\n", plan.CreatedAt.Format("2006-01-02 15:04"))
			steps, err := core.GetPlanSteps(planID)
			if err != nil {
				return true, false, fmt.Errorf("failed to get plan steps: %w", err)
			}
			fmt.Printf("  Steps (%d):\n", len(steps))
			for _, s := range steps {
				marker := "  "
				switch s.Status {
				case runtime.PlanStepStatusCompleted:
					marker = "[✓]"
				case runtime.PlanStepStatusFailed:
					marker = "[✗]"
				case runtime.PlanStepStatusRunning:
					marker = "[→]"
				}
				fmt.Printf("    %s %s - %s (tool: %s, deps: %v)\n", marker, s.ID[:8], s.Description, s.ToolID, s.DependsOn)
			}
		} else {
			// List all plans.
			plans, err := store.ListPlans("", "")
			if err != nil {
				return true, false, fmt.Errorf("failed to list plans: %w", err)
			}
			if len(plans) == 0 {
				fmt.Println("No plans.")
			} else {
				fmt.Println("Plans:")
				for _, p := range plans {
					fmt.Printf("  %s - %s (status: %s, priority: %d)\n", p.ID[:8], p.Description, p.Status, p.Priority)
				}
			}
		}
		return true, false, nil

	default:
		fmt.Printf("Unknown command: %s. Type /help for available commands.\n", cmd)
		return true, false, nil
	}
}

// initBudget initializes default budget limits if they don't exist.
func initBudget(store *runtime.Store) error {
	now := time.Now()
	dayReset := now.Add(24 * time.Hour).Truncate(time.Hour)
	cycleReset := now.Add(1 * time.Hour).Truncate(time.Hour)

	defaults := []struct {
		scope  string
		metric string
		limit  int
		reset  string
	}{
		{"cycle", "api_calls", 50, cycleReset.Format(time.RFC3339Nano)},
		{"cycle", "tokens", 100000, cycleReset.Format(time.RFC3339Nano)},
		{"cycle", "execution_seconds", 300, cycleReset.Format(time.RFC3339Nano)},
		{"day", "api_calls", 500, dayReset.Format(time.RFC3339Nano)},
		{"day", "tokens", 1000000, dayReset.Format(time.RFC3339Nano)},
	}

	for _, d := range defaults {
		existing, err := store.GetBudgetLimitByScopeMetric(d.scope, d.metric)
		if err == nil {
			// Already exists, skip.
			_ = existing
			continue
		}
		if err != runtime.ErrTaskNotFound {
			return err
		}
		resetTime, err := time.Parse(time.RFC3339Nano, d.reset)
		if err != nil {
			return err
		}
		limit := runtime.NewBudgetLimit(runtime.NextID(), d.scope, d.metric, d.limit, resetTime)
		if err := store.InsertBudgetLimit(limit); err != nil {
			return err
		}
	}
	return nil
}

func timeNowStr() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

// These methods are exposed on Core for CLI command handling.
// They delegate to the internal engines.
