package jdanalysis

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"mrolescope/internal/aimodel"
)

const (
	AIControlledConfigurationCreator         = "FAN"
	AIControlledOutputAuditDiagnosticCreator = "FAN/audit-diagnostic"
	// AIOutputAuditDiagnosticExecutionContractV1 records the first execution
	// environment that can durably reserve and capture diagnostic output in the
	// root-only CVM audit mount. It deliberately gives post-fix diagnostics a
	// new immutable candidate identity rather than retrying prior safe failures.
	AIOutputAuditDiagnosticExecutionContractV1 = "diagnostic_output_audit_execution=ai-output-audit-root-mount-v1"
	AIValidatorVersionV1                       = "ai-semantic-validator-v1"
	AIValidatorVersionV2                       = "ai-semantic-validator-v2"
	AIValidatorVersionV3                       = "ai-semantic-validator-v3"
	// AIValidatorVersionV4 identifies the current validator after candidate
	// capacity and soft-boundary handling became part of the frozen contract.
	// Earlier validator versions remain available only for immutable history.
	AIValidatorVersionV4    = "ai-semantic-validator-v4"
	AISpanContractVersionV1 = "ai-span-contract-v1"
)

// AIControlledTrialPreparation is the profile-bound result used by new Worker
// operations. It has no model-family assumption.
type AIControlledTrialPreparation struct {
	BudgetGroupID         string
	BodyContentVersionIDs []string
	Configuration         AIConfiguration
	Queued                int
	Reused                bool
}

// AIControlledOutputAuditDiagnosticPreparation is the profile-bound
// diagnostic preparation result used by new controlled Worker operations.
type AIControlledOutputAuditDiagnosticPreparation struct {
	BodyContentVersionIDs []string
	Configuration         AIConfiguration
	Queued                int
	Reused                bool
}

// PrepareControlledAITrialForProfile prepares a candidate from the approved
// profile snapshot supplied by the Worker bootstrap, rather than a model name.
func (repository *Repository) PrepareControlledAITrialForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile) (AIControlledTrialPreparation, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return AIControlledTrialPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	requestProfile, err := QwenRequestProfileForModelProfile(workspaceID, modelProfile)
	if err != nil {
		return AIControlledTrialPreparation{}, err
	}
	pricingProfile, err := AITrialPricingProfileForModelProfile(modelProfile)
	if err != nil {
		return AIControlledTrialPreparation{}, err
	}
	prepared, err := repository.PrepareAITrial(ctx, AITrialPreparationInput{
		Configuration: controlledAIConfigurationInputForModelProfile(technologyConfigurationID, requestProfile, pricingProfile, modelProfile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator),
	})
	if err != nil {
		return AIControlledTrialPreparation{}, err
	}
	return AIControlledTrialPreparation{
		BudgetGroupID:         prepared.BudgetGroupID,
		BodyContentVersionIDs: prepared.BodyContentVersionIDs,
		Configuration:         prepared.Configuration,
		Queued:                prepared.Queued,
		Reused:                prepared.Reused,
	}, nil
}

// PrepareControlledAIOutputAuditDiagnosticForProfile creates a fresh,
// profile-bound diagnostic candidate. It is intentionally separate from the
// historical baseline helper so a future approved profile never reuses a
// candidate whose identity or pricing snapshot differs.
func (repository *Repository) PrepareControlledAIOutputAuditDiagnosticForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile) (AIControlledOutputAuditDiagnosticPreparation, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	requestProfile, err := QwenRequestProfileForModelProfile(workspaceID, modelProfile)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}
	pricingProfile, err := AITrialPricingProfileForModelProfile(modelProfile)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}
	prepared, err := repository.prepareProfileBoundAIOutputAuditDiagnostic(ctx,
		controlledAIConfigurationInputForModelProfile(technologyConfigurationID, requestProfile, pricingProfile, modelProfile, controlledAIOutputAuditDiagnosticInputContractSHA256(), AIControlledOutputAuditDiagnosticCreator),
	)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}
	return prepared, nil
}

// ControlledAITrialConfigurationIDForProfile resolves one exact frozen
// profile-derived candidate. It never searches for an arbitrary model or a
// latest configuration.
func (repository *Repository) ControlledAITrialConfigurationIDForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile) (string, error) {
	input, err := repository.controlledAIConfigurationInputForProfile(ctx, workspaceID, modelProfile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator)
	if err != nil {
		return "", err
	}
	return repository.controlledAIConfigurationIDForProfile(ctx, input, modelProfile)
}

// ControlledAIOutputAuditDiagnosticConfigurationIDForProfile resolves only
// the diagnostic candidate for one profile. It never falls through to the
// ordinary trial candidate when the diagnostic was not prepared.
func (repository *Repository) ControlledAIOutputAuditDiagnosticConfigurationIDForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile) (string, error) {
	input, err := repository.controlledAIConfigurationInputForProfile(ctx, workspaceID, modelProfile, controlledAIOutputAuditDiagnosticInputContractSHA256(), AIControlledOutputAuditDiagnosticCreator)
	if err != nil {
		return "", err
	}
	return repository.controlledAIConfigurationIDForProfile(ctx, input, modelProfile)
}

// ControlledAIOutputAuditConfigurationIDsForProfile resolves the closed
// diagnostic and trial set associated with one frozen profile.
func (repository *Repository) ControlledAIOutputAuditConfigurationIDsForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile) ([]string, error) {
	trial, err := repository.controlledAIConfigurationInputForProfile(ctx, workspaceID, modelProfile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator)
	if err != nil {
		return nil, err
	}
	diagnostic, err := repository.controlledAIConfigurationInputForProfile(ctx, workspaceID, modelProfile, controlledAIOutputAuditDiagnosticInputContractSHA256(), AIControlledOutputAuditDiagnosticCreator)
	if err != nil {
		return nil, err
	}
	configurationIDs := make([]string, 0, 2)
	for _, input := range []CandidateAIConfigurationInput{diagnostic, trial} {
		configurationID, found, err := repository.findControlledAIConfigurationIDForProfile(ctx, input, modelProfile)
		if err != nil {
			return nil, err
		}
		if found {
			configurationIDs = append(configurationIDs, configurationID)
		}
	}
	return configurationIDs, nil
}

func (repository *Repository) controlledAIConfigurationInputForProfile(ctx context.Context, workspaceID string, modelProfile aimodel.Profile, inputContractSHA256, createdBy string) (CandidateAIConfigurationInput, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return CandidateAIConfigurationInput{}, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	requestProfile, err := QwenRequestProfileForModelProfile(workspaceID, modelProfile)
	if err != nil {
		return CandidateAIConfigurationInput{}, err
	}
	pricingProfile, err := AITrialPricingProfileForModelProfile(modelProfile)
	if err != nil {
		return CandidateAIConfigurationInput{}, err
	}
	return controlledAIConfigurationInputForModelProfile(technologyConfigurationID, requestProfile, pricingProfile, modelProfile, inputContractSHA256, createdBy), nil
}

func (repository *Repository) controlledAIConfigurationIDForProfile(ctx context.Context, input CandidateAIConfigurationInput, modelProfile aimodel.Profile) (string, error) {
	configurationID, found, err := repository.findControlledAIConfigurationIDForProfile(ctx, input, modelProfile)
	if err != nil || !found {
		return "", NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	return configurationID, nil
}

func (repository *Repository) findControlledAIConfigurationIDForProfile(ctx context.Context, input CandidateAIConfigurationInput, modelProfile aimodel.Profile) (string, bool, error) {
	if input.ModelProfileID != modelProfile.ID || input.ModelProfileVersion != modelProfile.Version || input.ModelProfileSHA256 != modelProfile.SHA256 {
		return "", false, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
	}
	var configurationID string
	err := repository.pool.QueryRow(ctx, `
SELECT configuration.id::text
FROM ai_analysis_configurations AS configuration
JOIN ai_analysis_trial_budget_group_members AS membership
  ON membership.ai_analysis_configuration_id = configuration.id
WHERE configuration.configuration_sha256 = $1
  AND configuration.technology_analysis_configuration_id = $2
  AND configuration.model_profile_id = $3
  AND configuration.model_profile_version = $4
  AND configuration.model_profile_sha256 = $5`, input.ConfigurationSHA256, input.TechnologyConfigurationID, modelProfile.ID, modelProfile.Version, modelProfile.SHA256).Scan(&configurationID)
	if err == pgx.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	return configurationID, true, nil
}

func controlledAIConfigurationInput(technologyConfigurationID string, requestProfile QwenRequestProfile, pricingProfile AITrialPricingProfile, inputContractSHA256, createdBy string) CandidateAIConfigurationInput {
	input := CandidateAIConfigurationInput{
		TechnologyConfigurationID: technologyConfigurationID,
		Provider:                  "bailian",
		Model:                     requestProfile.Model(),
		RequestProfileSHA256:      requestProfile.SHA256(),
		PromptSHA256:              AISystemPromptV4SHA256(),
		ResponseSchemaVersion:     AIResponseSchemaVersionV4,
		ResponseSchemaSHA256:      AIResponseSchemaV4SHA256(),
		InputContractVersion:      AIInputContractVersionV1,
		InputContractSHA256:       inputContractSHA256,
		ValidatorVersion:          AIValidatorVersionV4,
		ValidatorSHA256:           sha256Hex(AIValidatorVersionV4),
		PricingProfileVersion:     pricingProfile.Version,
		PricingProfileSHA256:      pricingProfile.SHA256(),
		CreatedBy:                 createdBy,
	}
	input.ConfigurationSHA256 = candidateAIConfigurationSHA256(input)
	return input
}

func controlledAIConfigurationInputForModelProfile(technologyConfigurationID string, requestProfile QwenRequestProfile, pricingProfile AITrialPricingProfile, modelProfile aimodel.Profile, inputContractSHA256, createdBy string) CandidateAIConfigurationInput {
	input := controlledAIConfigurationInput(technologyConfigurationID, requestProfile, pricingProfile, inputContractSHA256, createdBy)
	input.ModelProfileID = modelProfile.ID
	input.ModelProfileVersion = modelProfile.Version
	input.ModelProfileSHA256 = modelProfile.SHA256
	input.ConfigurationSHA256 = candidateAIConfigurationSHA256(input)
	return input
}

func (repository *Repository) prepareProfileBoundAIOutputAuditDiagnostic(ctx context.Context, input CandidateAIConfigurationInput) (AIControlledOutputAuditDiagnosticPreparation, error) {
	if !validAIConfigurationInput(input, "") || input.ModelProfileID == "" {
		return AIControlledOutputAuditDiagnosticPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
	}
	tx, err := repository.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, fmt.Errorf("begin AI output audit diagnostic preparation: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	configuration, reused, err := prepareAITrialConfigurationTx(ctx, tx, input, "candidate")
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}
	budgetGroupID, err := ensureAITrialBudgetGroupTx(ctx, tx, configuration.ID)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}

	sample, err := loadAITrialWorkSample(ctx, tx, configuration.ID)
	if err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, err
	}
	preparation := AIControlledOutputAuditDiagnosticPreparation{Configuration: configuration}
	if len(sample) != 0 {
		if len(sample) != aiOutputAuditDiagnosticSampleSize {
			return AIControlledOutputAuditDiagnosticPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
		}
		preparation.BodyContentVersionIDs = sample
		preparation.Reused = reused
	} else {
		metrics, err := loadAITrialSamplingMetrics(ctx, tx, input.TechnologyConfigurationID)
		if err != nil {
			return AIControlledOutputAuditDiagnosticPreparation{}, err
		}
		sample, err = SelectAIOutputAuditDiagnosticSampleV1(metrics)
		if err != nil {
			return AIControlledOutputAuditDiagnosticPreparation{}, err
		}
		sort.Strings(sample)
		queued, err := enqueueAITrialWork(ctx, tx, configuration.ID, sample)
		if err != nil {
			return AIControlledOutputAuditDiagnosticPreparation{}, err
		}
		if queued != aiOutputAuditDiagnosticSampleSize {
			return AIControlledOutputAuditDiagnosticPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
		}
		preparation.BodyContentVersionIDs = sample
		preparation.Queued = queued
		preparation.Reused = reused
	}
	_ = budgetGroupID // Bound before any diagnostic work is eligible.
	if err := tx.Commit(ctx); err != nil {
		return AIControlledOutputAuditDiagnosticPreparation{}, fmt.Errorf("commit AI output audit diagnostic preparation: %w", err)
	}
	return preparation, nil
}

func candidateAIConfigurationSHA256(input CandidateAIConfigurationInput) string {
	return sha256Hex(strings.Join([]string{
		input.TechnologyConfigurationID,
		input.Provider,
		input.Model,
		input.ModelProfileID,
		input.ModelProfileVersion,
		input.ModelProfileSHA256,
		input.RequestProfileSHA256,
		input.PromptSHA256,
		input.ResponseSchemaVersion,
		input.ResponseSchemaSHA256,
		input.InputContractVersion,
		input.InputContractSHA256,
		input.ValidatorVersion,
		input.ValidatorSHA256,
		input.PricingProfileVersion,
		input.PricingProfileSHA256,
		input.CreatedBy,
	}, "\n"))
}

// controlledAIInputContractSHA256 records every non-secret rule that affects
// the provider-visible input or the pre-send decision. Changing the estimator
// produces a new candidate rather than reusing historical trial results that
// were accepted or rejected under a different counting contract.
func controlledAIInputContractSHA256() string {
	components := []string{
		AIInputContractVersionV1,
		AISpanContractVersionV1,
		AIInputTokenEstimatorVersionV3,
		AIInputTokenEstimatorSHA256(),
		"formal_trial_sampling_version=" + aiTrialSamplingVersionV2,
		"formal_trial_sample_size=5",
		"formal_trial_max_logical_tasks=5",
		"formal_trial_max_attempts=15",
		"formal_trial_max_charge_nano_rmb=2500000000",
	}
	components = append(components, aiOutputAuditInputContractComponents()...)
	return sha256Hex(strings.Join(components, "|"))
}

// legacyThirtyBodyControlledAIInputContractSHA256 preserves the exact input
// contract digest used by the already-created v3 30-body trials. It is kept
// only so their CVM-resident audit artifacts remain readable; fixed lifecycle
// operations resolve the current five-body digest and therefore cannot reuse
// that historical candidate.
func legacyThirtyBodyControlledAIInputContractSHA256() string {
	components := []string{
		AIInputContractVersionV1,
		AISpanContractVersionV1,
		AIInputTokenEstimatorVersionV3,
		AIInputTokenEstimatorSHA256(),
	}
	components = append(components, aiOutputAuditInputContractComponents()...)
	return sha256Hex(strings.Join(components, "|"))
}

func controlledAIOutputAuditDiagnosticInputContractSHA256() string {
	return sha256Hex(strings.Join([]string{
		controlledAIInputContractSHA256(),
		"diagnostic_execution=approved_profile",
		"diagnostic_sample_size=5",
		AIOutputAuditDiagnosticExecutionContractV1,
	}, "|"))
}

func legacyThirtyBodyControlledAIOutputAuditDiagnosticInputContractSHA256() string {
	return sha256Hex(strings.Join([]string{
		legacyThirtyBodyControlledAIInputContractSHA256(),
		"diagnostic_execution=plus_only",
		"diagnostic_sample_size=5",
	}, "|"))
}

func aiInputContractSHA256(estimatorVersion, estimatorSHA256 string) string {
	return sha256Hex(strings.Join([]string{
		AIInputContractVersionV1,
		AISpanContractVersionV1,
		estimatorVersion,
		estimatorSHA256,
	}, "|"))
}
