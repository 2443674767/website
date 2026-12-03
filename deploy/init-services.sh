#!/usr/bin/env bash
# Run in the cloud release directory after starting PostgreSQL and MinIO.
set -euo pipefail
umask 077
exec 8>.service-storage.lock
flock 8
touch .env
chmod 600 .env
for key in CONTENT_DB_PASSWORD CHAT_DB_PASSWORD CHAT_MINIO_SECRET_KEY; do
    if ! grep -q "^${key}=" .env; then
        printf '%s=%s\n' "$key" "$(openssl rand -hex 32)" >> .env
    fi
done
. ./.env

{
    printf "\\set content_password '%s'\n" "$CONTENT_DB_PASSWORD"
    printf "\\set chat_password '%s'\n" "$CHAT_DB_PASSWORD"
    cat <<'SQL'
SELECT format('CREATE ROLE website_content LOGIN PASSWORD %L', :'content_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'website_content')
\gexec
SELECT format('CREATE ROLE website_chat LOGIN PASSWORD %L', :'chat_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'website_chat')
\gexec
SELECT 'CREATE DATABASE website_content'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'website_content')
\gexec
SELECT 'CREATE DATABASE website_chat'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'website_chat')
\gexec
REVOKE CONNECT ON DATABASE website_content, website_chat FROM PUBLIC;
GRANT CONNECT ON DATABASE website_content TO website_content;
GRANT CONNECT ON DATABASE website_chat TO website_chat;
\connect website_content
GRANT USAGE, CREATE ON SCHEMA public TO website_content;
\connect website_chat
GRANT USAGE, CREATE ON SCHEMA public TO website_chat;
SQL
} | docker compose exec -T postgres psql -q -v ON_ERROR_STOP=1 -U website -d website

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export MC_CONFIG_DIR="$tmp/mc"
export MC_HOST_site="http://website-store:${MINIO_ROOT_PASSWORD}@127.0.0.1:19000"
mc=./bin/mc
"$mc" mb --ignore-existing site/comm-tcp >/dev/null
cat > "$tmp/policy.json" <<'JSON'
{
  "Version":"2012-10-17",
  "Statement":[
    {
      "Effect":"Allow",
      "Action":["s3:GetBucketLocation","s3:GetBucketPolicy","s3:ListBucket","s3:ListBucketMultipartUploads"],
      "Resource":["arn:aws:s3:::comm-tcp"]
    },
    {
      "Effect":"Allow",
      "Action":["s3:GetObject","s3:PutObject","s3:DeleteObject","s3:ListMultipartUploadParts","s3:AbortMultipartUpload"],
      "Resource":["arn:aws:s3:::comm-tcp/*"]
    }
  ]
}
JSON
"$mc" admin policy create site website-chat-objects "$tmp/policy.json" >/dev/null
printf '%s\n' "$CHAT_MINIO_SECRET_KEY" | "$mc" admin user add site website-chat >/dev/null
if ! "$mc" admin user info --json site website-chat | python3 -c 'import sys,json; sys.exit("website-chat-objects" not in json.load(sys.stdin).get("policyName","").split(","))'; then
    "$mc" admin policy attach site website-chat-objects --user website-chat >/dev/null
fi
