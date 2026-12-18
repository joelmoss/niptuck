# The plugin's version, from the launcher's VERSION= line (the release workflow keeps them in step).
VERSION := $(shell sed -n 's/^VERSION=//p' plugins/niptuck/bin/niptuck)
# NIPTUCK_STATE_DIR moves the state folder, as it does for the launcher and the binary.
STATE   := $(or $(NIPTUCK_STATE_DIR),$(HOME)/.local/state/niptuck)

.PHONY: build install demo

# The agent and fixture app `make demo` runs: AGENT=claude|omp, FIXTURE=a folder in fixtures/.
AGENT   ?= claude
FIXTURE ?= vite-react19

# A development build (version "dev") for NIPTUCK_BIN and the e2e suite.
build:
	go build -o dist/niptuck ./cmd/niptuck

# Your local build as your Niptuck: stamped with the plugin's version and put where the plugin's
# launcher looks before downloading, so every Claude Code session with the plugin runs it, on the
# usual port and state folder. A running bridge is stopped; the next niptuck command, or a watcher
# within about 10 seconds, starts this one. Releases are built by .github/workflows/release.yml.
install:
	@mkdir -p "$(STATE)/bin/$(VERSION)"
	go build -trimpath -ldflags "-X github.com/joelmoss/niptuck/internal/version.Version=$(VERSION)" \
		-o "$(STATE)/bin/$(VERSION)/.niptuck.make.download" ./cmd/niptuck
	@mv -f "$(STATE)/bin/$(VERSION)/.niptuck.make.download" "$(STATE)/bin/$(VERSION)/niptuck"
	@echo "installed niptuck $(VERSION) at $(STATE)/bin/$(VERSION)/niptuck"
	@port=$$(sed -n 's/.*"port": *\([0-9]*\).*/\1/p' "$(STATE)/bridge.json" 2>/dev/null); \
	if [ -n "$$port" ] && curl -fsS -m 5 -X POST -H 'x-niptuck: 1' "http://127.0.0.1:$$port/shutdown" >/dev/null 2>&1; then \
		echo "stopped the running bridge: the next niptuck command, or a watcher within about 10 seconds, starts the new one"; fi

# The development build with a real agent in a temporary copy of a fixture app, on its own bridge
# port (NIPTUCK_PORT, default 47402) and state folder, so it never touches the live bridge.
demo: build
	node scripts/demo.js $(AGENT) $(FIXTURE) -- $(ARGS)
