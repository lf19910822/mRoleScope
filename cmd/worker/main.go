package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mrolescope/internal/aimodel"
	"mrolescope/internal/aitrend"
	"mrolescope/internal/collector"
	"mrolescope/internal/config"
	"mrolescope/internal/jdanalysis"
	"mrolescope/internal/jdserving"
	"mrolescope/internal/jobsync"
)

func main() {
	arguments := os.Args[1:]
	if len(arguments) > 0 {
		switch arguments[0] {
		case "sync":
			runSync(arguments[1:])
			return
		case "analyze":
			runPendingAnalysis(arguments[1:])
			return
		case "analyze-ai":
			runAIAnalysis(arguments[1:])
			return
		case "validate-ai-model-profiles":
			runAIModelProfilePreflight(arguments[1:])
			return
		case "review-ai":
			runAIReview(arguments[1:])
			return
		case "audit-ai":
			runAIOutputAudit(arguments[1:])
			return
		case "backfill-versioned-content":
			runVersionedContentBackfill(arguments[1:])
			return
		case "repair-observation":
			runObservationRepair(arguments[1:])
			return
		case "dictionary-v0.1":
			runV01Dictionary(arguments[1:])
			return
		case "dictionary-v0.2":
			runV02Dictionary(arguments[1:])
			return
		case "dictionary-v0.3":
			runV03Dictionary(arguments[1:])
			return
		case "dictionary-v0.4":
			runV04Dictionary(arguments[1:])
			return
		case "analyze-candidate-v0.1":
			runV01CandidateAnalysis(arguments[1:])
			return
		case "analyze-candidate-v0.2":
			runV02CandidateAnalysis(arguments[1:])
			return
		case "analyze-candidate-v0.3":
			runV03CandidateAnalysis(arguments[1:])
			return
		case "analyze-candidate-v0.4":
			runV04CandidateAnalysis(arguments[1:])
			return
		case "release-v0.2":
			runV02ReleaseLifecycle(arguments[1:])
			return
		case "release-v0.3":
			runV03ReleaseUpgrade(arguments[1:])
			return
		case "release-v0.4":
			runV04ReleaseUpgrade(arguments[1:])
			return
		}
	}
	// Preserve the reviewed synchronization helper's existing flag-only
	// invocation while making new analysis execution explicit.
	runSync(arguments)
}

type aiAnalysisOperation string

const aiOutputAuditRoot = "/var/lib/mrolescope/ai-output-audit"

const (
	aiAnalysisOperationExpand                       aiAnalysisOperation = "expand"
	aiAnalysisOperationPrepareOutputAuditDiagnostic aiAnalysisOperation = "prepare-output-audit-diagnostic"
	aiAnalysisOperationPrepareTrial                 aiAnalysisOperation = "prepare-trial"
	aiAnalysisOperationPublish                      aiAnalysisOperation = "publish"
	aiAnalysisOperationRunOutputAuditDiagnostic     aiAnalysisOperation = "run-output-audit-diagnostic"
	aiAnalysisOperationRunTrial                     aiAnalysisOperation = "run-trial"
	aiAnalysisOperationStatus                       aiAnalysisOperation = "status"
)

// parseAIAnalysisOperation deliberately provides no escape hatch for a model,
// prompt, SQL statement, path, price, body ID, payload, or credential. The
// root-owned helper/Compose service selects one of these exact verbs.
func parseAIAnalysisOperation(arguments []string) (aiAnalysisOperation, error) {
	if len(arguments) != 1 {
		return "", fmt.Errorf("analyze-ai accepts exactly one fixed operation")
	}
	switch aiAnalysisOperation(arguments[0]) {
	case aiAnalysisOperationPrepareOutputAuditDiagnostic,
		aiAnalysisOperationPrepareTrial,
		aiAnalysisOperationRunOutputAuditDiagnostic,
		aiAnalysisOperationRunTrial,
		aiAnalysisOperationExpand,
		aiAnalysisOperationPublish,
		aiAnalysisOperationStatus:
		return aiAnalysisOperation(arguments[0]), nil
	default:
		return "", fmt.Errorf("analyze-ai operation is not allowlisted")
	}
}

func runAIAnalysis(arguments []string) {
	operation, err := parseAIAnalysisOperation(arguments)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(2)
	}
	// Reject a missing provider credential before configuration or database
	// initialization. A trial cannot make progress without it, and this keeps
	// the failure local without creating a path that could construct a client.
	if aiAnalysisOperationRequiresCredential(operation) && strings.TrimSpace(os.Getenv("MROLESCOPE_QWEN_API_KEY")) == "" {
		slog.Error("AI model credential is not configured")
		os.Exit(1)
	}
	workspaceID := os.Getenv("MROLESCOPE_QWEN_WORKSPACE_ID")
	if _, err := jdanalysis.QwenBeijingWorkspaceCompatibleBaseURL(workspaceID); err != nil {
		slog.Error("AI model workspace is not configured")
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid AI analysis configuration")
		os.Exit(1)
	}
	modelProfile, err := workerJDAnalysisModelProfile(cfg)
	if err != nil {
		slog.Error("AI model profile configuration is invalid")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("AI analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	switch operation {
	case aiAnalysisOperationPrepareOutputAuditDiagnostic:
		prepared, err := repository.PrepareControlledAIOutputAuditDiagnosticForProfile(ctx, workspaceID, modelProfile)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err))
			os.Exit(1)
		}
		slog.Info("controlled AI output-audit diagnostic prepared",
			"configuration_id", prepared.Configuration.ID,
			"queued", prepared.Queued,
			"reused", prepared.Reused,
		)
	case aiAnalysisOperationPrepareTrial:
		prepared, err := repository.PrepareControlledAITrialForProfile(ctx, workspaceID, modelProfile)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err))
			os.Exit(1)
		}
		slog.Info("controlled AI trial prepared",
			"configuration_id", prepared.Configuration.ID,
			"budget_group_id", prepared.BudgetGroupID,
			"queued", prepared.Queued,
			"reused", prepared.Reused,
		)
	case aiAnalysisOperationRunTrial:
		runControlledAITrial(ctx, repository, workspaceID, modelProfile)
	case aiAnalysisOperationRunOutputAuditDiagnostic:
		runControlledAIOutputAuditDiagnostic(ctx, repository, workspaceID, modelProfile)
	case aiAnalysisOperationExpand:
		configurationID, err := repository.ControlledAITrialConfigurationIDForProfile(ctx, workspaceID, modelProfile)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err))
			os.Exit(1)
		}
		summary, err := repository.ExpandAIConfiguration(ctx, configurationID)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err), "configuration_id", configurationID)
			os.Exit(1)
		}
		slog.Info("controlled AI profile expansion completed",
			"configuration_id", summary.AIConfigurationID,
			"existing_expansion_work", summary.ExistingExpansionWorkCount,
			"queued", summary.Queued,
		)
	case aiAnalysisOperationPublish:
		configurationID, err := repository.ControlledAITrialConfigurationIDForProfile(ctx, workspaceID, modelProfile)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err))
			os.Exit(1)
		}
		summary, err := repository.PublishAIConfiguration(ctx, configurationID)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err), "configuration_id", configurationID)
			os.Exit(1)
		}
		slog.Info("controlled AI profile configuration published",
			"configuration_id", summary.AIConfigurationID,
			"trial_body_count", summary.TrialBodyCount,
			"total_work_count", summary.TotalWorkCount,
			"terminal_work_count", summary.TerminalWorkCount,
			"structural_success_count", summary.StructuralSuccessCount,
			"safe_failure_count", summary.SafeFailureCount,
			"attempt_count", summary.AttemptCount,
			"input_token_count", summary.InputTokenCount,
			"output_token_count", summary.OutputTokenCount,
			"charge_nano_rmb", summary.ChargeNanoRMB,
			"publisher", summary.Publisher,
		)
	case aiAnalysisOperationStatus:
		runControlledAITrialStatus(ctx, repository, workspaceID, modelProfile)
	}
}

func workerJDAnalysisModelProfile(cfg config.Config) (aimodel.Profile, error) {
	registry, err := cfg.AIModelRegistry()
	if err != nil {
		return aimodel.Profile{}, err
	}
	return jdanalysis.ResolveJDAnalysisModelProfile(registry)
}

// runAIModelProfilePreflight validates all API and Worker role bindings from
// the exact root-owned Compose environment without opening a database or
// constructing a provider request.
func runAIModelProfilePreflight(arguments []string) {
	if len(arguments) != 0 {
		fmt.Fprintln(os.Stderr, "AI model profile preflight accepts no arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI model profile configuration is invalid")
		os.Exit(1)
	}
	registry, err := cfg.AIModelRegistry()
	if err == nil {
		err = aitrend.ValidateTrendModelRegistry(registry)
	}
	if err == nil {
		_, err = jdanalysis.ResolveJDAnalysisModelProfile(registry)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI model profile configuration is invalid")
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, "AI model profile registry is valid")
}

// parseAIReviewArguments rejects model and configuration selectors. The
// Worker resolves the single approved jd-analysis role at startup.
func parseAIReviewArguments(arguments []string) error {
	if len(arguments) != 0 {
		return fmt.Errorf("review-ai accepts no arguments")
	}
	return nil
}

// runAIReview is intentionally separate from runAIAnalysis: it writes JD
// text only to the directly attached CVM terminal and never through slog,
// systemd, GitHub Actions, or a status operation.
func runAIReview(arguments []string) {
	if err := parseAIReviewArguments(arguments); err != nil {
		fmt.Fprintln(os.Stderr, "AI review operation is not allowlisted")
		os.Exit(2)
	}
	workspaceID := os.Getenv("MROLESCOPE_QWEN_WORKSPACE_ID")
	if _, err := jdanalysis.QwenBeijingWorkspaceCompatibleBaseURL(workspaceID); err != nil {
		fmt.Fprintln(os.Stderr, "AI review workspace is not configured")
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI review configuration is unavailable")
		os.Exit(1)
	}
	modelProfile, err := workerJDAnalysisModelProfile(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI review model profile is unavailable")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI review database is unavailable")
		os.Exit(1)
	}
	defer repository.Close()
	configurationID, err := repository.ControlledAITrialConfigurationIDForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI review candidate is unavailable")
		os.Exit(1)
	}
	if _, err := jdanalysis.RunControlledAIReviewSessionForProfile(ctx, repository, configurationID, modelProfile, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "AI review was not recorded")
		os.Exit(1)
	}
}

func aiAnalysisOperationRequiresCredential(operation aiAnalysisOperation) bool {
	return operation == aiAnalysisOperationRunTrial || operation == aiAnalysisOperationRunOutputAuditDiagnostic
}

func runControlledAITrial(ctx context.Context, repository *jdanalysis.Repository, workspaceID string, modelProfile aimodel.Profile) {
	configurationID, err := repository.ControlledAITrialConfigurationIDForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	runControlledAIConfiguration(ctx, repository, configurationID, workspaceID, modelProfile, "controlled AI profile trial")
}

func runControlledAIOutputAuditDiagnostic(ctx context.Context, repository *jdanalysis.Repository, workspaceID string, modelProfile aimodel.Profile) {
	configurationID, err := repository.ControlledAIOutputAuditDiagnosticConfigurationIDForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	runControlledAIConfiguration(ctx, repository, configurationID, workspaceID, modelProfile, "controlled AI output-audit diagnostic")
}

func runControlledAIConfiguration(ctx context.Context, repository *jdanalysis.Repository, configurationID, workspaceID string, modelProfile aimodel.Profile, operation string) {
	apiKey := strings.TrimSpace(os.Getenv("MROLESCOPE_QWEN_API_KEY"))
	if apiKey == "" {
		slog.Error("AI model credential is not configured")
		os.Exit(1)
	}
	httpClient := &http.Client{Timeout: 90 * time.Second}
	client, err := jdanalysis.NewQwenClientForModelProfile(apiKey, httpClient, workspaceID, modelProfile)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	summary, err := (jdanalysis.AISemanticProcessor{
		Repository:                   repository,
		ModelProfile:                 modelProfile,
		RequirePersistentTrialBudget: true,
		OutputAudit:                  jdanalysis.NewAIOutputAuditStore(aiOutputAuditRoot),
		RequireOutputAudit:           true,
		Runner: jdanalysis.AIModelAttemptRunner{
			Client:    client,
			Estimator: jdanalysis.ConservativeAIInputTokenEstimator{},
		},
	}).ProcessPending(ctx, configurationID)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err), "operation", operation, "configuration_id", configurationID, "run_id", summary.RunID, "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		os.Exit(1)
	}
	slog.Info(operation+" completed", "profile_id", modelProfile.ID, "profile_version", modelProfile.Version, "profile_sha256", modelProfile.SHA256, "configuration_id", configurationID, "run_id", summary.RunID, "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
}

// runAIOutputAudit is intentionally separate from analysis and semantic
// review. It can display raw model output only to a directly attached CVM TTY.
func runAIOutputAudit(arguments []string) {
	if len(arguments) == 1 && arguments[0] == "status" {
		runAIOutputAuditStatus()
		return
	}
	if err := parseAIOutputAuditArguments(arguments); err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit operation is not allowlisted")
		os.Exit(2)
	}
	if !isDirectTerminal(os.Stdin) || !isDirectTerminal(os.Stdout) {
		fmt.Fprintln(os.Stderr, "AI output audit requires a direct terminal")
		os.Exit(2)
	}
	workspaceID := os.Getenv("MROLESCOPE_QWEN_WORKSPACE_ID")
	if _, err := jdanalysis.QwenBeijingWorkspaceCompatibleBaseURL(workspaceID); err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit workspace is not configured")
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit configuration is unavailable")
		os.Exit(1)
	}
	modelProfile, err := workerJDAnalysisModelProfile(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit model profile is unavailable")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit database is unavailable")
		os.Exit(1)
	}
	defer repository.Close()
	configurationIDs, err := repository.ControlledAIOutputAuditConfigurationIDsForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit candidate is unavailable")
		os.Exit(1)
	}
	if _, err := jdanalysis.RunControlledAIOutputAuditSessionForProfile(ctx, repository, jdanalysis.NewAIOutputAuditStore(aiOutputAuditRoot), configurationIDs, modelProfile, true, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "AI output audit was not recorded")
		os.Exit(1)
	}
}

// runAIOutputAuditStatus is the non-interactive, text-free status seam for
// CVM artifact capacity and pending contract-audit counts. Unlike the review
// session, it never opens a response and therefore does not require a TTY.
func runAIOutputAuditStatus() {
	workspaceID := os.Getenv("MROLESCOPE_QWEN_WORKSPACE_ID")
	if _, err := jdanalysis.QwenBeijingWorkspaceCompatibleBaseURL(workspaceID); err != nil {
		slog.Error("AI output audit workspace is not configured")
		os.Exit(1)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("AI output audit configuration is unavailable")
		os.Exit(1)
	}
	modelProfile, err := workerJDAnalysisModelProfile(cfg)
	if err != nil {
		slog.Error("AI output audit model profile is unavailable")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("AI output audit database is unavailable")
		os.Exit(1)
	}
	defer repository.Close()
	configurationIDs, err := repository.ControlledAIOutputAuditConfigurationIDsForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		slog.Error("AI output audit candidate is unavailable")
		os.Exit(1)
	}
	store := jdanalysis.NewAIOutputAuditStore(aiOutputAuditRoot)
	storage, err := store.Status()
	if err != nil {
		slog.Error("AI output audit storage is unavailable")
		os.Exit(1)
	}
	pending, err := repository.ReadAIOutputAuditPendingStatus(ctx, configurationIDs, store)
	if err != nil {
		slog.Error("AI output audit pending status is unavailable")
		os.Exit(1)
	}
	attributes := []any{
		"captured_artifacts", storage.CapturedArtifactCount,
		"pending_contract_audits", pending.PendingReviewCount,
		"storage_capacity_bytes", storage.CapacityBytes,
		"storage_used_bytes", storage.UsedBytes,
		"storage_available_bytes", storage.AvailableBytes,
	}
	for _, failureCount := range pending.FailureCounts {
		attributes = append(attributes, "pending_"+failureCount.SafeErrorCode, failureCount.Count)
	}
	slog.Info("AI output audit status", attributes...)
}

func parseAIOutputAuditArguments(arguments []string) error {
	if len(arguments) != 0 {
		return fmt.Errorf("audit-ai accepts no arguments except status")
	}
	return nil
}

func isDirectTerminal(file *os.File) bool {
	if file == nil {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func runControlledAITrialStatus(ctx context.Context, repository *jdanalysis.Repository, workspaceID string, modelProfile aimodel.Profile) {
	configurationID, err := repository.ControlledAITrialConfigurationIDForProfile(ctx, workspaceID, modelProfile)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	report, err := repository.ReadAITrialReportForProfile(ctx, configurationID, modelProfile)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	slog.Info("controlled AI trial status",
		"configuration_id", report.AIConfigurationID,
		"logical_tasks", report.LogicalTaskCount,
		"pending", report.PendingTaskCount,
		"complete", report.CompleteTaskCount,
		"input_tokens", report.InputTokenCount,
		"output_tokens", report.OutputTokenCount,
	)
}

func runSync(arguments []string) {
	flags := flag.NewFlagSet("sync", flag.ExitOnError)
	runID := flags.String("run-id", "", "unique collection run ID (generated when empty)")
	outputDir := flags.String("output-dir", "", "private collector task directory below SYNC_TEMP_ROOT")
	fixture := flags.String("fixture", "", "offline collector fixture; development and tests only")
	trigger := flags.String("trigger", string(jobsync.TriggerInitialization), "initialization, scheduled, or retry")
	attemptNumber := flags.Int("attempt-number", 1, "positive whole-run attempt number")
	_ = flags.Parse(arguments)
	if *outputDir == "" {
		fmt.Fprintln(os.Stderr, "--output-dir is required")
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration")
		os.Exit(1)
	}
	if err := cfg.ValidateSync(); err != nil {
		slog.Error("invalid synchronization configuration")
		os.Exit(1)
	}
	if !isWithin(filepath.Clean(*outputDir), cfg.SyncTempRoot) {
		slog.Error("unsafe worker output directory")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()

	repository, err := jobsync.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	store, err := jobsync.NewCOSStore(ctx, cfg.COS)
	if err != nil {
		slog.Error("COS initialization failed")
		os.Exit(1)
	}
	service := jobsync.Service{
		Repository: repository,
		Collector:  collector.Runner{Python: cfg.CollectorPython, Script: cfg.CollectorScript},
		Archiver:   jobsync.Archiver{Store: store, Prefix: cfg.COS.Prefix},
		Rechecker:  jobsync.MihoyoDetailRechecker{},
	}
	if err := service.Run(ctx, jobsync.RunOptions{
		RunID: *runID, OutputDir: filepath.Clean(*outputDir), FixturePath: *fixture,
		Trigger: jobsync.TriggerKind(*trigger), AttemptNumber: *attemptNumber,
	}); err != nil {
		slog.Error("synchronization failed")
		os.Exit(1)
	}
	slog.Info("synchronization published", "trigger", *trigger, "attempt", *attemptNumber)
}

func runPendingAnalysis(arguments []string) {
	flags := flag.NewFlagSet("analyze", flag.ExitOnError)
	_ = flags.Parse(arguments)
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "analyze accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid analysis configuration")
		os.Exit(1)
	}
	initializationContext, cancelInitialization := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	repository, err := jdanalysis.NewRepository(initializationContext, cfg.DatabaseURL)
	cancelInitialization()
	if err != nil {
		slog.Error("analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	projectContext, cancelProject := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	projectSummary, projectErr := jdanalysis.ProcessPendingProjectTags(projectContext, repository)
	cancelProject()
	if projectErr != nil {
		// Project tags are derived only from immutable source titles. Keep their
		// failure downstream of source synchronization and do not expose remote
		// title or database values through the operation boundary.
		slog.Error("deterministic project-tag analysis failed")
	} else {
		slog.Info("deterministic project-tag analysis completed",
			"processed", projectSummary.Processed,
			"reused", projectSummary.Reused,
			"unidentified", projectSummary.Unidentified,
		)
	}
	jobFamilyContext, cancelJobFamily := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	jobFamilySummary, jobFamilyErr := jdanalysis.ProcessPendingJobFamilies(jobFamilyContext, repository)
	cancelJobFamily()
	if jobFamilyErr != nil {
		// Job-family processing is title-only and provider-free. Keep an
		// operation-level failure safe and continue with all other independent
		// deterministic stages. The partial summary is aggregate-only, so it
		// remains safe to emit even when a retry audit cannot be stored.
		slog.Error("deterministic job-family analysis failed",
			"processed", jobFamilySummary.Processed,
			"reused", jobFamilySummary.Reused,
			"classified", jobFamilySummary.Classified,
			"unclassified", jobFamilySummary.Unclassified,
			"out_of_scope", jobFamilySummary.OutOfScope,
			"scope_unknown", jobFamilySummary.ScopeUnknown,
			"invalid_title", jobFamilySummary.InvalidTitle,
			"retryable_failures", jobFamilySummary.RetryableFailures,
		)
	} else {
		slog.Info("deterministic job-family analysis completed",
			"processed", jobFamilySummary.Processed,
			"reused", jobFamilySummary.Reused,
			"classified", jobFamilySummary.Classified,
			"unclassified", jobFamilySummary.Unclassified,
			"out_of_scope", jobFamilySummary.OutOfScope,
			"scope_unknown", jobFamilySummary.ScopeUnknown,
			"invalid_title", jobFamilySummary.InvalidTitle,
			"retryable_failures", jobFamilySummary.RetryableFailures,
		)
	}
	educationContext, cancelEducation := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	educationSummary, educationErr := jdanalysis.ProcessPendingEducationRequirements(educationContext, repository)
	cancelEducation()
	if educationErr != nil {
		// The deterministic education path is independent from technology
		// publication. Do not expose a database error because it can carry
		// remote values; retain only a fixed operation-level message.
		slog.Error("deterministic education analysis failed")
	} else {
		slog.Info("deterministic education analysis completed",
			"processed", educationSummary.Processed,
			"reused", educationSummary.Reused,
		)
	}
	experienceContext, cancelExperience := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	experienceSummary, experienceErr := jdanalysis.ProcessPendingExperienceRequirements(experienceContext, repository)
	cancelExperience()
	if experienceErr != nil {
		// This path is provider-free and independent from technology publication.
		// Keep diagnostics safe because database failures can contain remote values.
		slog.Error("deterministic experience analysis failed")
	} else {
		slog.Info("deterministic experience analysis completed",
			"processed", experienceSummary.Processed,
			"reused", experienceSummary.Reused,
			"configured", experienceSummary.Configured,
			"not_configured", experienceSummary.NotConfigured,
			"uncertain", experienceSummary.Uncertain,
		)
	}
	technologyContext, cancelTechnology := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	configurationID, err := repository.PublishedConfigurationID(technologyContext)
	var summary jdanalysis.ProcessSummary
	technologyErr := err
	if technologyErr != nil {
		slog.Error(jdanalysis.SafeOperationMessage(technologyErr))
	} else {
		summary, technologyErr = (jdanalysis.Processor{Repository: repository}).ProcessPending(technologyContext, configurationID)
		if technologyErr != nil {
			slog.Error(jdanalysis.SafeOperationMessage(technologyErr), "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		}
	}
	cancelTechnology()
	servingContext, cancelServing := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	servingRepository, servingInitErr := jdserving.NewRepository(servingContext, cfg.DatabaseURL)
	servingReconciled := false
	if servingInitErr != nil {
		// Serving is a retryable DWD projection. Its availability must not turn
		// an already-published source run, or any of the independent analysis
		// stages above, into a failure.
		slog.Error("serving reconciliation database initialization failed")
	} else {
		servingSummary, servingErr := servingRepository.ReconcilePublishedInventory(servingContext)
		servingRepository.Close()
		if servingErr != nil {
			// Do not expose database/source values at this operation boundary.
			// The next ordinary analysis run retries the durable projection.
			slog.Error("serving reconciliation failed")
		} else {
			servingReconciled = true
			slog.Info("serving reconciliation completed",
				"reconciled_runs", servingSummary.ReconciledRuns,
				"memberships_created", servingSummary.MembershipsCreated,
				"memberships_reused", servingSummary.MembershipsReused,
				"retryable_failures", servingSummary.RetryableFailures,
			)
		}
	}
	cancelServing()
	if projectErr == nil && jobFamilyErr == nil && educationErr == nil && experienceErr == nil && technologyErr == nil && servingReconciled {
		trendReleaseContext, cancelTrendRelease := context.WithTimeout(context.Background(), cfg.SyncTimeout)
		candidate, prepareErr := repository.PrepareTrendFormalRelease(trendReleaseContext)
		if prepareErr != nil {
			// The formal release is a serving guard, not a reason to treat an
			// already completed best-effort deterministic pass as a source or
			// collection failure. The next ordinary analysis pass retries it.
			slog.Error("trend formal release preparation failed")
		} else {
			published, publishErr := repository.PublishTrendFormalRelease(trendReleaseContext, candidate.ID)
			switch {
			case publishErr == nil:
				slog.Info("trend formal release is current", "reused", published.Reused)
			case errors.Is(publishErr, jdanalysis.ErrTrendFormalReleaseIncomplete):
				// Never switch to a partial release. The preceding published
				// selection, if any, remains readable until historical catch-up
				// completes under this exact identity.
				slog.Info("trend formal release remains unchanged while historical coverage completes")
			default:
				slog.Error("trend formal release publication check failed")
			}
		}
		cancelTrendRelease()
	}
	if projectErr != nil || jobFamilyErr != nil || educationErr != nil || experienceErr != nil || technologyErr != nil {
		os.Exit(1)
	}
	slog.Info("analysis completed",
		"project_processed", projectSummary.Processed,
		"project_reused", projectSummary.Reused,
		"project_unidentified", projectSummary.Unidentified,
		"job_family_processed", jobFamilySummary.Processed,
		"job_family_reused", jobFamilySummary.Reused,
		"job_family_classified", jobFamilySummary.Classified,
		"job_family_unclassified", jobFamilySummary.Unclassified,
		"job_family_out_of_scope", jobFamilySummary.OutOfScope,
		"job_family_scope_unknown", jobFamilySummary.ScopeUnknown,
		"job_family_invalid_title", jobFamilySummary.InvalidTitle,
		"job_family_retryable_failures", jobFamilySummary.RetryableFailures,
		"education_processed", educationSummary.Processed,
		"education_reused", educationSummary.Reused,
		"experience_processed", experienceSummary.Processed,
		"experience_reused", experienceSummary.Reused,
		"experience_configured", experienceSummary.Configured,
		"experience_not_configured", experienceSummary.NotConfigured,
		"experience_uncertain", experienceSummary.Uncertain,
		"claimed", summary.Claimed,
		"completed", summary.Completed,
		"failed", summary.Failed,
	)
}

// runVersionedContentBackfill has a deliberately narrow interface because it
// is invoked only through the root-owned remote maintenance helper. It reads
// the already-published baseline from PostgreSQL and emits counts only.
func runVersionedContentBackfill(arguments []string) {
	flags := flag.NewFlagSet("backfill-versioned-content", flag.ExitOnError)
	_ = flags.Parse(arguments)
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "backfill-versioned-content accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid versioned-content backfill configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jobsync.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("versioned-content backfill database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	summary, err := repository.BackfillVersionedContent(ctx)
	if err != nil {
		// Repository errors may wrap database values. Never expose them from a
		// command that operates over real remote JD data.
		slog.Error("versioned-content baseline backfill failed")
		os.Exit(1)
	}
	slog.Info("versioned-content baseline backfill completed",
		"published_observations", summary.PublishedObservations,
		"version_references_created", summary.VersionReferencesCreated,
		"body_periods_created", summary.BodyPeriodsCreated,
		"skipped_observations", summary.SkippedObservations,
		"skipped_body_periods", summary.SkippedBodyPeriods,
	)
}

// runObservationRepair is intentionally date-only and scope-fixed. The
// operator cannot supply SQL, a run ID, a scope ID, or an arbitrary member
// list; the repository selects and audits the immutable source publication.
func runObservationRepair(arguments []string) {
	flags := flag.NewFlagSet("repair-observation", flag.ExitOnError)
	sourceDate := flags.String("source-date", "", "successful source calendar date (YYYY-MM-DD)")
	targetDate := flags.String("target-date", "", "missing target calendar date (YYYY-MM-DD)")
	_ = flags.Parse(arguments)
	if flags.NArg() != 0 || strings.TrimSpace(*sourceDate) == "" || strings.TrimSpace(*targetDate) == "" {
		fmt.Fprintln(os.Stderr, "repair-observation requires --source-date and --target-date")
		os.Exit(2)
	}
	shanghai, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		slog.Error("repair calendar configuration failed")
		os.Exit(1)
	}
	source, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*sourceDate), shanghai)
	if err != nil {
		slog.Error("invalid repair source date")
		os.Exit(2)
	}
	target, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(*targetDate), shanghai)
	if err != nil {
		slog.Error("invalid repair target date")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid repair configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jobsync.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("repair database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	scope, err := repository.EnsureScope(ctx, jobsync.MihoyoTechnicalScope())
	if err != nil {
		slog.Error("repair observation scope initialization failed")
		os.Exit(1)
	}
	summary, err := repository.RepairPublishedObservation(ctx, scope, source, target)
	if err != nil {
		slog.Error("historical observation repair failed")
		os.Exit(1)
	}
	slog.Info("historical observation repair completed",
		"source_date", summary.SourceDate,
		"target_date", summary.TargetDate,
		"memberships_copied", summary.MembershipsCopied,
		"already_repaired", summary.AlreadyRepaired,
	)
}

// runV01Dictionary exposes only the fixed v0.1 lifecycle. It cannot accept a
// dictionary document, SQL, parser version, database address, or source text
// from a caller. The root-owned adapter supplies the authenticated operator.
func runV01Dictionary(arguments []string) {
	if len(arguments) < 2 {
		fmt.Fprintln(os.Stderr, "dictionary-v0.1 accepts seed <operator>, approve <rule-key> <operator>, or prepare-analysis <operator>")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid dictionary lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("dictionary lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	seed := jdanalysis.CandidateV01Seed()
	switch arguments[0] {
	case "seed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.1 seed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ImportCandidateDictionary(ctx, seed, arguments[1])
		if err != nil {
			slog.Error("candidate dictionary import failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary import completed", "rules_created", summary.RulesCreated, "candidates_created", summary.CandidatesCreated, "reused", summary.Reused)
	case "approve":
		if len(arguments) != 3 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.1 approve accepts exactly one rule key and one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveCandidateRule(ctx, seed.VersionLabel, arguments[1], arguments[2])
		if err != nil {
			slog.Error("candidate dictionary approval failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary rule approval completed", "reused", summary.Reused)
	case "prepare-analysis":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.1 prepare-analysis accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.PrepareCandidateConfigurationForDictionary(ctx, seed.VersionLabel, jdanalysis.V01ParserVersion, arguments[1])
		if err != nil {
			slog.Error("candidate analysis preparation failed")
			os.Exit(1)
		}
		slog.Info("candidate analysis preparation completed", "queued", summary.Queued, "reused", summary.Reused)
	default:
		fmt.Fprintln(os.Stderr, "dictionary-v0.1 operation must be seed, approve, or prepare-analysis")
		os.Exit(2)
	}
}

// runV02Dictionary exposes only the reviewed v0.2 lifecycle. The rule key is
// still passed through the root-owned adapter, but the repository rejects any
// key outside the completed local review allowlist before it can be enabled.
func runV02Dictionary(arguments []string) {
	if len(arguments) < 2 {
		fmt.Fprintln(os.Stderr, "dictionary-v0.2 accepts seed <operator>, approve <rule-key> <operator>, approve-reviewed <operator>, or prepare-analysis <operator>")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid dictionary lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("dictionary lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	seed := jdanalysis.CandidateV02Seed()
	switch arguments[0] {
	case "seed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.2 seed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ImportCandidateDictionary(ctx, seed, arguments[1])
		if err != nil {
			slog.Error("candidate dictionary import failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary import completed", "rules_created", summary.RulesCreated, "candidates_created", summary.CandidatesCreated, "reused", summary.Reused)
	case "approve":
		if len(arguments) != 3 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.2 approve accepts exactly one rule key and one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveV02ReviewedRule(ctx, arguments[1], arguments[2])
		if err != nil {
			slog.Error("candidate dictionary approval failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary rule approval completed", "reused", summary.Reused)
	case "approve-reviewed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.2 approve-reviewed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveAllV02ReviewedRules(ctx, arguments[1])
		if err != nil {
			slog.Error("reviewed candidate dictionary bulk approval failed")
			os.Exit(1)
		}
		slog.Info("reviewed candidate dictionary bulk approval completed", "approved", summary.Approved, "reused", summary.Reused)
	case "prepare-analysis":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.2 prepare-analysis accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.PrepareCandidateConfigurationForDictionary(ctx, seed.VersionLabel, jdanalysis.V01ParserVersion, arguments[1])
		if err != nil {
			slog.Error("candidate analysis preparation failed")
			os.Exit(1)
		}
		slog.Info("candidate analysis preparation completed", "queued", summary.Queued, "reused", summary.Reused)
	default:
		fmt.Fprintln(os.Stderr, "dictionary-v0.2 operation must be seed, approve, approve-reviewed, or prepare-analysis")
		os.Exit(2)
	}
}

// runV03Dictionary exposes only the fixed v0.3 correction lifecycle. The
// root-owned adapter supplies no dictionary content or caller-selected policy.
func runV03Dictionary(arguments []string) {
	if len(arguments) < 2 {
		fmt.Fprintln(os.Stderr, "dictionary-v0.3 accepts seed <operator>, approve <rule-key> <operator>, approve-reviewed <operator>, or prepare-analysis <operator>")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid dictionary lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("dictionary lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	seed := jdanalysis.CandidateV03Seed()
	switch arguments[0] {
	case "seed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.3 seed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ImportCandidateDictionary(ctx, seed, arguments[1])
		if err != nil {
			slog.Error("candidate dictionary import failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary import completed", "rules_created", summary.RulesCreated, "candidates_created", summary.CandidatesCreated, "reused", summary.Reused)
	case "approve":
		if len(arguments) != 3 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.3 approve accepts exactly one rule key and one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveV03ReviewedRule(ctx, arguments[1], arguments[2])
		if err != nil {
			slog.Error("candidate dictionary approval failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary rule approval completed", "reused", summary.Reused)
	case "approve-reviewed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.3 approve-reviewed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveAllV03ReviewedRules(ctx, arguments[1])
		if err != nil {
			slog.Error("reviewed candidate dictionary bulk approval failed")
			os.Exit(1)
		}
		slog.Info("reviewed candidate dictionary bulk approval completed", "approved", summary.Approved, "reused", summary.Reused)
	case "prepare-analysis":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.3 prepare-analysis accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.PrepareCandidateConfigurationForDictionary(ctx, seed.VersionLabel, jdanalysis.V01ParserVersion, arguments[1])
		if err != nil {
			slog.Error("candidate analysis preparation failed")
			os.Exit(1)
		}
		slog.Info("candidate analysis preparation completed", "queued", summary.Queued, "reused", summary.Reused)
	default:
		fmt.Fprintln(os.Stderr, "dictionary-v0.3 operation must be seed, approve, approve-reviewed, or prepare-analysis")
		os.Exit(2)
	}
}

// runV04Dictionary exposes only the fixed v0.4 successor lifecycle. The
// root-owned adapter supplies no dictionary content or caller-selected policy.
func runV04Dictionary(arguments []string) {
	if len(arguments) < 2 {
		fmt.Fprintln(os.Stderr, "dictionary-v0.4 accepts seed <operator>, approve <rule-key> <operator>, approve-reviewed <operator>, or prepare-analysis <operator>")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid dictionary lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("dictionary lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	seed := jdanalysis.CandidateV04Seed()
	switch arguments[0] {
	case "seed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.4 seed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ImportCandidateDictionary(ctx, seed, arguments[1])
		if err != nil {
			slog.Error("candidate dictionary import failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary import completed", "rules_created", summary.RulesCreated, "candidates_created", summary.CandidatesCreated, "reused", summary.Reused)
	case "approve":
		if len(arguments) != 3 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.4 approve accepts exactly one rule key and one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveV04ReviewedRule(ctx, arguments[1], arguments[2])
		if err != nil {
			slog.Error("candidate dictionary approval failed")
			os.Exit(1)
		}
		slog.Info("candidate dictionary rule approval completed", "reused", summary.Reused)
	case "approve-reviewed":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.4 approve-reviewed accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.ApproveAllV04ReviewedRules(ctx, arguments[1])
		if err != nil {
			slog.Error("reviewed candidate dictionary bulk approval failed")
			os.Exit(1)
		}
		slog.Info("reviewed candidate dictionary bulk approval completed", "approved", summary.Approved, "reused", summary.Reused)
	case "prepare-analysis":
		if len(arguments) != 2 {
			fmt.Fprintln(os.Stderr, "dictionary-v0.4 prepare-analysis accepts exactly one operator")
			os.Exit(2)
		}
		summary, err := repository.PrepareCandidateConfigurationForDictionary(ctx, seed.VersionLabel, jdanalysis.V01ParserVersion, arguments[1])
		if err != nil {
			slog.Error("candidate analysis preparation failed")
			os.Exit(1)
		}
		slog.Info("candidate analysis preparation completed", "queued", summary.Queued, "reused", summary.Reused)
	default:
		fmt.Fprintln(os.Stderr, "dictionary-v0.4 operation must be seed, approve, approve-reviewed, or prepare-analysis")
		os.Exit(2)
	}
}

// runV01CandidateAnalysis processes only the fixed, un-published v0.1
// configuration. Normal `analyze` continues to resolve the published pointer
// and therefore cannot accidentally consume this candidate.
func runV01CandidateAnalysis(arguments []string) {
	if len(arguments) != 0 {
		fmt.Fprintln(os.Stderr, "analyze-candidate-v0.1 accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid candidate analysis configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("candidate analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	configurationID, err := repository.CandidateConfigurationID(ctx, jdanalysis.CandidateV01Seed().VersionLabel, jdanalysis.V01ParserVersion)
	if err != nil {
		slog.Error("candidate analysis configuration is unavailable")
		os.Exit(1)
	}
	summary, err := (jdanalysis.Processor{Repository: repository}).ProcessPending(ctx, configurationID)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err), "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		os.Exit(1)
	}
	slog.Info("candidate analysis completed", "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
}

// runV02CandidateAnalysis processes only the isolated v0.2 candidate
// configuration. It never resolves or changes the published configuration.
func runV02CandidateAnalysis(arguments []string) {
	if len(arguments) != 0 {
		fmt.Fprintln(os.Stderr, "analyze-candidate-v0.2 accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid candidate analysis configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("candidate analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	configurationID, err := repository.CandidateConfigurationID(ctx, jdanalysis.CandidateV02Seed().VersionLabel, jdanalysis.V01ParserVersion)
	if err != nil {
		slog.Error("candidate analysis configuration is unavailable")
		os.Exit(1)
	}
	summary, err := (jdanalysis.Processor{Repository: repository}).ProcessPending(ctx, configurationID)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err), "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		os.Exit(1)
	}
	slog.Info("candidate analysis completed", "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
}

// runV03CandidateAnalysis processes only the isolated v0.3 candidate. It
// cannot resolve or change the published pointer.
func runV03CandidateAnalysis(arguments []string) {
	if len(arguments) != 0 {
		fmt.Fprintln(os.Stderr, "analyze-candidate-v0.3 accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid candidate analysis configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("candidate analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	configurationID, err := repository.CandidateConfigurationID(ctx, jdanalysis.CandidateV03Seed().VersionLabel, jdanalysis.V01ParserVersion)
	if err != nil {
		slog.Error("candidate analysis configuration is unavailable")
		os.Exit(1)
	}
	summary, err := (jdanalysis.Processor{Repository: repository}).ProcessPending(ctx, configurationID)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err), "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		os.Exit(1)
	}
	slog.Info("candidate analysis completed", "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
}

// runV04CandidateAnalysis processes only the isolated v0.4 candidate. It
// cannot resolve or change the published pointer.
func runV04CandidateAnalysis(arguments []string) {
	if len(arguments) != 0 {
		fmt.Fprintln(os.Stderr, "analyze-candidate-v0.4 accepts no positional arguments")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid candidate analysis configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("candidate analysis database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	configurationID, err := repository.CandidateConfigurationID(ctx, jdanalysis.CandidateV04Seed().VersionLabel, jdanalysis.V01ParserVersion)
	if err != nil {
		slog.Error("candidate analysis configuration is unavailable")
		os.Exit(1)
	}
	summary, err := (jdanalysis.Processor{Repository: repository}).ProcessPending(ctx, configurationID)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err), "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
		os.Exit(1)
	}
	slog.Info("candidate analysis completed", "claimed", summary.Claimed, "completed", summary.Completed, "failed", summary.Failed)
}

// runV02ReleaseLifecycle is deliberately a two-action worker command. Its
// Compose services hard-code the action, and the publisher arrives only via
// the root-owned adapter's authenticated-actor environment variable. It
// cannot receive a configuration ID, dictionary, rule, SQL statement, path,
// image, raw JD text, or free-form withdrawal reason.
func runV02ReleaseLifecycle(arguments []string) {
	if len(arguments) != 1 {
		fmt.Fprintln(os.Stderr, "release-v0.2 accepts publish, withdraw-quality, or withdraw-security")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid release lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("release lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()
	publisher := os.Getenv("MROLESCOPE_RELEASE_PUBLISHER")

	switch arguments[0] {
	case "publish":
		summary, err := repository.ReleaseV02Baseline(ctx, publisher)
		if err != nil {
			slog.Error(jdanalysis.SafeOperationMessage(err))
			os.Exit(1)
		}
		slog.Info("v0.2 analysis baseline published",
			"configuration_id", summary.ConfigurationID,
			"dictionary_version_id", summary.DictionaryVersionID,
			"rule_set_sha256", summary.RuleSetSHA256,
			"release_gate_version", summary.ReleaseGateVersion,
			"publisher", summary.Publisher,
			"queued", summary.Queued,
			"pending", summary.Pending,
			"missing_results", summary.MissingResults,
			"evidence_total", summary.EvidenceTotal,
			"invalid_evidence", summary.InvalidEvidence,
			"reused", summary.Reused,
		)
	case "withdraw-quality":
		runV02BaselineWithdrawal(ctx, repository, publisher, jdanalysis.WithdrawalMaterialResultQualityDefect)
	case "withdraw-security":
		runV02BaselineWithdrawal(ctx, repository, publisher, jdanalysis.WithdrawalSecurityPrivacyIncident)
	default:
		fmt.Fprintln(os.Stderr, "release-v0.2 action must be publish, withdraw-quality, or withdraw-security")
		os.Exit(2)
	}
}

// runV03ReleaseUpgrade accepts no target selection or free-form release
// action. Its private Compose service hard-codes the only supported upgrade.
func runV03ReleaseUpgrade(arguments []string) {
	if len(arguments) != 1 || arguments[0] != "publish-upgrade" {
		fmt.Fprintln(os.Stderr, "release-v0.3 accepts only publish-upgrade")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid release lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("release lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	summary, servingSummary, err := publishV03UpgradeAndReconcile(
		ctx,
		repository,
		cfg.DatabaseURL,
		os.Getenv("MROLESCOPE_RELEASE_PUBLISHER"),
		newServingInventoryReconciler,
	)
	if err != nil {
		if summary.Published {
			// The immutable release already committed.  A repeated fixed v0.3
			// operation safely reuses it and retries only this Serving projection.
			slog.Error("v0.3 release committed but serving projection refresh failed; retry the fixed v0.3 release operation")
		} else {
			slog.Error(jdanalysis.SafeOperationMessage(err))
		}
		os.Exit(1)
	}
	slog.Info("v0.3 technology analysis upgrade published",
		"configuration_id", summary.ConfigurationID,
		"dictionary_version_id", summary.DictionaryVersionID,
		"rule_set_sha256", summary.RuleSetSHA256,
		"release_gate_version", summary.ReleaseGateVersion,
		"publisher", summary.Publisher,
		"queued", summary.Queued,
		"pending", summary.Pending,
		"missing_results", summary.MissingResults,
		"evidence_total", summary.EvidenceTotal,
		"invalid_evidence", summary.InvalidEvidence,
		"reused", summary.Reused,
		"serving_reconciled_runs", servingSummary.ReconciledRuns,
		"serving_memberships_created", servingSummary.MembershipsCreated,
		"serving_memberships_reused", servingSummary.MembershipsReused,
		"serving_retryable_failures", servingSummary.RetryableFailures,
	)
}

func runV04ReleaseUpgrade(arguments []string) {
	if len(arguments) != 1 || arguments[0] != "publish-upgrade" {
		fmt.Fprintln(os.Stderr, "release-v0.4 accepts only publish-upgrade")
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid release lifecycle configuration")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), cfg.SyncTimeout)
	defer cancel()
	repository, err := jdanalysis.NewRepository(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("release lifecycle database initialization failed")
		os.Exit(1)
	}
	defer repository.Close()

	summary, servingSummary, err := publishV04UpgradeAndReconcile(
		ctx,
		repository,
		cfg.DatabaseURL,
		os.Getenv("MROLESCOPE_RELEASE_PUBLISHER"),
		newServingInventoryReconciler,
	)
	if err != nil {
		if summary.Published {
			slog.Error("v0.4 release committed but serving projection refresh failed; retry the fixed v0.4 release operation")
		} else {
			slog.Error(jdanalysis.SafeOperationMessage(err))
		}
		os.Exit(1)
	}
	slog.Info("v0.4 technology analysis upgrade published",
		"configuration_id", summary.ConfigurationID,
		"dictionary_version_id", summary.DictionaryVersionID,
		"rule_set_sha256", summary.RuleSetSHA256,
		"release_gate_version", summary.ReleaseGateVersion,
		"publisher", summary.Publisher,
		"queued", summary.Queued,
		"pending", summary.Pending,
		"missing_results", summary.MissingResults,
		"evidence_total", summary.EvidenceTotal,
		"invalid_evidence", summary.InvalidEvidence,
		"reused", summary.Reused,
		"serving_reconciled_runs", servingSummary.ReconciledRuns,
		"serving_memberships_created", servingSummary.MembershipsCreated,
		"serving_memberships_reused", servingSummary.MembershipsReused,
		"serving_retryable_failures", servingSummary.RetryableFailures,
	)
}

// v03UpgradeReleaser keeps the immutable release gate independent from its
// post-commit Serving projection.  The production repository and test fakes
// both satisfy this narrow seam.
type v03UpgradeReleaser interface {
	ReleaseV03Upgrade(context.Context, string) (jdanalysis.ReleaseSummary, error)
}

type v04UpgradeReleaser interface {
	ReleaseV04Upgrade(context.Context, string) (jdanalysis.ReleaseSummary, error)
}

// servingInventoryReconciler exposes exactly the read-model refresh needed
// after a technology release; it deliberately cannot mutate source facts.
type servingInventoryReconciler interface {
	ReconcilePublishedInventory(context.Context) (jdserving.ReconciliationSummary, error)
	Close()
}

type servingInventoryReconcilerFactory func(context.Context, string) (servingInventoryReconciler, error)

func newServingInventoryReconciler(ctx context.Context, databaseURL string) (servingInventoryReconciler, error) {
	repository, err := jdserving.NewRepository(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	return repository, nil
}

// publishV03UpgradeAndReconcile commits the fixed immutable v0.3 upgrade
// before refreshing Serving.  Projection errors deliberately do not roll back
// the release; rerunning the same fixed operation receives the reused release
// summary and retries reconciliation.
func publishV03UpgradeAndReconcile(
	ctx context.Context,
	releaseRepository v03UpgradeReleaser,
	databaseURL, publisher string,
	newServingRepository servingInventoryReconcilerFactory,
) (jdanalysis.ReleaseSummary, jdserving.ReconciliationSummary, error) {
	summary, err := releaseRepository.ReleaseV03Upgrade(ctx, publisher)
	if err != nil {
		return summary, jdserving.ReconciliationSummary{}, err
	}
	servingRepository, err := newServingRepository(ctx, databaseURL)
	if err != nil {
		return summary, jdserving.ReconciliationSummary{}, fmt.Errorf("initialize serving projection after v0.3 release: %w", err)
	}
	defer servingRepository.Close()
	servingSummary, err := servingRepository.ReconcilePublishedInventory(ctx)
	if err != nil {
		return summary, servingSummary, fmt.Errorf("reconcile serving projection after v0.3 release: %w", err)
	}
	return summary, servingSummary, nil
}

func publishV04UpgradeAndReconcile(
	ctx context.Context,
	releaseRepository v04UpgradeReleaser,
	databaseURL, publisher string,
	newServingRepository servingInventoryReconcilerFactory,
) (jdanalysis.ReleaseSummary, jdserving.ReconciliationSummary, error) {
	summary, err := releaseRepository.ReleaseV04Upgrade(ctx, publisher)
	if err != nil {
		return summary, jdserving.ReconciliationSummary{}, err
	}
	servingRepository, err := newServingRepository(ctx, databaseURL)
	if err != nil {
		return summary, jdserving.ReconciliationSummary{}, fmt.Errorf("initialize serving projection after v0.4 release: %w", err)
	}
	defer servingRepository.Close()
	servingSummary, err := servingRepository.ReconcilePublishedInventory(ctx)
	if err != nil {
		return summary, servingSummary, fmt.Errorf("reconcile serving projection after v0.4 release: %w", err)
	}
	return summary, servingSummary, nil
}

func runV02BaselineWithdrawal(ctx context.Context, repository *jdanalysis.Repository, publisher string, category jdanalysis.WithdrawalCategory) {
	summary, err := repository.WithdrawV02Baseline(ctx, publisher, category)
	if err != nil {
		slog.Error(jdanalysis.SafeOperationMessage(err))
		os.Exit(1)
	}
	slog.Warn("v0.2 analysis baseline withdrawn",
		"configuration_id", summary.ConfigurationID,
		"dictionary_version_id", summary.DictionaryVersionID,
		"rule_set_sha256", summary.RuleSetSHA256,
		"release_gate_version", summary.ReleaseGateVersion,
		"publisher", summary.Publisher,
		"withdrawal_category", summary.Category,
		"reused", summary.Reused,
	)
}

func isWithin(candidate, root string) bool {
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != ".." && !filepath.IsAbs(relative) && relative != "."
}
