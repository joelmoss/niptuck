// Package cli is the niptuck command line: `niptuck mcp`, the MCP server
// agents drive Niptuck through (ADR 0004), the watcher, the agents' hooks,
// and `niptuck bridge`, which runs the bridge itself.
package cli

import (
	stdctx "context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/joelmoss/niptuck/internal/config"
	"github.com/joelmoss/niptuck/internal/version"
)

// Env is what a command reads from its surroundings.
type Env struct {
	Getenv func(string) string
	Home   string
	Dir    string // working folder: the session's project
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// OSEnv is the process's own environment.
func OSEnv() Env {
	home, _ := os.UserHomeDir()
	dir, _ := os.Getwd()
	return Env{Getenv: os.Getenv, Home: home, Dir: dir, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
}

// Run runs one command and returns the exit code: 0, 1 when the command
// failed (one line on stderr saying what to do), 2 for a usage error.
func Run(args []string, env Env) int {
	if len(args) == 0 {
		usage(env.Stderr)
		return 2
	}
	// The session comes only from --session: a token (ADR 0004). Agents
	// run their tools through niptuck mcp, and only the hooks read an
	// agent's own session ID, from their input.
	rest, session := sessionFlag(args[1:])
	cmd := args[0]
	if cmd == "hook" {
		return runHook(rest, env)
	}
	commands := map[string]func(*context, []string) error{
		"bridge":  runBridge,
		"claims":  listClaims,
		"watch":   watch,
		"mcp":     runMCP,
		"version": showVersion,
	}
	f, ok := commands[cmd]
	if !ok {
		fmt.Fprintf(env.Stderr, "unknown command %q: run niptuck with no arguments to list commands\n", cmd)
		return 2
	}
	cfg, err := config.Resolve(env.Getenv, env.Home)
	if err != nil {
		fmt.Fprintln(env.Stderr, err)
		return 1
	}
	err = f(&context{Env: env, cfg: cfg, session: session}, rest)
	var u usageError
	switch {
	case errors.As(err, &u):
		fmt.Fprintln(env.Stderr, err)
		return 2
	case err != nil:
		fmt.Fprintln(env.Stderr, err)
		return 1
	}
	return 0
}

type context struct {
	Env
	cfg     config.Config
	session string
	warned  map[string]bool
	// handedOver is whether this command has tried a handover (handover.go).
	handedOver bool

	// Test seams for niptuck watch's backoff: nil is the real clock and
	// startBridge.
	sleep func(time.Duration)
	now   func() time.Time
	start func() (int, error)
}

func (c *context) wait(d time.Duration) {
	if c.sleep != nil {
		c.sleep(d)
		return
	}
	time.Sleep(d)
}

// waitFor is wait, cut short when ctx is done.
func (c *context) waitFor(ctx stdctx.Context, d time.Duration) {
	if c.sleep != nil {
		c.sleep(d)
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}

func (c *context) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// warn prints one of the bridge's warnings (no watcher running, a claim
// lost) on stderr, once per command.
func (c *context) warn(line string) {
	if c.warned == nil {
		c.warned = map[string]bool{}
	}
	if !c.warned[line] {
		c.warned[line] = true
		fmt.Fprintln(c.Stderr, line)
	}
}

type usageError string

func (u usageError) Error() string { return string(u) }

var errNoSession = errors.New("no session: pass --session with the token the claim tool returned")

// sessionFlag takes --session <id> or --session=<id> from anywhere in args.
func sessionFlag(args []string) (rest []string, session string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--session" && i+1 < len(args):
			session = args[i+1]
			i++
		case strings.HasPrefix(a, "--session="):
			session = strings.TrimPrefix(a, "--session=")
		default:
			rest = append(rest, a)
		}
	}
	return rest, session
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: niptuck <command>

commands:
  mcp                         the MCP server agents drive Niptuck through: claim pages, then work on their tweaks
  watch --session <token>     print one line per new tweak, reply, tweak sent again, undo conflict, claim released, restored or lost, or the extension connecting (for an agent without MCP Events, such as Claude Code's Monitor)
  claims                      list every claim and its session
  version                     print the binary and protocol versions
  hook <name>                 run an agent hook: pre-edit, claimed or session-end
  bridge                      run the bridge (started by the other commands as needed)
`)
}

// showVersion prints the binary's version and protocol, then the running
// bridge's version and the connected extension's, asking the bridge on
// bridge.json's port or the configured one. It never starts a bridge.
func showVersion(c *context, args []string) error {
	if len(args) != 0 {
		return usageError("usage: niptuck version")
	}
	fmt.Fprintf(c.Stdout, "binary %s\nprotocol %d\n", version.Version, version.Protocol)
	_, info, ok := c.find()
	switch {
	case !ok:
		fmt.Fprintln(c.Stdout, "bridge not running")
	case info.Protocol != version.Protocol:
		fmt.Fprintf(c.Stdout, "bridge %s (protocol %d)\n", info.Version, info.Protocol)
	default:
		fmt.Fprintf(c.Stdout, "bridge %s\n", info.Version)
	}
	if info.Extension == "" {
		fmt.Fprintln(c.Stdout, "extension not connected")
	} else {
		fmt.Fprintf(c.Stdout, "extension %s\n", info.Extension)
	}
	return nil
}
