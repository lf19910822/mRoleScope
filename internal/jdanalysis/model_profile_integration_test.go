package jdanalysis

import (
	"context"
	"testing"

	"mrolescope/internal/aimodel"
)

func TestProfileBoundCandidatePersistsFrozenIdentityAndKeepsLegacyRowsReadable(t *testing.T) {
	repository := newIntegrationRepository(t)
	ctx := context.Background()
	bodyID, dictionaryID, technologyID, ruleID := insertSyntheticAnalysisPrerequisites(t, repository)
	technologyConfigurationID := preparePublishedTechnologyConfigurationForAI(t, repository, bodyID, dictionaryID, technologyID, ruleID, "profile-bound-candidate")

	registry, err := aimodel.ParseRegistry(jdAnalysisModelProfileRegistryJSON)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ResolveJDAnalysisModelProfile(registry)
	if err != nil {
		t.Fatal(err)
	}
	request, err := QwenRequestProfileForModelProfile("llm-mrolescope", profile)
	if err != nil {
		t.Fatal(err)
	}
	pricing, err := AITrialPricingProfileForModelProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	input := controlledAIConfigurationInputForModelProfile(technologyConfigurationID, request, pricing, profile, controlledAIInputContractSHA256(), AIControlledConfigurationCreator)
	configuration, err := repository.CreateCandidateAIConfiguration(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := repository.ReadAIConfiguration(ctx, configuration.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Model != profile.Model || stored.ModelProfileID != profile.ID || stored.ModelProfileVersion != profile.Version || stored.ModelProfileSHA256 != profile.SHA256 || stored.PricingProfileSHA256 != pricing.SHA256() {
		t.Fatalf("stored profile snapshot = %#v", stored)
	}

	missingProfile := input
	missingProfile.ModelProfileID = ""
	missingProfile.ModelProfileVersion = ""
	missingProfile.ModelProfileSHA256 = ""
	missingProfile.ConfigurationSHA256 = candidateAIConfigurationSHA256(missingProfile)
	if _, err := repository.CreateCandidateAIConfiguration(ctx, missingProfile); err == nil {
		t.Fatal("new candidate without a frozen profile identity was accepted")
	}
}
