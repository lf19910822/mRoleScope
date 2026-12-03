package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"mrolescope/internal/config"
)

func TestParseAIAnalysisOperationAllowsOnlyFixedActions(t *testing.T) {
	for _, arguments := range [][]string{
		{"prepare-output-audit-diagnostic"},
		{"prepare-trial"},
		{"run-output-audit-diagnostic"},
		{"run-trial"},
		{"expand"},
		{"publish"},
		{"status"},
	} {
		if _, err := parseAIAnalysisOperation(arguments); err != nil {
			t.Fatalf("fixed AI operation %q rejected: %v", arguments, err)
		}
	}

	for _, arguments := range [][]string{
		nil,
		{"qwen-plus"},
		{"run-flash-trial"},
		{"run-trial", "qwen-flash"},
		{"run-trial", "--prompt", "anything"},
		{"run-trial", "--sql", "select 1"},
		{"run-trial", "--api-key", "not-a-key"},
		{"run-trial", "--body-id", "00000000-0000-4000-8000-000000000001"},
	} {
		if _, err := parseAIAnalysisOperation(arguments); err == nil {
			t.Fatalf("uncontrolled AI arguments were accepted: %q", arguments)
		}
	}
}

func TestWorkerJDAnalysisProfileFailsBeforeProviderOrDatabaseUse(t *testing.T) {
	valid := config.Config{AIModelRegistryJSON: `{
  "version":"v1",
  "profiles":[{"id":"jd-v1","version":"v1","provider":"qwen-compatible","model":"qwen-next","capabilities":{"strict_schema":true,"tool_calling":false,"streaming_text":false,"non_streaming_text":true,"usage_reporting":true},"limits":{"max_input_tokens":9000,"max_output_tokens":4000},"pricing":{"version":"2026-12","input_nano_rmb_per_token":700,"output_nano_rmb_per_token":1800}}],
  "bindings":{"jd-analysis":"jd-v1"}
}`}
	profile, err := workerJDAnalysisModelProfile(valid)
	if err != nil || profile.ID != "jd-v1" || profile.Model != "qwen-next" {
		t.Fatalf("worker model profile = %#v, %v", profile, err)
	}

	invalid := valid
	invalid.AIModelRegistryJSON = strings.Replace(invalid.AIModelRegistryJSON, `"jd-analysis":"jd-v1"`, `"trend.classifier":"jd-v1"`, 1)
	if _, err := workerJDAnalysisModelProfile(invalid); err == nil {
		t.Fatal("missing jd-analysis binding was accepted before provider construction")
	}
}

func TestParseAIReviewArgumentsRejectModelSelection(t *testing.T) {
	if err := parseAIReviewArguments(nil); err != nil {
		t.Fatalf("argument-free review rejected: %v", err)
	}
	for _, arguments := range [][]string{
		{"plus"},
		{"flash"},
		{"qwen-plus"},
		{"plus", "--body-id", "00000000-0000-4000-8000-000000000001"},
		{"plus", "--sql", "select 1"},
		{"plus", "--reviewer", "someone"},
	} {
		if err := parseAIReviewArguments(arguments); err == nil {
			t.Fatalf("uncontrolled AI review arguments were accepted: %q", arguments)
		}
	}
}

func TestParseAIOutputAuditArgumentsRejectModelSelection(t *testing.T) {
	if err := parseAIOutputAuditArguments(nil); err != nil {
		t.Fatalf("argument-free output audit rejected: %v", err)
	}
	for _, arguments := range [][]string{
		{"plus"},
		{"flash"},
		{"qwen-plus"},
		{"plus", "--path", "/var/lib/mrolescope/ai-output-audit"},
		{"plus", "--attempt", "1"},
		{"plus", "--sql", "select 1"},
	} {
		if err := parseAIOutputAuditArguments(arguments); err == nil {
			t.Fatalf("uncontrolled AI output-audit arguments were accepted: %q", arguments)
		}
	}
}

func TestRunAIOutputAuditSafeCommandsAreAvailableWithoutTerminalAndRejectExtraArguments(t *testing.T) {
	if os.Getenv("GO_WANT_AI_OUTPUT_AUDIT_STATUS_HELPER") == "1" {
		runAIOutputAudit(strings.Fields(os.Getenv("AI_OUTPUT_AUDIT_ARGUMENTS")))
		return
	}

	for _, operation := range []string{"status"} {
		command := exec.Command(os.Args[0], "-test.run=TestRunAIOutputAuditSafeCommandsAreAvailableWithoutTerminalAndRejectExtraArguments")
		command.Env = append(os.Environ(),
			"GO_WANT_AI_OUTPUT_AUDIT_STATUS_HELPER=1",
			"AI_OUTPUT_AUDIT_ARGUMENTS="+operation,
			"MROLESCOPE_QWEN_WORKSPACE_ID=",
			"DATABASE_URL=",
		)
		output, err := command.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "AI output audit workspace is not configured") || strings.Contains(string(output), "requires a direct terminal") {
			t.Fatalf("non-terminal %s output = %q, error = %v; want workspace validation without terminal rejection", operation, output, err)
		}
	}

	withArguments := exec.Command(os.Args[0], "-test.run=TestRunAIOutputAuditSafeCommandsAreAvailableWithoutTerminalAndRejectExtraArguments")
	withArguments.Env = append(os.Environ(),
		"GO_WANT_AI_OUTPUT_AUDIT_STATUS_HELPER=1",
		"AI_OUTPUT_AUDIT_ARGUMENTS=status unexpected",
	)
	extraOutput, extraErr := withArguments.CombinedOutput()
	if extraErr == nil || !strings.Contains(string(extraOutput), "AI output audit operation is not allowlisted") {
		t.Fatalf("audit status with arguments output = %q, error = %v; want allowlist rejection", extraOutput, extraErr)
	}
}

func TestRunAIAnalysisTrialWithoutCredentialFailsBeforeDatabaseInitialization(t *testing.T) {
	if os.Getenv("GO_WANT_AI_MISSING_CREDENTIAL_HELPER") == "1" {
		runAIAnalysis([]string{"run-trial"})
		return
	}

	t.Setenv("MROLESCOPE_QWEN_API_KEY", "")
	t.Setenv("MROLESCOPE_QWEN_WORKSPACE_ID", "llm-mrolescope")
	t.Setenv("DATABASE_URL", "")
	command := exec.Command(os.Args[0], "-test.run=TestRunAIAnalysisTrialWithoutCredentialFailsBeforeDatabaseInitialization")
	command.Env = append(os.Environ(), "GO_WANT_AI_MISSING_CREDENTIAL_HELPER=1")
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatal("missing model credential unexpectedly allowed a controlled trial")
	}
	if !strings.Contains(string(output), "AI model credential is not configured") {
		t.Fatalf("missing-credential failure did not use its safe message: %s", output)
	}
	if strings.Contains(string(output), "invalid AI analysis configuration") {
		t.Fatalf("worker initialized database configuration before rejecting missing credential: %s", output)
	}
}

func TestRunAIAnalysisRequiresWorkspaceBeforeDatabaseInitialization(t *testing.T) {
	if os.Getenv("GO_WANT_AI_MISSING_WORKSPACE_HELPER") == "1" {
		runAIAnalysis([]string{"prepare-trial"})
		return
	}

	t.Setenv("MROLESCOPE_QWEN_WORKSPACE_ID", "")
	t.Setenv("DATABASE_URL", "")
	command := exec.Command(os.Args[0], "-test.run=TestRunAIAnalysisRequiresWorkspaceBeforeDatabaseInitialization")
	command.Env = append(os.Environ(), "GO_WANT_AI_MISSING_WORKSPACE_HELPER=1")
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatal("missing model Workspace unexpectedly allowed a controlled operation")
	}
	if !strings.Contains(string(output), "AI model workspace is not configured") {
		t.Fatalf("missing-Workspace failure did not use its safe message: %s", output)
	}
	if strings.Contains(string(output), "invalid AI analysis configuration") {
		t.Fatalf("worker initialized database configuration before rejecting missing Workspace: %s", output)
	}
}
