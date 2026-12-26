# v1.8.21 verification scope (unreleased)

Local Linux amd64: build, full Go tests, plugin race test, release gate and 35 Pages files passed. Verified vi input, resize and PNG (65×12), unchanged external executable checksum, and Chrome open/close followed by removal. No release artifacts verified yet.

- [x] Linux amd64: install `agent-terminal` in clean and pre-provisioned workspaces, exercise `terminal`, and check the skill and agent.
- [x] Remove the plugin and verify private dependencies disappear while shared and pre-existing tools remain.
- [x] Confirm a failing install hook fails the command and `agent-browser` provisions its CLI and Chrome during installation.
