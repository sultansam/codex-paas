package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"paas-indonesia/apps/worker/internal/config"
	"paas-indonesia/apps/worker/internal/runner"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		log.Fatalf("ping database: %v", err)
	}

	deploymentRunner := runner.New(db, runner.Config{
		PollInterval:  2 * time.Second,
		StepDelay:     800 * time.Millisecond,
		WorkspaceRoot: cfg.WorkspaceRoot,
	})

	go deploymentRunner.Run(ctx)

	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"data": map[string]any{
				"status": "ok",
				"time":   time.Now().UTC().Format(time.RFC3339),
			},
		})
	})

	mux.HandleFunc("POST /internal/deployments/{deployment_id}/run", func(w http.ResponseWriter, r *http.Request) {
		deploymentID := r.PathValue("deployment_id")
		if deploymentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{
					"code":    "DEPLOYMENT_ID_REQUIRED",
					"message": "deployment_id is required",
				},
			})
			return
		}

		if err := deploymentRunner.RunOne(r.Context(), deploymentID); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error": map[string]any{
					"code":    "DEPLOYMENT_RUN_FAILED",
					"message": err.Error(),
				},
			})
			return
		}

		writeJSON(w, http.StatusAccepted, map[string]any{
			"data": map[string]any{
				"deployment_id": deploymentID,
				"status":        "accepted",
			},
		})
	})

	log.Printf("worker listening on %s", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, mux); err != nil {
		log.Fatalf("worker stopped: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
