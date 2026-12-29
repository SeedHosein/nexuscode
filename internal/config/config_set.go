package config

import "fmt"

// Dotted-key setters shared by `config set` and the TUI `/set` command.

func setStr(c *Config, key, v string) error {
	switch key {
	case "provider":
		c.Provider = v
	case "model":
		c.Model = v
	case "reasoning_effort":
		c.ReasoningEffort = v
	case "sandbox.profile":
		c.Sandbox.Profile = v
	case "search.backend":
		c.Search.Backend = v
	case "orchestration.provider":
		c.Orchestration.Provider = v
	case "orchestration.model":
		c.Orchestration.Model = v
	case "orchestration.model_plan":
		c.Orchestration.ModelPlan = v
	case "orchestration.model_review":
		c.Orchestration.ModelReview = v
	case "orchestration.model_fix":
		c.Orchestration.ModelFix = v
	case "serve.hostname":
		c.Serve.Hostname = v
	case "serve.user":
		c.Serve.User = v
	case "serve.pass":
		c.Serve.Pass = v
	default:
		return fmt.Errorf("unhandled key %q", key)
	}
	return nil
}

func setInt(c *Config, key string, v int) error {
	switch key {
	case "max_steps":
		c.MaxSteps = v
	case "retries":
		c.Retries = v
	case "compaction.threshold_chars":
		c.Compaction.ThresholdChars = v
	case "compaction.keep_recent":
		c.Compaction.KeepRecent = v
	case "serve.port":
		c.Serve.Port = v
	default:
		return fmt.Errorf("unhandled key %q", key)
	}
	return nil
}

func setBool(c *Config, key string, v bool) error {
	switch key {
	case "git_snapshots":
		c.GitSnapshots = v
	case "memory_enabled":
		c.MemoryEnabled = v
	case "compaction.enabled":
		c.Compaction.Enabled = v
	case "permissions.disable_always":
		c.Permissions.DisableAlways = v
	case "sandbox.enabled":
		c.Sandbox.Enabled = v
	case "telemetry.enabled":
		c.Telemetry.Enabled = v
	case "serve.cors":
		c.Serve.CORS = v
	default:
		return fmt.Errorf("unhandled key %q", key)
	}
	return nil
}

func setList(c *Config, key string, v []string) error {
	switch key {
	case "permission_rules.allow":
		c.PermissionRules.Allow = v
	case "permission_rules.ask":
		c.PermissionRules.Ask = v
	case "permission_rules.deny":
		c.PermissionRules.Deny = v
	case "permissions.protect":
		c.Permissions.Protect = v
	case "plugin_hubs":
		c.PluginHubs = v
	case "plugin_trust":
		c.PluginTrust = v
	default:
		return fmt.Errorf("unhandled key %q", key)
	}
	return nil
}
