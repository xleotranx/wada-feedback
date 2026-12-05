#!/usr/bin/env bash
# Checks the provisioning script without Docker.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

TENANTS_DIR="$tmp" \
	SMTP_URL='smtp://user:pa$word@mail.test:587' \
	UPGRADE_URL='https://example.test/upgrade' \
	SITE_NAME='Acme Feedback' \
	IMAGE='registry.test/feedback:1' \
	"$root/deploy/provision.sh" acme feedback.acme.com owner@acme.com 8100 >/dev/null

env_file="$tmp/acme/.env"
grep -q '^PLAN=free$' "$env_file"
grep -q '^PORT=8100$' "$env_file"
grep -q '^BASE_URL=https://feedback.acme.com$' "$env_file"
grep -q '^ADMIN_EMAIL="owner@acme.com"$' "$env_file"
grep -q '^SITE_NAME="Acme Feedback"$' "$env_file"
grep -q '^ENV=prod$' "$env_file"
grep -q '^UPGRADE_URL="https://example.test/upgrade"$' "$env_file"
grep -qF 'SMTP_URL="smtp://user:pa$$word@mail.test:587"' "$env_file"
grep -qE '^SESSION_SECRET=[0-9a-f]{64}$' "$env_file"
test -f "$tmp/acme/compose.yaml"
grep -q '^  init:' "$tmp/acme/compose.yaml"
grep -q 'service_completed_successfully' "$tmp/acme/compose.yaml"

if TENANTS_DIR="$tmp" SMTP_URL=x UPGRADE_URL=https://example.test/up "$root/deploy/provision.sh" acme other.test owner@acme.com 8101 >/dev/null 2>&1; then
	echo "provision accepted a duplicate tenant" >&2
	exit 1
fi
if TENANTS_DIR="$tmp" SMTP_URL=x UPGRADE_URL=https://example.test/up "$root/deploy/provision.sh" low feedback.low.test owner@low.test 1000 >/dev/null 2>&1; then
	echo "provision accepted a privileged port" >&2
	exit 1
fi
if TENANTS_DIR="$tmp" SMTP_URL=x UPGRADE_URL=https://example.test/up "$root/deploy/provision.sh" bad feedback.bad.test $'owner@bad.test\nPLAN=standard' 8102 >/dev/null 2>&1; then
	echo "provision accepted a control character in the admin email" >&2
	exit 1
fi
if TENANTS_DIR="$tmp" SMTP_URL=x UPGRADE_URL=https://example.test/up SITE_NAME=$'Acme\nADMIN_EMAIL=attacker@example.test' "$root/deploy/provision.sh" badsite feedback.badsite.test owner@badsite.test 8104 >/dev/null 2>&1; then
	echo "provision accepted a control character in SITE_NAME" >&2
	exit 1
fi
if TENANTS_DIR="$tmp" SMTP_URL=x UPGRADE_URL=$'https://example.test/up\nPLAN=standard' "$root/deploy/provision.sh" badup feedback.badup.test owner@badup.test 8105 >/dev/null 2>&1; then
	echo "provision accepted a control character in UPGRADE_URL" >&2
	exit 1
fi
test ! -e "$tmp/bad" && test ! -e "$tmp/badsite" && test ! -e "$tmp/badup"
if TENANTS_DIR="$tmp" SMTP_URL=x "$root/deploy/provision.sh" noup feedback.noup.test owner@noup.test 8103 >/dev/null 2>&1; then
	echo "provision accepted a missing upgrade URL" >&2
	exit 1
fi

echo "provision ok"
