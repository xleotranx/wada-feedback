.PHONY: dev build test seed clean check tear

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

# Run backend and frontend test suites.
test:
	mkdir -p web/dist && touch web/dist/.gitkeep
	go test -race ./...
	cd web && npm run typecheck && npm test
	./deploy/provision_test.sh

check: test

# Model tests drive a real server through its HTTP API; needs Bun and
# `npm install` in test/tear. See test/tear/README.md.
tear:
	cd test/tear && npx tear test --runs 50

# Seed demo posts into DATABASE_PATH (default: feedback.db) if empty.
seed:
	go run ./cmd/server seed

clean:
	rm -rf bin web/dist
