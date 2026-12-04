// Package promptsource parses prompt-library fragments for deterministic build
// tooling. Runtime code uses only generated embedded assets.
package promptsource

import (
	"fmt"
	"regexp"
	"strings"
)

const DimensionSemanticsV1 = "dimension-semantics-v1"

var dimensionSemanticsStart = regexp.MustCompile(`(?m)^<!-- prompt-fragment:dimension-semantics-v1:start dimensions="([a-z_,]+)" -->$`)

const dimensionSemanticsEnd = "<!-- prompt-fragment:dimension-semantics-v1:end -->"

type DimensionSemanticsFragment struct {
	Version    string
	Dimensions []string
	Text       string
}

func ExtractDimensionSemanticsV1(document string) (DimensionSemanticsFragment, error) {
	matches := dimensionSemanticsStart.FindAllStringSubmatchIndex(document, -1)
	if len(matches) != 1 {
		return DimensionSemanticsFragment{}, fmt.Errorf("%s source must contain exactly one start marker", DimensionSemanticsV1)
	}
	if count := strings.Count(document, dimensionSemanticsEnd); count != 1 {
		return DimensionSemanticsFragment{}, fmt.Errorf("%s source must contain exactly one end marker", DimensionSemanticsV1)
	}

	match := matches[0]
	endOffset := strings.Index(document[match[1]:], dimensionSemanticsEnd)
	if endOffset < 0 {
		return DimensionSemanticsFragment{}, fmt.Errorf("%s end marker must follow start marker", DimensionSemanticsV1)
	}
	block := strings.TrimSpace(document[match[1] : match[1]+endOffset])
	if !strings.HasPrefix(block, "```text\n") || !strings.HasSuffix(block, "\n```") {
		return DimensionSemanticsFragment{}, fmt.Errorf("%s source must be a text code block", DimensionSemanticsV1)
	}
	text := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(block, "```text\n"), "\n```"))
	if text == "" || strings.Contains(text, "{{"+DimensionSemanticsV1+"}}") {
		return DimensionSemanticsFragment{}, fmt.Errorf("%s source text is invalid", DimensionSemanticsV1)
	}
	dimensions, err := parseDimensions(document[match[2]:match[3]])
	if err != nil {
		return DimensionSemanticsFragment{}, err
	}
	return DimensionSemanticsFragment{Version: DimensionSemanticsV1, Dimensions: dimensions, Text: text}, nil
}

func parseDimensions(raw string) ([]string, error) {
	seen := make(map[string]struct{})
	parts := strings.Split(raw, ",")
	dimensions := make([]string, 0, len(parts))
	for _, part := range parts {
		dimension := strings.TrimSpace(part)
		if dimension == "" || !regexp.MustCompile(`^[a-z_]+$`).MatchString(dimension) {
			return nil, fmt.Errorf("%s dimensions marker is invalid", DimensionSemanticsV1)
		}
		if _, ok := seen[dimension]; ok {
			return nil, fmt.Errorf("%s dimensions marker contains duplicate %q", DimensionSemanticsV1, dimension)
		}
		seen[dimension] = struct{}{}
		dimensions = append(dimensions, dimension)
	}
	return dimensions, nil
}
