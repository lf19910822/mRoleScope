package jdanalysis

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5"

	"mrolescope/internal/aimodel"
)

// This file deliberately contains the retired Plus/Flash fixture vocabulary
// used by historical-read regression tests. Production code resolves every
// new invocation through an approved aimodel profile; these helpers make it
// possible to retain pre-profile rows in migration and audit tests.

type AIPlusTrialPreparationInput struct {
	Plus CandidateAIConfigurationInput
}

type AIPlusTrialPreparation struct {
	BudgetGroupID         string
	BodyContentVersionIDs []string
	Plus                  AIConfiguration
	PlusQueued            int
	Reused                bool
}

type AIOutputAuditDiagnosticPreparation struct {
	BodyContentVersionIDs []string
	Plus                  AIConfiguration
	PlusQueued            int
	Reused                bool
}

func legacyFixtureProfileBound(input CandidateAIConfigurationInput) CandidateAIConfigurationInput {
	if input.ModelProfileID != "" {
		return input
	}
	input.ModelProfileID = "legacy-qwen-plus-test"
	input.ModelProfileVersion = "legacy-v1"
	input.ModelProfileSHA256 = sha256Hex("legacy-qwen-plus-test@legacy-v1")
	input.ConfigurationSHA256 = candidateAIConfigurationSHA256(input)
	return input
}

func legacyFixtureModelProfile() aimodel.Profile {
	pricing := QwenPlusTrialPricingProfile()
	return aimodel.Profile{
		ID:                    "legacy-qwen-plus-test",
		Version:               "legacy-v1",
		Provider:              aimodel.ProviderQwenCompatible,
		Model:                 pricing.Model,
		Capabilities:          aimodel.Capabilities{StrictSchema: true, NonStreamingText: true, UsageReporting: true},
		MaxInputTokens:        pricing.MaxInputTokens,
		MaxOutputTokens:       pricing.MaxOutputTokens,
		PricingVersion:        pricing.Version,
		InputNanoRMBPerToken:  pricing.inputNanoRMBPerToken,
		OutputNanoRMBPerToken: pricing.outputNanoRMBPerToken,
		SHA256:                sha256Hex("legacy-qwen-plus-test@legacy-v1"),
	}
}

func legacyAIPlusPreparation(prepared AITrialPreparation) AIPlusTrialPreparation {
	return AIPlusTrialPreparation{
		BudgetGroupID:         prepared.BudgetGroupID,
		BodyContentVersionIDs: prepared.BodyContentVersionIDs,
		Plus:                  prepared.Configuration,
		PlusQueued:            prepared.Queued,
		Reused:                prepared.Reused,
	}
}

func legacyAIOutputAuditPreparation(prepared AIControlledOutputAuditDiagnosticPreparation) AIOutputAuditDiagnosticPreparation {
	return AIOutputAuditDiagnosticPreparation{
		BodyContentVersionIDs: prepared.BodyContentVersionIDs,
		Plus:                  prepared.Configuration,
		PlusQueued:            prepared.Queued,
		Reused:                prepared.Reused,
	}
}

func (repository *Repository) PrepareAIPlusTrial(ctx context.Context, input AIPlusTrialPreparationInput) (AIPlusTrialPreparation, error) {
	prepared, err := repository.PrepareAITrial(ctx, AITrialPreparationInput{Configuration: legacyFixtureProfileBound(input.Plus)})
	if err != nil {
		return AIPlusTrialPreparation{}, err
	}
	return legacyAIPlusPreparation(prepared), nil
}

func (repository *Repository) PrepareControlledAITrial(ctx context.Context, workspaceID string) (AIPlusTrialPreparation, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return AIPlusTrialPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return AIPlusTrialPreparation{}, err
	}
	return repository.PrepareAIPlusTrial(ctx, AIPlusTrialPreparationInput{
		Plus: controlledAITrialConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile()),
	})
}

func (repository *Repository) PrepareControlledAIOutputAuditDiagnostic(ctx context.Context, workspaceID string) (AIOutputAuditDiagnosticPreparation, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return AIOutputAuditDiagnosticPreparation{}, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return AIOutputAuditDiagnosticPreparation{}, err
	}
	prepared, err := repository.prepareProfileBoundAIOutputAuditDiagnostic(ctx, legacyFixtureProfileBound(
		controlledAIOutputAuditDiagnosticConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile()),
	))
	if err != nil {
		return AIOutputAuditDiagnosticPreparation{}, err
	}
	return legacyAIOutputAuditPreparation(prepared), nil
}

func (repository *Repository) prepareControlledAIOutputAuditDiagnostic(ctx context.Context, input CandidateAIConfigurationInput) (AIOutputAuditDiagnosticPreparation, error) {
	prepared, err := repository.prepareProfileBoundAIOutputAuditDiagnostic(ctx, legacyFixtureProfileBound(input))
	if err != nil {
		return AIOutputAuditDiagnosticPreparation{}, err
	}
	return legacyAIOutputAuditPreparation(prepared), nil
}

func (repository *Repository) ControlledAIPlusTrialConfigurationID(ctx context.Context, workspaceID string) (string, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return "", NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return "", err
	}
	return repository.legacyControlledAIConfigurationID(ctx, legacyFixtureProfileBound(
		controlledAITrialConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile()),
	))
}

func (repository *Repository) ControlledAIOutputAuditDiagnosticConfigurationID(ctx context.Context, workspaceID string) (string, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return "", NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return "", err
	}
	return repository.legacyControlledAIConfigurationID(ctx, legacyFixtureProfileBound(
		controlledAIOutputAuditDiagnosticConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile()),
	))
}

func (repository *Repository) ControlledAIOutputAuditConfigurationIDs(ctx context.Context, workspaceID string) ([]string, error) {
	technologyConfigurationID, err := repository.PublishedConfigurationID(ctx)
	if err != nil {
		return nil, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return nil, err
	}
	inputs := []CandidateAIConfigurationInput{
		legacyFixtureProfileBound(controlledAIOutputAuditDiagnosticConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile())),
		legacyFixtureProfileBound(controlledAITrialConfigurationInput(technologyConfigurationID, profile, QwenPlusTrialPricingProfile())),
	}
	configurationIDs := make([]string, 0, len(inputs))
	for _, input := range inputs {
		id, found, err := repository.legacyFindControlledAIConfigurationID(ctx, input)
		if err != nil {
			return nil, err
		}
		if found {
			configurationIDs = append(configurationIDs, id)
		}
	}
	return configurationIDs, nil
}

func (repository *Repository) legacyControlledAIConfigurationID(ctx context.Context, input CandidateAIConfigurationInput) (string, error) {
	configurationID, found, err := repository.legacyFindControlledAIConfigurationID(ctx, input)
	if err != nil || !found {
		return "", NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	return configurationID, nil
}

func (repository *Repository) legacyFindControlledAIConfigurationID(ctx context.Context, input CandidateAIConfigurationInput) (string, bool, error) {
	var configurationID string
	err := repository.pool.QueryRow(ctx, `
SELECT configuration.id::text
FROM ai_analysis_configurations AS configuration
JOIN ai_analysis_trial_budget_group_members AS membership
  ON membership.ai_analysis_configuration_id = configuration.id
WHERE configuration.configuration_sha256 = $1
  AND configuration.technology_analysis_configuration_id = $2
  AND configuration.model = $3`, input.ConfigurationSHA256, input.TechnologyConfigurationID, input.Model).Scan(&configurationID)
	if err == pgx.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	return configurationID, true, nil
}

func controlledAITrialConfigurationInput(technologyConfigurationID string, requestProfile QwenRequestProfile, pricingProfile AITrialPricingProfile) CandidateAIConfigurationInput {
	return controlledAIConfigurationInput(technologyConfigurationID, requestProfile, pricingProfile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator)
}

func controlledAIOutputAuditDiagnosticConfigurationInput(technologyConfigurationID string, requestProfile QwenRequestProfile, pricingProfile AITrialPricingProfile) CandidateAIConfigurationInput {
	return controlledAIConfigurationInput(technologyConfigurationID, requestProfile, pricingProfile, controlledAIOutputAuditDiagnosticInputContractSHA256(), AIControlledOutputAuditDiagnosticCreator)
}

func QwenFlashComparisonPricingProfile() AITrialPricingProfile {
	return AITrialPricingProfile{MaxInputTokens: 10000, MaxOutputTokens: 5000, Model: "qwen-flash", Version: "bailian-beijing-short-context-2026-10-23-v2", inputNanoRMBPerToken: 150, outputNanoRMBPerToken: 1500, usageSupported: true, verified: true}
}

func QwenPlusTrialPricingProfile() AITrialPricingProfile {
	return AITrialPricingProfile{MaxInputTokens: 10000, MaxOutputTokens: 5000, Model: "qwen-plus", Version: "bailian-beijing-short-context-2026-10-23-v2", inputNanoRMBPerToken: 800, outputNanoRMBPerToken: 2000, usageSupported: true, verified: true}
}

func QwenFlashComparisonProfileForBeijingWorkspace(workspaceID string) (QwenRequestProfile, error) {
	baseURL, err := QwenBeijingWorkspaceCompatibleBaseURL(workspaceID)
	if err != nil {
		return QwenRequestProfile{}, err
	}
	return QwenRequestProfile{baseURL: baseURL, maxInputTokens: 10000, maxOutputTokens: 5000, model: "qwen-flash"}, nil
}

func QwenPlusTrialProfileForBeijingWorkspace(workspaceID string) (QwenRequestProfile, error) {
	baseURL, err := QwenBeijingWorkspaceCompatibleBaseURL(workspaceID)
	if err != nil {
		return QwenRequestProfile{}, err
	}
	return QwenRequestProfile{baseURL: baseURL, maxInputTokens: 10000, maxOutputTokens: 5000, model: "qwen-plus"}, nil
}

func NewQwenFlashComparisonClient(apiKey string, httpClient *http.Client, workspaceID string) (*QwenClient, error) {
	profile, err := QwenFlashComparisonProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return nil, err
	}
	return newQwenClientForEndpoint(apiKey, httpClient, profile, profile.baseURL)
}

func NewQwenPlusClient(apiKey string, httpClient *http.Client, workspaceID string) (*QwenClient, error) {
	profile, err := QwenPlusTrialProfileForBeijingWorkspace(workspaceID)
	if err != nil {
		return nil, err
	}
	return newQwenClientForEndpoint(apiKey, httpClient, profile, profile.baseURL)
}

func (repository *Repository) NewPersistentAITrialBudget(ctx context.Context, configurationID string) (*PersistentAITrialBudget, error) {
	if repository == nil || configurationID == "" {
		return nil, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
	}
	var groupID, pricingVersion, pricingSHA256 string
	err := repository.pool.QueryRow(ctx, `
SELECT budget_group.id::text,
       configuration.pricing_profile_version,
       configuration.pricing_profile_sha256
FROM ai_analysis_configurations AS configuration
JOIN ai_analysis_trial_budget_group_members AS member
  ON member.ai_analysis_configuration_id = configuration.id
JOIN ai_analysis_trial_budget_groups AS budget_group
  ON budget_group.id = member.ai_analysis_trial_budget_group_id
WHERE configuration.id = $1
  AND configuration.model = 'qwen-plus'
  AND configuration.status = 'candidate'`, configurationID).Scan(&groupID, &pricingVersion, &pricingSHA256)
	if err != nil {
		return nil, NewSafeAIError(AISafeErrorConfigurationInvalid, err)
	}
	profile := QwenPlusTrialPricingProfile()
	if pricingVersion != profile.Version || pricingSHA256 != profile.SHA256() || !validAITrialPricingProfile(profile) {
		return nil, NewSafeAIError(AISafeErrorConfigurationInvalid, nil)
	}
	return &PersistentAITrialBudget{configurationID: configurationID, groupID: groupID, profile: profile, repository: repository}, nil
}

func (repository *Repository) ExpandAIPlusCandidate(ctx context.Context, configurationID string) (AIExpansionSummary, error) {
	return repository.ExpandAIConfiguration(ctx, configurationID)
}
