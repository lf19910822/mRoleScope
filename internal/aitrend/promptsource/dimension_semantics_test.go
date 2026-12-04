package promptsource

import (
	"strings"
	"testing"
)

const validDimensionSemanticsDocument = "prefix\n" +
	"<!-- prompt-fragment:dimension-semantics-v1:start dimensions=\"technology,project,job_family,location\" -->\n" +
	"```text\n" +
	"technology means a technology keyword.\n" +
	"```\n" +
	"<!-- prompt-fragment:dimension-semantics-v1:end -->\n" +
	"suffix\n"

func TestExtractDimensionSemanticsV1(t *testing.T) {
	fragment, err := ExtractDimensionSemanticsV1(validDimensionSemanticsDocument)
	if err != nil {
		t.Fatal(err)
	}
	if fragment.Version != "dimension-semantics-v1" {
		t.Fatalf("version = %q", fragment.Version)
	}
	if got, want := strings.Join(fragment.Dimensions, ","), "technology,project,job_family,location"; got != want {
		t.Fatalf("dimensions = %q, want %q", got, want)
	}
	if fragment.Text != "technology means a technology keyword." {
		t.Fatalf("text = %q", fragment.Text)
	}
}

func TestExtractDimensionSemanticsV1RejectsInvalidSource(t *testing.T) {
	tests := map[string]string{
		"missing start": strings.Replace(validDimensionSemanticsDocument, "<!-- prompt-fragment:dimension-semantics-v1:start dimensions=\"technology,project,job_family,location\" -->\n", "", 1),
		"missing end":   strings.Replace(validDimensionSemanticsDocument, "<!-- prompt-fragment:dimension-semantics-v1:end -->", "", 1),
		"duplicate":     validDimensionSemanticsDocument + validDimensionSemanticsDocument,
		"wrong fence":   strings.Replace(validDimensionSemanticsDocument, "```text", "```markdown", 1),
		"empty dimensions": strings.Replace(validDimensionSemanticsDocument,
			"dimensions=\"technology,project,job_family,location\"", "dimensions=\"\"", 1),
	}
	for name, document := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ExtractDimensionSemanticsV1(document); err == nil {
				t.Fatal("invalid source was accepted")
			}
		})
	}
}
