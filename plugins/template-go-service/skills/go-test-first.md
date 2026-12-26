---
description: test-first workflow for Go services
---
1. Add a table-driven test for the service behavior. Run it in the package
   and confirm it fails for the expected reason.
2. Make the smallest fix and rerun the test. Format changed Go files.
3. Run `go build ./... && go test ./...`. Report paths, results and blockers.
