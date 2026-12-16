package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The MCP tests run `niptuck mcp` as an agent does: a child process speaking
// JSON-RPC over stdio, in the session's folder, against the sandbox's bridge.

// agent is one `niptuck mcp` process: what an agent starts for a session.
type agent struct {
	t      *testing.T
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	mu     sync.Mutex
	nextID int
	// waiting holds a channel per request ID still waiting for its answer.
	waiting map[string]chan rpcMessage
	// notes gets every notification the server sends, in order.
	notes chan rpcMessage
	// meta is the _meta sent with every request: a modern client's, or none
	// for a legacy one (after initialize).
	meta map[string]any
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data,omitempty"`
	} `json:"error,omitempty"`
}

// mcp starts `niptuck mcp` in folder, with extra environment for it.
func (s *sandbox) mcp(folder string, extra ...string) *agent {
	s.t.Helper()
	cmd := exec.Command(s.exe(), "mcp")
	cmd.Env = s.env(extra...)
	cmd.Dir = folder
	stdin, err := cmd.StdinPipe()
	if err != nil {
		s.t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		s.t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := start(cmd); err != nil {
		s.t.Fatal(err)
	}
	a := &agent{t: s.t, cmd: cmd, stdin: stdin, waiting: map[string]chan rpcMessage{}, notes: make(chan rpcMessage, 1000), meta: modernMeta("test")}
	go func() {
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			var m rpcMessage
			if json.Unmarshal(sc.Bytes(), &m) != nil {
				continue
			}
			if m.Method != "" {
				a.notes <- m
				continue
			}
			a.mu.Lock()
			ch := a.waiting[string(m.ID)]
			delete(a.waiting, string(m.ID))
			a.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		}
		close(a.notes)
	}()
	s.t.Cleanup(func() {
		stdin.Close()
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			cmd.Process.Kill()
			s.t.Errorf("niptuck mcp didn't exit when its stdin closed; stderr: %s", stderr.String())
		}
	})
	return a
}

// modernMeta is the per-request _meta of a modern (2026-07-28) client named
// name, declaring the Events extension.
func modernMeta(name string) map[string]any {
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion": "2026-07-28",
		"io.modelcontextprotocol/clientInfo":      map[string]string{"name": name, "version": "1"},
		"io.modelcontextprotocol/clientCapabilities": map[string]any{
			"extensions": map[string]any{"io.modelcontextprotocol/events": map[string]any{}},
		},
	}
}

// initialize makes a an older, initialize-based client named name.
func (a *agent) initialize(name string) {
	a.t.Helper()
	a.meta = nil
	var init map[string]any
	a.result("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": name, "version": "1"}}, &init)
}

// send writes a request and returns its ID, without waiting for the answer.
func (a *agent) send(method string, params map[string]any) (string, chan rpcMessage) {
	a.t.Helper()
	a.mu.Lock()
	a.nextID++
	id := fmt.Sprint(a.nextID)
	ch := make(chan rpcMessage, 1)
	a.waiting[id] = ch
	a.mu.Unlock()
	if params == nil {
		params = map[string]any{}
	}
	if _, ok := params["_meta"]; !ok && a.meta != nil {
		params["_meta"] = a.meta
	}
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": a.nextID, "method": method, "params": params})
	if _, err := a.stdin.Write(append(raw, '\n')); err != nil {
		a.t.Fatalf("writing %s: %v", method, err)
	}
	return id, ch
}

// request sends a request and waits for its answer.
func (a *agent) request(method string, params map[string]any) rpcMessage {
	a.t.Helper()
	_, ch := a.send(method, params)
	select {
	case m := <-ch:
		return m
	case <-time.After(20 * time.Second):
		a.t.Fatalf("no answer to %s", method)
		return rpcMessage{}
	}
}

// result sends a request and decodes its result, failing on an error.
func (a *agent) result(method string, params map[string]any, out any) {
	a.t.Helper()
	m := a.request(method, params)
	if m.Error != nil {
		a.t.Fatalf("%s: error %d %s %s", method, m.Error.Code, m.Error.Message, m.Error.Data)
	}
	if err := json.Unmarshal(m.Result, out); err != nil {
		a.t.Fatalf("%s: %v in %s", method, err, m.Result)
	}
}

// toolResult is a tool's answer: its text blocks, and whether it is an error.
type toolResult struct {
	Content []struct{ Type, Text string }
	IsError bool
}

// call calls a tool.
func (a *agent) call(tool string, args map[string]any) toolResult {
	a.t.Helper()
	var r toolResult
	a.result("tools/call", map[string]any{"name": tool, "arguments": args}, &r)
	return r
}

// text is a tool result's first text block: what the command printed.
func (r toolResult) text() string {
	if len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].Text
}

// warnings is the rest of a tool result's text blocks: one per warning.
func (r toolResult) warnings() []string {
	var out []string
	for _, c := range r.Content[min(1, len(r.Content)):] {
		out = append(out, c.Text)
	}
	return out
}

func TestMCPDiscoverAdvertisesToolsEventsAndInstructions(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))

	var discover struct {
		ResultType        string
		SupportedVersions []string
		Capabilities      struct {
			Tools      map[string]any
			Extensions map[string]map[string]any
		}
		Meta         map[string]struct{ Name, Version string } `json:"_meta"`
		Instructions string
	}
	a.result("server/discover", nil, &discover)
	if discover.ResultType != "complete" || !slices.Contains(discover.SupportedVersions, "2026-07-28") {
		t.Fatalf("discover %+v", discover)
	}
	if discover.Capabilities.Tools == nil || discover.Capabilities.Extensions["io.modelcontextprotocol/events"] == nil {
		t.Fatalf("capabilities %+v", discover.Capabilities)
	}
	if info := discover.Meta["io.modelcontextprotocol/serverInfo"]; info.Name != "niptuck" || info.Version != "dev" {
		t.Fatalf("serverInfo %+v", info)
	}
	// The instructions are the one copy of how to handle a tweak.
	for _, want := range []string{"tweak <n> new:", "work", "done", "decline", "Never commit"} {
		if !strings.Contains(discover.Instructions, want) {
			t.Errorf("instructions don't mention %q", want)
		}
	}

	// 2026-07-28 list results carry ttlMs and cacheScope: OpenCode refuses
	// a tools/list without them.
	var tools struct {
		TTLMs      *int `json:"ttlMs"`
		CacheScope string
		Tools      []struct {
			Name        string
			Description string
			InputSchema map[string]any
		}
	}
	a.result("tools/list", nil, &tools)
	if tools.TTLMs == nil || tools.CacheScope != "private" {
		t.Fatalf("tools/list ttlMs %v cacheScope %q", tools.TTLMs, tools.CacheScope)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Description == "" || tool.InputSchema["type"] != "object" {
			t.Errorf("tool %s: description %q, inputSchema %v", tool.Name, tool.Description, tool.InputSchema)
		}
	}
	want := []string{"claim", "claims", "release", "work", "plan", "ask", "done", "decline", "queue", "undo", "undone"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools %v, want %v", names, want)
	}

	var events struct {
		TTLMs      *int `json:"ttlMs"`
		CacheScope string
		Events     []struct {
			Name          string
			Delivery      []string
			InputSchema   map[string]any
			PayloadSchema map[string]any
		}
	}
	a.result("events/list", nil, &events)
	if events.TTLMs == nil || len(events.Events) != 1 {
		t.Fatalf("events/list %+v", events)
	}
	if e := events.Events[0]; e.Name != "tweaks" || !slices.Equal(e.Delivery, []string{"push"}) || e.InputSchema["required"] == nil || e.PayloadSchema == nil {
		t.Fatalf("tweaks event %+v", e)
	}
}

// A client on the older, initialize-based protocol gets the tools and the
// instructions, but no Events: they need 2026-07-28.
func TestMCPLegacyInitialize(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.meta = nil
	var init struct {
		ProtocolVersion string
		Capabilities    map[string]any
		ServerInfo      struct{ Name string }
		Instructions    string
	}
	a.result("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "old", "version": "1"}}, &init)
	if init.ProtocolVersion != "2025-11-25" || init.ServerInfo.Name != "niptuck" || init.Instructions == "" {
		t.Fatalf("initialize %+v", init)
	}
	if _, ok := init.Capabilities["tools"]; !ok {
		t.Fatalf("capabilities %v", init.Capabilities)
	}
	if _, ok := init.Capabilities["extensions"]; ok {
		t.Fatalf("a legacy client was offered extensions: %v", init.Capabilities)
	}
}

// token is the session token in a claim's text.
var tokenRE = regexp.MustCompile(`nt_[a-z0-9]+`)

func token(t *testing.T, r toolResult) string {
	t.Helper()
	tok := tokenRE.FindString(r.text())
	if tok == "" {
		t.Fatalf("no session token in %q", r.text())
	}
	return tok
}

// The first claim mints the session's token; a later claim that passes it
// joins the same session. A client with Events is told to subscribe to
// tweaks with the token.
func TestMCPClaimMintsASessionToken(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	a := s.mcp(ernie)

	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	if r.IsError || !strings.HasPrefix(r.text(), "claimed https://ernie.localhost/*\n") {
		t.Fatalf("claim: error %v, text %q", r.IsError, r.text())
	}
	tok := token(t, r)
	if want := fmt.Sprintf(`subscribe to this server's tweaks event with {"session": %q}`, tok); !strings.Contains(r.text(), want) {
		t.Fatalf("claim text %q doesn't say %q", r.text(), want)
	}
	if w := r.warnings(); !slices.Equal(w, []string{notInstalled(s)}) {
		t.Fatalf("warnings %q", w)
	}

	r = a.call("claim", map[string]any{"url": "http://localhost:3000", "session": tok})
	if r.IsError || token(t, r) != tok {
		t.Fatalf("second claim: error %v, text %q", r.IsError, r.text())
	}
	r = a.call("claims", map[string]any{})
	want := fmt.Sprintf("https://ernie.localhost/*  session %s in %s\nhttp://localhost:3000/*  session %s in %s\n", tok, ernie, tok, ernie)
	if r.IsError || r.text() != want {
		t.Fatalf("claims %q, want %q", r.text(), want)
	}

	// Another conversation's claim mints another token.
	other := s.mcp(s.folder("bert")).call("claim", map[string]any{"url": "https://bert.localhost"})
	if token(t, other) == tok {
		t.Fatal("two conversations got the same token")
	}
}

// A refused claim is an error result with the bridge's one line.
func TestMCPAnOverlappingClaimIsRefused(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	first := s.mcp(ernie).call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	tok := token(t, first)
	r := s.mcp(s.folder("ernie-2")).call("claim", map[string]any{"url": "https://ernie.localhost/admin/*"})
	want := fmt.Sprintf("https://ernie.localhost/admin/* overlaps https://ernie.localhost/*, claimed by the session in ~/dev/ernie (%s)", tok)
	if !r.IsError || r.text() != want {
		t.Fatalf("error %v, text %q, want %q", r.IsError, r.text(), want)
	}
}

// Claude Code has no Events yet: its claim says to start a Monitor running
// niptuck watch with the token. It speaks the older protocol.
func TestMCPClaimInClaudeCodeStartsAWatcher(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.initialize("claude-code")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	tok := token(t, r)
	want := fmt.Sprintf("start a Monitor with command `niptuck watch --session %s`", tok)
	if r.IsError || !strings.Contains(r.text(), want) {
		t.Fatalf("claim text %q doesn't say %q", r.text(), want)
	}
	if strings.Contains(r.text(), "subscribe") {
		t.Fatalf("a client without Events was told to subscribe: %q", r.text())
	}
}

// OpenCode gets the automation that subscribes, ready to create.
func TestMCPClaimInOpenCodeGivesTheAutomation(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.meta = modernMeta("opencode")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	tok := token(t, r)
	for _, want := range []string{
		`"trigger": {"type": "event", "server": "niptuck", "event": "tweaks", "args": {"session": "` + tok + `"}}`,
		`input.event.data.line`,
	} {
		if !strings.Contains(r.text(), want) {
			t.Fatalf("claim text %q doesn't say %q", r.text(), want)
		}
	}
}

// A tool called without what it needs (a model can leave out a required
// argument) is an error result saying what it needs, and nothing is sent.
func TestMCPToolsNeedTheirArguments(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"claim", map[string]any{}, "claim needs url"},
		{"work", map[string]any{"number": 1}, "work needs session"},
		{"work", map[string]any{"session": "nt_x"}, "work needs number"},
		{"work", map[string]any{"session": "nt_x", "number": 0}, "work needs number"},
		{"plan", map[string]any{"session": "nt_x", "number": 1}, "plan needs message"},
		{"ask", map[string]any{"session": "nt_x", "number": 1, "message": "  "}, "ask needs message"},
		{"decline", map[string]any{"session": "nt_x", "message": "no"}, "decline needs number"},
		{"queue", map[string]any{"session": "nt_x"}, "queue needs numbers"},
		{"queue", map[string]any{"session": "nt_x", "numbers": []int{1, 0}}, "queue needs numbers"},
		{"undone", map[string]any{"number": 1, "message": "x"}, "undone needs session"},
		{"release", map[string]any{}, "release needs session"},
	} {
		r := a.call(c.tool, c.args)
		if !r.IsError || !strings.HasPrefix(r.text(), c.want) {
			t.Errorf("%s %v: error %v, %q, want %q…", c.tool, c.args, r.IsError, r.text(), c.want)
		}
	}
	m := a.request("tools/call", map[string]any{"name": "rename", "arguments": map[string]any{}})
	if m.Error == nil || m.Error.Code != -32602 {
		t.Fatalf("an unknown tool answered %+v", m)
	}
}

func TestMCPUnknownMethodIsMethodNotFound(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	m := a.request("resources/list", nil)
	if m.Error == nil || m.Error.Code != -32601 {
		t.Fatalf("resources/list answered %+v", m)
	}
}
