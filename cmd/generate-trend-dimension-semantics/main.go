package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"

	"mrolescope/internal/aitrend/promptsource"
)

func main() {
	sourcePath := flag.String("source", "", "path to the prompt-library source document")
	outputPath := flag.String("output", "", "path to the generated embedded prompt asset")
	check := flag.Bool("check", false, "verify the generated asset is current without writing")
	flag.Parse()
	if *sourcePath == "" || *outputPath == "" {
		fail("-source and -output are required")
	}
	document, err := os.ReadFile(*sourcePath)
	if err != nil {
		fail("read source: %v", err)
	}
	fragment, err := promptsource.ExtractDimensionSemanticsV1(string(document))
	if err != nil {
		fail("extract source: %v", err)
	}
	want := []byte(fragment.Text + "\n")
	if *check {
		got, err := os.ReadFile(*outputPath)
		if err != nil || !bytes.Equal(got, want) {
			fail("generated asset is stale; run go generate ./internal/aitrend")
		}
		return
	}
	if err := os.WriteFile(*outputPath, want, 0o644); err != nil {
		fail("write generated asset: %v", err)
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
