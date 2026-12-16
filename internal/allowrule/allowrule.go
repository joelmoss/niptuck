// Package allowrule tells whether Claude Code's settings allow Niptuck
// without a prompt: its MCP server's tools, and the watcher its Monitor runs.
// The claim tool warns about whichever rule is missing (ADR 0004). It only
// reads settings files.
package allowrule

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The allow rules the claim tool offers to add.
const (
	// ToolsRule allows every tool of the plugin's MCP server, which Claude
	// Code names plugin_<plugin>_<server>.
	ToolsRule = "mcp__plugin_niptuck_niptuck"
	// WatchRule allows the watcher the Monitor runs.
	WatchRule = "Bash(niptuck watch *)"
)

// Missing lists the rules (ToolsRule, then WatchRule) that no settings file
// Claude Code reads for a session in dir allows. home is the user's home
// folder.
func Missing(getenv func(string) string, home, dir string) []string {
	tools, watch := false, false
	for _, f := range files(getenv, home, dir) {
		for _, r := range allowList(f) {
			tools = tools || coversTools(r)
			watch = watch || coversWatch(r)
		}
	}
	var missing []string
	if !tools {
		missing = append(missing, ToolsRule)
	}
	if !watch {
		missing = append(missing, WatchRule)
	}
	return missing
}

// UserFile is the user's settings file, where the claim tool asks to add the
// rules: settings.json in CLAUDE_CONFIG_DIR, or in ~/.claude.
func UserFile(getenv func(string) string, home string) string {
	if d := getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	return filepath.Join(home, ".claude", "settings.json")
}

// files lists the settings files whose permissions.allow lists Claude Code
// merges (code.claude.com/docs/en/settings): the user's, the shared project
// file in the session's folder, and the local file, which in a git repo lives
// at the root (a worktree's is the main checkout's). Claude Code also still
// reads a local file left in the session's folder by versions before 2.1.211.
// Managed settings, --settings and workspace trust aren't checked.
func files(getenv func(string) string, home, dir string) []string {
	fs := []string{
		UserFile(getenv, home),
		filepath.Join(dir, ".claude", "settings.json"),
		filepath.Join(dir, ".claude", "settings.local.json"),
	}
	if root := mainCheckout(dir); root != "" {
		fs = append(fs, filepath.Join(root, ".claude", "settings.local.json"))
	}
	return fs
}

// mainCheckout is the root of the git repo holding dir, the main checkout's
// for a worktree, or "" outside a repo.
func mainCheckout(dir string) string {
	cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir")
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	common := strings.TrimSpace(string(out))
	if filepath.Base(common) != ".git" {
		return "" // a bare repo, or a git folder kept elsewhere
	}
	return filepath.Dir(common)
}

// allowList is a file's permissions.allow. A missing, unreadable or malformed
// file has none, as Claude Code skips a broken settings file.
func allowList(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var s struct {
		Permissions struct {
			Allow []json.RawMessage `json:"allow"`
		} `json:"permissions"`
	}
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	var rules []string
	for _, raw := range s.Permissions.Allow {
		var r string
		if json.Unmarshal(raw, &r) == nil {
			rules = append(rules, r)
		}
	}
	return rules
}

// coversTools reports whether an allow rule allows every tool of the
// server: the server's name, or its __* form.
func coversTools(rule string) bool {
	return rule == ToolsRule || rule == ToolsRule+"__*"
}

// coversWatch reports whether an allow rule matches `niptuck watch …`: the
// rule itself, its `:*` spelling, the rule for every `niptuck` command
// Niptuck asked for before, or a rule allowing every Bash command. Other
// wildcards aren't matched; the warning then asks for the plain rule.
func coversWatch(rule string) bool {
	switch rule {
	case WatchRule, "Bash(niptuck watch:*)", "Bash(niptuck *)", "Bash(niptuck:*)", "Bash", "Bash(*)":
		return true
	}
	return false
}
