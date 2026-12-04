// Package aimodel owns the non-secret, root-configured allowlist of AI model
// profiles. It deliberately contains neither credentials nor provider origins.
package aimodel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
)

const (
	DocumentVersionV1      = "v1"
	ProviderQwenCompatible = "qwen-compatible"

	RoleTrendClassifier        Role = "trend.classifier"
	RoleTrendQueryRoute        Role = "trend.query-route"
	RoleTrendCrossScope        Role = "trend.cross-scope"
	RoleTrendCrossPresentation Role = "trend.cross-presentation"
	RoleTrendPlanning          Role = "trend.planning"
	RoleTrendFinalization      Role = "trend.finalization"
	RoleTrendDraftExplanation  Role = "trend.draft-explanation"
	RoleTrendCrossInsight      Role = "trend.cross-insight"
	RoleTrendAssistantReply    Role = "trend.assistant-reply"
	RoleJDAnalysis             Role = "jd-analysis"
)

var profileIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Role is a fixed application invocation boundary; it is never client input.
type Role string

// Requirement names a provider feature that a call must retain.
type Requirement string

const (
	RequireStrictSchema     Requirement = "strict schema"
	RequireToolCalling      Requirement = "tool calling"
	RequireStreamingText    Requirement = "streaming text"
	RequireNonStreamingText Requirement = "non-streaming text"
	RequireUsageReporting   Requirement = "usage reporting"
)

// Capabilities are explicitly declared by a reviewed profile. They do not
// weaken a call's existing response-schema/tool policy.
type Capabilities struct {
	StrictSchema     bool `json:"strict_schema"`
	ToolCalling      bool `json:"tool_calling"`
	StreamingText    bool `json:"streaming_text"`
	NonStreamingText bool `json:"non_streaming_text"`
	UsageReporting   bool `json:"usage_reporting"`
}

// Profile is the safe immutable-by-convention snapshot used by consumers and
// persisted audits. No field can carry a credential, provider URL, or header.
type Profile struct {
	ID                    string
	Version               string
	Provider              string
	Model                 string
	Capabilities          Capabilities
	MaxInputTokens        int
	MaxOutputTokens       int
	PricingVersion        string
	InputNanoRMBPerToken  int64
	OutputNanoRMBPerToken int64
	SHA256                string
}

// Snapshot returns a copy suitable for a configuration/audit record.
func (profile Profile) Snapshot() Profile { return profile }

// Registry is an immutable validated set of approved profiles and bindings.
type Registry struct {
	profiles map[string]Profile
	bindings map[Role]string
}

type registryDocument struct {
	Version  string            `json:"version"`
	Profiles []profileDocument `json:"profiles"`
	Bindings map[Role]string   `json:"bindings"`
}

type profileDocument struct {
	ID           string       `json:"id"`
	Version      string       `json:"version"`
	Provider     string       `json:"provider"`
	Model        string       `json:"model"`
	Capabilities Capabilities `json:"capabilities"`
	Limits       struct {
		MaxInputTokens  int `json:"max_input_tokens"`
		MaxOutputTokens int `json:"max_output_tokens"`
	} `json:"limits"`
	Pricing struct {
		Version               string `json:"version"`
		InputNanoRMBPerToken  int64  `json:"input_nano_rmb_per_token"`
		OutputNanoRMBPerToken int64  `json:"output_nano_rmb_per_token"`
	} `json:"pricing"`
}

// ParseRegistry accepts exactly the documented non-secret schema and fails
// closed before any provider can be called.
func ParseRegistry(raw string) (*Registry, error) {
	decoder := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	decoder.DisallowUnknownFields()
	var document registryDocument
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("parse AI model registry: %w", err)
	}
	if err := rejectTrailingJSON(decoder); err != nil {
		return nil, err
	}
	if document.Version != DocumentVersionV1 {
		return nil, fmt.Errorf("AI model registry version is unsupported")
	}
	if len(document.Profiles) == 0 {
		return nil, fmt.Errorf("AI model registry requires at least one profile")
	}
	if len(document.Bindings) == 0 {
		return nil, fmt.Errorf("AI model registry requires at least one binding")
	}

	registry := &Registry{profiles: make(map[string]Profile, len(document.Profiles)), bindings: make(map[Role]string, len(document.Bindings))}
	for _, source := range document.Profiles {
		profile, err := validatedProfile(source)
		if err != nil {
			return nil, err
		}
		if _, duplicate := registry.profiles[profile.ID]; duplicate {
			return nil, fmt.Errorf("AI model registry has duplicate profile %q", profile.ID)
		}
		registry.profiles[profile.ID] = profile
	}
	for role, profileID := range document.Bindings {
		if !knownRole(role) {
			return nil, fmt.Errorf("AI model registry role %q is unsupported", role)
		}
		profileID = strings.TrimSpace(profileID)
		if _, exists := registry.profiles[profileID]; !exists {
			return nil, fmt.Errorf("AI model registry role %q references unknown profile %q", role, profileID)
		}
		registry.bindings[role] = profileID
	}
	return registry, nil
}

func rejectTrailingJSON(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("AI model registry contains multiple JSON values")
		}
		return fmt.Errorf("parse AI model registry: %w", err)
	}
	return nil
}

func validatedProfile(source profileDocument) (Profile, error) {
	profile := Profile{
		ID:                    strings.TrimSpace(source.ID),
		Version:               strings.TrimSpace(source.Version),
		Provider:              strings.TrimSpace(source.Provider),
		Model:                 strings.TrimSpace(source.Model),
		Capabilities:          source.Capabilities,
		MaxInputTokens:        source.Limits.MaxInputTokens,
		MaxOutputTokens:       source.Limits.MaxOutputTokens,
		PricingVersion:        strings.TrimSpace(source.Pricing.Version),
		InputNanoRMBPerToken:  source.Pricing.InputNanoRMBPerToken,
		OutputNanoRMBPerToken: source.Pricing.OutputNanoRMBPerToken,
	}
	if !profileIDPattern.MatchString(profile.ID) || profile.Version == "" || profile.Model == "" || profile.PricingVersion == "" {
		return Profile{}, fmt.Errorf("AI model registry profile identity is invalid")
	}
	if profile.Provider != ProviderQwenCompatible {
		return Profile{}, fmt.Errorf("AI model registry profile %q has unsupported provider", profile.ID)
	}
	if profile.MaxInputTokens <= 0 || profile.MaxOutputTokens <= 0 || profile.InputNanoRMBPerToken <= 0 || profile.OutputNanoRMBPerToken <= 0 {
		return Profile{}, fmt.Errorf("AI model registry profile %q requires positive token and pricing bounds", profile.ID)
	}
	profile.SHA256 = profileDigest(profile)
	return profile, nil
}

func profileDigest(profile Profile) string {
	payload, _ := json.Marshal(struct {
		ID                    string       `json:"id"`
		Version               string       `json:"version"`
		Provider              string       `json:"provider"`
		Model                 string       `json:"model"`
		Capabilities          Capabilities `json:"capabilities"`
		MaxInputTokens        int          `json:"max_input_tokens"`
		MaxOutputTokens       int          `json:"max_output_tokens"`
		PricingVersion        string       `json:"pricing_version"`
		InputNanoRMBPerToken  int64        `json:"input_nano_rmb_per_token"`
		OutputNanoRMBPerToken int64        `json:"output_nano_rmb_per_token"`
	}{
		profile.ID, profile.Version, profile.Provider, profile.Model, profile.Capabilities,
		profile.MaxInputTokens, profile.MaxOutputTokens, profile.PricingVersion,
		profile.InputNanoRMBPerToken, profile.OutputNanoRMBPerToken,
	})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}

// Resolve returns the profile bound to role after enforcing every requirement.
func (registry *Registry) Resolve(role Role, requirements ...Requirement) (Profile, error) {
	if registry == nil {
		return Profile{}, fmt.Errorf("AI model registry is unavailable")
	}
	profileID, exists := registry.bindings[role]
	if !exists {
		return Profile{}, fmt.Errorf("AI model role %q is not bound", role)
	}
	return registry.Profile(profileID, requirements...)
}

// Profile resolves an explicit internal approved profile. It is intended for
// controlled DEBUG/evaluation boundaries, never public request input.
func (registry *Registry) Profile(profileID string, requirements ...Requirement) (Profile, error) {
	if registry == nil {
		return Profile{}, fmt.Errorf("AI model registry is unavailable")
	}
	profile, exists := registry.profiles[strings.TrimSpace(profileID)]
	if !exists {
		return Profile{}, fmt.Errorf("AI model profile %q is not approved", profileID)
	}
	for _, requirement := range requirements {
		if !profile.supports(requirement) {
			return Profile{}, fmt.Errorf("AI model profile %q does not support %s", profile.ID, requirement)
		}
	}
	return profile.Snapshot(), nil
}

// RequireRoles validates all required process bindings during startup.
func (registry *Registry) RequireRoles(requirements map[Role][]Requirement) error {
	roles := make([]string, 0, len(requirements))
	for role := range requirements {
		roles = append(roles, string(role))
	}
	sort.Strings(roles)
	for _, rawRole := range roles {
		role := Role(rawRole)
		if _, err := registry.Resolve(role, requirements[role]...); err != nil {
			return err
		}
	}
	return nil
}

// WithProfileForRoles returns an isolated resolver whose listed internal roles
// all use one already-approved profile. Controlled evaluation uses this to
// ensure every turn in a run exercises the selected profile; public callers
// never receive a Registry.
func (registry *Registry) WithProfileForRoles(profileID string, roles ...Role) (*Registry, error) {
	if registry == nil {
		return nil, fmt.Errorf("AI model registry is unavailable")
	}
	if _, err := registry.Profile(profileID); err != nil {
		return nil, err
	}
	bindings := make(map[Role]string, len(registry.bindings))
	for role, binding := range registry.bindings {
		bindings[role] = binding
	}
	for _, role := range roles {
		if !knownRole(role) {
			return nil, fmt.Errorf("AI model registry role %q is unsupported", role)
		}
		bindings[role] = profileID
	}
	return &Registry{profiles: registry.profiles, bindings: bindings}, nil
}

func (profile Profile) supports(requirement Requirement) bool {
	switch requirement {
	case RequireStrictSchema:
		return profile.Capabilities.StrictSchema
	case RequireToolCalling:
		return profile.Capabilities.ToolCalling
	case RequireStreamingText:
		return profile.Capabilities.StreamingText
	case RequireNonStreamingText:
		return profile.Capabilities.NonStreamingText
	case RequireUsageReporting:
		return profile.Capabilities.UsageReporting
	default:
		return false
	}
}

func knownRole(role Role) bool {
	switch role {
	case RoleTrendClassifier, RoleTrendQueryRoute, RoleTrendCrossScope, RoleTrendCrossPresentation,
		RoleTrendPlanning, RoleTrendFinalization, RoleTrendDraftExplanation,
		RoleTrendCrossInsight, RoleTrendAssistantReply, RoleJDAnalysis:
		return true
	default:
		return false
	}
}
