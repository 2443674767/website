#!/usr/bin/env bash
# Run in the cloud release directory after installing the matching Compose file.
set -euo pipefail
umask 077
exec 9>.storage.lock
flock 9
touch .env
chmod 600 .env

if [[ ${1:-} == --admin-hash-stdin ]]; then
    read -r admin_hash
    [[ $admin_hash =~ ^[a-zA-Z0-9_-]{80}$ ]]
    env_update=$(mktemp .env.blog.XXXXXX)
    trap 'rm -f "$env_update"' EXIT
    sed '/^BLOG_ADMIN_PASSWORD_HASH=/d' .env > "$env_update"
    printf 'BLOG_ADMIN_PASSWORD_HASH=%s\n' "$admin_hash" >> "$env_update"
    mv "$env_update" .env
fi

for key in BLOG_MONGO_ROOT_PASSWORD BLOG_MONGO_PASSWORD; do
    if ! grep -q "^${key}=" .env; then printf '%s=%s\n' "$key" "$(openssl rand -hex 32)" >> .env; fi
done
grep -q '^BLOG_MONGO_URI=' .env || printf '%s\n' 'BLOG_MONGO_URI=mongodb://mongo:27017' >> .env
export SITE_VERSION=${SITE_VERSION:-$(sed -n 's/^SITE_VERSION=//p' .env)}
export SITE_VERSION=${SITE_VERSION:-bootstrap}
docker compose up -d --wait --wait-timeout 120 mongo
