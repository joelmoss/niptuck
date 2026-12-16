package cli

import (
	stdctx "context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/joelmoss/niptuck/internal/bridge"
)

// The tweaks event (ADR 0004): for an agent with MCP Events, each
// events/stream request is one session's watcher, pushing its lines as
// notifications on stdout. Its cursor is the inbox sequence, so a client
// that comes back with its cursor gets only what came after it; and an
// event reaching the client is acknowledged as niptuck watch's printed line
// is. A stream ends when the session has no claims left (its last line,
// claim released or claim lost, sent first), or after a bridge updated
// line when a newer bridge refuses this protocol.

// Heartbeat bounds: what the server grants, whatever the client asks for.
const (
	heartbeatDefault = 30 * time.Second
	heartbeatMin     = time.Second
	heartbeatMax     = 60 * time.Second
)

const (
	subscriptionID = "io.modelcontextprotocol/subscriptionId"
	rpcUnsupported = -32026
)

// streamRequest is an events/stream request's parameters, checked.
type streamRequest struct {
	token     string
	after     int64 // the inbox sequence to follow from; zero for a null cursor
	heartbeat time.Duration
}

// parseStream checks an events/stream request: the event type, the
// session's token, and the cursor, which is an inbox sequence. The
// heartbeat asked for is kept within the server's bounds.
func parseStream(params json.RawMessage) (streamRequest, int, string, any) {
	var p struct {
		Name      string `json:"name"`
		Arguments struct {
			Session string `json:"session"`
		} `json:"arguments"`
		Cursor      *string `json:"cursor"`
		HeartbeatMs *int64  `json:"heartbeatMs"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return streamRequest{}, rpcInvalidParams, "InvalidParams", map[string]string{"reason": err.Error()}
	}
	if p.Name != "tweaks" {
		return streamRequest{}, rpcNotFound, "NotFound", map[string]string{"kind": "event"}
	}
	// A null cursor requests replay from the beginning, even after a previous acknowledgement.
	r := streamRequest{token: p.Arguments.Session, heartbeat: heartbeatDefault}
	if r.token == "" {
		return r, rpcInvalidParams, "InvalidParams", map[string]string{"reason": "session is required: the token claim returned"}
	}
	if p.Cursor != nil {
		n, err := strconv.ParseInt(*p.Cursor, 10, 64)
		if err != nil || n < 0 {
			return r, rpcInvalidParams, "InvalidParams", map[string]string{"reason": "cursor isn't one this server gave"}
		}
		r.after = n
	}
	if p.HeartbeatMs != nil {
		r.heartbeat = min(max(time.Duration(*p.HeartbeatMs)*time.Millisecond, heartbeatMin), heartbeatMax)
	}
	return r, 0, "", nil
}

func (s *mcpServer) stream(ctx stdctx.Context, id json.RawMessage, params json.RawMessage) {
	r, code, message, data := parseStream(params)
	if code != 0 {
		s.fail(id, code, message, data)
		return
	}
	if !bridge.ValidToken(r.token) {
		s.fail(id, rpcForbidden, "Forbidden", map[string]string{"reason": "this session has no claims: claim pages first"})
		return
	}

	if ctx.Err() != nil {
		return
	}
	// Only the inbox can tell us whether a disconnected session still has final events.
	c, _, _ := s.command(r.token)
	sub := &subscription{s: s, meta: map[string]any{subscriptionID: id}}
	sub.at(r.after)
	sub.send("notifications/events/active", map[string]any{"truncated": false, "heartbeatMs": r.heartbeat.Milliseconds()}, true)
	beats, stop := stdctx.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { sub.heartbeats(beats, r.heartbeat) })
	end, err := c.follow(ctx, r.after, sub.event, sub.at)
	stop()
	wg.Wait()
	if ctx.Err() != nil {
		return // cancelled: no result, as a stdio client expects
	}
	sub.end(end, err, s.clientOf(params).kind().name)
	s.result(id, map[string]any{"_meta": sub.meta})
}

// subscription is one open stream's state, under mu: its cursor (the
// inbox sequence it has sent up to) and when it last sent anything, which
// the heartbeat reads.
type subscription struct {
	s      *mcpServer
	meta   map[string]any // its subscription ID, on every notification
	mu     sync.Mutex
	cursor string
	last   time.Time
}

// send sends one of the stream's notifications, with the cursor if
// withCursor.
func (sub *subscription) send(method string, params map[string]any, withCursor bool) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	sub.sendLocked(method, params, withCursor)
}

func (sub *subscription) sendLocked(method string, params map[string]any, withCursor bool) {
	if withCursor {
		params["cursor"] = sub.cursor
	}
	params["_meta"] = sub.meta
	sub.s.notify(method, params)
	sub.last = time.Now()
}

// at moves the cursor to seq.
func (sub *subscription) at(seq int64) {
	sub.mu.Lock()
	defer sub.mu.Unlock()
	sub.cursor = strconv.FormatInt(seq, 10)
}

// event pushes one of the session's lines, with its tweak's number when
// it is about one, and its sequence as the cursor.
func (sub *subscription) event(l inboxLine) {
	data := map[string]any{"line": l.Text}
	if l.Tweak > 0 {
		data["number"] = l.Tweak
	}
	// A heartbeat must never advertise a cursor before the client receives its event.
	sub.mu.Lock()
	defer sub.mu.Unlock()
	sub.cursor = strconv.FormatInt(l.Seq, 10)
	sub.sendLocked("notifications/events/event", map[string]any{
		"eventId":   fmt.Sprintf("niptuck-%d", l.Seq),
		"name":      "tweaks",
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"data":      data,
	}, true)
}

// heartbeats sends a heartbeat, carrying the cursor, whenever every passes
// with nothing sent, until ctx is done.
func (sub *subscription) heartbeats(ctx stdctx.Context, every time.Duration) {
	t := time.NewTicker(every / 4)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			sub.mu.Lock()
			if time.Since(sub.last) >= every {
				sub.sendLocked("notifications/events/heartbeat", map[string]any{}, true)
			}
			sub.mu.Unlock()
		}
	}
}

// end ends the stream as following the inbox ended: after a bridge updated
// line in agent's words, for a newer bridge (Unsupported); or Forbidden,
// once the session has no claims left (its last line already sent) or on
// a refusal.
func (sub *subscription) end(end followEnd, err error, agent string) {
	terminated := func(code int, message, reason string) {
		sub.send("notifications/events/terminated", map[string]any{"error": map[string]any{"code": code, "message": message, "data": map[string]string{"reason": reason}}}, false)
	}
	switch {
	case end.updated:
		// It has no sequence of its own, so a fixed ID.
		line := bridgeUpdated(agent, end.patterns)
		sub.send("notifications/events/event", map[string]any{
			"eventId": "niptuck-updated", "name": "tweaks", "timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"data": map[string]any{"line": line},
		}, true)
		terminated(rpcUnsupported, "Unsupported", line)
	case err != nil && !errors.Is(err, errWatchNoClaims):
		var refused *refusal
		if !errors.As(err, &refused) {
			terminated(-32603, "InternalError", err.Error())
			return
		}
		terminated(rpcForbidden, "Forbidden", err.Error())
	default:
		terminated(rpcForbidden, "Forbidden", "this session has no claims left")
	}
}
