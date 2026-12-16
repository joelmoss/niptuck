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

func (s *mcpServer) stream(id json.RawMessage, params json.RawMessage) {
	var p struct {
		Name      string `json:"name"`
		Arguments struct {
			Session string `json:"session"`
		} `json:"arguments"`
		Cursor      *string `json:"cursor"`
		HeartbeatMs *int64  `json:"heartbeatMs"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		s.fail(id, rpcInvalidParams, "InvalidParams", map[string]string{"reason": err.Error()})
		return
	}
	if p.Name != "tweaks" {
		s.fail(id, rpcNotFound, "NotFound", map[string]string{"kind": "event"})
		return
	}
	token := p.Arguments.Session
	if token == "" {
		s.fail(id, rpcInvalidParams, "InvalidParams", map[string]string{"reason": "session is required: the token claim returned"})
		return
	}
	after := int64(-1)
	if p.Cursor != nil {
		n, err := strconv.ParseInt(*p.Cursor, 10, 64)
		if err != nil || n < 0 {
			s.fail(id, rpcInvalidParams, "InvalidParams", map[string]string{"reason": "cursor isn't one this server gave"})
			return
		}
		after = n
	}
	heartbeat := heartbeatDefault
	if p.HeartbeatMs != nil {
		heartbeat = min(max(time.Duration(*p.HeartbeatMs)*time.Millisecond, heartbeatMin), heartbeatMax)
	}
	cl := s.clientOf(params)
	c, _, _ := s.command(token)
	if !s.holdsClaims(c, token) {
		s.fail(id, rpcForbidden, "Forbidden", map[string]string{"reason": "this session has no claims: claim pages first"})
		return
	}

	ctx, cancel := stdctx.WithCancel(stdctx.Background())
	defer cancel()
	s.streams.Store(string(id), func() { cancel() })
	defer s.streams.Delete(string(id))
	meta := map[string]any{subscriptionID: id}

	// mu guards what the heartbeat reads: the cursor, and when the stream
	// last sent anything.
	var mu sync.Mutex
	var cursor *string
	if after >= 0 {
		v := strconv.FormatInt(after, 10)
		cursor = &v
	}
	last := time.Now()
	notify := func(method string, params map[string]any) {
		params["_meta"] = meta
		s.notify(method, params)
		last = time.Now()
	}
	mu.Lock()
	notify("notifications/events/active", map[string]any{"cursor": cursor, "truncated": false, "heartbeatMs": heartbeat.Milliseconds()})
	mu.Unlock()

	go func() {
		t := time.NewTicker(heartbeat / 4)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				mu.Lock()
				if time.Since(last) >= heartbeat {
					notify("notifications/events/heartbeat", map[string]any{"cursor": cursor})
				}
				mu.Unlock()
			}
		}
	}()

	event := func(seq, tweak int64, text string) {
		mu.Lock()
		defer mu.Unlock()
		v := strconv.FormatInt(seq, 10)
		cursor = &v
		data := map[string]any{"line": text}
		if tweak > 0 {
			data["number"] = tweak
		}
		notify("notifications/events/event", map[string]any{
			"eventId":   fmt.Sprintf("niptuck-%d", seq),
			"name":      "tweaks",
			"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"data":      data,
			"cursor":    cursor,
		})
	}
	end, err := c.follow(ctx, after, func(l inboxLine) { event(l.Seq, l.Tweak, l.Text) }, func(seq int64) {
		mu.Lock()
		defer mu.Unlock()
		v := strconv.FormatInt(seq, 10)
		cursor = &v
	})
	if ctx.Err() != nil {
		return // cancelled: no result, as a stdio client expects
	}
	cancel() // stop the heartbeat before the last notifications
	terminated := func(code int, message, reason string) {
		mu.Lock()
		defer mu.Unlock()
		notify("notifications/events/terminated", map[string]any{"error": map[string]any{"code": code, "message": message, "data": map[string]string{"reason": reason}}})
	}
	switch {
	case end.updated:
		mu.Lock()
		at := cursor
		mu.Unlock()
		// No sequence of its own: an ID that changes with what it follows.
		line := bridgeUpdated(cl.kind().name, end.patterns)
		mu.Lock()
		notify("notifications/events/event", map[string]any{
			"eventId": "niptuck-updated", "name": "tweaks", "timestamp": time.Now().UTC().Format(time.RFC3339Nano),
			"data": map[string]any{"line": line}, "cursor": at,
		})
		mu.Unlock()
		terminated(rpcUnsupported, "Unsupported", line)
	case err != nil:
		terminated(rpcForbidden, "Forbidden", err.Error())
	default:
		terminated(rpcForbidden, "Forbidden", "this session has no claims left")
	}
	s.result(id, map[string]any{"_meta": meta})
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
