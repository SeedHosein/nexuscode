---
description: how to exercise the hello-nexus plugin tool
---
1. Run the tool through the agent: emit <tool>{"name":"echo","args":{"args":["it","works"]}}</tool>
2. Verify the JSON-stdio envelope: {"ok":true,"result":"..."}
3. From the shell: nexuscode plugin call hello-nexus echo it works
