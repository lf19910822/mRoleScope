package aitrend

import (
	_ "embed"
	"strings"
)

//go:generate go run ../../cmd/generate-trend-dimension-semantics -source ../../Docs/开发指导/AI评测/提示词库/AI趋势智能体提示词-v2.md -output assets/dimension_semantics_v1.txt

//go:embed assets/dimension_semantics_v1.txt
var dimensionSemanticsV1 string

const dimensionSemanticsInclude = "{{dimension-semantics-v1}}"

func DimensionSemanticsV1() string {
	return strings.TrimSpace(dimensionSemanticsV1)
}

func composeDimensionSemantics(template string) string {
	return strings.Replace(template, dimensionSemanticsInclude, DimensionSemanticsV1(), 1)
}
