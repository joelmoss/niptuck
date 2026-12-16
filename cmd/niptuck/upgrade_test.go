package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joelmoss/niptuck/internal/pattern"
	"github.com/joelmoss/niptuck/internal/store"
)

// Upgrading to session tokens (ADR 0004): a state folder an older Niptuck
// left, with a Claude Code session (keyed by its own session ID) holding a
// claim and a tweak it had been sent. The store's upgrade marks such a
// session for ending; the new bridge ends it as it starts. Its claim goes,
// and its tweak goes back to sent and reaches the next session to claim
// the page, as new.
func TestUpgradingReleasesClaimsFromBeforeTokens(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	ernie := s.folder("ernie")

	os.MkdirAll(s.state, 0o700)
	st, err := store.Open(filepath.Join(s.state, "tweak.db"), "1.0.1")
	if err != nil {
		t.Fatal(err)
	}
	const old = "3f0c1d2e-9a8b-4c7d-8e6f-5a4b3c2d1e0f"
	st.RegisterSession(store.Session{ID: old, Agent: "claude-code", Folder: ernie})
	p, _ := pattern.Parse("https://ernie.localhost/*")
	if _, err := st.Claim(old, p); err != nil {
		t.Fatal(err)
	}
	tw, err := st.CreateTweak(store.NewTweak{
		URL: "https://ernie.localhost/", Request: "make it green",
		Targets: json.RawMessage(`{"elements":[{"label":"button.save","text":"Save","selector":"#save"}]}`),
		Anchor:  json.RawMessage(`{"x":0.5,"y":0.5}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	in, _ := st.Inbox(old, -1)
	st.Inbox(old, in.Seq) // its watcher printed it: delivered
	st.Close()
	// What the upgrade does to every session that was there before it.
	raw, err := sql.Open("sqlite", filepath.Join(s.state, "tweak.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO ending (session) VALUES (?)`, old); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	if r := s.tweak("", ernie, "claims"); r.code != 0 || r.stdout != "no claims\n" {
		t.Fatalf("claims after the upgrade: %d %q %q", r.code, r.stdout, r.stderr)
	}
	s.tweak("s2", ernie, "claim", "https://ernie.localhost/*")
	w := s.watch("s2", ernie)
	if got := w.line(); !strings.HasPrefix(got, "tweak 1 new: make it green") {
		t.Fatalf("the next session's first line %q, want tweak %d new", got, tw.Number)
	}
}
