package jdanalysis

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAIModelProfileIdentityMigrationIsAdditiveAndPreservesLegacyRows(t *testing.T) {
	_, sourceFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate migration contract test")
	}
	upPath := filepath.Join(filepath.Dir(sourceFile), "..", "..", "migrations", "000042_ai_model_profile_identity.up.sql")
	up, err := os.ReadFile(upPath)
	if err != nil {
		t.Fatal(err)
	}
	schema := string(up)
	for _, required := range []string{
		"ADD COLUMN model_profile_id TEXT",
		"ADD COLUMN model_profile_version TEXT",
		"ADD COLUMN model_profile_sha256 CHAR(64)",
		"ai_analysis_configurations_model_profile_identity_check",
		"OLD.model_profile_id IS DISTINCT FROM NEW.model_profile_id",
		"published candidates require a frozen model profile",
	} {
		if !strings.Contains(schema, required) {
			t.Fatalf("up migration missing %q", required)
		}
	}
	if strings.Contains(schema, "require_ai_analysis_configuration_model_profile") {
		t.Fatal("up migration blocks readable pre-migration rows with an insert-only profile trigger")
	}

	downPath := filepath.Join(filepath.Dir(sourceFile), "..", "..", "migrations", "000042_ai_model_profile_identity.down.sql")
	down, err := os.ReadFile(downPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"cannot remove persisted AI model profile identities",
		"DROP COLUMN model_profile_sha256",
		"DROP COLUMN model_profile_version",
		"DROP COLUMN model_profile_id",
	} {
		if !strings.Contains(string(down), required) {
			t.Fatalf("down migration missing %q", required)
		}
	}
}
