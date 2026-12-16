package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/joelmoss/niptuck/internal/atomicfile"
	"github.com/joelmoss/niptuck/internal/bridge"
	"github.com/joelmoss/niptuck/internal/config"
)

// The hooks every agent runs (docs/design.md, "Capture" and "Claims"; ADR
// 0004), each reading its agent's own input: niptuck hook pre-edit before an
// edit tool runs; niptuck hook claimed after the claim tool, linking the
// agent's session ID to the session's token; and niptuck hook session-end
// as the session ends. A hook prints nothing and exits 0 whatever happens,
// within hookDeadline: exit 2 would block the edit, and any output would
// reach the agent. It never starts a bridge.

// hookDeadline is how long a hook may take before it gives up: well inside
// what hooks.json gives it (5 seconds for pre-edit, 2 for session-end),
// leaving the launcher its start.
const hookDeadline = time.Second

// handoverWait is how much longer niptuck hook pre-edit waits for a bridge
// while a handover is under way (docs/design.md, "Handing over to a newer
// bridge"), so an edit made then keeps its before copy. hooks.json gives
// it 5 seconds for this.
const handoverWait = 3 * time.Second

// handoverFresh is how old a handover file may be and still count as a
// handover under way: longer than one takes, so a file left by a command
// that died slows no edit for long.
const handoverFresh = 30 * time.Second

// handingOver reports whether a command is handing over to a newer bridge
// now: its handover file is there, and fresh.
func handingOver(env Env) bool {
	cfg, err := config.Resolve(env.Getenv, env.Home)
	if err != nil {
		return false
	}
	info, err := os.Stat(cfg.Handover())
	return err == nil && time.Since(info.ModTime()) < handoverFresh
}

var hooks = map[string]func(Env, time.Time){
	"pre-edit":    preEdit,
	"claimed":     claimed,
	"session-end": sessionEnd,
}

// runHook runs niptuck hook <name> and always returns 0. An unknown hook
// does nothing, so a newer hooks.json can't break an older binary's edits.
func runHook(args []string, env Env) int {
	if len(args) != 1 || hooks[args[0]] == nil {
		return 0
	}
	budget := hookDeadline
	if args[0] == "pre-edit" && handingOver(env) {
		budget += handoverWait
	}
	deadline := time.Now().Add(budget)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer func() { recover() }()
		hooks[args[0]](env, deadline)
	}()
	select {
	case <-finished:
	case <-time.After(time.Until(deadline)):
	}
	return 0
}

// hookInput is a hook's input in either agent's format: Claude Code's own
// hook JSON, or an OpenCode event as the OpenCode plugin passes it, marked
// "agent": "opencode" (its session already resolved to the top-level one,
// so a subagent's edits count). See docs/design.md, "Capture".
type hookInput struct {
	Agent string `json:"agent"`

	// Claude Code. Edit and Write name the file in tool_input.file_path;
	// NotebookEdit's own input names it notebook_path.
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	ToolInput struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
	ToolResponse json.RawMessage `json:"tool_response"`

	// OpenCode: a tool hook's sessionID, tool, input and result, and the
	// location's directory.
	OpenCodeSession string          `json:"sessionID"`
	Directory       string          `json:"directory"`
	Tool            string          `json:"tool"`
	Input           json.RawMessage `json:"input"`
	Result          json.RawMessage `json:"result"`
}

// readHook decodes a hook's input from stdin. Codex uses Claude Code's envelope
// but passes an apply_patch command instead of an individual file path.
func readHook(env Env) (hookInput, bool) {
	var in hookInput
	if env.Stdin == nil || json.NewDecoder(env.Stdin).Decode(&in) != nil {
		return in, false
	}
	if env.Getenv("NIPTUCK_AGENT") == "codex" {
		in.Agent = "codex"
	}
	return in, in.session() != ""
}

func (in hookInput) agent() string {
	if in.Agent == "opencode" || in.Agent == "codex" {
		return in.Agent
	}
	return "claude-code"
}

// session is the agent's own session ID.
func (in hookInput) session() string {
	if in.agent() == "opencode" {
		return in.OpenCodeSession
	}
	return in.SessionID
}

// dir is the folder a relative path is taken against.
func (in hookInput) dir(env Env) string {
	switch {
	case in.agent() == "opencode" && in.Directory != "":
		return in.Directory
	case in.Cwd != "":
		return in.Cwd
	}
	return env.Dir
}

// Codex and OpenCode use the same patch format.
var patchFile = regexp.MustCompile(`(?m)^\*\*\* (?:(?:Add|Update|Delete) File|Move to): (.+)$`)

// paths is every file an edit tool names, absolute.
func (in hookInput) paths(env Env) []string {
	var paths []string
	var patch string
	if in.agent() == "opencode" {
		var input struct {
			Path, FilePath, PatchText string
		}
		json.Unmarshal(in.Input, &input)
		switch {
		case input.PatchText != "":
			patch = input.PatchText
		case input.Path != "":
			paths = append(paths, input.Path)
		case input.FilePath != "":
			paths = append(paths, input.FilePath)
		}
	} else if in.agent() == "codex" {
		patch = in.ToolInput.Command
	} else if p := cmp.Or(in.ToolInput.FilePath, in.ToolInput.NotebookPath); p != "" {
		paths = append(paths, p)
	}
	for _, m := range patchFile.FindAllStringSubmatch(patch, -1) {
		paths = append(paths, strings.TrimSpace(m[1]))
	}
	for i, p := range paths {
		if !filepath.IsAbs(p) {
			paths[i] = filepath.Join(in.dir(env), p)
		}
	}
	return paths
}

// claimToken is the session token in a claim tool's result.
var claimToken = regexp.MustCompile(`Session token: (` + bridge.TokenPrefix + `[a-z0-9]+)`)

// token is the session token the hook's agent session belongs to, from
// its link file, or "" when it has made no claim.
func (in hookInput) token(cfg config.Config) string {
	raw, err := os.ReadFile(cfg.Link(in.agent(), in.session()))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// claimed runs after the claim tool: it links the agent's own session ID to
// the token the claim returned, so the other hooks find the session. It
// reads only the tool's result and never contacts the bridge.
func claimed(env Env, _ time.Time) {
	cfg, err := config.Resolve(env.Getenv, env.Home)
	if err != nil {
		return
	}
	in, ok := readHook(env)
	if !ok {
		return
	}
	m := claimToken.FindSubmatch(in.ToolResponse)
	if m == nil {
		m = claimToken.FindSubmatch(in.Result)
	}
	if m == nil {
		return
	}
	writeWhole(cfg.Link(in.agent(), in.session()), string(m[1])+"\n")
}

// preEdit tells the bridge which files are about to be edited, if this
// session is capturing: with no link or no marker file it stops at once,
// without contacting the bridge. It waits for the bridge's answer, since the
// edit runs as soon as the hook exits and the before copy must be saved first.
func preEdit(env Env, deadline time.Time) {
	cfg, err := config.Resolve(env.Getenv, env.Home)
	if err != nil {
		return
	}
	in, ok := readHook(env)
	if !ok {
		return
	}
	token := in.token(cfg)
	if token == "" {
		return
	}
	if _, err := os.Stat(cfg.Marker(token)); err != nil {
		return
	}
	for _, path := range in.paths(env) {
		beforeEdit(env, cfg, token, path, deadline)
	}
}

// beforeEdit posts one file's path. No bridge, or none answering: the edit
// goes unrecorded. Mid-handover, it tries again until the new bridge answers
// or the handover ends.
func beforeEdit(env Env, cfg config.Config, token, path string, deadline time.Time) {
	for {
		if f, err := bridge.ReadBridgeFile(cfg.StateDir); err == nil {
			cl := &client{port: f.Port, session: token, http: &http.Client{Timeout: min(time.Until(deadline), hookDeadline)}}
			var refused *refusal
			if err := cl.call("POST", "/edits/before", map[string]string{"path": path}, nil); err == nil || errors.As(err, &refused) {
				return
			}
		}
		if time.Until(deadline) < handoverPoll || !handingOver(env) {
			return
		}
		time.Sleep(handoverPoll)
	}
}

// sessionEnd releases the session's claims and ends its capture as it ends:
// Claude Code's exit and /clear, OpenCode's session archived or deleted.
// With no bridge to tell (or none answering in time), it leaves
// released/<token> for the next bridge to start to act on. Either way the
// link goes. It never starts a bridge.
func sessionEnd(env Env, deadline time.Time) {
	cfg, err := config.Resolve(env.Getenv, env.Home)
	if err != nil {
		return
	}
	in, ok := readHook(env)
	if !ok {
		return
	}
	token := in.token(cfg)
	if token == "" {
		return
	}
	defer os.Remove(cfg.Link(in.agent(), in.session()))
	if f, err := bridge.ReadBridgeFile(cfg.StateDir); err == nil {
		// Leave time to write the marker if the bridge doesn't answer.
		cl := &client{port: f.Port, session: token, http: &http.Client{Timeout: time.Until(deadline) * 2 / 3}}
		if cl.call("POST", "/sessions/end", nil, nil) == nil {
			return
		}
	}
	writeWhole(cfg.Released(token), token+"\n")
}

// writeWhole writes a marker that appears whole or not at all, so the
// bridge never reads half of one.
func writeWhole(path, text string) {
	if os.MkdirAll(filepath.Dir(path), 0o700) == nil {
		atomicfile.Write(path, []byte(text), 0o600)
	}
}
