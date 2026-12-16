package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/joelmoss/niptuck/internal/allowrule"
)

// The tools: the session's commands, run in-process with the token as the
// session. A tool's first text block is what the command printed; each
// warning (a claim lost, no watcher running) follows as a block of its own.
// A refusal is an error result carrying the bridge's one line.

type toolArgs struct {
	URL     string  `json:"url"`
	Session string  `json:"session"`
	Pattern *string `json:"pattern"`
	Number  int64   `json:"number"`
	Numbers []int64 `json:"numbers"`
	Message string  `json:"message"`
}

// client is what the server knows of the agent calling it: its name (from
// clientInfo) and whether it declared the Events extension.
type mcpClient struct {
	name   string
	events bool
}

// clientOf reads the calling agent from a modern request's _meta, or from
// the initialize handshake of a legacy one.
func (s *mcpServer) clientOf(params json.RawMessage) mcpClient {
	var p struct {
		Meta struct {
			Info struct{ Name string } `json:"io.modelcontextprotocol/clientInfo"`
			Caps struct {
				Extensions map[string]json.RawMessage `json:"extensions"`
			} `json:"io.modelcontextprotocol/clientCapabilities"`
		} `json:"_meta"`
	}
	json.Unmarshal(params, &p)
	if p.Meta.Info.Name != "" {
		_, events := p.Meta.Caps.Extensions[mcpEvents]
		return mcpClient{name: p.Meta.Info.Name, events: events}
	}
	s.legacyMu.Lock()
	defer s.legacyMu.Unlock()
	return s.legacy
}

// agent is the session's agent as the bridge records it.
func (cl mcpClient) agent() string {
	switch cl.name {
	case "claude-code", "opencode":
		return cl.name
	}
	return "other"
}

func (s *mcpServer) callTool(id json.RawMessage, params json.RawMessage) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.fail(id, rpcInvalidParams, "tools/call needs a name and arguments", nil)
		return
	}
	var a toolArgs
	if len(p.Arguments) > 0 {
		if err := json.Unmarshal(p.Arguments, &a); err != nil {
			s.fail(id, rpcInvalidParams, "bad arguments for "+p.Name+": "+err.Error(), nil)
			return
		}
	}
	if !knownTool[p.Name] {
		s.fail(id, rpcInvalidParams, "no such tool: "+p.Name, nil)
		return
	}
	if missing := a.missing(p.Name); missing != "" {
		s.result(id, toolOut{text: p.Name + " needs " + missing, isError: true}.result())
		return
	}
	cl := s.clientOf(params)
	n := strconv.FormatInt(a.Number, 10)
	var out toolOut
	switch p.Name {
	case "claim":
		out = s.claim(cl, a)
	case "claims":
		// As a session (optional), it checks in and carries its warnings.
		out = s.run(cl, a.Session, listClaims)
	case "release":
		var args []string
		if a.Pattern != nil {
			args = []string{*a.Pattern}
		}
		out = s.run(cl, a.Session, release, args...)
		if !out.isError && strings.HasPrefix(out.text, "released ") {
			out.text += releasedListening(cl)
		}
	case "work":
		out = s.run(cl, a.Session, work, n)
	case "plan":
		out = s.run(cl, a.Session, plan, n, a.Message)
	case "ask":
		out = s.run(cl, a.Session, ask, n, a.Message)
	case "done":
		out = s.run(cl, a.Session, done, n, a.Message)
	case "decline":
		out = s.run(cl, a.Session, decline, n, a.Message)
	case "queue":
		args := make([]string, len(a.Numbers))
		for i, x := range a.Numbers {
			args[i] = strconv.FormatInt(x, 10)
		}
		out = s.run(cl, a.Session, queue, args...)
	case "undo":
		out = s.run(cl, a.Session, undo, n)
	case "undone":
		out = s.run(cl, a.Session, undone, n, a.Message)
	}
	s.result(id, out.result())
}

// knownTool and required are read from the tool list: each tool's name,
// and the arguments its input schema requires.
var (
	knownTool = map[string]bool{}
	required  = map[string][]string{}
)

func init() {
	for _, t := range mcpToolList() {
		name := t["name"].(string)
		knownTool[name] = true
		required[name] = t["inputSchema"].(map[string]any)["required"].([]string)
	}
}

// missing names the first argument tool needs and a lacks, saying what it
// is, or "" when it has them all.
func (a toolArgs) missing(tool string) string {
	const (
		session = "session: the token claim returned (nt_...)"
		number  = "number: the tweak's number, 1 or more"
		message = "message: "
	)
	what := map[string]string{
		"plan": "a short plan naming the file you're changing", "ask": "your question",
		"done": "one sentence on what you changed", "decline": "why not", "undone": "what you did",
	}
	for _, need := range required[tool] {
		switch {
		case need == "url" && strings.TrimSpace(a.URL) == "":
			return "url: the app's URL or a match pattern, such as https://ernie.localhost/*"
		case need == "session" && strings.TrimSpace(a.Session) == "":
			return session
		case need == "number" && a.Number < 1:
			return number
		case need == "message" && strings.TrimSpace(a.Message) == "":
			return message + what[tool]
		case need == "numbers" && (len(a.Numbers) == 0 || slices.Min(a.Numbers) < 1):
			return "numbers: the tweaks' numbers, each 1 or more"
		}
	}
	return ""
}

// toolOut is a tool's answer before it is sent.
type toolOut struct {
	text     string
	warnings []string
	isError  bool
}

func (o toolOut) result() map[string]any {
	content := []any{map[string]any{"type": "text", "text": o.text}}
	for _, w := range o.warnings {
		content = append(content, map[string]any{"type": "text", "text": w})
	}
	return map[string]any{"content": content, "isError": o.isError}
}

// command is a context for one tool call as session: its own output, and
// no stdin (a message is always an argument).
func (s *mcpServer) command(session string) (*context, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	env := s.c.Env
	env.Stdin, env.Stdout, env.Stderr = nil, &out, &errOut
	return &context{Env: env, cfg: s.c.cfg, session: session, sleep: s.c.sleep, now: s.c.now, start: s.c.start}, &out, &errOut
}

// updatedLine is the bridge updated line for the calling agent when err
// is a newer bridge refusing this protocol: every tool answers with it, as
// the stream's last event does.
func updatedLine(cl mcpClient, err error) (string, bool) {
	var refused *refusal
	if errors.As(err, &refused) && refused.updated() {
		return bridgeUpdated(cl.agent(), refused.patterns), true
	}
	return "", false
}

// run runs a command as session: what it printed, its warnings, or its
// refusal.
func (s *mcpServer) run(cl mcpClient, session string, f func(*context, []string) error, args ...string) toolOut {
	c, out, errOut := s.command(session)
	err := f(c, args)
	o := toolOut{text: out.String(), warnings: lines(errOut.String())}
	// A newer bridge refusing this protocol: say how to update, as the
	// stream's last event does.
	if line, ok := updatedLine(cl, err); ok {
		return toolOut{text: line, isError: true}
	}
	if err != nil {
		// What went through before a refusal still counts (queue goes on
		// past a refused tweak), so it stays, then the refusal.
		o.isError = true
		o.text = out.String() + err.Error()
	}
	return o
}

func lines(s string) []string {
	var out []string
	for l := range strings.Lines(s) {
		if l = strings.TrimRight(l, "\n"); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// claim registers the session (minting its token on its first claim) and
// claims a pattern. Its text says how this agent listens for tweaks.
func (s *mcpServer) claim(cl mcpClient, a toolArgs) toolOut {
	c, _, errOut := s.command(a.Session)
	failed := func(err error) toolOut {
		if line, ok := updatedLine(cl, err); ok {
			return toolOut{text: line, isError: true}
		}
		return toolOut{text: err.Error(), isError: true}
	}
	bc, err := c.connect()
	if err != nil {
		return failed(err)
	}
	var se struct{ ID string }
	if err := bc.call("POST", "/sessions", map[string]string{"agent": cl.agent(), "folder": c.Dir}, &se); err != nil {
		return failed(err)
	}
	bc.session = se.ID
	var made claimOut
	if err := bc.call("POST", "/claims", map[string]string{"pattern": a.URL}, &made); err != nil {
		return failed(err)
	}
	text := fmt.Sprintf("claimed %s\nSession token: %s\n\n%s", made.Pattern, se.ID, listening(cl, se.ID, a.Session != ""))
	warnings := append(made.Warnings, lines(errOut.String())...)
	if cl.name == "claude-code" {
		if w := allowRulesMissing(c); w != "" {
			warnings = append(warnings, w)
		}
	}
	return toolOut{text: text, warnings: warnings}
}

// allowRulesMissing is Claude Code's warning that its settings don't allow
// Niptuck's tools or its watcher without a prompt, naming the user's
// settings file, where the developer is asked to add them; or "".
func allowRulesMissing(c *context) string {
	missing := allowrule.Missing(c.Getenv, c.Home, c.Dir)
	if len(missing) == 0 {
		return ""
	}
	file := allowrule.UserFile(c.Getenv, c.Home)
	if rel, err := filepath.Rel(c.Home, file); err == nil && c.Home != "" && !strings.HasPrefix(rel, "..") {
		file = "~/" + filepath.ToSlash(rel)
	}
	quoted := make([]string, len(missing))
	for i, r := range missing {
		quoted[i] = strconv.Quote(r)
	}
	if len(missing) == 1 {
		return fmt.Sprintf("allow rule missing: add %s to permissions.allow in %s, or Niptuck may stop for permission", quoted[0], file)
	}
	return fmt.Sprintf("allow rules missing: add %s to permissions.allow in %s, or Niptuck may stop for permission", strings.Join(quoted, " and "), file)
}

// listening says how this agent listens for the session's tweaks: an
// Events subscription where it has them (OpenCode's as an automation), or
// niptuck watch where it doesn't (Claude Code's under Monitor).
func listening(cl mcpClient, token string, hasToken bool) string {
	var how string
	switch {
	case cl.name == "opencode":
		code := fmt.Sprintf("return { send: { prompt: %q + input.event.data.line } };", "Niptuck (session "+token+"): ")
		how = fmt.Sprintf("Listen for tweaks with one automation: call automation.create with\n"+
			"{\"name\": \"Niptuck tweaks (%s)\", \"trigger\": {\"type\": \"event\", \"server\": \"niptuck\", \"event\": \"tweaks\", \"args\": {\"session\": %q}}, \"action\": {\"type\": \"code\", \"code\": %q}}\n"+
			"If this conversation has a paused one for this session from an earlier claim, resume it instead.\n", token, token, code)
	case cl.events:
		how = fmt.Sprintf("Listen for tweaks: subscribe to this server's tweaks event with {\"session\": %q}. Each event's line is one of the events in this server's instructions.\n", token)
	case cl.name == "claude-code":
		how = fmt.Sprintf("Listen for tweaks: start a Monitor with command `niptuck watch --session %s`, description `tweaks from the browser`, timeout_ms 1800000. Each line it prints is an event.\n"+
			"When the Monitor reports [Monitor expired, or a tool warns `no watcher running`, start it again with the same arguments, without comment. If it ends any other way (not after `claim released`, `claim lost` or `bridge updated`), start it again once; if it ends again within a minute, tell the developer in one line with the error and stop restarting it.\n", token)
	default:
		how = fmt.Sprintf("Listen for tweaks: run `niptuck watch --session %s --agent other` in the background. Each line it prints is an event.\n", token)
	}
	if hasToken {
		return "If you're already listening for this session's tweaks, carry on. Otherwise:\n" + how
	}
	return how
}

// releasedListening tells the agent how to stop listening after a release.
func releasedListening(cl mcpClient) string {
	switch {
	case cl.name == "opencode":
		return "Once the session has no claims left, delete its Niptuck tweaks automation.\n"
	case cl.events:
		return "Once the session has no claims left, its tweaks events end by themselves.\n"
	}
	return "Once the session has no claims left, its watcher exits by itself.\n"
}
