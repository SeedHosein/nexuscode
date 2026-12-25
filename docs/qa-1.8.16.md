# v1.8.16 verification scope (unreleased)

Linux, disposable HOME and temporary test files: `go build ./...`, `go test ./... -count=1` and `go test -race ./... -count=1` passed.

Engine tests covered external read/write approval and refusal, protected settings, patches, explicit deny, no approver, mixed patch refusal and changed symlink destinations. Doctor and shell tests covered unknown sandbox profiles. No live approval UI, OS confinement, macOS/Windows runtime or release artifacts were verified.
