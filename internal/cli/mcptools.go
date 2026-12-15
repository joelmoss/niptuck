package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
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
	cl := s.clientOf(params)
	n := strconv.FormatInt(a.Number, 10)
	var out toolOut
	switch p.Name {
	case "claim":
		out = s.claim(cl, a)
	case "claims":
		out = s.run("", listClaims)
	case "release":
		var args []string
		if a.Pattern != nil {
			args = []string{*a.Pattern}
		}
		out = s.run(a.Session, release, args...)
		if !out.isError {
			out.text += releasedListening(cl)
		}
	case "work":
		out = s.run(a.Session, work, n)
	case "plan":
		out = s.run(a.Session, plan, n, a.Message)
	case "ask":
		out = s.run(a.Session, ask, n, a.Message)
	case "done":
		out = s.run(a.Session, done, n, a.Message)
	case "decline":
		out = s.run(a.Session, decline, n, a.Message)
	case "queue":
		args := make([]string, len(a.Numbers))
		for i, x := range a.Numbers {
			args[i] = strconv.FormatInt(x, 10)
		}
		out = s.run(a.Session, queue, args...)
	case "undo":
		out = s.run(a.Session, undo, n)
	case "undone":
		out = s.run(a.Session, undone, n, a.Message)
	default:
		s.fail(id, rpcInvalidParams, "no such tool: "+p.Name, nil)
		return
	}
	s.result(id, out.result())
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

// run runs a command as session: what it printed, its warnings, or its
// refusal.
func (s *mcpServer) run(session string, f func(*context, []string) error, args ...string) toolOut {
	c, out, errOut := s.command(session)
	err := f(c, args)
	o := toolOut{text: out.String(), warnings: lines(errOut.String())}
	if err != nil {
		o.isError = true
		o.text = err.Error()
		if session == "" && err == errNoSession {
			o.text = "no session token: pass the token claim returned as session"
		}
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
	if a.URL == "" {
		return toolOut{text: "claim needs a url, for example https://ernie.localhost/*", isError: true}
	}
	c, _, errOut := s.command(a.Session)
	bc, err := c.connect()
	if err != nil {
		return toolOut{text: err.Error(), isError: true}
	}
	var se struct{ ID string }
	if err := bc.call("POST", "/sessions", map[string]string{"agent": cl.agent(), "folder": c.Dir}, &se); err != nil {
		return toolOut{text: err.Error(), isError: true}
	}
	bc.session = se.ID
	var made claimOut
	if err := bc.call("POST", "/claims", map[string]string{"pattern": a.URL}, &made); err != nil {
		return toolOut{text: err.Error(), isError: true}
	}
	text := fmt.Sprintf("claimed %s\nSession token: %s\n\n%s", made.Pattern, se.ID, listening(cl, se.ID, a.Session != ""))
	return toolOut{text: text, warnings: append(made.Warnings, lines(errOut.String())...)}
}

// listening says how this agent listens for the session's tweaks: an
// Events subscription where it has them (OpenCode's as an automation), or
// niptuck watch where it doesn't (Claude Code's under Monitor).
func listening(cl mcpClient, token string, again bool) string {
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
		how = fmt.Sprintf("Listen for tweaks: run `niptuck watch --session %s` in the background. Each line it prints is an event.\n", token)
	}
	if again {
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

// stream serves one events/stream subscription. (Later slice.)
func (s *mcpServer) stream(id json.RawMessage, params json.RawMessage) {
	s.fail(id, rpcMethodNotFound, "events aren't implemented yet", nil)
}
