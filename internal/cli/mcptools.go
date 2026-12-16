package cli

import (
	"bytes"
	stdctx "context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/joelmoss/niptuck/internal/allowrule"
	"github.com/joelmoss/niptuck/internal/bridge"
)

// The tools: the session's commands, run in-process with the token as the
// session. A tool's first text block is what the command printed; each
// warning (a claim lost, no watcher running) follows as a block of its own.
// A refusal is an error result carrying the bridge's one line.

type toolArgs struct {
	Folder  string  `json:"folder"`
	After   *int64  `json:"after"`
	URL     string  `json:"url"`
	Session string  `json:"session"`
	Pattern *string `json:"pattern"`
	Number  int64   `json:"number"`
	Numbers []int64 `json:"numbers"`
	Message string  `json:"message"`
}

// mcpClient records the calling agent and whether it has shown support for Events.
type mcpClient struct {
	name   string
	events bool
	plugin bool
}

// clientOf reads the calling agent from a modern request's _meta, or from
// the initialize handshake of a legacy one.
func (s *mcpServer) clientOf(params json.RawMessage) mcpClient {
	if s.codex() {
		return mcpClient{name: "codex", plugin: true}
	}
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
		if p.Meta.Info.Name == "claude-code" && s.claudeListedEvents.Load() {
			events = true
		}
		return mcpClient{name: p.Meta.Info.Name, events: events}
	}
	s.legacyMu.Lock()
	defer s.legacyMu.Unlock()
	return s.legacy
}

// kind is the calling agent, as Niptuck talks to it.
func (cl mcpClient) kind() agentKind {
	// A manually configured Codex server has the standard tools, without wait.
	if cl.name == "codex" && !cl.plugin {
		return agentNamed("other")
	}
	return agentNamed(cl.name)
}

// The plugin opts into bounded waits, independent of the host's clientInfo name.
func (s *mcpServer) codex() bool { return s.c.Getenv("NIPTUCK_AGENT") == "codex" }

func (s *mcpServer) callTool(ctx stdctx.Context, id json.RawMessage, params json.RawMessage) {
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
	required, known := s.tools().required[p.Name]
	if !known {
		s.fail(id, rpcInvalidParams, "no such tool: "+p.Name, nil)
		return
	}
	if missing := a.missing(p.Name, required); missing != "" {
		s.result(id, toolOut{text: p.Name + " needs " + missing, isError: true}.result())
		return
	}
	cl := s.clientOf(params)
	n := strconv.FormatInt(a.Number, 10)
	var out toolOut
	switch p.Name {
	case "wait":
		if a.After != nil && *a.After < 0 {
			s.result(id, toolOut{text: "after must be a non-negative cursor", isError: true}.result())
			return
		}
		out = s.run(cl, a.Session, func(c *context, _ []string) error {
			return c.waitBatch(ctx, a.After)
		})
		if ctx.Err() != nil {
			return
		}
	case "claim":
		out = s.claim(cl, a)
	case "claims":
		// As a session (optional), it checks in and carries its warnings.
		out = s.run(cl, a.Session, func(c *context, _ []string) error {
			return printClaims(c, true)
		})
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

// Validate calls against the same tool schemas this server advertised.
type toolSet struct {
	list     []map[string]any
	required map[string][]string
}

func newToolSet(codex bool) toolSet {
	set := toolSet{list: mcpToolList(codex), required: map[string][]string{}}
	for _, t := range set.list {
		set.required[t["name"].(string)] = t["inputSchema"].(map[string]any)["required"].([]string)
	}
	return set
}

var standardTools, codexTools = newToolSet(false), newToolSet(true)

func (s *mcpServer) tools() toolSet {
	if s.codex() {
		return codexTools
	}
	return standardTools
}

// missing names the first argument tool needs and a lacks, saying what it
// is, or "" when it has them all.
func (a toolArgs) missing(tool string, required []string) string {
	const (
		session = "session: the token claim returned (nt_...)"
		number  = "number: the tweak's number, 1 or more"
		message = "message: "
	)
	what := map[string]string{
		"plan": "a short plan naming the file you're changing", "ask": "your question",
		"done": "one sentence on what you changed", "decline": "why not", "undone": "what you did",
	}
	for _, need := range required {
		switch {
		case need == "folder" && !filepath.IsAbs(a.Folder):
			return "folder: the project's absolute path"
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
		return bridgeUpdated(cl.kind().name, refused.patterns), true
	}
	return "", false
}

// run runs a command as session: what it printed, its warnings, or its
// refusal.
func (s *mcpServer) run(cl mcpClient, session string, f func(*context, []string) error, args ...string) toolOut {
	c, out, errOut := s.command(session)
	err := f(c, args)
	o := toolOut{text: out.String(), warnings: cl.warnings(errOut.String())}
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

// Codex waits between tasks, so it has no watcher while it's working.
func (cl mcpClient) warnings(stderr string) []string {
	warnings := lines(stderr)
	if cl.plugin {
		warnings = slices.DeleteFunc(warnings, func(w string) bool {
			return strings.HasPrefix(w, "no watcher running:")
		})
	}
	return warnings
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
	if a.Session != "" && !bridge.ValidToken(a.Session) {
		return toolOut{text: "invalid session token: omit session on the first claim, then pass the token claim returned (nt_...)", isError: true}
	}
	c, _, errOut := s.command(a.Session)
	// Codex runs the bundled executable from the plugin root, not the app.
	if s.codex() {
		c.Dir = filepath.Clean(a.Folder)
	}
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
	if err := bc.call("POST", "/sessions", map[string]string{"agent": cl.kind().name, "folder": c.Dir}, &se); err != nil {
		return failed(err)
	}
	bc.session = se.ID
	var made claimOut
	if err := bc.call("POST", "/claims", map[string]string{"pattern": a.URL}, &made); err != nil {
		// The bridge appends the holder's session ID in parentheses.
		var refused *refusal
		if errors.As(err, &refused) && refused.code == "overlap" {
			if i := strings.LastIndex(refused.message, " ("); i >= 0 {
				return toolOut{text: refused.message[:i], isError: true}
			}
		}
		return failed(err)
	}
	text := fmt.Sprintf("claimed %s\nSession token: %s\n\n%s", made.Pattern, se.ID, listening(cl, se.ID, a.Session != ""))
	warnings := append(made.Warnings, cl.warnings(errOut.String())...)
	if cl.kind().allowRules {
		warnings = append(warnings, allowRulesMissing(c, cl.events)...)
	}
	return toolOut{text: text, warnings: warnings}
}

// allowRulesMissing gives Claude Code one warning per missing rule.
func allowRulesMissing(c *context, events bool) []string {
	missing := allowrule.Missing(c.Getenv, c.Home, c.Dir)
	if events {
		missing = slices.DeleteFunc(missing, func(rule string) bool { return rule == allowrule.WatchRule })
	}
	if len(missing) == 0 {
		return nil
	}
	file := allowrule.UserFile(c.Getenv, c.Home)
	if rel, err := filepath.Rel(c.Home, file); err == nil && c.Home != "" && !strings.HasPrefix(rel, "..") {
		file = "~/" + filepath.ToSlash(rel)
	}
	warnings := make([]string, len(missing))
	for i, r := range missing {
		warnings[i] = fmt.Sprintf("allow rule missing: add %q to permissions.allow in %s, or Niptuck may stop for permission", r, file)
	}
	return warnings
}

// listening says how this agent listens for the session's tweaks; with
// hasToken (a later claim), only if it isn't already.
func listening(cl mcpClient, token string, hasToken bool) string {
	how := cl.kind().listen(token, cl.events)
	if hasToken {
		return "If you're already listening for this session's tweaks, carry on. Otherwise:\n" + how
	}
	return how
}

// releasedListening tells the agent how to stop listening after a release.
func releasedListening(cl mcpClient) string { return cl.kind().stop(cl.events) }
