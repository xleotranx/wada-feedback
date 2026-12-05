# Stage 1: build the React SPA
FROM node:26-alpine AS web
WORKDIR /app/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: build the static Go binary with web/dist embedded (pure-Go SQLite, no CGO)
FROM golang:1.27-alpine AS go
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY web/embed.go ./web/embed.go
COPY --from=web /app/web/dist ./web/dist
# BuildKit: fresh named volumes inherit /data's owner; without this the nonroot image cannot write.
RUN mkdir -p /out/data && chown 65532:65532 /out/data
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /feedback ./cmd/server

# Stage 3: minimal runtime image — mount a volume at /data for feedback.db
FROM gcr.io/distroless/static-debian12:nonroot
ENV ADDR=":8080" \
    DATABASE_PATH="/data/feedback.db" \
    ENV="prod"
EXPOSE 8080
VOLUME ["/data"]
COPY --from=go --chown=65532:65532 /out/data /data
COPY --from=go /feedback /feedback
ENTRYPOINT ["/feedback"]
