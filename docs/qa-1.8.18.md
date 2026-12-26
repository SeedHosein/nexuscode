# v1.8.18 verification

[Release run](https://github.com/SeedHosein/nexuscode/actions/runs/51889101453) succeeded. All 11 [published binaries](https://github.com/SeedHosein/nexuscode/releases/tag/v1.8.18) were downloaded and checked against the published SHA256SUMS. The downloaded Linux amd64 binary reported `nexuscode 1.8.18 (linux/amd64, go1.27.5)`.

Build, vet, full tests, race suite and release checks passed. The live Company regression passed 100 repetitions under the race detector. All 11 targets cross-compiled and passed local checksum checks. The Linux amd64 executable reported 1.8.18.

Focused config, scoped approval and live Company tests passed five times. The test waits for idle and joins the Company before cleanup. No external provider or non-Linux runtime tested.
