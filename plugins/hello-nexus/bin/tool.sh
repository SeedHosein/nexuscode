#!/bin/sh
# nexuscode plugin tool protocol: JSON {"name","args"} on stdin, {"ok","result"} on stdout.
# POSIX-shell dialect: `plugin call hello-nexus echo hello world` forwards
# tokens as args.args[], which we join back into one line.
payload=$(cat)
msg=$(printf '%s' "$payload" | grep -o '"args":\[.*\]' | cut -c9- | tr -d '[]"')
printf '{"ok":true,"result":"hello-nexus says: %s"}\n' "${msg:-nexuscode}"
