package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hookJSON is Claude Code's PreToolUse input for an edit tool, as the hooks
// reference documents it for Edit and Write. NotebookEdit's tool_input
// names the file notebook_path.
func hookJSON(session, cwd, tool string, input map[string]any) string {
	raw, _ := json.Marshal(map[string]any{
		"session_id":      session,
		"transcript_path": "/tmp/transcript.jsonl",
		"cwd":             cwd,
		"permission_mode": "default",
		"hook_event_name": "PreToolUse",
		"tool_name":       tool,
		"tool_input":      input,
		"tool_use_id":     "toolu_01",
	})
	return string(raw)
}

// subagent is hook input as a subagent's edit sends it: the parent's
// session_id, plus agent_id and agent_type.
func subagent(input string) string {
	var m map[string]any
	json.Unmarshal([]byte(input), &m)
	m["agent_id"], m["agent_type"] = "agent_7f3a", "general-purpose"
	raw, _ := json.Marshal(m)
	return string(raw)
}

// hook runs niptuck hook pre-edit with stdin, checking the contract every
// time: exit 0, no output, well inside the 2-second timeout.
func (s *sandbox) hook(folder, stdin string, args ...string) {
	s.t.Helper()
	if len(args) == 0 {
		args = []string{"hook", "pre-edit"}
	}
	began := time.Now()
	r := s.tweakIn(strings.NewReader(stdin), "", folder, args...)
	if took := time.Since(began); took > 2*time.Second {
		s.t.Fatalf("tweak %v took %s", args, took)
	}
	if r.code != 0 || r.stdout != "" || r.stderr != "" {
		s.t.Fatalf("tweak %v with %q: exit %d, stdout %q, stderr %q", args, stdin, r.code, r.stdout, r.stderr)
	}
}

func TestTheEditHookRecordsBeforeCopiesWhileCapturing(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	a, tok := s.claudeCode("s1", ernie, "https://ernie.localhost/*")
	ext := s.extension()
	n := ext.create("https://ernie.localhost/", "make it green")
	a.tool("work", tok, map[string]any{"number": n})

	css := filepath.Join(ernie, "app.css")
	os.WriteFile(css, []byte("red\n"), 0o644)
	s.hook(ernie, hookJSON("s1", ernie, "Edit", map[string]any{"file_path": css, "old_string": "red", "new_string": "green", "replace_all": false}))
	os.WriteFile(css, []byte("green\n"), 0o644)
	// A subagent's edit: the same session_id, with an agent_id. It counts.
	// Its path is relative, taken against cwd.
	s.hook(ernie, subagent(hookJSON("s1", ernie, "Write", map[string]any{"file_path": "new.rb", "content": "x"})))
	os.WriteFile(filepath.Join(ernie, "new.rb"), []byte("x"), 0o644)
	nb := filepath.Join(ernie, "nb.ipynb")
	os.WriteFile(nb, []byte(`{"cells": []}`), 0o644)
	s.hook(ernie, hookJSON("s1", ernie, "NotebookEdit", map[string]any{"notebook_path": nb, "cell_id": "c1", "new_source": "print(1)", "edit_mode": "replace"}))
	os.WriteFile(nb, []byte(`{"cells": [1]}`), 0o644)

	a.tool("done", tok, map[string]any{"number": n, "message": "made it green"})
	if got := doneChange(t, ext, n); strings.Join(got, " ") != "app.css new.rb nb.ipynb" {
		t.Fatalf("change files %v", got)
	}
}

// Without a marker the hook stops before contacting any bridge, and it never
// starts one. Whatever its input, it's silent and exits 0.
func TestTheEditHookIsAQuietNoOpOtherwise(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	edit := hookJSON("s1", ernie, "Edit", map[string]any{"file_path": filepath.Join(ernie, "a.css")})
	for _, stdin := range []string{"", "not json", "{}", `{"session_id": 3}`, edit} {
		s.hook(ernie, stdin)
	}
	s.hook(ernie, edit, "hook", "session-start") // a hook this binary doesn't know
	s.hook(ernie, edit, "hook")

	// A marker left behind with no bridge running: still nothing.
	marker := filepath.Join(s.state, "capturing", "s1")
	os.MkdirAll(filepath.Dir(marker), 0o700)
	os.WriteFile(marker, []byte("1\n"), 0o600)
	s.hook(ernie, edit)
	if _, ok := s.bridgeFile(); ok {
		t.Fatal("the hook started a bridge")
	}
}

// During a handover (the handover file there, the bridge restarting) the
// edit hook waits up to 3 seconds for the new bridge, so the edit keeps its
// before copy. A handover file left behind by a command that died is old,
// and the hook gives up in its usual time.
func TestTheEditHookWaitsForABridgeMidHandover(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	a, tok := s.claudeCode("s1", ernie, "https://ernie.localhost/*")
	ext := s.extension()
	n := ext.create("https://ernie.localhost/", "make it green")
	a.tool("work", tok, map[string]any{"number": n})
	css := filepath.Join(ernie, "app.css")
	os.WriteFile(css, []byte("red\n"), 0o644)
	edit := hookJSON("s1", ernie, "Edit", map[string]any{"file_path": css, "old_string": "red", "new_string": "green"})

	// A handover file from a command that died a minute ago: no wait.
	handover := filepath.Join(s.state, "handover")
	os.WriteFile(handover, []byte("1\n"), 0o600)
	old := time.Now().Add(-time.Minute)
	os.Chtimes(handover, old, old)
	ext.c.CloseNow()
	s.stopBridge()
	s.hook(ernie, edit)
	if _, ok := s.bridgeFile(); ok {
		t.Fatal("the hook started a bridge")
	}

	// A handover under way: the bridge is back a second later.
	os.WriteFile(handover, []byte("1\n"), 0o600)
	go func() {
		time.Sleep(time.Second)
		s.tweak("", ernie, "claims")
	}()
	began := time.Now()
	r := s.tweakIn(strings.NewReader(edit), "", ernie, "hook", "pre-edit")
	if took := time.Since(began); r.code != 0 || r.stdout != "" || r.stderr != "" || took > 4*time.Second || took < time.Second {
		t.Fatalf("exit %d, stdout %q, stderr %q, after %s", r.code, r.stdout, r.stderr, took)
	}
	os.Remove(handover)
	os.WriteFile(css, []byte("green\n"), 0o644)

	ext = s.extension()
	a.tool("done", tok, map[string]any{"number": n, "message": "made it green"})
	if got := doneChange(t, ext, n); strings.Join(got, " ") != "app.css" {
		t.Fatalf("change files %v", got)
	}
}

// postToolUseJSON is Claude Code's PostToolUse input after an MCP tool: the
// claim tool from the plugin's server, with its result as the content blocks
// the model saw.
func postToolUseJSON(session, cwd, resultText string) string {
	raw, _ := json.Marshal(map[string]any{
		"session_id":      session,
		"transcript_path": "/tmp/transcript.jsonl",
		"cwd":             cwd,
		"permission_mode": "default",
		"hook_event_name": "PostToolUse",
		"tool_name":       "mcp__plugin_niptuck_niptuck__claim",
		"tool_input":      map[string]any{"url": "https://ernie.localhost/*"},
		"tool_response":   []any{map[string]any{"type": "text", "text": resultText}},
		"tool_use_id":     "toolu_02",
		"mcp_server":      map[string]any{"name": "plugin_niptuck_niptuck"},
	})
	return string(raw)
}

// openCodeJSON is what the OpenCode plugin passes a hook: OpenCode's own
// event, its session already resolved to the top-level one, marked with
// the agent.
func openCodeJSON(event map[string]any) string {
	event["agent"] = "opencode"
	raw, _ := json.Marshal(event)
	return string(raw)
}

// claudeCode is a Claude Code session in folder: niptuck mcp as its plugin
// starts it, a claim of pattern, and the PostToolUse hook that links
// session (Claude Code's own ID) to the token.
func (s *sandbox) claudeCode(session, folder, pattern string) (*agent, string) {
	s.t.Helper()
	a := s.mcp(folder)
	a.initialize("claude-code")
	r := a.call("claim", map[string]any{"url": pattern})
	if r.IsError {
		s.t.Fatalf("claim %s: %s", pattern, r.text())
	}
	tok := token(s.t, r)
	s.hook(folder, postToolUseJSON(session, folder, r.text()), "hook", "claimed")
	return a, tok
}

// tool calls a tool as the session tok, failing on an error result.
func (a *agent) tool(name, tok string, args map[string]any) string {
	a.t.Helper()
	args["session"] = tok
	r := a.call(name, args)
	if r.IsError {
		a.t.Fatalf("%s: %s", name, r.text())
	}
	return r.text()
}

// doneChange waits for tweak n to be done and returns its change's files.
func doneChange(t *testing.T, ext *extension, n int) []string {
	t.Helper()
	for {
		ev := ext.until("event")
		tw, _ := ev["tweak"].(map[string]any)
		if tw == nil || tw["status"] != "done" || int(tw["number"].(float64)) != n {
			continue
		}
		change, _ := tw["change"].(map[string]any)
		files, _ := change["files"].([]any)
		var got []string
		for _, f := range files {
			got = append(got, f.(map[string]any)["path"].(string))
		}
		return got
	}
}

// claude-code's claim through the plugin's MCP server, then its PostToolUse
// hook: from then on, Claude Code's session ID finds the session's token.
// The edit hook records the session's edits while it works on a tweak, and
// the session-end hook releases its claims.
func TestTheClaimedHookLinksAClaudeCodeSessionToItsToken(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	a := s.mcp(ernie)
	a.initialize("claude-code")
	claimed := a.call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	tok := token(t, claimed)
	s.hook(ernie, postToolUseJSON("cc-1", ernie, claimed.text()), "hook", "claimed")

	ext := s.extension()
	n := ext.create("https://ernie.localhost/", "make it green")
	if r := a.call("work", map[string]any{"session": tok, "number": n}); r.IsError {
		t.Fatal(r.text())
	}
	css := filepath.Join(ernie, "app.css")
	os.WriteFile(css, []byte("red\n"), 0o644)
	s.hook(ernie, hookJSON("cc-1", ernie, "Edit", map[string]any{"file_path": css, "old_string": "red", "new_string": "green"}))
	os.WriteFile(css, []byte("green\n"), 0o644)
	// Another Claude Code session's edit isn't this session's.
	other := filepath.Join(ernie, "other.css")
	s.hook(ernie, hookJSON("cc-2", ernie, "Write", map[string]any{"file_path": other, "content": "x"}))
	os.WriteFile(other, []byte("x\n"), 0o644)
	if r := a.call("done", map[string]any{"session": tok, "number": n, "message": "made it green"}); r.IsError {
		t.Fatal(r.text())
	}
	if got := doneChange(t, ext, n); strings.Join(got, " ") != "app.css" {
		t.Fatalf("change files %v", got)
	}

	s.hook(ernie, sessionEndJSON("cc-1", ernie, "prompt_input_exit"), "hook", "session-end")
	if r := a.call("claims", map[string]any{}); r.text() != "no claims\n" {
		t.Fatalf("claims after the session ended: %q", r.text())
	}
}

func TestCodexHooksRecordPatchesAndReleaseOnExit(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.extra = []string{"NIPTUCK_AGENT=codex"}
	dir := s.folder("ernie")
	a := s.mcp(s.folder("plugin"))
	a.initialize("codex_cli_rs")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost/*", "folder": dir})
	tok := token(t, r)
	hook := func(name string, fields map[string]any) {
		fields["session_id"], fields["cwd"] = "thread-1", dir
		raw, _ := json.Marshal(fields)
		s.hook(dir, string(raw), "hook", name)
	}
	hook("claimed", map[string]any{"tool_name": "mcp__niptuck__claim", "tool_response": r})
	ext := s.extension()
	n := ext.create("https://ernie.localhost/", "make it green")
	a.tool("work", tok, map[string]any{"number": n})
	patch := "*** Begin Patch\n*** Add File: app.css\n+green\n*** End Patch"
	hook("pre-edit", map[string]any{"tool_name": "apply_patch", "tool_input": map[string]string{"command": patch}})
	os.WriteFile(filepath.Join(dir, "app.css"), []byte("green\n"), 0o644)
	a.tool("done", tok, map[string]any{"number": n, "message": "made it green"})
	if got := doneChange(t, ext, n); strings.Join(got, " ") != "app.css" {
		t.Fatalf("change files %v", got)
	}
	hook("session-end", map[string]any{"reason": "other"})
	if got := a.call("claims", nil).text(); got != "no claims\n" {
		t.Fatalf("claims after exit: %q", got)
	}
}

// The same in OpenCode's format: the plugin passes OpenCode's events. A
// patch names several files, and archiving or deleting the session ends it.
func TestTheClaimedHookLinksAnOpenCodeSessionToItsToken(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	a := s.mcp(ernie)
	a.meta = modernMeta("opencode")
	claimed := a.call("claim", map[string]any{"url": "https://ernie.localhost/*"})
	tok := token(t, claimed)
	// The claim ran inside Code Mode's execute: the hook sees the result
	// wrapped in execute's own.
	s.hook(ernie, openCodeJSON(map[string]any{
		"event": "execute.after", "tool": "execute", "sessionID": "ses_1", "directory": ernie,
		"input":  map[string]any{"code": "return await tools.niptuck.claim({ url: \"https://ernie.localhost/*\" })"},
		"result": map[string]any{"output": map[string]any{"output": claimed.text()}},
	}), "hook", "claimed")

	ext := s.extension()
	n := ext.create("https://ernie.localhost/", "make it green")
	if r := a.call("work", map[string]any{"session": tok, "number": n}); r.IsError {
		t.Fatal(r.text())
	}
	css := filepath.Join(ernie, "a.css")
	os.WriteFile(css, []byte("red\n"), 0o644)
	patch := "*** Begin Patch\n*** Update File: a.css\n@@\n-red\n+green\n*** Add File: b.css\n+blue\n*** End Patch\n"
	s.hook(ernie, openCodeJSON(map[string]any{
		"event": "execute.before", "tool": "patch", "sessionID": "ses_1", "directory": ernie,
		"input": map[string]any{"patchText": patch},
	}))
	os.WriteFile(css, []byte("green\n"), 0o644)
	os.WriteFile(filepath.Join(ernie, "b.css"), []byte("blue\n"), 0o644)
	s.hook(ernie, openCodeJSON(map[string]any{
		"event": "execute.before", "tool": "edit", "sessionID": "ses_1", "directory": ernie,
		"input": map[string]any{"path": "c.css", "oldString": "", "newString": "x"},
	}))
	os.WriteFile(filepath.Join(ernie, "c.css"), []byte("x\n"), 0o644)
	if r := a.call("done", map[string]any{"session": tok, "number": n, "message": "made it green"}); r.IsError {
		t.Fatal(r.text())
	}
	if got := doneChange(t, ext, n); strings.Join(got, " ") != "a.css b.css c.css" {
		t.Fatalf("change files %v", got)
	}

	s.hook(ernie, openCodeJSON(map[string]any{"event": "session.archived", "sessionID": "ses_1"}), "hook", "session-end")
	if r := a.call("claims", map[string]any{}); r.text() != "no claims\n" {
		t.Fatalf("claims after the session was archived: %q", r.text())
	}
}

// A hook whose stdin never closes still exits in time.
func TestTheEditHookNeverHangs(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	cmd := exec.Command(tweakBin, "hook", "pre-edit")
	cmd.Env = s.env()
	stdin, _ := cmd.StdinPipe()
	defer stdin.Close()
	stdin.Write([]byte(`{"session_id": "s1", "tool_input": {`))
	began := time.Now()
	forks.RLock()
	out, err := cmd.Output()
	forks.RUnlock()
	if err != nil || len(out) != 0 || time.Since(began) > 2*time.Second {
		t.Fatalf("exit %v, stdout %q, after %s", err, out, time.Since(began))
	}
}
