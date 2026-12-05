package tools

// RegisterAll wires every builtin tool into a registry with its JSON Schema
// (draft-07 subset), powering pre-execution argument validation (FR-3.2).

import "strings"

// obj builds a schema object compactly.
func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = strings.Join(required, ",") // replaced below with typed list
		delete(s, "required")
		var req []any
		for _, r := range required {
			req = append(req, r)
		}
		s["required"] = req
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

// RegisterAll registers the builtin tools on reg for env.
func RegisterAll(reg *Registry, env *Env) {
	reg.Register(readTool{env}, obj(map[string]any{
		"path":   str("file path, relative to the workspace root"),
		"offset": num("1-based starting line"),
		"limit":  num("max lines to return"),
	}, "path"))
	reg.Register(writeTool{env}, obj(map[string]any{
		"path":    str("file path to create or overwrite"),
		"content": str("full file content"),
	}, "path", "content"))
	reg.Register(editTool{env}, obj(map[string]any{
		"path":        str("file to modify"),
		"old_text":    str("exact text to find"),
		"new_text":    str("replacement text"),
		"replace_all": boolean("replace every occurrence"),
	}, "path", "old_text", "new_text"))
	reg.Register(globTool{env}, obj(map[string]any{
		"pattern": str("glob pattern, '**' spans directories"),
		"path":    str("optional directory to search under"),
	}, "pattern"))
	reg.Register(grepTool{env}, obj(map[string]any{
		"pattern":     str("regular expression"),
		"glob":        str("optional file-name glob filter"),
		"path":        str("optional directory to search under"),
		"max":         num("max results (default 50)"),
		"ignore_case": boolean("case-insensitive"),
		"fixed":       boolean("treat pattern as fixed text"),
	}, "pattern"))
	reg.Register(listTool{env}, obj(map[string]any{
		"path": str("optional directory (default: shallow workspace tree)"),
	}))
	reg.Register(bashTool{env}, obj(map[string]any{
		"command":    str("shell command to run"),
		"timeout_ms": num("timeout in milliseconds (default 120000)"),
	}, "command"))
	reg.Register(fetchTool{env}, obj(map[string]any{
		"url":       str("http(s) URL to fetch"),
		"max_chars": num("max text length (default 20000)"),
	}, "url"))
	reg.Register(searchTool{env}, obj(map[string]any{
		"query":       str("search query"),
		"max_results": num("max results (default 5)"),
	}, "query"))
	reg.Register(patchTool{env}, obj(map[string]any{
		"patch": str("unified diff (git format) possibly touching many files"),
	}, "patch"))
	reg.Register(todoTool{env}, obj(map[string]any{
		"action": map[string]any{"type": "string", "enum": []any{"add", "list", "done", "clear"}, "description": "checklist operation"},
		"text":   str("todo text for add"),
		"index":  num("1-based index for done"),
	}, "action"))
	reg.Register(snapshotTool{env}, obj(map[string]any{
		"paths": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "files to snapshot"},
	}, "paths"))
	reg.Register(sessionListTool{env}, obj(map[string]any{
		"all": boolean("include other projects"),
	}))
	reg.Register(skillTool{env}, obj(map[string]any{
		"name": str("skill name"),
		"args": map[string]any{"type": "object", "description": "key/value substitutions for {{placeholders}}"},
	}, "name"))
	reg.Register(skillAddTool{env}, obj(map[string]any{
		"name":        str("skill name"),
		"description": str("one-line description"),
	}, "name"))
	reg.Register(agentListTool{env}, obj(map[string]any{}))
	reg.Register(agentAddTool{env}, obj(map[string]any{
		"name":        str("agent name"),
		"description": str("one-line description"),
	}, "name"))
	reg.Register(mcpAddTool{env}, obj(map[string]any{
		"name":    str("server name"),
		"command": str("stdio server command"),
		"args":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "command arguments"},
		"url":     str("remote server URL"),
	}, "name"))
	reg.Register(mcpCallTool{env}, obj(map[string]any{
		"server": str("MCP server name"),
		"tool":   str("tool name on the server"),
		"args":   map[string]any{"type": "object", "description": "tool arguments"},
	}, "server", "tool"))
	reg.Register(lspTool{env}, obj(map[string]any{
		"operation": map[string]any{"type": "string", "enum": []any{"definition", "references", "hover", "document_symbols", "workspace_symbols"}},
		"path":      str("file path"),
		"line":      num("1-based line"),
		"col":       num("1-based column"),
		"query":     str("symbol query for workspace_symbols"),
	}, "operation", "path"))
	reg.Register(memoryAddTool{env}, obj(map[string]any{
		"fact": str("fact or preference to remember"),
	}, "fact"))
	reg.Register(memoryListTool{env}, obj(map[string]any{
		"query": str("optional keyword filter"),
	}))
}
