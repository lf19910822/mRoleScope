package aimodel

import (
	"strings"
	"testing"
)

const validDocument = `{
  "version":"v1",
  "profiles":[{
    "id":"qwen-plus-v1",
    "version":"2026-12-03",
    "provider":"qwen-compatible",
    "model":"qwen-plus",
    "capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},
    "limits":{"max_input_tokens":10000,"max_output_tokens":5000},
    "pricing":{"version":"rmb-nano-v1","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}
  }],
  "bindings":{"trend.classifier":"qwen-plus-v1","trend.query-route":"qwen-plus-v1"}
}`

func TestParseRegistryResolvesStableProfileIdentity(t *testing.T) {
	registry, err := ParseRegistry(validDocument)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	profile, err := registry.Resolve(RoleTrendClassifier, RequireStrictSchema)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if profile.ID != "qwen-plus-v1" || profile.Model != "qwen-plus" || profile.Version != "2026-12-03" {
		t.Fatalf("profile = %#v", profile)
	}
	if len(profile.SHA256) != 64 || profile.SHA256 != profile.Snapshot().SHA256 {
		t.Fatalf("profile SHA256 = %q", profile.SHA256)
	}
	if profile.MaxOutputTokens != 5000 || profile.InputNanoRMBPerToken != 800 {
		t.Fatalf("profile bounds/pricing = %#v", profile)
	}
}

func TestParseRegistryRejectsInvalidOrUnsafeDocument(t *testing.T) {
	tests := []struct {
		name    string
		replace string
		want    string
	}{
		{name: "duplicate profile", replace: "\n  }],\n  \"bindings\"", want: "duplicate profile"},
		{name: "unknown binding", replace: `"qwen-plus-v1"}`, want: "unknown profile"},
		{name: "invalid price", replace: `"input_nano_rmb_per_token":800`, want: "positive"},
		{name: "unsupported provider", replace: `"qwen-compatible"`, want: "unsupported provider"},
		{name: "unknown endpoint field", replace: `"model":"qwen-plus"`, want: "unknown field"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := validDocument
			switch test.name {
			case "duplicate profile":
				document = strings.Replace(document, test.replace, `
  },{
    "id":"qwen-plus-v1",
    "version":"2026-12-03",
    "provider":"qwen-compatible",
    "model":"qwen-plus",
    "capabilities":{"strict_schema":true,"tool_calling":true,"streaming_text":true,"non_streaming_text":true,"usage_reporting":true},
    "limits":{"max_input_tokens":10000,"max_output_tokens":5000},
    "pricing":{"version":"rmb-nano-v1","input_nano_rmb_per_token":800,"output_nano_rmb_per_token":2000}
	  }
	  ],
	  "bindings"`, 1)
			case "unknown binding":
				document = strings.Replace(document, `"trend.query-route":"qwen-plus-v1"`, `"trend.query-route":"unknown"`, 1)
			case "invalid price":
				document = strings.Replace(document, test.replace, `"input_nano_rmb_per_token":0`, 1)
			case "unsupported provider":
				document = strings.Replace(document, test.replace, `"other"`, 1)
			case "unknown endpoint field":
				document = strings.Replace(document, test.replace, `"model":"qwen-plus","endpoint":"https://example.invalid"`, 1)
			}
			if _, err := ParseRegistry(document); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ParseRegistry() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestRegistryRejectsMissingBindingAndCapabilityMismatch(t *testing.T) {
	registry, err := ParseRegistry(validDocument)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	if _, err := registry.Resolve(RoleTrendPlanning, RequireToolCalling); err == nil || !strings.Contains(err.Error(), "not bound") {
		t.Fatalf("Resolve(missing) error = %v", err)
	}
	registry, err = ParseRegistry(strings.Replace(validDocument, `"tool_calling":true`, `"tool_calling":false`, 1))
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	if _, err := registry.Resolve(RoleTrendClassifier, RequireToolCalling); err == nil || !strings.Contains(err.Error(), "tool calling") {
		t.Fatalf("Resolve(capability mismatch) error = %v", err)
	}
}

func TestRegistryProfileOverrideIsClosedAndCapabilityChecked(t *testing.T) {
	registry, err := ParseRegistry(validDocument)
	if err != nil {
		t.Fatalf("ParseRegistry() error = %v", err)
	}
	if _, err := registry.Profile("not-present", RequireStrictSchema); err == nil {
		t.Fatal("Profile(unknown) unexpectedly succeeded")
	}
	profile, err := registry.Profile("qwen-plus-v1", RequireStrictSchema, RequireToolCalling)
	if err != nil || profile.ID != "qwen-plus-v1" {
		t.Fatalf("Profile() = %#v, %v", profile, err)
	}
}
