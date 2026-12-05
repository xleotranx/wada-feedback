.PHONY: dev build test gen seed clean check check-gen

# Run the Go API on :8080 and the Vite dev server on :5173 (proxies /api → :8080).
dev:
	@trap 'kill 0' INT TERM; \
		(go run ./cmd/server) & \
		(cd web && npm run dev) & \
		wait

# Build the SPA into web/dist, then embed it into one static Go binary.
build:
	cd web && npm run build
	touch web/dist/.gitkeep
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/feedback ./cmd/server

# Regenerate sqlc queries (uses isolated tools/go.mod to keep root go.mod lean).
gen:
	go tool -modfile=tools/go.mod sqlc generate

# Run backend and frontend test suites.
test:
	mkdir -p web/dist && touch web/dist/.gitkeep
	go test -race ./...
	cd web && npm run typecheck && npm test
	./deploy/provision_test.sh

# Regenerate sqlc and fail if the committed output is stale.
check-gen:
	$(MAKE) gen
	git diff --exit-code -- internal/store/db

# What CI runs: tests plus generated-code drift.
check: test check-gen

# Seed demo posts into DATABASE_PATH (default: feedback.db) if empty.
seed:
	go run ./cmd/server seed

clean:
	rm -rf bin web/dist
