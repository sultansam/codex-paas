package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Config struct {
	PollInterval  time.Duration
	StepDelay     time.Duration
	WorkspaceRoot string
}

type Runner struct {
	db  *pgxpool.Pool
	cfg Config
}

type deploymentJob struct {
	ID            string
	ProjectID     string
	ApplicationID string
	Number        int
	Metadata      map[string]any
	HealthPath    string
	InternalPort  int
}

type deploymentStep struct {
	ID       string
	Type     string
	Order    int
	Messages []string
}

func New(db *pgxpool.Pool, cfg Config) *Runner {
	if cfg.PollInterval == 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.StepDelay == 0 {
		cfg.StepDelay = time.Second
	}
	if cfg.WorkspaceRoot == "" {
		cfg.WorkspaceRoot = "../.."
	}
	return &Runner{db: db, cfg: cfg}
}

func (r *Runner) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.PollInterval)
	defer ticker.Stop()

	log.Printf("deployment worker loop started")
	for {
		select {
		case <-ctx.Done():
			log.Printf("deployment worker loop stopped")
			return
		case <-ticker.C:
			if err := r.processNext(ctx); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				log.Printf("process deployment: %v", err)
			}
		}
	}
}

func (r *Runner) RunOne(ctx context.Context, deploymentID string) error {
	job, err := r.claimDeploymentByID(ctx, deploymentID)
	if err != nil {
		return err
	}
	return r.execute(ctx, job)
}

func (r *Runner) processNext(ctx context.Context) error {
	job, err := r.claimNextDeployment(ctx)
	if err != nil {
		return err
	}
	return r.execute(ctx, job)
}

func (r *Runner) claimNextDeployment(ctx context.Context) (deploymentJob, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return deploymentJob{}, err
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
		SELECT d.id, d.project_id, d.application_id, d.deployment_number, d.metadata,
			a.health_check_path,
			COALESCE((a.ports->0->>'internal')::int, 8080) AS internal_port
		FROM deployments d
		JOIN applications a ON a.id = d.application_id
		WHERE d.status = 'pending'
		ORDER BY d.created_at ASC
		FOR UPDATE SKIP LOCKED
		LIMIT 1
	`)

	var job deploymentJob
	if err := row.Scan(&job.ID, &job.ProjectID, &job.ApplicationID, &job.Number, &job.Metadata, &job.HealthPath, &job.InternalPort); err != nil {
		return deploymentJob{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE deployments
		SET status = 'building'
		WHERE id = $1
	`, job.ID); err != nil {
		return deploymentJob{}, err
	}

	if err := insertLog(ctx, tx, job.ID, nil, "info", "worker", "Deployment claimed by worker"); err != nil {
		return deploymentJob{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return deploymentJob{}, err
	}

	return job, nil
}

func (r *Runner) claimDeploymentByID(ctx context.Context, deploymentID string) (deploymentJob, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return deploymentJob{}, err
	}
	defer tx.Rollback(ctx)

	row := tx.QueryRow(ctx, `
		SELECT d.id, d.project_id, d.application_id, d.deployment_number, d.metadata,
			a.health_check_path,
			COALESCE((a.ports->0->>'internal')::int, 8080) AS internal_port
		FROM deployments d
		JOIN applications a ON a.id = d.application_id
		WHERE d.id = $1 AND d.status = 'pending'
		FOR UPDATE
	`, deploymentID)

	var job deploymentJob
	if err := row.Scan(&job.ID, &job.ProjectID, &job.ApplicationID, &job.Number, &job.Metadata, &job.HealthPath, &job.InternalPort); err != nil {
		return deploymentJob{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE deployments
		SET status = 'building'
		WHERE id = $1
	`, job.ID); err != nil {
		return deploymentJob{}, err
	}

	if err := insertLog(ctx, tx, job.ID, nil, "info", "worker", "Deployment manually claimed by worker"); err != nil {
		return deploymentJob{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return deploymentJob{}, err
	}

	return job, nil
}

func (r *Runner) execute(ctx context.Context, job deploymentJob) error {
	log.Printf("running deployment %s (#%d)", job.ID, job.Number)
	startedAt := time.Now()

	steps, err := r.listSteps(ctx, job.ID)
	if err != nil {
		return r.failDeployment(ctx, job.ID, fmt.Errorf("list steps: %w", err))
	}

	sourcePath, hasSourcePath := stringMetadata(job.Metadata, "source_path")
	if hasSourcePath {
		return r.executeDockerLocal(ctx, job, steps, sourcePath, startedAt)
	}

	for _, step := range steps {
		if step.Type == "deploy" {
			if err := r.updateDeploymentStatus(ctx, job.ID, "deploying"); err != nil {
				return err
			}
		}

		if err := r.runStep(ctx, job.ID, step); err != nil {
			return r.failDeployment(ctx, job.ID, err)
		}
	}

	durationMs := int(time.Since(startedAt).Milliseconds())
	if _, err := r.db.Exec(ctx, `
		UPDATE deployments
		SET status = 'success', duration_ms = $2, finished_at = NOW()
		WHERE id = $1
	`, job.ID, durationMs); err != nil {
		return err
	}

	if _, err := r.db.Exec(ctx, `
		UPDATE applications
		SET status = 'active', current_version = COALESCE(
			(SELECT git_commit_sha FROM deployments WHERE id = $2),
			CONCAT('deployment-', (SELECT deployment_number FROM deployments WHERE id = $2))
		), deployed_at = NOW()
		WHERE id = $1
	`, job.ApplicationID, job.ID); err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, level, source, message)
		VALUES ($1, 'info', 'worker', 'Deployment completed successfully')
	`, job.ID)
	return err
}

func (r *Runner) executeDockerLocal(ctx context.Context, job deploymentJob, steps []deploymentStep, sourcePath string, startedAt time.Time) error {
	sourceDir, err := r.resolveSourcePath(sourcePath)
	if err != nil {
		return r.failDeployment(ctx, job.ID, err)
	}

	imageTag := fmt.Sprintf("paas-local/%s:%s", shortID(job.ApplicationID), shortID(job.ID))
	containerName := fmt.Sprintf("paas-%s", shortID(job.ApplicationID))
	hostPort, err := freePort()
	if err != nil {
		return r.failDeployment(ctx, job.ID, err)
	}

	for _, step := range steps {
		if err := r.startStep(ctx, job.ID, step); err != nil {
			return r.failDeployment(ctx, job.ID, err)
		}

		switch step.Type {
		case "clone":
			err = r.runSourceStep(ctx, job.ID, step, sourceDir)
		case "build":
			err = r.runBuildStep(ctx, job.ID, step, sourceDir, imageTag)
		case "deploy":
			if statusErr := r.updateDeploymentStatus(ctx, job.ID, "deploying"); statusErr != nil {
				return r.failDeployment(ctx, job.ID, statusErr)
			}
			err = r.runDeployStep(ctx, job, step, imageTag, containerName, hostPort)
		case "verify":
			err = r.runVerifyStep(ctx, job.ID, step, hostPort, job.HealthPath)
		default:
			err = r.runDummyStepBody(ctx, job.ID, step)
		}

		if err != nil {
			_ = r.failStep(ctx, step.ID, err)
			return r.failDeployment(ctx, job.ID, err)
		}

		if err := r.finishStep(ctx, step.ID); err != nil {
			return r.failDeployment(ctx, job.ID, err)
		}
	}

	durationMs := int(time.Since(startedAt).Milliseconds())
	if _, err := r.db.Exec(ctx, `
		UPDATE deployments
		SET status = 'success', duration_ms = $2, finished_at = NOW()
		WHERE id = $1
	`, job.ID, durationMs); err != nil {
		return err
	}

	if _, err := r.db.Exec(ctx, `
		UPDATE applications
		SET status = 'active', current_version = COALESCE(
			(SELECT git_commit_sha FROM deployments WHERE id = $2),
			CONCAT('deployment-', (SELECT deployment_number FROM deployments WHERE id = $2))
		), deployed_at = NOW()
		WHERE id = $1
	`, job.ApplicationID, job.ID); err != nil {
		return err
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, level, source, message, metadata)
		VALUES ($1, 'info', 'worker', 'Docker deployment completed successfully', $2)
	`, job.ID, map[string]any{
		"url":            fmt.Sprintf("http://localhost:%d", hostPort),
		"container_name": containerName,
		"image":          imageTag,
	})
	return err
}

func (r *Runner) runStep(ctx context.Context, deploymentID string, step deploymentStep) error {
	if err := r.startStep(ctx, deploymentID, step); err != nil {
		return err
	}

	if err := r.runDummyStepBody(ctx, deploymentID, step); err != nil {
		return err
	}

	return r.finishStep(ctx, step.ID)
}

func (r *Runner) startStep(ctx context.Context, deploymentID string, step deploymentStep) error {
	if _, err := r.db.Exec(ctx, `
		UPDATE deployment_steps
		SET status = 'running', started_at = NOW()
		WHERE id = $1
	`, step.ID); err != nil {
		return err
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, step_id, level, source, message)
		VALUES ($1, $2, 'info', $3, $4)
	`, deploymentID, step.ID, step.Type, fmt.Sprintf("%s step started", step.Type))
	return err
}

func (r *Runner) runDummyStepBody(ctx context.Context, deploymentID string, step deploymentStep) error {
	for _, message := range step.Messages {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.cfg.StepDelay):
		}

		if _, err := r.db.Exec(ctx, `
			INSERT INTO deployment_logs (deployment_id, step_id, level, source, message)
			VALUES ($1, $2, 'info', $3, $4)
		`, deploymentID, step.ID, step.Type, message); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runner) finishStep(ctx context.Context, stepID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE deployment_steps
		SET status = 'success', finished_at = NOW()
		WHERE id = $1
	`, stepID)
	return err
}

func (r *Runner) failStep(ctx context.Context, stepID string, cause error) error {
	_, err := r.db.Exec(ctx, `
		UPDATE deployment_steps
		SET status = 'failed', finished_at = NOW(), error_message = $2
		WHERE id = $1
	`, stepID, cause.Error())
	return err
}

func (r *Runner) runSourceStep(ctx context.Context, deploymentID string, step deploymentStep, sourceDir string) error {
	return r.log(ctx, deploymentID, &step.ID, "info", "clone", fmt.Sprintf("Using local source %s", sourceDir), nil)
}

func (r *Runner) runBuildStep(ctx context.Context, deploymentID string, step deploymentStep, sourceDir, imageTag string) error {
	if err := r.log(ctx, deploymentID, &step.ID, "info", "build", fmt.Sprintf("Building Docker image %s", imageTag), nil); err != nil {
		return err
	}
	return r.runCommand(ctx, deploymentID, &step.ID, "build", sourceDir, "docker", "build", "-t", imageTag, ".")
}

func (r *Runner) runDeployStep(ctx context.Context, job deploymentJob, step deploymentStep, imageTag, containerName string, hostPort int) error {
	_ = r.runCommand(ctx, job.ID, &step.ID, "deploy", "", "docker", "rm", "-f", containerName)

	if err := r.runCommand(
		ctx,
		job.ID,
		&step.ID,
		"deploy",
		"",
		"docker",
		"run",
		"-d",
		"--name", containerName,
		"--label", "paas.managed=true",
		"--label", "paas.application_id="+job.ApplicationID,
		"--label", "paas.deployment_id="+job.ID,
		"-p", fmt.Sprintf("127.0.0.1:%d:%d", hostPort, job.InternalPort),
		imageTag,
	); err != nil {
		return err
	}

	if _, err := r.db.Exec(ctx, `
		UPDATE application_instances
		SET status = 'stopped', stopped_at = NOW()
		WHERE application_id = $1 AND status IN ('starting', 'running')
	`, job.ApplicationID); err != nil {
		return err
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO application_instances (application_id, instance_id, region, status, metadata)
		VALUES ($1, $2, 'local', 'running', $3)
	`, job.ApplicationID, containerName+"-"+shortID(job.ID), map[string]any{
		"container_name": containerName,
		"image":          imageTag,
		"host_port":      hostPort,
		"internal_port":  job.InternalPort,
		"url":            fmt.Sprintf("http://localhost:%d", hostPort),
	})
	return err
}

func (r *Runner) runVerifyStep(ctx context.Context, deploymentID string, step deploymentStep, hostPort int, healthPath string) error {
	if healthPath == "" {
		healthPath = "/"
	}
	url := fmt.Sprintf("http://localhost:%d%s", hostPort, healthPath)
	if err := r.log(ctx, deploymentID, &step.ID, "info", "verify", fmt.Sprintf("Checking %s", url), nil); err != nil {
		return err
	}

	client := http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(20 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				return r.log(ctx, deploymentID, &step.ID, "info", "verify", fmt.Sprintf("Health check passed with HTTP %d", resp.StatusCode), nil)
			}
			lastErr = fmt.Errorf("health check returned HTTP %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("health check failed: %w", lastErr)
}

func (r *Runner) runCommand(ctx context.Context, deploymentID string, stepID *string, source, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan error, 2)
	go r.scanCommandOutput(ctx, deploymentID, stepID, source, "info", stdout, done)
	go r.scanCommandOutput(ctx, deploymentID, stepID, source, "warn", stderr, done)

	scanErr1 := <-done
	scanErr2 := <-done
	waitErr := cmd.Wait()
	if scanErr1 != nil {
		return scanErr1
	}
	if scanErr2 != nil {
		return scanErr2
	}
	if waitErr != nil {
		return waitErr
	}
	return nil
}

func (r *Runner) scanCommandOutput(ctx context.Context, deploymentID string, stepID *string, source, level string, pipe any, done chan<- error) {
	reader, ok := pipe.(interface{ Read([]byte) (int, error) })
	if !ok {
		done <- fmt.Errorf("invalid command pipe")
		return
	}

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		if err := r.log(ctx, deploymentID, stepID, level, source, scanner.Text(), nil); err != nil {
			done <- err
			return
		}
	}
	done <- scanner.Err()
}

func (r *Runner) listSteps(ctx context.Context, deploymentID string) ([]deploymentStep, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, step_type, step_order
		FROM deployment_steps
		WHERE deployment_id = $1
		ORDER BY step_order ASC
	`, deploymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	steps := make([]deploymentStep, 0)
	for rows.Next() {
		var step deploymentStep
		if err := rows.Scan(&step.ID, &step.Type, &step.Order); err != nil {
			return nil, err
		}
		step.Messages = dummyMessages(step.Type)
		steps = append(steps, step)
	}

	return steps, rows.Err()
}

func dummyMessages(stepType string) []string {
	switch stepType {
	case "clone":
		return []string{
			"Resolving repository metadata",
			"Fetching source archive",
			"Source prepared",
		}
	case "build":
		return []string{
			"Detecting runtime",
			"Installing dependencies",
			"Building application image",
			"Build artifact created",
		}
	case "deploy":
		return []string{
			"Allocating runtime slot",
			"Starting new application instance",
			"Routing traffic to new instance",
		}
	case "verify":
		return []string{
			"Running health check",
			"Health check returned 200",
			"Deployment verified",
		}
	default:
		return []string{"Step completed"}
	}
}

func (r *Runner) updateDeploymentStatus(ctx context.Context, deploymentID, status string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE deployments
		SET status = $2
		WHERE id = $1
	`, deploymentID, status)
	return err
}

func (r *Runner) resolveSourcePath(sourcePath string) (string, error) {
	root, err := filepath.Abs(r.cfg.WorkspaceRoot)
	if err != nil {
		return "", err
	}
	candidate := sourcePath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, sourcePath)
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("source_path must be inside workspace root")
	}
	return candidate, nil
}

func (r *Runner) log(ctx context.Context, deploymentID string, stepID *string, level, source, message string, metadata map[string]any) error {
	if metadata == nil {
		metadata = map[string]any{}
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, step_id, level, source, message, metadata)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, deploymentID, stepID, level, source, message, metadata)
	return err
}

func (r *Runner) failDeployment(ctx context.Context, deploymentID string, cause error) error {
	message := cause.Error()
	_, _ = r.db.Exec(ctx, `
		UPDATE deployments
		SET status = 'failed', finished_at = NOW()
		WHERE id = $1
	`, deploymentID)
	_, _ = r.db.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, level, source, message)
		VALUES ($1, 'error', 'worker', $2)
	`, deploymentID, message)
	return cause
}

func stringMetadata(metadata map[string]any, key string) (string, bool) {
	value, ok := metadata[key]
	if !ok {
		return "", false
	}
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	return text, text != ""
}

func shortID(id string) string {
	id = strings.ReplaceAll(id, "-", "")
	if len(id) <= 12 {
		return id
	}
	return id[:12]
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()

	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("could not determine free port")
	}
	return address.Port, nil
}

func insertLog(ctx context.Context, tx pgx.Tx, deploymentID string, stepID *string, level, source, message string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO deployment_logs (deployment_id, step_id, level, source, message)
		VALUES ($1, $2, $3, $4, $5)
	`, deploymentID, stepID, level, source, message)
	return err
}
