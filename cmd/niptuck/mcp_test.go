package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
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
			if stderr.Len() > 0 {
				s.t.Logf("niptuck mcp stderr: %s", stderr.String())
			}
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
		compiler := jsonschema.NewCompiler()
		if err := compiler.AddResource("input.json", tool.InputSchema); err != nil {
			t.Fatal(err)
		}
		if _, err := compiler.Compile("input.json"); err != nil {
			t.Errorf("%s: invalid tool schema: %v", tool.Name, err)
		}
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
	want := fmt.Sprintf("https://ernie.localhost/*  other in %s\nhttp://localhost:3000/*  other in %s\n", ernie, ernie)
	if r.IsError || r.text() != want {
		t.Fatalf("claims %q, want %q", r.text(), want)
	}

	// Another conversation's claim mints another token.
	other := s.mcp(s.folder("bert")).call("claim", map[string]any{"url": "https://bert.localhost"})
	if token(t, other) == tok {
		t.Fatal("two conversations got the same token")
	}
	list := a.call("claims", map[string]any{"session": tok}).text()
	if !strings.Contains(list, tok) || !strings.Contains(list, "https://bert.localhost/*") || strings.Contains(list, token(t, other)) {
		t.Fatalf("expected both projects but only the caller's token: %s", list)
	}
}

// claims lists every claim; with a session, it is also that session
// checking in, so it carries the session's warnings, such as no watcher.
func TestMCPClaimsAsASessionCarriesItsWarnings(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.extra = append(s.extra, "NIPTUCK_TEST_UNWATCHED_AFTER=200ms")
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	time.Sleep(300 * time.Millisecond)
	if r := a.call("claims", map[string]any{}); len(r.warnings()) != 0 {
		t.Fatalf("claims with no session warned: %q", r.warnings())
	}
	r := a.call("claims", map[string]any{"session": tok})
	if want := []string{"no watcher running: listen for this session's tweaks again, as the claim said"}; r.IsError || !slices.Equal(r.warnings(), want) {
		t.Fatalf("error %v, warnings %q", r.IsError, r.warnings())
	}
}

// A refused claim is an error result with the bridge's one line.
func TestMCPAnOverlappingClaimIsRefused(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	first := s.mcp(ernie).call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	token(t, first)
	r := s.mcp(s.folder("ernie-2")).call("claim", map[string]any{"url": "https://ernie.localhost/admin/*"})
	want := "https://ernie.localhost/admin/* overlaps https://ernie.localhost/*, claimed by the session in ~/dev/ernie"
	if !r.IsError || r.text() != want {
		t.Fatalf("error %v, text %q, want %q", r.IsError, r.text(), want)
	}
}

func TestMCPClaudeCodeWithEventsNeedsOnlyTheToolsRule(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"), "CLAUDE_CONFIG_DIR="+t.TempDir())
	a.meta = modernMeta("claude-code")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	tok := token(t, r)
	if !strings.Contains(r.text(), `subscribe to this server's tweaks event with {"session": "`+tok+`"}`) {
		t.Fatal(r.text())
	}
	var text string
	for _, block := range r.Content {
		text += block.Text
	}
	if !strings.Contains(text, "mcp__plugin_niptuck_niptuck") || strings.Contains(text, "niptuck watch") {
		t.Fatal(text)
	}
}

// Claude Code 2.1.350 can list events without declaring the extension on tools/call.
func TestMCPClaudeCodeDiscoversEventsBeforeClaim(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	folder := s.folder("ernie")
	meta := modernMeta("claude-code")
	meta["io.modelcontextprotocol/clientCapabilities"] = map[string]any{
		"roots":       map[string]bool{"listChanged": true},
		"elicitation": map[string]any{"form": map[string]any{}, "url": map[string]any{}},
	}
	a := s.mcp(folder, "CLAUDE_CONFIG_DIR="+t.TempDir())
	a.meta = meta
	var events struct{ Events []struct{ Name string } }
	a.result("events/list", nil, &events)
	if len(events.Events) != 1 || events.Events[0].Name != "tweaks" {
		t.Fatal(events)
	}
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	tok := token(t, r)
	if !strings.Contains(r.text(), "subscribe to this server's tweaks event") ||
		strings.Contains(r.text()+strings.Join(r.warnings(), ""), "niptuck watch") {
		t.Fatalf("after discovery: %+v", r)
	}
	if got := a.tool("release", tok, map[string]any{}); !strings.Contains(got, "events end") {
		t.Fatal(got)
	}

	// A separate session with the same flags and protocol but no McpEvents still needs Monitor.
	b := s.mcp(folder, "CLAUDE_CODE_EXPERIMENTAL_MCP_EVENTS=1")
	b.meta = meta
	b.result("server/discover", nil, &map[string]any{})
	if got := b.call("claim", map[string]any{"url": "https://ernie.localhost"}); !strings.Contains(got.text(), "start a Monitor") {
		t.Fatal(got)
	}
}

// Without the Events beta, Claude Code still needs a Monitor.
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

// subscription is one events/stream request's notifications.
type subscription struct {
	a  *agent
	id string
	// result gets the request's answer: an error, or the stream's closing
	// result.
	result chan rpcMessage
}

type note struct {
	Method string
	Params struct {
		Cursor      *string
		Truncated   bool
		HeartbeatMs int
		EventID     string `json:"eventId"`
		Name        string
		Timestamp   string
		Data        struct {
			Number int
			Line   string
		}
		Error struct {
			Code    int
			Message string
			Data    map[string]any
		}
		Meta map[string]json.RawMessage `json:"_meta"`
	}
}

// subscribe opens events/stream for the session tok, from cursor (nil:
// from where the last watcher left off), asking for a heartbeat every
// heartbeatMs (0: the server's choice).
func (a *agent) subscribe(tok string, cursor *string, heartbeatMs int) *subscription {
	a.t.Helper()
	params := map[string]any{"name": "tweaks", "arguments": map[string]any{"session": tok}, "cursor": cursor}
	if heartbeatMs > 0 {
		params["heartbeatMs"] = heartbeatMs
	}
	id, ch := a.send("events/stream", params)
	return &subscription{a: a, id: id, result: ch}
}

// next is the subscription's next notification, other subscriptions' left
// for them.
func (sub *subscription) next() note {
	sub.a.t.Helper()
	for {
		select {
		case m, ok := <-sub.a.notes:
			if !ok {
				sub.a.t.Fatal("niptuck mcp closed its stdout")
			}
			var n note
			json.Unmarshal(m.Params, &n.Params)
			n.Method = m.Method
			if string(n.Params.Meta["io.modelcontextprotocol/subscriptionId"]) != sub.id {
				sub.a.t.Fatalf("%s for subscription %s, want %s", m.Method, n.Params.Meta["io.modelcontextprotocol/subscriptionId"], sub.id)
			}
			return n
		case <-time.After(15 * time.Second):
			sub.a.t.Fatal("no notification on the stream")
		}
	}
}

// event is the subscription's next event, skipping heartbeats and the
// extension connecting (no news to these tests).
func (sub *subscription) event() note {
	sub.a.t.Helper()
	for {
		n := sub.next()
		if n.Method == "notifications/events/heartbeat" || (n.Method == "notifications/events/event" && n.Params.Data.Line == "extension connected") {
			continue
		}
		if n.Method != "notifications/events/event" {
			sub.a.t.Fatalf("%s, want an event: %+v", n.Method, n.Params)
		}
		return n
	}
}

// cancel ends the subscription as a stdio client does.
func (sub *subscription) cancel() {
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "notifications/cancelled", "params": map[string]any{"requestId": json.RawMessage(sub.id)}})
	sub.a.stdin.Write(append(raw, '\n'))
}

// An Events client subscribes to tweaks with its token: the stream says
// it's active, then pushes each of the session's lines as an event, with
// the tweak's number and a cursor. The open stream is the session's
// watcher, so the tweak it pushed becomes delivered.
func TestMCPTheTweaksStreamPushesTheSessionsLines(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	ext := s.extension()

	sub := a.subscribe(tok, nil, 0)
	active := sub.next()
	if active.Method != "notifications/events/active" || active.Params.HeartbeatMs != 30000 || active.Params.Truncated {
		t.Fatalf("first notification %+v", active)
	}
	n := ext.create("https://ernie.localhost/", "make it green")
	ev := sub.event()
	want := fmt.Sprintf("tweak %d new: make it green [on /, 1 element]", n)
	if ev.Params.Name != "tweaks" || ev.Params.Data.Line != want || ev.Params.Data.Number != n || ev.Params.EventID == "" || ev.Params.Cursor == nil || ev.Params.Timestamp == "" {
		t.Fatalf("event %+v, want line %q", ev.Params, want)
	}
	for {
		e := ext.until("event")
		if tw, _ := e["tweak"].(map[string]any); tw != nil && tw["status"] == "delivered" {
			break
		}
	}
	// A claim's later lines don't name a tweak.
	if r := a.call("release", map[string]any{"session": tok}); r.IsError {
		t.Fatal(r.text())
	}
	if ev := sub.event(); ev.Params.Data.Line != "claim released: https://ernie.localhost/*" || ev.Params.Data.Number != 0 {
		t.Fatalf("event %+v", ev.Params)
	}
}

// Heartbeats come at the interval granted, carrying the cursor, so a
// client's position moves on while nothing happens.
func TestMCPTheTweaksStreamSendsHeartbeats(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	sub := a.subscribe(tok, nil, 1000)
	if active := sub.next(); active.Params.HeartbeatMs != 1000 {
		t.Fatalf("active %+v", active.Params)
	}
	began := time.Now()
	hb := sub.next()
	if hb.Method != "notifications/events/heartbeat" || hb.Params.Cursor == nil || time.Since(began) > 3*time.Second {
		t.Fatalf("after %s: %+v", time.Since(began), hb)
	}
}

// A client that comes back with its cursor gets only what came after it:
// the event it already had isn't sent again.
func TestMCPTheTweaksStreamResumesFromACursor(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	ext := s.extension()
	sub := a.subscribe(tok, nil, 0)
	sub.next() // active
	first := ext.create("https://ernie.localhost/", "one")
	ev := sub.event()
	if ev.Params.Data.Number != first {
		t.Fatalf("event %+v", ev.Params)
	}
	sub.cancel()

	second := ext.create("https://ernie.localhost/", "two")
	again := a.subscribe(tok, ev.Params.Cursor, 0)
	if active := again.next(); active.Method != "notifications/events/active" || active.Params.Truncated {
		t.Fatalf("active %+v", active)
	}
	if ev := again.event(); ev.Params.Data.Number != second {
		t.Fatalf("after resuming: %+v, want tweak %d", ev.Params, second)
	}
	again.cancel()
	replay := a.subscribe(tok, nil, 0)
	replay.next()
	if got := replay.event(); got.Params.EventID != ev.Params.EventID {
		t.Fatalf("null cursor skipped the acknowledged first event: %+v", got.Params)
	}
}

func TestMCPReconnectDeliversReleaseWhileOffline(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	a.tool("release", tok, map[string]any{})
	cursor := "0"
	sub := a.subscribe(tok, &cursor, 0)
	sub.next()
	if ev := sub.event(); ev.Params.Data.Line != "claim released: https://ernie.localhost/*" {
		t.Fatal(ev.Params)
	}
	if end := sub.next(); end.Params.Error.Code != -32024 {
		t.Fatal(end.Params)
	}
}

// When the session has no claims left, its last line (claim released, or
// claim lost) is sent first, then the stream ends: terminated, Forbidden,
// then the closing result. OpenCode tells the session nothing of a
// termination, so the line is how it hears.
func TestMCPTheTweaksStreamEndsAfterTheLastClaim(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	sub := a.subscribe(tok, nil, 0)
	sub.next() // active
	a.call("release", map[string]any{"session": tok})
	if ev := sub.event(); ev.Params.Data.Line != "claim released: https://ernie.localhost/*" {
		t.Fatalf("event %+v", ev.Params)
	}
	end := sub.next()
	for end.Method == "notifications/events/heartbeat" {
		end = sub.next()
	}
	if end.Method != "notifications/events/terminated" || end.Params.Error.Code != -32024 || end.Params.Error.Message != "Forbidden" {
		t.Fatalf("%+v", end)
	}
	select {
	case m := <-sub.result:
		var closing struct {
			ResultType string
			Meta       map[string]json.RawMessage `json:"_meta"`
		}
		json.Unmarshal(m.Result, &closing)
		if m.Error != nil || closing.ResultType != "complete" || string(closing.Meta["io.modelcontextprotocol/subscriptionId"]) != sub.id {
			t.Fatalf("closing result %+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no closing result")
	}
}

// A subscription that can't be served is refused at once: an event type
// this server doesn't have, no session, or a session with no claims.
func TestMCPTheTweaksStreamRefusesWhatItCantServe(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	for _, c := range []struct {
		params map[string]any
		code   int
	}{
		{map[string]any{"name": "pushes", "arguments": map[string]any{"session": "nt_x"}}, -32023},
		{map[string]any{"name": "tweaks", "arguments": map[string]any{}}, -32602},
		{map[string]any{"name": "tweaks", "arguments": map[string]any{"session": "nt_nobody"}}, -32024},
	} {
		m := a.request("events/stream", c.params)
		if m.Error == nil || m.Error.Code != c.code {
			t.Errorf("%v: %+v, want error %d", c.params, m, c.code)
		}
	}
}

// newerBridge stands in for a newer bridge on the sandbox's port: one
// whose protocol this binary doesn't speak, refusing it as every bridge
// does, naming the session's claims.
func (s *sandbox) newerBridge(patterns ...string) {
	s.t.Helper()
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if err != nil {
		s.t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-niptuck-version", "9.9.9")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/bridge" {
			json.NewEncoder(w).Encode(map[string]any{"version": "9.9.9", "protocol": 99, "port": s.port})
			return
		}
		w.WriteHeader(400)
		json.NewEncoder(w).Encode(map[string]any{"error": "protocol", "message": "niptuck speaks protocol 1; the bridge speaks 99", "patterns": patterns})
	})}
	go srv.Serve(l)
	s.t.Cleanup(func() { srv.Close() })
}

// A newer bridge taking over refuses this server's protocol: the stream's
// last event says how to update (OpenCode's step here), then it ends, and
// every tool answers with the same line.
func TestMCPANewerBridgeEndsTheStreamWithBridgeUpdated(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.meta = modernMeta("opencode")
	tok := token(t, a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}))
	sub := a.subscribe(tok, nil, 0)
	sub.next() // active

	s.stopBridge()
	s.newerBridge("https://ernie.localhost/*")
	const line = "bridge updated: run opencode plugin update, then /niptuck https://ernie.localhost/* again"
	if ev := sub.event(); ev.Params.Data.Line != line {
		t.Fatalf("event %+v", ev.Params)
	}
	end := sub.next()
	for end.Method == "notifications/events/heartbeat" {
		end = sub.next()
	}
	if end.Method != "notifications/events/terminated" || end.Params.Error.Code != -32026 {
		t.Fatalf("%+v", end)
	}
	reconnect := a.subscribe(tok, nil, 0)
	reconnect.next()
	if ev := reconnect.event(); ev.Params.Data.Line != line {
		t.Fatalf("reconnecting to a newer bridge: %+v", ev.Params)
	}
	if r := a.call("work", map[string]any{"session": tok, "number": 1}); !r.IsError || r.text() != line {
		t.Fatalf("work: error %v, %q", r.IsError, r.text())
	}
	// claim too, in each agent's own words, whichever called before.
	if r := a.call("claim", map[string]any{"session": tok, "url": "https://ernie.localhost/*"}); !r.IsError || r.text() != line {
		t.Fatalf("claim: error %v, %q", r.IsError, r.text())
	}
	cc := s.mcp(s.folder("ernie"))
	cc.initialize("claude-code")
	want := "bridge updated: run /reload-plugins, then /niptuck https://ernie.localhost/* again"
	if r := cc.call("claim", map[string]any{"session": tok, "url": "https://ernie.localhost/*"}); !r.IsError || r.text() != want {
		t.Fatalf("Claude Code's claim: error %v, %q", r.IsError, r.text())
	}
}

func TestCodexWaitDeliversTweaksAndStopsAfterRelease(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.extra = append(s.extra, "NIPTUCK_TEST_UNWATCHED_AFTER=1ms")
	a := s.mcp(s.folder("plugin"), "NIPTUCK_AGENT=codex")
	a.initialize("codex_cli_rs")
	if r := a.call("claim", map[string]any{"url": "https://ernie.localhost/*"}); !r.IsError {
		t.Fatal("claimed the plugin directory")
	}
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost/*", "folder": s.folder("ernie")})
	tok := token(t, r)
	ext := s.extension()
	if !strings.Contains(r.text(), "call wait") {
		t.Fatal(r.text())
	}
	ext.create("https://ernie.localhost/", "make it green")
	first := a.tool("wait", tok, map[string]any{})
	cursor := regexp.MustCompile(`cursor: (\d+)`).FindStringSubmatch(first)
	if cursor == nil || !strings.Contains(first, "tweak 1 new") {
		t.Fatal(first)
	}
	time.Sleep(10 * time.Millisecond)
	if r := a.call("work", map[string]any{"session": tok, "number": 1}); r.IsError || len(r.warnings()) != 0 {
		t.Fatalf("Codex works between waits: %+v", r)
	}
	a.tool("release", tok, map[string]any{})
	last := a.tool("wait", tok, map[string]any{"after": json.RawMessage(cursor[1])})
	if !strings.Contains(last, "no claims left") || strings.Contains(last, "tweak 1 new") {
		t.Fatal(last)
	}
}

// An agent Niptuck doesn't know is told to run niptuck watch with --agent
// other, so a newer bridge's line names no Claude Code step. It names the
// binary by its full path: such an agent (omp, say) needn't have the plugin's
// bin folder on PATH.
func TestMCPAnUnknownAgentsWatcherNamesItsAgent(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.initialize("some-agent")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	tok := token(t, r)
	if want := fmt.Sprintf("`%s watch --session %s --agent other`", s.exe(), tok); !strings.Contains(r.text(), want) {
		t.Fatalf("claim text %q doesn't say %q", r.text(), want)
	}
	s.stopBridge()
	s.newerBridge("https://ernie.localhost/*")
	w := s.watchAs("other", tok, s.folder("ernie"))
	if got, want := w.next(), "bridge updated: update Niptuck's MCP server, then /niptuck https://ernie.localhost/* again"; got != want {
		t.Fatalf("watch printed %q, want %q", got, want)
	}
}

// omp has no MCP Events, but a background job started with a notify pattern
// wakes an idle session with each line it prints (ADR 0005). So omp's claim
// says to start the watcher that way, by the binary's full path, and the
// bridge records the session as another agent's.
func TestMCPOmpStartsItsWatcherWithNotify(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	a.initialize("omp-coding-agent")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	tok := token(t, r)
	for _, want := range []string{
		fmt.Sprintf("`%s watch --session %s --agent other &`", s.exe(), tok),
		"`timeout: 0`",
		"`notify: \".\"`",
	} {
		if !strings.Contains(r.text(), want) {
			t.Fatalf("claim text %q doesn't say %q", r.text(), want)
		}
	}
	if got := a.call("claims", map[string]any{}).text(); !strings.Contains(got, "other") {
		t.Fatalf("claims %q don't record the session as another agent's", got)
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
