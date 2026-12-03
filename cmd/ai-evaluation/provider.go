package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"mrolescope/internal/aimodel"
	"mrolescope/internal/aitrend"
	"mrolescope/internal/aitrend/evaluation"
)

const (
	evaluationProviderFixture = "fixture"
	evaluationProviderQwen    = "qwen"
)

type environmentLookup func(string) (string, bool)

func validateEvaluationProviderConfiguration(mode, profileID string, httpClient *http.Client, lookup environmentLookup) error {
	_, err := newEvaluationProvider(mode, profileID, evaluation.Case{}, httpClient, lookup)
	return err
}

func newEvaluationProvider(mode, profileID string, item evaluation.Case, httpClient *http.Client, lookup environmentLookup) (aitrend.IntentProvider, error) {
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "" {
		mode = evaluationProviderFixture
	}
	switch mode {
	case evaluationProviderFixture:
		return &fixtureProvider{item: item}, nil
	case evaluationProviderQwen:
		profile, registry, err := resolveEvaluationProfile(profileID, lookup)
		if err != nil {
			return nil, err
		}
		evaluationRegistry, err := registry.WithProfileForRoles(profile.ID, aitrend.TrendModelRoles()...)
		if err != nil || aitrend.ValidateTrendModelRegistry(evaluationRegistry) != nil {
			return nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测模型档案不兼容"}
		}
		if lookup == nil {
			lookup = os.LookupEnv
		}
		apiKey, keyOK := lookup("MROLESCOPE_QWEN_API_KEY")
		workspaceID, workspaceOK := lookup("MROLESCOPE_QWEN_WORKSPACE_ID")
		if !keyOK || strings.TrimSpace(apiKey) == "" || !workspaceOK || strings.TrimSpace(workspaceID) == "" {
			return nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测 provider 未配置"}
		}
		if httpClient == nil {
			httpClient = http.DefaultClient
		}
		return aitrend.NewQwenIntentProvider(apiKey, workspaceID, httpClient, evaluationRegistry)
	default:
		return nil, fmt.Errorf("unknown evaluation provider %q", mode)
	}
}

func resolveEvaluationProfile(profileID string, lookup environmentLookup) (aimodel.Profile, *aimodel.Registry, error) {
	if lookup == nil {
		lookup = os.LookupEnv
	}
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return aimodel.Profile{}, nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测必须指定模型档案"}
	}
	raw, ok := lookup("MROLESCOPE_AI_MODEL_REGISTRY_JSON")
	if !ok || strings.TrimSpace(raw) == "" {
		return aimodel.Profile{}, nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测模型档案未配置"}
	}
	registry, err := aimodel.ParseRegistry(raw)
	if err != nil {
		return aimodel.Profile{}, nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测模型档案无效"}
	}
	profile, err := registry.Profile(profileID)
	if err != nil {
		return aimodel.Profile{}, nil, &aitrend.ContractError{Code: aitrend.ErrorConfigurationFailure, Message: "真实评测模型档案未获批准"}
	}
	return profile, registry, nil
}
