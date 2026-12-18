package cli

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
)

// An agentKind is an agent Niptuck knows how to talk to (ADR 0004): its name
// as the bridge records a session's agent, how its sessions listen for
// tweaks and stop, the step that updates Niptuck in it, and whether its
// settings hold allow rules the claim checks. Another agent is one place:
// a new entry in agentKinds.
type agentKind struct {
	name string
	// listen says how a session listens for tweaks, given its token and
	// whether the agent supports MCP Events.
	listen func(token string, events bool) string
	// stop says how listening ends once the session has no claims left.
	stop func(events bool) string
	// updateStep is what a bridge updated line tells it to do.
	updateStep string
	// allowRules: the claim checks Claude Code's settings for its rules.
	allowRules bool
}

var agentKinds = map[string]agentKind{
	"claude-code": {
		name: "claude-code",
		listen: func(token string, events bool) string {
			if events {
				return subscribe(token)
			}
			return fmt.Sprintf("Listen for tweaks: start a Monitor with command `niptuck watch --session %s`, description `tweaks from the browser`, timeout_ms 1800000. Each line it prints is an event.\n"+
				"When the Monitor reports [Monitor expired, or a tool warns `no watcher running`, start it again with the same arguments, without comment. If it ends any other way (not after `claim released`, `claim lost` or `bridge updated`), start it again once; if it ends again within a minute, tell the developer in one line with the error and stop restarting it.\n", token)
		},
		stop:       eventsOrWatcher,
		updateStep: "run /reload-plugins",
		allowRules: true,
	},
	"opencode": {
		name: "opencode",
		// OpenCode subscribes through an automation, which wakes the session
		// that created it.
		listen: func(token string, _ bool) string {
			code := fmt.Sprintf("return { send: { prompt: %q + input.event.data.line } };", "Niptuck (session "+token+"): ")
			return fmt.Sprintf("Listen for tweaks with one automation: call automation.create with\n"+
				"{\"name\": \"Niptuck tweaks (%s)\", \"trigger\": {\"type\": \"event\", \"server\": \"niptuck\", \"event\": \"tweaks\", \"args\": {\"session\": %q}}, \"action\": {\"type\": \"code\", \"code\": %q}}\n"+
				"If this conversation has a paused one for this session from an earlier claim, resume it instead.\n", token, token, code)
		},
		// A terminated stream only pauses the automation.
		stop: func(bool) string {
			return "Once the session has no claims left, delete its Niptuck tweaks automation.\n"
		},
		updateStep: "run opencode plugin update",
	},
	"codex": {
		name: "codex",
		listen: func(token string, _ bool) string {
			return fmt.Sprintf("Listen continuously: call wait with session %s. Pass the last cursor as after on subsequent calls. Keep waiting through empty batches until interrupted or no claims remain.\n", token)
		},
		stop:       func(bool) string { return "Once the session has no claims left, stop calling wait.\n" },
		updateStep: "update the Niptuck plugin",
	},
	"other": {
		name: "other",
		listen: func(token string, events bool) string {
			if events {
				return subscribe(token)
			}
			return fmt.Sprintf("Listen for tweaks: run `%s watch --session %s --agent other` in the background. Each line it prints is an event.\n", thisBinary(), token)
		},
		stop:       eventsOrWatcher,
		updateStep: "update Niptuck's MCP server",
	},
}

// agentNamed falls back to other for any agent Niptuck doesn't know.
func agentNamed(name string) agentKind {
	if k, ok := agentKinds[name]; ok {
		return k
	}
	return agentKinds["other"]
}

// thisBinary is this binary's full path, quoted for a shell when it needs
// it. An agent Niptuck doesn't know (omp, say) may not have the plugin's bin
// folder on PATH, so `niptuck` alone wouldn't run. Claude Code does, and its
// allow rule matches `niptuck watch`, so it keeps the bare name.
func thisBinary() string {
	exe, err := os.Executable()
	if err != nil {
		return "niptuck"
	}
	switch {
	case plainPath.MatchString(exe):
		return exe
	case runtime.GOOS == "windows":
		return `"` + exe + `"`
	default:
		return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "'"
	}
}

// plainPath matches a path a shell takes as one word, unquoted.
var plainPath = regexp.MustCompile(`^[A-Za-z0-9_./:\\-]+$`)

// subscribe is how an agent with MCP Events listens.
func subscribe(token string) string {
	return fmt.Sprintf("Listen for tweaks: subscribe to this server's tweaks event with {\"session\": %q}. Each event's line is one of the events in this server's instructions.\n", token)
}

func eventsOrWatcher(events bool) string {
	if events {
		return "Once the session has no claims left, its tweaks events end by themselves.\n"
	}
	return "Once the session has no claims left, its watcher exits by itself.\n"
}
