#!/usr/bin/env bash
# Run in the cloud release directory; the pinned mc client connects over loopback.
set -euo pipefail
umask 077
exec 8>.model-reader.lock
flock 8
if ! grep -q '^MINIO_READER_SECRET_KEY=' .env; then
    printf 'MINIO_READER_SECRET_KEY=%s\n' "$(openssl rand -hex 32)" >> .env
fi
. ./.env
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export MC_CONFIG_DIR="$tmp/mc"
export MC_HOST_site="http://website-store:${MINIO_ROOT_PASSWORD}@127.0.0.1:19000"
mc=./bin/mc
cat > "$tmp/policy.json" <<'JSON'
{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":["s3:GetObject"],"Resource":["arn:aws:s3:::website/model-files/*"]}]}
JSON
"$mc" admin policy create site website-model-read "$tmp/policy.json" >/dev/null
printf '%s\n' "$MINIO_READER_SECRET_KEY" | "$mc" admin user add site website-model-reader >/dev/null
if ! "$mc" admin user info --json site website-model-reader | python3 -c 'import sys,json; sys.exit("website-model-read" not in json.load(sys.stdin).get("policyName","").split(","))'; then
    "$mc" admin policy attach site website-model-read --user website-model-reader >/dev/null
fi
