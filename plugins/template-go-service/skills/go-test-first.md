---
description: test-first workflow for Go services
---
1. Write the failing table-driven test in the service package.
2. Implement the minimal handler change.
3. Run `go test ./...` via bash and iterate until green.
4. Snapshot via gitsnap is automatic; report paths and test output.
