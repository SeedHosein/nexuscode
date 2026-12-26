---
description: how to exercise the hello-nexus plugin tool
---
1. Call `<tool>{"name":"echo","args":{"args":["hello"]}}</tool>`.
2. Check that the result starts with `hello-nexus says:` and includes `hello`.
   Report errors or mismatches. CLI equivalent: `nexuscode plugin call hello-nexus echo hello`.
