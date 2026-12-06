# Hosted free tier

One team per instance: one container, one SQLite volume, one domain. A reverse proxy
terminates TLS and routes each domain to that team's port. There is no multi-tenancy,
billing, or shared workspace schema.

The free plan is the full app with one limit: **3 admins**. End users are unlimited.
Set `PLAN=standard` (the default) to lift the cap after an upgrade.

## Prerequisites

- Docker Engine with Compose v2
- A reverse proxy with automatic HTTPS (Caddy shown below)
- A DNS record per team pointing at the host
- An SMTP relay for magic links and notifications

## Provision a team

```bash
SMTP_URL='smtp://user:pass@smtp.example.com:587?from=Feedback%20<hello@example.com>' \
UPGRADE_URL='https://example.com/hosting' \
SITE_NAME='Acme Feedback' \
deploy/provision.sh acme feedback.acme.com owner@acme.com 8100
```

`SMTP_URL` and `UPGRADE_URL` are required. This writes `tenants/acme/` (gitignored)
with a generated session secret, a `.env`, and a compose file. Then:

```bash
cd tenants/acme
docker compose up -d
```

Add the printed block to your Caddyfile and reload Caddy:

```
feedback.acme.com {
    reverse_proxy 127.0.0.1:8100 {
        header_up True-Client-IP {remote_host}
        header_up X-Forwarded-For {remote_host}
        header_up X-Real-IP {remote_host}
    }
}
```

The header overrides stop clients from spoofing the IPs used by rate limits.

The owner signs in at the domain with the admin email; no separate setup step.

`ADMIN_EMAIL` is the bootstrap admin and counts toward the 3 seats. Keep it to one
address per free tenant; additional admins should be promoted in the app so the seat
limit applies. If the seats are full and that account is not an admin, signing in will
not re-promote it; free a seat first. `IMAGE` defaults to `wada-feedback:latest`; build
or pull your image before starting.

The compose stack runs a one-shot `init` step that gives the nonroot app ownership of
the volume, including volumes created by older images. The upgrade, update, and restore
commands below refresh a tenant's `compose.yaml`, so older tenants pick up that step too.
If you run the image directly with `docker run` instead of compose, build it with BuildKit
(`DOCKER_BUILDKIT=1`) so a fresh volume inherits the image's `/data` owner.

## Upgrade a team

Change `PLAN=free` to `PLAN=standard` in `tenants/<slug>/.env`, refresh the
tenant's compose file, then restart:

```bash
cd tenants/<slug>
cp ../../deploy/compose.yaml compose.yaml
docker compose up -d
```

The admin-seat limit disappears; data stays put.

## Update

Build or pull the image first, then refresh each tenant's compose file and restart:

```bash
DOCKER_BUILDKIT=1 docker build -t wada-feedback:latest .
for d in tenants/*/; do
  cp deploy/compose.yaml "$d/compose.yaml"
  (cd "$d" && docker compose up -d)
done
```

## Back up and restore

Back up the whole `/data` volume (the SQLite database **and** uploaded images) and the
tenant directory (its `.env` holds `SESSION_SECRET`, `SMTP_URL`, and `ADMIN_EMAIL`). Stop
the tenant so SQLite and its WAL are consistent, archive the volume, then start again:

```bash
cd tenants/acme
VOL=acme_feedback-data   # <compose project>_feedback-data; confirm with: docker volume ls
docker volume inspect "$VOL" >/dev/null || { echo "wrong volume name"; exit 1; }
cp ../../deploy/compose.yaml compose.yaml
docker compose stop
docker run --rm \
  -v "$VOL":/data \
  -v "$PWD":/backup \
  alpine tar czf "/backup/acme-$(date +%F).tgz" -C /data .
cp .env "acme-$(date +%F).env"
docker compose up -d
```

Restore only after checking the archive, because the next step erases the volume:

```bash
cd tenants/acme
VOL=acme_feedback-data
ARCHIVE=acme-YYYY-MM-DD.tgz
docker volume inspect "$VOL" >/dev/null || { echo "wrong volume name"; exit 1; }
tar tzf "$ARCHIVE" | grep -q 'feedback.db' || { echo "archive is empty or truncated"; exit 1; }
cp "acme-YYYY-MM-DD.env" .env   # skip if the current .env is still correct
cp ../../deploy/compose.yaml compose.yaml
docker compose stop
docker run --rm -e ARCHIVE="$ARCHIVE" \
  -v "$VOL":/data \
  -v "$PWD":/backup \
  alpine sh -c 'rm -rf /data/* && tar xzf "/backup/$ARCHIVE" -C /data'
docker compose up -d
```

Keep the backups off the host.

## Health

```bash
curl https://feedback.acme.com/healthz
```
