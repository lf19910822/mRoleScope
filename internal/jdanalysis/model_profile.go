package jdanalysis

import (
	"fmt"

	"mrolescope/internal/aimodel"
)

// ResolveJDAnalysisModelProfile resolves the only model identity available to
// controlled JD-analysis operations. The caller supplies the root-owned,
// already parsed registry; command arguments and persisted user data never
// select a profile.
func ResolveJDAnalysisModelProfile(registry *aimodel.Registry) (aimodel.Profile, error) {
	profile, err := registry.Resolve(
		aimodel.RoleJDAnalysis,
		aimodel.RequireStrictSchema,
		aimodel.RequireNonStreamingText,
		aimodel.RequireUsageReporting,
	)
	if err != nil {
		return aimodel.Profile{}, fmt.Errorf("resolve JD-analysis model profile: %w", err)
	}
	return profile, nil
}
