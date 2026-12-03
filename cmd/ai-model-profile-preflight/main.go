// ai-model-profile-preflight validates the non-secret root-owned model
// registry before a Compose rollout. It intentionally never prints the
// supplied document, provider headers, or environment values.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"mrolescope/internal/aimodel"
	"mrolescope/internal/aitrend"
	"mrolescope/internal/jdanalysis"
)

func main() {
	file := flag.String("file", "", "non-secret model-registry JSON file")
	flag.Parse()
	if flag.NArg() != 0 {
		fail()
	}
	raw, err := registryDocument(*file)
	if err != nil || validateRegistry(raw) != nil {
		fail()
	}
	fmt.Println("AI model profile registry is valid")
}

func registryDocument(file string) (string, error) {
	if strings.TrimSpace(file) == "" {
		return os.Getenv("MROLESCOPE_AI_MODEL_REGISTRY_JSON"), nil
	}
	contents, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return string(contents), nil
}

func validateRegistry(raw string) error {
	registry, err := aimodel.ParseRegistry(raw)
	if err != nil {
		return err
	}
	if err := aitrend.ValidateTrendModelRegistry(registry); err != nil {
		return err
	}
	_, err = jdanalysis.ResolveJDAnalysisModelProfile(registry)
	return err
}

func fail() {
	fmt.Fprintln(os.Stderr, "AI model profile registry is invalid")
	os.Exit(1)
}
