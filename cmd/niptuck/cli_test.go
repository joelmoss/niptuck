package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joelmoss/niptuck/internal/version"
)

// The CLI tests run the built binary, which starts a real bridge on a random
// port with a temporary state folder and HOME: never the live one.

var tweakBin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "niptuck-cli-test")
	if err != nil {
		panic(err)
	}
	tweakBin = filepath.Join(dir, "niptuck")
	if out, err := exec.Command("go", "build", "-o", tweakBin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type sandbox struct {
	t     *testing.T
	port  int
	state string
	home  string
	// installed runs the binary as an installed one, without NIPTUCK_BIN (still
	// on the sandbox's own port and state folder).
	installed bool
	// extra is more environment for every command, and so for the bridge
	// the first one starts.
	extra []string
	// bin is the binary commands run (the test build when empty), such as a
	// release build kept under the state folder's bin/<version>/.
	bin string

	// agentsMu guards the Claude Code sessions tests run agent commands as
	// (asAgent): each one's niptuck mcp process, and its session's token
	// once it has claimed.
	agentsMu sync.Mutex
	agents   map[string]*agent
	tokens   map[string]string
}

// sessionArg takes --session <id> out of args, as the CLI did.
func sessionArg(session string, args []string) (string, []string) {
	var rest []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--session" && i+1 < len(args) {
			session = args[i+1]
			i++
			continue
		}
		rest = append(rest, args[i])
	}
	return session, rest
}

// toolCommands are the commands that became MCP tools (ADR 0004).
var toolCommands = map[string]bool{
	"claim": true, "release": true, "work": true, "plan": true, "ask": true,
	"done": true, "decline": true, "queue": true, "undo": true, "undone": true,
}

// token is the session token of the Claude Code session tests call session,
// or session itself before it has claimed.
func (s *sandbox) token(session string) string {
	s.agentsMu.Lock()
	defer s.agentsMu.Unlock()
	if tok := s.tokens[session]; tok != "" {
		return tok
	}
	return session
}

// asAgent runs an agent command the way an agent now does: as its tool,
// through a niptuck mcp process kept for session, a Claude Code session in
// folder. Its first claim runs the claimed hook, as the plugin does. The
// result reads like the command's did: the tool's text on stdout and its
// warnings on stderr, or exit 1 with the warnings and refusal on stderr.
func (s *sandbox) asAgent(session, folder string, args []string) result {
	s.t.Helper()
	s.agentsMu.Lock()
	if s.agents == nil {
		s.agents, s.tokens = map[string]*agent{}, map[string]string{}
	}
	a := s.agents[session]
	tok := s.tokens[session]
	s.agentsMu.Unlock()
	if a == nil {
		a = s.mcp(folder)
		a.initialize("claude-code")
		s.agentsMu.Lock()
		s.agents[session] = a
		s.agentsMu.Unlock()
	}
	number := func(i int) int {
		n, _ := strconv.Atoi(args[i])
		return n
	}
	in := map[string]any{}
	if tok != "" {
		in["session"] = tok
	}
	switch args[0] {
	case "claim":
		in["url"] = args[1]
	case "release":
		if len(args) > 1 {
			in["pattern"] = args[1]
		}
	case "work", "undo":
		in["number"] = number(1)
	case "plan", "ask", "done", "decline", "undone":
		in["number"], in["message"] = number(1), args[2]
	case "queue":
		var ns []int
		for i := range args[1:] {
			ns = append(ns, number(i+1))
		}
		in["numbers"] = ns
	}
	r := a.call(args[0], in)
	if args[0] == "claim" && !r.IsError && tok == "" {
		tok = token(s.t, r)
		s.agentsMu.Lock()
		s.tokens[session] = tok
		s.agentsMu.Unlock()
		s.hook(folder, postToolUseJSON(session, folder, r.text()), "hook", "claimed")
	}
	var warnings strings.Builder
	for _, w := range r.warnings() {
		warnings.WriteString(w + "\n")
	}
	if r.IsError {
		return result{1, "", warnings.String() + r.text() + "\n"}
	}
	return result{0, r.text(), warnings.String()}
}

func (s *sandbox) exe() string {
	if s.bin != "" {
		return s.bin
	}
	return tweakBin
}

var (
	portsMu sync.Mutex
	ports   = map[int]bool{} // handed out to a sandbox in this run
)

// freePort is a port free now for a sandbox's bridge, which binds it later.
// The tests run in parallel, so it is one no other sandbox has had, and
// below the kernel's ephemeral range (from 32768 on Linux, 49152 on macOS),
// so a bridge on port 0 or an outgoing connection can't take it meanwhile.
func freePort(t *testing.T) int {
	t.Helper()
	portsMu.Lock()
	defer portsMu.Unlock()
	for range 1000 {
		p := 20000 + rand.IntN(12000)
		if ports[p] {
			continue
		}
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err != nil {
			continue
		}
		l.Close()
		ports[p] = true
		return p
	}
	t.Fatal("no free port")
	return 0
}

func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	// Canonical (macOS's /var is /private/var), so folders in it are under
	// HOME as the bridge sees them, and lines show them from ~.
	root, _ := filepath.EvalSymlinks(t.TempDir())
	s := &sandbox{t: t, port: freePort(t), state: filepath.Join(root, "state"), home: filepath.Join(root, "home")}
	// The allow rules are in the user's settings, so Claude Code's claim has
	// nothing to warn about unless a test moves them
	// (TestClaimWarnsWhenTheAllowRulesAreMissing).
	os.MkdirAll(filepath.Join(s.home, ".claude"), 0o700)
	os.WriteFile(filepath.Join(s.home, ".claude", "settings.json"), []byte(allowBoth), 0o600)
	t.Cleanup(s.stopBridge)
	return s
}

func (s *sandbox) env(extra ...string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + s.home,
		fmt.Sprintf("NIPTUCK_PORT=%d", s.port),
		"NIPTUCK_STATE_DIR=" + s.state,
	}
	if !s.installed {
		env = append(env, "NIPTUCK_BIN="+tweakBin)
	}
	env = append(env, s.extra...)
	return append(env, extra...)
}

type result struct {
	code           int
	stdout, stderr string
}

// forks keeps a process from starting while install (handover_test.go)
// writes a binary. Tests run in parallel, and a fork in one inherits the
// other's open write handle until it execs: Linux then refuses to run the
// binary just written ("text file busy"). Every process a test starts takes
// the read side; install takes the write side.
var forks sync.RWMutex

// start is cmd.Start, never while a binary is being written.
func start(cmd *exec.Cmd) error {
	forks.RLock()
	defer forks.RUnlock()
	return cmd.Start()
}

// tweak runs the binary as a session (or none, with "") in folder. An agent
// command runs as its tool instead (asAgent), --session naming the session.
func (s *sandbox) tweak(session, folder string, args ...string) result {
	s.t.Helper()
	if len(args) > 0 && toolCommands[args[0]] {
		session, args = sessionArg(session, args)
		return s.asAgent(session, folder, args)
	}
	if len(args) > 0 && args[0] == "watch" && session != "" {
		args = append(args, "--session", s.token(session))
	}
	cmd := exec.Command(s.exe(), args...)
	cmd.Env = s.env()
	if session != "" {
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_SESSION_ID="+session)
	}
	cmd.Dir = folder
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	done := make(chan error, 1)
	if err := start(cmd); err != nil {
		s.t.Fatal(err)
	}
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		cmd.Process.Kill()
		s.t.Fatalf("tweak %v hung (did the bridge keep its stdio?)", args)
	}
	return result{cmd.ProcessState.ExitCode(), out.String(), errOut.String()}
}

func (s *sandbox) folder(name string) string {
	d := filepath.Join(s.home, "dev", name)
	os.MkdirAll(d, 0o700)
	d, _ = filepath.EvalSymlinks(d)
	return d
}

type bridgeFile struct {
	Port, PID int
	Version   string
}

func (s *sandbox) bridgeFile() (bridgeFile, bool) {
	var f bridgeFile
	raw, err := os.ReadFile(filepath.Join(s.state, "bridge.json"))
	if err != nil {
		return f, false
	}
	return f, json.Unmarshal(raw, &f) == nil
}

// stopBridge shuts down the sandbox's bridge, by its own bridge.json only.
func (s *sandbox) stopBridge() {
	f, ok := s.bridgeFile()
	if !ok || f.Port != s.port {
		return
	}
	r, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/shutdown", f.Port), nil)
	r.Header.Set("x-niptuck", "1")
	if resp, err := http.DefaultClient.Do(r); err == nil {
		resp.Body.Close()
	}
	for range 50 {
		if _, ok := s.bridgeFile(); !ok {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	if p, err := os.FindProcess(f.PID); err == nil {
		p.Kill()
	}
	s.t.Errorf("bridge %d didn't stop; killed it", f.PID)
}

// allowBoth is user settings allowing Niptuck's tools and its watcher.
const allowBoth = `{"permissions":{"allow":["mcp__plugin_niptuck_niptuck","Bash(niptuck *)"]}}`

// Claude Code's claim reads the settings Claude Code reads, here the user
// file in CLAUDE_CONFIG_DIR, and warns about whichever rule is missing. The
// claim still succeeds.
func TestClaimWarnsWhenTheAllowRulesAreMissing(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	config := filepath.Join(s.home, "claude-config")
	s.extra = append(s.extra, "CLAUDE_CONFIG_DIR="+config)
	ernie := s.folder("ernie")
	a := s.mcp(ernie)
	a.initialize("claude-code")
	args := map[string]any{"url": "https://ernie.localhost"}
	r := a.call("claim", args)
	want := []string{
		notInstalled(s),
		`allow rule missing: add "mcp__plugin_niptuck_niptuck" to permissions.allow in ~/claude-config/settings.json, or Niptuck may stop for permission`,
		`allow rule missing: add "Bash(niptuck watch *)" to permissions.allow in ~/claude-config/settings.json, or Niptuck may stop for permission`,
	}
	if r.IsError || !slices.Equal(r.warnings(), want) {
		t.Fatalf("error %v, warnings %q, want %q", r.IsError, r.warnings(), want)
	}
	args["session"] = token(t, r)

	// The rule Niptuck asked for before still covers the watcher.
	os.MkdirAll(config, 0o700)
	os.WriteFile(filepath.Join(config, "settings.json"), []byte(`{"permissions":{"allow":["Bash(niptuck *)"]}}`), 0o600)
	r = a.call("claim", args)
	if r.IsError || !slices.Equal(r.warnings(), want[:2]) {
		t.Fatalf("error %v, warnings %q, want %q", r.IsError, r.warnings(), want[:2])
	}

	os.WriteFile(filepath.Join(config, "settings.json"), []byte(allowBoth), 0o600)
	r = a.call("claim", args)
	if r.IsError || !slices.Equal(r.warnings(), want[:1]) {
		t.Fatalf("error %v, warnings %q, want %q", r.IsError, r.warnings(), want[:1])
	}
}

// notInstalled is the claim's warning while no extension has ever connected.
func notInstalled(s *sandbox) string {
	return "extension not connected: to install it, open chrome://extensions, turn on Developer mode, click Load unpacked and choose " + filepath.Join(s.state, "extension") +
		". Working on Niptuck itself? Load the repo's extension/ folder instead"
}

// Without CLAUDE_CONFIG_DIR, the file is ~/.claude/settings.json, shown from ~.
func TestTheAllowRuleWarningNamesTheUsersSettingsFile(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	os.Remove(filepath.Join(s.home, ".claude", "settings.json"))
	r := s.tweak("s1", s.folder("ernie"), "claim", "https://ernie.localhost")
	if want := "in ~/.claude/settings.json, or Niptuck may stop for permission\n"; r.code != 0 || !strings.HasSuffix(r.stderr, want) {
		t.Fatalf("exit %d, stderr %q, want …%q", r.code, r.stderr, want)
	}
}

// Only Claude Code's settings hold these rules: another agent's claim
// doesn't read them.
func TestOnlyClaudeCodesClaimChecksTheAllowRules(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	os.Remove(filepath.Join(s.home, ".claude", "settings.json"))
	a := s.mcp(s.folder("ernie"))
	a.meta = modernMeta("opencode")
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost"})
	if r.IsError || !slices.Equal(r.warnings(), []string{notInstalled(s)}) {
		t.Fatalf("error %v, warnings %q", r.IsError, r.warnings())
	}
}

func TestClaimStartsTheBridgeAndClaims(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	r := s.tweak("s1", ernie, "claim", "https://ernie.localhost")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	// No extension has ever said hello: the claim says how to install it.
	if want := "claimed https://ernie.localhost/*\nSession token: " + s.token("s1") + "\n"; !strings.HasPrefix(r.stdout, want) || r.stderr != notInstalled(s)+"\n" {
		t.Fatalf("stdout %q, stderr %q, want stdout %q…", r.stdout, r.stderr, want)
	}
	f, ok := s.bridgeFile()
	if !ok || f.Port != s.port || f.Version != "dev" || f.PID == 0 {
		t.Fatalf("bridge.json %+v", f)
	}

	r = s.tweak("s1", ernie, "claims")
	want := fmt.Sprintf("https://ernie.localhost/*  session %s in %s\n", s.token("s1"), ernie)
	if r.code != 0 || r.stdout != want {
		t.Fatalf("claims: %d %q, want %q", r.code, r.stdout, want)
	}
}

func TestClaimRejectsAnAgentSessionID(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	a := s.mcp(s.folder("ernie"))
	r := a.call("claim", map[string]any{"url": "https://ernie.localhost", "session": "ses_agent"})
	if !r.IsError || !strings.Contains(r.text(), "invalid session token") {
		t.Fatalf("error %v, text %q", r.IsError, r.text())
	}
	if r := a.call("claims", map[string]any{}); r.IsError || r.text() != "no claims\n" {
		t.Fatalf("error %v, claims %q", r.IsError, r.text())
	}
}

func TestAnOverlappingClaimIsRefusedWithItsHolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie, ernie2 := s.folder("ernie"), s.folder("ernie-2")
	if r := s.tweak("s1", ernie, "claim", "https://ernie.localhost/*"); r.code != 0 {
		t.Fatalf("first claim: %s", r.stderr)
	}
	r := s.tweak("s2", ernie2, "claim", "https://ernie.localhost/admin/*")
	want := "https://ernie.localhost/admin/* overlaps https://ernie.localhost/*, claimed by the session in ~/dev/ernie\n"
	if r.code != 1 || r.stderr != want || r.stdout != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q\nwant stderr %q", r.code, r.stdout, r.stderr, want)
	}
}

func TestReleaseOneOrAll(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")
	s.tweak("s1", ernie, "claim", "https://ernie.localhost/*")
	s.tweak("s1", ernie, "claim", "http://localhost:3000")

	// Claude Code is told its watcher stops by itself once nothing's left.
	const stops = "Once the session has no claims left, its watcher exits by itself.\n"
	r := s.tweak("s1", ernie, "release", "http://localhost:3000/*")
	if r.code != 0 || r.stdout != "released http://localhost:3000/*\n"+stops {
		t.Fatalf("release one: %d %q %q", r.code, r.stdout, r.stderr)
	}
	r = s.tweak("s1", ernie, "release")
	if r.code != 0 || r.stdout != "released https://ernie.localhost/*\n"+stops {
		t.Fatalf("release all: %d %q %q", r.code, r.stdout, r.stderr)
	}
	r = s.tweak("s1", ernie, "release")
	if r.code != 0 || r.stdout != "no claims to release\n" {
		t.Fatalf("release none: %d %q %q", r.code, r.stdout, r.stderr)
	}
	if r := s.tweak("s1", ernie, "claims"); r.stdout != "no claims\n" {
		t.Fatalf("claims %q", r.stdout)
	}
}

func TestAnyCommandStartsTheBridge(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	r := s.tweak("", s.folder("x"), "claims")
	if r.code != 0 || r.stdout != "no claims\n" {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
	if _, ok := s.bridgeFile(); !ok {
		t.Fatal("no bridge started")
	}
}

func TestTwoCommandsStartingAtOnceShareOneBridge(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	var wg sync.WaitGroup
	results := make([]result, 3)
	for i := range results {
		wg.Go(func() { results[i] = s.tweak("", s.folder("x"), "claims") })
	}
	wg.Wait()
	for _, r := range results {
		if r.code != 0 || r.stdout != "no claims\n" {
			t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
		}
	}
}

func TestPortInUseByAnotherProgram(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	r := s.tweak("s1", s.folder("ernie"), "claim", "https://ernie.localhost/*")
	want := fmt.Sprintf("port %d is in use by another program: set NIPTUCK_PORT\n", s.port)
	if r.code != 1 || r.stderr != want {
		t.Fatalf("exit %d, stderr %q, want %q", r.code, r.stderr, want)
	}
}

func TestABadPatternSaysWhy(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	r := s.tweak("s1", s.folder("ernie"), "claim", "ernie.localhost")
	if r.code != 1 || !strings.Contains(r.stderr, "https://ernie.localhost/*") {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
}

// claims is GET /claims from the sandbox's bridge, asked as no session (so
// it checks no one in): each held claim's pattern and its session's last
// check-in.
func (s *sandbox) claims() map[string]string {
	s.t.Helper()
	r, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/claims", s.port), nil)
	r.Header.Set("x-niptuck", "1")
	r.Header.Set("x-niptuck-protocol", fmt.Sprint(version.Protocol))
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		s.t.Fatalf("GET /claims: %v", err)
	}
	defer resp.Body.Close()
	var out struct {
		Claims []struct {
			Pattern string
			Session struct{ LastCheckIn string }
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		s.t.Fatalf("GET /claims: %v", err)
	}
	m := map[string]string{}
	for _, c := range out.Claims {
		m[c.Pattern] = c.Session.LastCheckIn
	}
	return m
}

// until polls cond every 20 ms, for up to 10 seconds.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

// polling starts the session's watcher, whose session holds pattern, and
// waits for its long-poll: the inbox request checks the session in.
func (s *sandbox) polling(session, folder, pattern string) *watcher {
	s.t.Helper()
	before := s.claims()[pattern]
	w := s.watch(session, folder)
	until(s.t, "the watcher's long-poll", func() bool { return s.claims()[pattern] != before })
	return w
}

func TestDevelopmentBuildRefusesTheLiveStateFolder(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	cmd := exec.Command(tweakBin, "claims")
	// Our own port, but the default state folder (under a fake HOME).
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + s.home, "NIPTUCK_BIN=" + tweakBin, fmt.Sprintf("NIPTUCK_PORT=%d", s.port)}
	forks.RLock()
	out, err := cmd.CombinedOutput()
	forks.RUnlock()
	if err == nil || !strings.Contains(string(out), "NIPTUCK_BIN is set") || !strings.Contains(string(out), "NIPTUCK_STATE_DIR") {
		t.Fatalf("err %v, output %q", err, out)
	}
	if _, err := os.Stat(filepath.Join(s.home, ".local")); err == nil {
		t.Fatal("the default state folder was touched")
	}
}
