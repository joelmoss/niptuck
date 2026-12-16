// The rails fixture's round trips again, with the session woken by niptuck
// watch (Claude Code's route) instead of the tweaks event: each round trip
// runs both ways (ADR 0004). A file of its own, as node --test runs files
// in parallel but a file's describes one after another.
import { loadFixture, onWatchRoute } from "./harness/index.js";

const fixture = loadFixture("rails");
const off = { ...fixture, env: { ...fixture.env, ANNOTATE_VIEWS: "0" } };

onWatchRoute("rails, annotations on", fixture, fixture.cases.filter((c) => c.annotations !== false));
onWatchRoute("rails, annotations off", off, off.cases.filter((c) => c.annotations === false));
