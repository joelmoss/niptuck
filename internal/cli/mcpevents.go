package cli

import (
	stdctx "context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"
	"time"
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
	after     int64 // the inbox sequence to follow from; -1: where the last watcher left off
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
	r := streamRequest{token: p.Arguments.Session, after: -1, heartbeat: heartbeatDefault}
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

func (s *mcpServer) stream(id json.RawMessage, params json.RawMessage) {
	r, code, message, data := parseStream(params)
	if code != 0 {
		s.fail(id, code, message, data)
		return
	}
	c, _, _ := s.command(r.token)
	if !s.holdsClaims(c, r.token) {
		s.fail(id, rpcForbidden, "Forbidden", map[string]string{"reason": "this session has no claims: claim pages first"})
		return
	}

	ctx, cancel := stdctx.WithCancel(stdctx.Background())
	defer cancel()
	s.streams.Store(string(id), func() { cancel() })
	defer s.streams.Delete(string(id))

	sub := &subscription{s: s, meta: map[string]any{subscriptionID: id}}
	if r.after >= 0 {
		sub.at(r.after)
	}
	sub.send("notifications/events/active", map[string]any{"truncated": false, "heartbeatMs": r.heartbeat.Milliseconds()}, true)
	go sub.heartbeats(ctx, r.heartbeat)
	end, err := c.follow(ctx, r.after, sub.event, sub.at)
	if ctx.Err() != nil {
		return // cancelled: no result, as a stdio client expects
	}
	cancel() // stop the heartbeat before the last notifications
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
	cursor *string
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
	v := strconv.FormatInt(seq, 10)
	sub.cursor = &v
}

// event pushes one of the session's lines, with its tweak's number when
// it is about one, and its sequence as the cursor.
func (sub *subscription) event(l inboxLine) {
	sub.at(l.Seq)
	data := map[string]any{"line": l.Text}
	if l.Tweak > 0 {
		data["number"] = l.Tweak
	}
	sub.send("notifications/events/event", map[string]any{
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
	case err != nil:
		terminated(rpcForbidden, "Forbidden", err.Error())
	default:
		terminated(rpcForbidden, "Forbidden", "this session has no claims left")
	}
}

// holdsClaims reports whether the session holds a claim now: a stream for
// one that doesn't would end at once.
func (s *mcpServer) holdsClaims(c *context, token string) bool {
	bc, err := c.connect()
	if err != nil {
		return false
	}
	var out struct {
		Claims []struct {
			Session struct{ ID string }
		}
	}
	if bc.call("GET", "/claims", nil, &out) != nil {
		return false
	}
	for _, x := range out.Claims {
		if x.Session.ID == token {
			return true
		}
	}
	return false
}
