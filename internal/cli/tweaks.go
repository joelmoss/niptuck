package cli

import (
	stdctx "context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/joelmoss/niptuck/internal/version"
)

// What a session does on tweaks: watch (for an agent without MCP Events,
// such as Claude Code's Monitor), and the MCP tools' commands (mcptools.go):
// work, plan, ask, done, decline and queue, and undo and undone after an
// undo conflict. See docs/design.md and ADR 0004.

// inboxTimeout outlasts the bridge's long-poll hold.
const inboxTimeout = 60 * time.Second

// ackTimeout bounds an acknowledgement watch sends between lines, and the
// one before it exits.
const ackTimeout = 5 * time.Second

// linePace is the least time between two lines watch prints: outside
// Monitor's 200 ms batching window, which lost and cut lines in a burst
// (docs/design.md, "No lost tweaks").
const linePace = 250 * time.Millisecond

// watchBackoff is how long watch waits before asking again after the bridge
// didn't answer, or failed: 1, 2, 5 seconds, then every 10.
var watchBackoff = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second}

// watchStartAfter is how long watch goes without an answer before it starts
// the bridge itself: longer than a handover takes, so it doesn't race the
// newer bridge for the port.
const watchStartAfter = 10 * time.Second

var errWatchNoClaims = errors.New("this session has no claims: call claim first, then listen again")

// inboxLine is one line of a session's inbox: its sequence (where to ask
// after next), the tweak it is about (0: none) and its text.
type inboxLine struct {
	Seq   int64
	Tweak int64
	Text  string
}

type inboxBatch struct {
	Seq    int64
	Claims int
	Lines  []inboxLine
}

// Keep empty polls inside the server. Renew the tool call before Codex's
// 420-second timeout, leaving room for a final inbox request (up to 60s).
const codexRenewAfter = 5 * time.Minute

// Only the next call acknowledges the returned lines: an interrupted wait loses none.
func (c *context) waitBatch(ctx stdctx.Context, after *int64) error {
	renew := c.clock().Add(codexRenewAfter)
	cl, err := c.connect()
	if err != nil {
		return err
	}
	cl.ctx = ctx
	for {
		path := "/inbox"
		if after != nil {
			path += "?after=" + strconv.FormatInt(*after, 10)
		}
		var in inboxBatch
		if err := cl.callWithin(inboxTimeout, "GET", path, nil, &in); err != nil {
			return err
		}
		if len(in.Lines) == 0 && in.Claims > 0 && c.clock().Before(renew) {
			after = &in.Seq
			continue
		}
		fmt.Fprintf(c.Stdout, "cursor: %d\n", in.Seq)
		for _, line := range in.Lines {
			fmt.Fprintln(c.Stdout, line.Text)
		}
		if in.Claims == 0 {
			fmt.Fprintln(c.Stdout, "no claims left: stop listening")
		} else if len(in.Lines) == 0 {
			fmt.Fprintln(c.Stdout, "no events: call wait again with this cursor as after")
		}
		return nil
	}
}

// followEnd is how following a session's inbox ended without an error.
type followEnd struct {
	// updated is set when a newer bridge refused this protocol: its plugin
	// is too old. patterns are the session's claims, to claim again.
	updated  bool
	patterns []string
}

// follow long-polls the session's inbox from after (-1: where the last
// watcher left off), calling emit for each line and acknowledging it as
// soon as emit returns (asking for what comes after it), so the bridge
// hands out again only what wasn't emitted. at gets the cursor after each
// read, for heartbeats. The long-poll is the session's watcher. It ends
// after the lines of a read that leaves the session no claims, when a newer
// bridge refuses its protocol, or when ctx is done (ctx.Err()); a session
// with no claims to start with is errWatchNoClaims.
//
// A bridge that doesn't answer, or fails, is asked again with backoff; after
// watchStartAfter without an answer, follow starts one itself, saying
// nothing about it (docs/design.md, "When the bridge or extension is down").
// Only a refusal (such as another protocol) or a bridge that can't be
// started ends it otherwise.
func (c *context) follow(ctx stdctx.Context, after int64, emit func(inboxLine), at func(int64)) (followEnd, error) {
	first, attempt := true, 0
	var down time.Time // since when no bridge has answered; zero while one does
	startAfter := c.knob("NIPTUCK_TEST_WATCH_START_AFTER", watchStartAfter)
	retry := func() {
		d := watchBackoff[min(attempt, len(watchBackoff)-1)]
		attempt++
		// Try again just as the wait for a start runs out, not after it.
		if !down.IsZero() {
			if left := down.Add(startAfter).Sub(c.clock()); left > 0 && left < d {
				d = left
			}
		}
		c.waitFor(ctx, d)
	}
	for {
		if err := ctx.Err(); err != nil {
			return followEnd{}, err
		}
		cl, err := c.running()
		if err != nil {
			return followEnd{}, err // a handover that failed both ways
		}
		if cl == nil {
			if down.IsZero() {
				down = c.clock()
			}
			if c.clock().Sub(down) < startAfter {
				retry()
				continue
			}
			if cl, err = c.started(); err != nil {
				return followEnd{}, err
			}
			down = time.Time{}
		}
		cl.ctx = ctx
		path := "/inbox"
		if after >= 0 {
			path += "?after=" + strconv.FormatInt(after, 10)
		}
		var in inboxBatch
		err = cl.callWithin(inboxTimeout, "GET", path, nil, &in)
		var refused *refusal
		switch {
		case ctx.Err() != nil:
			return followEnd{}, ctx.Err()
		case errors.As(err, &refused) && refused.updated():
			return followEnd{updated: true, patterns: refused.patterns}, nil
		case errors.As(err, &refused) && refused.status < 500:
			return followEnd{}, err
		case errors.As(err, &refused):
			// It answered, so it's running: no start, only a wait.
			retry()
			continue
		case err != nil:
			if down.IsZero() {
				down = c.clock()
			}
			retry()
			continue
		}
		attempt, down = 0, time.Time{}
		// A fresh read holds no old releases, so lines here are this watcher's.
		if first && in.Claims == 0 && len(in.Lines) == 0 {
			return followEnd{}, errWatchNoClaims
		}
		first = false
		for i, l := range in.Lines {
			emit(l)
			if i < len(in.Lines)-1 {
				// Acknowledge this one now: the rest are already here, so the
				// bridge answers at once. A failed ack only means a repeat; the
				// next poll acknowledges it with the rest.
				cl.callWithin(ackTimeout, "GET", "/inbox?after="+strconv.FormatInt(l.Seq, 10), nil, nil)
			}
		}
		// Asking after in.Seq next acknowledges the last line.
		after = in.Seq
		if at != nil {
			at(after)
		}
		if in.Claims == 0 {
			// No next poll: acknowledge now, or the next watcher emits them
			// again. The bridge acknowledges before it would hold the request,
			// so a short wait is enough; a failed ack only means a repeat.
			if len(in.Lines) > 0 {
				cl.callWithin(ackTimeout, "GET", "/inbox?after="+strconv.FormatInt(after, 10), nil, nil)
			}
			return followEnd{}, nil
		}
	}
}

// watch prints the session's inbox, one line per event, at most one every
// linePace: for an agent without MCP Events, such as Claude Code's Monitor.
// It exits at once for a session with no claims, and after "claim released"
// once none are left.
func watch(c *context, args []string) error {
	// --agent names the agent whose step a bridge updated line gives:
	// claude-code (the Monitor's, and the default) or other.
	agent := "claude-code"
	if len(args) == 2 && args[0] == "--agent" {
		agent, args = args[1], nil
	}
	if len(args) != 0 {
		return usageError("usage: niptuck watch --session <token> [--agent claude-code|other]")
	}
	if c.session == "" {
		return errNoSession
	}
	var printed time.Time // when the last line went out
	end, err := c.follow(stdctx.Background(), -1, func(l inboxLine) {
		time.Sleep(time.Until(printed.Add(linePace)))
		fmt.Fprintln(c.Stdout, l.Text)
		printed = time.Now()
	}, nil)
	if err == nil && end.updated {
		fmt.Fprintln(c.Stdout, bridgeUpdated(agent, end.patterns))
	}
	return err
}

// updated reports whether this refusal is a newer bridge's, for this
// watcher's protocol: its plugin is too old (docs/design.md, "Older
// clients"). An older bridge's, after a failed handover, is not.
func (r *refusal) updated() bool {
	return r.code == "protocol" && !version.Older(r.version, version.Version)
}

// bridgeUpdated is the last line when a newer bridge refuses this
// protocol, naming the agent's step to update Niptuck and what to claim
// again afterwards. The claims stay meanwhile.
func bridgeUpdated(agent string, patterns []string) string {
	command := "/niptuck "
	if agent == "codex" {
		command = "$niptuck:niptuck "
	}
	again := command + "<url>"
	if len(patterns) > 0 {
		again = command + strings.Join(patterns, " and "+command)
	}
	return "bridge updated: " + agentNamed(agent).updateStep + ", then " + again + " again"
}

// tweakArg reads a tweak number.
func tweakArg(s, usage string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, usageError(usage)
	}
	return n, nil
}

// work prints the brief and sets working.
func work(c *context, args []string) error {
	const usage = "work needs number: the tweak's number, 1 or more"
	if len(args) != 1 {
		return usageError(usage)
	}
	n, err := tweakArg(args[0], usage)
	if err != nil {
		return err
	}
	if c.session == "" {
		return errNoSession
	}
	cl, err := c.connect()
	if err != nil {
		return err
	}
	brief, err := cl.text("POST", fmt.Sprintf("/tweaks/%d/work", n))
	if err != nil {
		return err
	}
	_, err = io.WriteString(c.Stdout, brief)
	return err
}

// The status commands the agent finishes a step with: one tweak and the agent's
// message, sent as POST /tweaks/:n/status. Each prints "tweak <n>: <status>".
var (
	done    = withMessage("done", "done", "one sentence on what you changed")
	ask     = withMessage("ask", "question", "your question")
	decline = withMessage("decline", "declined", "why not")
)

func withMessage(name, status, what string) func(*context, []string) error {
	usage := fmt.Sprintf("%s needs number and message: %s", name, what)
	return func(c *context, args []string) error {
		if len(args) != 2 {
			return usageError(usage)
		}
		n, err := tweakArg(args[0], usage)
		if err != nil {
			return err
		}
		msg := args[1]
		cl, err := c.client()
		if err != nil {
			return err
		}
		return c.setStatus(cl, n, map[string]string{"status": status, "message": msg})
	}
}

// queue sets queued on one or more tweaks, one line each. A refused one
// doesn't stop the rest: the refusals are returned together, one line each
// on stderr, and the exit is 1.
func queue(c *context, args []string) error {
	const usage = "queue needs numbers: the tweaks' numbers, each 1 or more"
	if len(args) == 0 {
		return usageError(usage)
	}
	var numbers []int64
	for _, a := range args {
		n, err := tweakArg(a, usage)
		if err != nil {
			return err
		}
		numbers = append(numbers, n)
	}
	cl, err := c.client()
	if err != nil {
		return err
	}
	var refusals []error
	for _, n := range numbers {
		if err := c.setStatus(cl, n, map[string]string{"status": "queued"}); err != nil {
			var refused *refusal
			if !errors.As(err, &refused) {
				return err // the bridge is gone: the rest would fail the same way
			}
			refusals = append(refusals, err)
		}
	}
	return errors.Join(refusals...)
}

// plan posts the agent's optional plan on a tweak it's working on.
func plan(c *context, args []string) error {
	const usage = "plan needs number and message: a short plan naming the file you're changing"
	if len(args) != 2 {
		return usageError(usage)
	}
	n, err := tweakArg(args[0], usage)
	if err != nil {
		return err
	}
	msg := args[1]
	cl, err := c.client()
	if err != nil {
		return err
	}
	if err := cl.call("POST", fmt.Sprintf("/tweaks/%d/entries", n), map[string]string{"kind": "plan", "text": msg}, nil); err != nil {
		return err
	}
	fmt.Fprintf(c.Stdout, "tweak %d: plan posted\n", n)
	return nil
}

// client is the session's connection to the bridge.
func (c *context) client() (*client, error) {
	if c.session == "" {
		return nil, errNoSession
	}
	return c.connect()
}

func (c *context) setStatus(cl *client, n int64, body map[string]string) error {
	return c.post(cl, fmt.Sprintf("/tweaks/%d/status", n), body)
}

// post sends a status change and prints its confirmation line: the status,
// or what became of an undo asked of the tweak.
func (c *context) post(cl *client, path string, body map[string]string) error {
	var out struct {
		Number int64
		Status string
		Undo   string
	}
	if err := cl.call("POST", path, body, &out); err != nil {
		return err
	}
	switch {
	case out.Undo == "declined":
		fmt.Fprintf(c.Stdout, "tweak %d: undo declined, change kept\n", out.Number)
	case out.Undo == "undone":
		fmt.Fprintf(c.Stdout, "tweak %d: undone\n", out.Number)
	case out.Status == "withdrawn": // the developer took it back: the agent's last word kept the change
		fmt.Fprintf(c.Stdout, "tweak %d: withdrawn, change kept for Undo\n", out.Number)
	default:
		fmt.Fprintf(c.Stdout, "tweak %d: %s\n", out.Number, out.Status)
	}
	return nil
}

// undo prints the change to reverse by hand after an undo conflict. It
// starts no capture and changes no status.
func undo(c *context, args []string) error {
	const usage = "undo needs number: the tweak's number, 1 or more"
	if len(args) != 1 {
		return usageError(usage)
	}
	n, err := tweakArg(args[0], usage)
	if err != nil {
		return err
	}
	cl, err := c.client()
	if err != nil {
		return err
	}
	text, err := cl.text("GET", fmt.Sprintf("/tweaks/%d/undo", n))
	if err != nil {
		return err
	}
	_, err = io.WriteString(c.Stdout, text)
	return err
}

// undone reports a conflicting undo reversed by hand.
func undone(c *context, args []string) error {
	const usage = "undone needs number and message: what you did"
	if len(args) != 2 {
		return usageError(usage)
	}
	n, err := tweakArg(args[0], usage)
	if err != nil {
		return err
	}
	msg := args[1]
	cl, err := c.client()
	if err != nil {
		return err
	}
	return c.post(cl, fmt.Sprintf("/tweaks/%d/undone", n), map[string]string{"message": msg})
}
