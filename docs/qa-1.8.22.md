# v1.8.22 verification scope (unreleased)

Passed locally with mock providers on Linux amd64:

- Verified `hire` skips the approval prompt in `default` and `acceptEdits`.
- Verified explicit `company` ask and deny rules still prompt and block respectively.
- Verified employee tools still follow their own permission rules.
