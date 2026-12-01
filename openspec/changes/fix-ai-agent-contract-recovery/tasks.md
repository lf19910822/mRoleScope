# Tasks

## 1. Conditional contract recovery

- [x] 1.1 Add red tests for the mode-specialized final Intent schema, trend-classified incomplete Agent retry, initial trend correction tool guidance, and guidance-only initial recovery.
- [x] 1.2 Encode the `trend_intent` rule in the trend-specific final Agent Schema while preserving the pure guidance envelope and Qwen-compatible schema keywords.
- [x] 1.3 Restrict initial guidance fallback to classifications without `trend`; send trend-classified contract errors through the bounded correction loop and validation stream.
- [x] 1.4 Keep the existing tool-call-with-incidental-text recovery and planning prompt behavior compatible with the corrected contract.

## 2. Verification

- [x] 2.1 Run focused and package Go tests, `go vet ./...`, `git diff --check`, and strict OpenSpec validation.
- [x] 2.2 Do not deploy or rerun the paid Agent Benchmark without a separate user authorization.
