#!/usr/bin/env bash
# Provision one hosted team: a tenant directory with secrets, config, and a
# compose file. Reads SITE_NAME, SMTP_URL, UPGRADE_URL, IMAGE, TENANTS_DIR.
# SMTP_URL and UPGRADE_URL are required.
#
# Usage: deploy/provision.sh <slug> <domain> <admin-email> <port>
set -euo pipefail

if [ "$#" -ne 4 ]; then
	echo "usage: $0 <slug> <domain> <admin-email> <port>" >&2
	exit 2
fi

slug=$1
domain=$2
admin=$3
port=$4

if [[ "$slug$domain$admin$port${SITE_NAME:-}${UPGRADE_URL:-}${IMAGE:-}${SMTP_URL:-}" == *[[:cntrl:]]* ]]; then
	echo "arguments must not contain control characters" >&2
	exit 1
fi
if [[ ! "$slug" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?$ ]]; then
	echo "slug: use lowercase letters, numbers, and hyphens" >&2
	exit 1
fi
if [[ ! "$domain" =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ ]] || [[ "$domain" == *..* ]]; then
	echo "domain: use a hostname like feedback.acme.com" >&2
	exit 1
fi
if [[ ! "$admin" =~ ^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$ ]]; then
	echo "admin email looks invalid" >&2
	exit 1
fi
case "$port" in
[1-9][0-9][0-9][0-9] | [1-9][0-9][0-9][0-9][0-9]) ;;
*)
	echo "port: use 1024-65535" >&2
	exit 1
	;;
esac
if [ "$port" -lt 1024 ] || [ "$port" -gt 65535 ]; then
	echo "port: use 1024-65535" >&2
	exit 1
fi

: "${SMTP_URL:?set SMTP_URL to your outbound mail server}"
: "${UPGRADE_URL:?set UPGRADE_URL to your upgrade or contact page}"
if command -v openssl >/dev/null 2>&1; then
	secret=$(openssl rand -hex 32)
else
	secret=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
fi
if [ "${#secret}" -ne 64 ] || [[ "$secret" == *[!0-9a-f]* ]]; then
	echo "could not generate a 64-character hex session secret" >&2
	exit 1
fi

root=$(cd "$(dirname "$0")/.." && pwd)
tenants=${TENANTS_DIR:-"$root/tenants"}
dir="$tenants/$slug"
if [ -e "$dir" ]; then
	echo "tenant already exists: $dir" >&2
	exit 1
fi

image=${IMAGE:-wada-feedback:latest}
site=${SITE_NAME:-$slug}

escape() {
	printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/\$/$$/g'
}

umask 077
mkdir -p "$dir"
{
	echo "TENANT=$slug"
	echo "PORT=$port"
	echo "IMAGE=$(escape "$image")"
	echo "BASE_URL=https://$domain"
	echo "SESSION_SECRET=$secret"
	echo "ADMIN_EMAIL=\"$(escape "$admin")\""
	echo "SITE_NAME=\"$(escape "$site")\""
	echo "SMTP_URL=\"$(escape "$SMTP_URL")\""
	echo "PLAN=free"
	echo "UPGRADE_URL=\"$(escape "$UPGRADE_URL")\""
	echo "ENV=prod"
	echo "TRUST_PROXY=true"
} >"$dir/.env"
cp "$root/deploy/compose.yaml" "$dir/compose.yaml"

cat <<EOF
Provisioned $slug in $dir

1. DNS: point $domain at this host.
2. Reverse proxy (Caddy):

$domain {
	reverse_proxy 127.0.0.1:$port {
		header_up True-Client-IP {remote_host}
		header_up X-Forwarded-For {remote_host}
		header_up X-Real-IP {remote_host}
	}
}

3. Start:
	cd "$dir" && docker compose up -d

4. Open https://$domain and sign in as $admin.

Upgrade later: set PLAN=standard in $dir/.env and run docker compose up -d.
Backups: deploy/README.md.
EOF
