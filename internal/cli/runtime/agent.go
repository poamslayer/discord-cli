package cliruntime

import "strings"

// isAgent reports whether an AI coding agent is running the tool, from the
// variables agents set in their child processes. DISCORD_AGENT=1 or 0
// forces the answer either way. The variables are the ones cloudflare/cf
// keys on (packages/cli/src/lib/agent-context.ts).
func isAgent(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv("DISCORD_AGENT"))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	for _, k := range []string{"CLAUDECODE", "CURSOR_AGENT", "GEMINI_CLI", "OPENCODE"} {
		if getenv(k) == "1" {
			return true
		}
	}
	return getenv("CODEX_THREAD_ID") != "" || getenv("AI_AGENT") != ""
}
