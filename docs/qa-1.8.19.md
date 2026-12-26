# v1.8.19 verification

Compared with 5a9faab using the same Go engineHarness, empty workspace normalized to /work, builtin tools and each persona's mode and tool filter. Counted composeSystem strings with o200k_base outside the project: default coder 816 → 580 tokens; 11 persona prompts summed 9,149 → 6,655. Separate CompanyProtocol (pod, depth 3, no routing restrictions): 400 → 202. These are template counts, not total request cost or a measure of model accuracy. No external model or non-Linux runtime tested.
Local Linux amd64: full test run (425 passed, 19 skipped), race suite, 35 HTML pages validated. No release published.
