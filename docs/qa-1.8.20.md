# v1.8.20 verification scope

Linux amd64: build, vet, race suite and release check passed. Full suite: 430 passed, 19 skipped. All 35 HTML pages validated.

Live CLI with OmniRoute (`omniroute-free`): final isolated run passed 19/19 cases (5 modes, 11 built-in agents, Team, Orchestrate and Company). Synthetic addition defect and unique per-case ticket; checked on-disk edits and worker results. Standalone Orchestrator proposed separate docs writes for guide.md and api.md without executing them. Review requested changes. Team and Orchestrate approved the inspection; Company returned the worker ticket and both nodes finished.

Earlier development runs exposed planner-only restrictions in writer briefs and missing tool evidence in review. Review now receives worker tool names and statuses, not raw tool output. Results describe this run, not a guarantee of model behavior. No interactive UI, non-Linux runtime or public release tested.