#!/usr/bin/env bash
# Run inside /opt/zhangyuan-site after installing compose.yaml and the images.
set -euo pipefail
umask 077
mkdir -p releases /var/www/website-acme/.well-known/acme-challenge
chmod 755 /var/www/website-acme /var/www/website-acme/.well-known /var/www/website-acme/.well-known/acme-challenge
exec 9>.storage.lock
flock 9
touch .env
chmod 600 .env
for key in POSTGRES_PASSWORD APP_DB_PASSWORD MINIO_ROOT_PASSWORD; do
    if ! grep -q "^${key}=" .env; then printf '%s=%s\n' "$key" "$(openssl rand -hex 32)" >> .env; fi
done
grep -q '^MINIO_IMAGE=' .env || echo 'MINIO_IMAGE=zhangyuan-minio:RELEASE.2025-10-15T17-29-55Z' >> .env
set -a
. ./.env
set +a
export SITE_VERSION=${SITE_VERSION:-bootstrap}
docker compose up -d postgres minio
for i in {1..30}; do
    docker compose exec -T postgres pg_isready -U website -d website >/dev/null && break
    sleep 1
done
# Supply the secret through stdin so it is absent from process arguments.
{
    printf "\\set app_password '%s'\n" "$APP_DB_PASSWORD"
    cat <<'SQL'
SELECT format('CREATE ROLE website_app LOGIN PASSWORD %L', :'app_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='website_app')
\gexec
GRANT CONNECT ON DATABASE website TO website_app;
GRANT USAGE, CREATE ON SCHEMA public TO website_app;
SQL
} | docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U website -d website

bash init-model-reader.sh
