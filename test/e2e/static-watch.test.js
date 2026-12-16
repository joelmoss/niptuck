// The static fixture's round trips again, with the session woken by
// niptuck watch (Claude Code's route) instead of the tweaks event: each
// round trip runs both ways (ADR 0004). A file of its own, as node --test
// runs files in parallel but a file's describes one after another.
import { loadFixture, onWatchRoute } from "./harness/index.js";

const fixture = loadFixture("static");

onWatchRoute("static", fixture, fixture.cases, { conversations: true });
