# v1.8.4 release-gate verification

## Failure evidence

On 23 December 2026, public GitHub Actions metadata confirmed that runs
[51200750456 (v1.8.2)](https://github.com/SeedHosein/nexuscode/actions/runs/51200750456)
and [51200749941 (v1.8.3)](https://github.com/SeedHosein/nexuscode/actions/runs/51200749941)
failed at **Verify formatting and static analysis**; cross-compilation and
publication were skipped. The unauthenticated job-log endpoint returned HTTP 403,
so no claim is made to have read its logs. The exact local first gate reproduced
the failure with Go 1.27.5: `gofmt -l .` printed only `internal/ui/webpage.go`.
`gofmt -d` identified a missing final newline outside the embedded HTML string.

## Local verification

Verified locally on Linux amd64 with Go 1.27.5 on 23 December 2026:

- Exact workflow gate: formatting, `go build ./...`, `go vet ./...`, and `go test ./internal/...` passed.
- Uncached `go test -count=1 ./...`: all packages passed.
- Documentation: 35 HTML pages, zero validation errors; all 6 Python tests passed. Regeneration updated 34 pages, then a second run updated zero.
- The workflow cross-compilation body produced all 11 named v1.8.4 binaries (Linux amd64/arm64/arm7/386/riscv64, Darwin amd64/arm64, Windows amd64/arm64, FreeBSD amd64 and OpenBSD amd64), with CGO disabled. All 11 SHA256SUMS entries verified.
- The native release binary reported `nexuscode 1.8.4 (linux/amd64, go1.27.5)`.

Reproduce the gate with:

```sh
bash scripts/check-release.sh v1.8.4
go test -count=1 ./...
python3 -m unittest discover -s docs-site -p 'test_*.py'
```

## Release handling and limitations

`app.Version` is the canonical runtime version; `main.version` did not exist and
the old linker override did not set the displayed version. The workflow now
checks the tag against the canonical version and checks source/docs agreement
before building. Use a new v1.8.4 tag on the corrected commit. Do not force-move
v1.8.2/v1.8.3: rerunning their unchanged commits repeats the formatting failure.
No manual-dispatch workaround is needed.

No remote writes, commits, tags or releases were made during this local repair.
Published download targets remain pinned to verified v1.8.1 assets. Cross-building
does not constitute runtime testing on foreign operating systems. No live-provider,
terminal or browser QA was repeated for this formatting-only dashboard repair;
prior evidence remains historical in [the v1.8.3 report](qa-1.8.3.md).
