# Builds the web viewer, then the single `todo` binary that embeds it.
# Uncommitted builds get a timestamp, so each one replaces the running server.
GIT_SHA := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
GIT_DIRTY := $(shell git diff --quiet HEAD 2>/dev/null || echo .dirty.$$(date +%s))
VERSION ?= 0.2.0-dev+$(GIT_SHA)$(GIT_DIRTY)
PG_PLATFORM := $(shell go env GOOS)-$(if $(filter darwin,$(shell go env GOOS)),universal,$(shell go env GOARCH))
LDFLAGS := -X main.version=$(VERSION)

.PHONY: build web postgres test install dev-web clean mac-app

build: web postgres
	go build -ldflags "$(LDFLAGS)" -o todo ./cmd/todo

web:
	cd apps/viewer && npm ci --no-audit --no-fund && npm run build

# The Postgres that `todo` runs for the local list, in build/postgres/.
# Downloads it once (15-70 MB).
postgres:
	go run ./internal/tools/fetchpg

test: postgres
	go test ./...

# Installs to ~/.local/bin. A running local server of another version is
# replaced automatically the next time an agent or `todo open` connects.
install: build
	mkdir -p $(HOME)/.local/bin
	# Copy then rename: overwriting a binary in place makes macOS kill it.
	cp todo $(HOME)/.local/bin/.todo.new && mv -f $(HOME)/.local/bin/.todo.new $(HOME)/.local/bin/todo
	mkdir -p $(HOME)/.local/lib/todo-for-ai
	rm -rf $(HOME)/.local/lib/todo-for-ai/postgres
	cp -R build/postgres/$(PG_PLATFORM) $(HOME)/.local/lib/todo-for-ai/postgres

# The Mac app, ad-hoc signed, in dist/. See scripts/build-mac-app.sh.
mac-app:
	scripts/build-mac-app.sh

# UI development with instant reload; proxies /api to the local server.
dev-web:
	cd apps/viewer && npm run dev

clean:
	rm -rf todo internal/webui/static/app
