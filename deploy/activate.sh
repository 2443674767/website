#!/usr/bin/env bash
# Run on the cloud host. Preflight a new edge and API before switching production.
set -Eeuo pipefail
cd /opt/zhangyuan-site
exec 9>.activate.lock
flock -n 9
v=${1:?release version required}
[[ $v =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$ ]]
test -s "releases/$v/manifest.json"
mkdir -p migration-state
# The API root filesystem is read-only. Large multipart files spill to this
# private disk-backed directory, shared by the canary and live API.
install -d -m 0700 -o 65532 -g 65532 model-upload-tmp
find model-upload-tmp -maxdepth 1 -type f -name 'multipart-*' -mtime +1 -delete
previous=$(docker inspect -f '{{.Config.Image}}' zhangyuan-api-1 2>/dev/null | sed 's/^zhangyuan-api://' || true)
previous_nginx=$(docker inspect -f '{{.Config.Image}}' zhangyuan-nginx-1 2>/dev/null || true)
if [[ -n "$previous" && -f "releases/$previous/services-enabled" && ! -f "releases/$v/services-enabled" ]]; then
    echo 'The target release predates PostgreSQL content and chat. Use a PostgreSQL-enabled release for rollback.' >&2
    exit 1
fi
write_lock=migration-state/write-lock
host_running=0
if systemctl is-active --quiet nginx; then host_running=1; fi
export SITE_VERSION="$v"
export NGINX_IMAGE="zhangyuan-nginx:$v"
dc() { docker compose -f compose.yaml "$@"; }
start_production() {
    # Register the new upstreams in Docker DNS before Nginx resolves map_api.
    dc up -d --wait api "$@"
    dc up -d --no-deps nginx
}
canary_api=zhangyuan-preview-api
canary_web=zhangyuan-preview-nginx
canary_content=zhangyuan-preview-content
canary_chat=zhangyuan-preview-chat
services=()
if [[ -f "releases/$v/services-enabled" ]]; then services=(content chat); fi
clean() {
    docker rm -f "$canary_web" "$canary_api" "$canary_content" "$canary_chat" >/dev/null 2>&1 || true
}
probe() (
    local port="$1" v="${2:-$v}" response
    response=$(mktemp)
    trap 'rm -f "$response"' EXIT
    curl -fsS --retry 6 --retry-all-errors --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/api/health"
    grep -Fq '"ok"' "$response"
    if [[ -f "releases/$v/world-ws-enabled" ]]; then
        python3 - "$port" <<'PY_SOCKET'
import base64, hashlib, http.client, os, secrets, socket, ssl, sys, time

port = int(sys.argv[1])
host = "zhangyuan.click"
authority = host if port == 443 else f"{host}:{port}"

def check_upgrade():
    key = base64.b64encode(os.urandom(16)).decode()
    with socket.create_connection(("127.0.0.1", port), timeout=5) as tcp:
        with ssl.create_default_context().wrap_socket(tcp, server_hostname=host) as ws:
            headers = [
                "GET /api/world/ws HTTP/1.1", f"Host: {authority}", f"Origin: https://{authority}",
                "Upgrade: websocket", "Connection: Upgrade", "Sec-WebSocket-Version: 13",
                f"Sec-WebSocket-Key: {key}", f"Sec-WebSocket-Protocol: map-world, {secrets.token_hex(32)}",
            ]
            ws.sendall(("\r\n".join(headers) + "\r\n\r\n").encode())
            response = http.client.HTTPResponse(ws)
            response.begin()
            if response.status in (502, 503, 504):
                raise ConnectionError(f"upstream HTTP {response.status}")
            expected = hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode()).digest()
            if (response.status != 101 or response.getheader("Sec-WebSocket-Protocol") != "map-world"
                    or response.getheader("Sec-WebSocket-Accept") != base64.b64encode(expected).decode()):
                sys.exit(f"Map WebSocket upgrade failed (HTTP {response.status})")

# The edge may start accepting TLS before the new map upstream accepts sockets.
for attempt in range(7):
    try:
        check_upgrade()
        break
    except (ConnectionError, TimeoutError) as error:
        if attempt == 6:
            sys.exit(f"Map WebSocket upstream unavailable: {error}")
        time.sleep(2)
PY_SOCKET
    fi
    if [[ -f "releases/$v/map-assistant-enabled" ]]; then
        local assistant_base="https://zhangyuan.click:$port"
        [[ $(curl -sS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null -w '%{http_code}' -X POST "$assistant_base/api/world/assistant") == 401 ]]
        [[ $(curl -sS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null -w '%{http_code}' "$assistant_base/chat/api/map/assistant-answer") == 404 ]]
    fi
    if [[ -f "releases/$v/world-enabled" ]]; then
        local world_url token code
        world_url="https://zhangyuan.click:$port/api/world/player"
        token=$(python3 -c 'import secrets; print(secrets.token_hex(32))')
        code=$(curl -sS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -X PUT \
            -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{}' \
            -o "$response" -w '%{http_code}' "$world_url")
        if [[ "$code" == 429 ]]; then
            grep -Fxq 'shared map is full' "$response"
        else
            [[ "$code" == 200 ]]
            python3 -c 'import json,sys; f=json.load(open(sys.argv[1])); assert f["spawned"] and len(f["self"]["pose"]) == 7' "$response"
            if [[ -f "releases/$v/map-voice-enabled" && "$port" == 18443 ]]; then
                # An authenticated driver without a signaling socket must be asked to connect.
                # This exercises the edge, the chat service and its lookup against the preview world.
                code=$(curl -sS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" \
                    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -d '{}' \
                    -o "$response" -w '%{http_code}' "https://zhangyuan.click:$port/chat/api/map/voice")
                [[ "$code" == 409 ]]
                grep -Fq '连接尚未就绪' "$response"
            fi
            curl -fsS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -X DELETE \
                -H "Authorization: Bearer $token" "$world_url"
        fi
    fi
    if python3 -c 'import json,sys; sys.exit(not any(a["path"] == "model-library/index.html" for a in json.load(open(sys.argv[1]))["assets"]))' "releases/$v/manifest.json"; then
        curl -fsS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/model-library/"
        grep -Fq "releases/$v/" "$response"
        curl -fsS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/api/world/build-models"
        python3 -c 'import json,sys; assert isinstance(json.load(open(sys.argv[1]))["models"], list)' "$response"
    fi
    if [[ -f "releases/$v/account-maps-enabled" ]]; then
        local base="https://zhangyuan.click:$port/api/world/maps"
        local route=(--max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1")
        curl -fsS "${route[@]}" "$base" -o "$response"
        python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); assert d["account"] is None and d["ownedMaps"] == []' "$response"
        curl -fsS "${route[@]}" "$base/default" -o "$response"
        python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); assert d["id"]=="default" and d["nativeTransforms"] and isinstance(d["generation"],int)' "$response"
        [[ $(curl -sS "${route[@]}" -o /dev/null -w '%{http_code}' -X POST "$base/mine") == 401 ]]
    fi
    if [[ -f "releases/$v/flight-world-enabled" ]]; then
        curl -fsS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/api/world/maps" -o "$response"
        python3 -c 'import json,sys; assert any(m["sceneKind"]=="flight" and m["public"] for m in json.load(open(sys.argv[1]))["siteMaps"])' "$response"
        local models=(skyIslands skyDrone)
        if [[ -f "releases/$v/flight-streaming-enabled" ]]; then
            models=(skyFlightOverview skyDrone skyChunkLaunchCay)
            curl -fsSI --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/chat/flight/" -o "$response"
            grep -iq '^x-frame-options: SAMEORIGIN' "$response"
            curl -fsSI --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/chat/" -o "$response"
            grep -iq '^x-frame-options: DENY' "$response"
        fi
        local model_args=() model
        for model in "${models[@]}"; do model_args+=(--data-urlencode "name=$model"); done
        curl -fsSG --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/api/releases/$v/models" "${model_args[@]}" -o "$response"
        python3 -c 'import json,sys; assert set(json.load(open(sys.argv[1]))["urls"])==set(sys.argv[2:])' "$response" "${models[@]}"
    fi
    if [[ -f "releases/$v/blog-enabled" ]]; then
        curl -fsS --retry 6 --retry-all-errors --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/api/blog/posts"
        python3 -c 'import json,sys; assert isinstance(json.load(open(sys.argv[1]))["items"], list)' "$response"
    fi
    if [[ -f "releases/$v/blog-admin-enabled" ]]; then
        local admin_path=/blog-admin/
        if python3 -c 'import json,sys; sys.exit(not any(a["path"] == "admin/index.html" for a in json.load(open(sys.argv[1]))["assets"]))' "releases/$v/manifest.json"; then
            admin_path=/admin/
            local old_path redirect
            for old_path in /admin /blog-admin /blog-admin/; do
                redirect=$(curl -sS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null -w '%{http_code} %{redirect_url}' "https://zhangyuan.click:$port$old_path?check=1")
                [[ "$redirect" == "308 https://zhangyuan.click:$port/admin/?check=1" || ( "$port" == 443 && "$redirect" == "308 https://zhangyuan.click/admin/?check=1" ) ]] || {
                    echo "Unexpected admin redirect from $old_path: $redirect" >&2
                    return 1
                }
            done
        fi
        curl -fsS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port$admin_path"
        grep -Fq "releases/$v/" "$response"
        [[ $(curl -sS -o /dev/null -w '%{http_code}' --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/api/blog/admin/session") == 401 ]]
    fi
    if [[ -f "releases/$v/services-enabled" ]]; then
        curl -fsS --retry 6 --retry-all-errors --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/chat/healthz"
        curl -fsS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/chat/"
        local asset
        asset=$(grep -oE '/chat/assets/[^" ]+\.js' "$response" | head -n 1)
        curl -fsS --max-time 5 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null "https://zhangyuan.click:$port$asset"
    fi
    if [[ -f "releases/$v/webmaster-inbox-enabled" ]]; then
        local inbox_url="https://zhangyuan.click:$port/chat/api/webmaster"
        [[ $(curl -sS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null -w '%{http_code}' "$inbox_url/messages") == 401 ]]
        if [[ "$port" == 18443 ]]; then
            # An unconfigured collector returns 503. This probe never claims a message.
            [[ $(curl -sS --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o /dev/null -w '%{http_code}' -X POST "$inbox_url/claim") == 401 ]]
        fi
    fi
    curl -fsS --retry 5 --retry-all-errors --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" -o "$response" "https://zhangyuan.click:$port/"
    grep -Fq "releases/$v/" "$response"
    if python3 -c 'import json,sys; sys.exit(not any(a.get("model") for a in json.load(open(sys.argv[1]))["assets"]))' "releases/$v/manifest.json"; then
        local signed
        signed=$(curl -fsS --retry 4 --retry-all-errors --resolve "zhangyuan.click:$port:127.0.0.1" \
            "https://zhangyuan.click:$port/api/releases/$v/models?name=introStaticBase" | \
            python3 -c 'import json,sys; print(json.load(sys.stdin)["urls"]["introStaticBase"])')
        [[ "$signed" == "https://zhangyuan.click/website/model-files/$v/"* ]]
        [[ $(curl -fsS --range 0-3 --connect-to "zhangyuan.click:443:127.0.0.1:$port" "$signed") == glTF ]]
        [[ $(curl -s -o /dev/null -w '%{http_code}' --connect-to "zhangyuan.click:443:127.0.0.1:$port" "${signed%%\?*}") == 403 ]]
    else
        curl -fsS --retry 5 --retry-all-errors --max-time 8 --resolve "zhangyuan.click:$port:127.0.0.1" "https://zhangyuan.click:$port/releases/$v/models/intro/static/base.glb" -o /dev/null
    fi
)
clean
trap clean EXIT
if [[ -f "releases/$v/world-enabled" ]]; then
    dc up -d --wait redis
fi
dc up -d postgres minio
if [[ -f "releases/$v/blog-admin-enabled" ]]; then
    grep -Eq '^BLOG_ADMIN_PASSWORD_HASH=.{80}$' .env || { echo 'Blog admin password verifier is missing.' >&2; exit 1; }
fi
if [[ -f "releases/$v/services-enabled" ]]; then
    bash init-services.sh
elif [[ -f "releases/$v/blog-enabled" ]]; then
    bash init-blog.sh
fi
# The previous API can still be writing the live room with its prior index format.
dc run --no-deps --name "$canary_api" -d -e WORLD_ROOM=personal_hub:world:preview -e MAP_ASSISTANT_URL="http://$canary_chat:18084/api/map/assistant-answer" \
    -e MAP_ACCOUNT_URL="http://$canary_chat:18084/internal/map/account" -e ARCADE_ADVICE_URL="http://$canary_chat:18084/internal/ai/arcade-advice" api >/dev/null
canary_chat_host=chat-edge
if [[ -f "releases/$v/services-enabled" ]]; then
    dc run --no-deps --name "$canary_content" -d -e AI_CONTROL_URL="http://$canary_chat:18084" -e MAP_CONTROL_URL="http://$canary_api:8080" content >/dev/null
    dc run --no-deps --name "$canary_chat" -d -e MAP_IDENTITY_URL="http://$canary_api:8080/api/world/identity" chat >/dev/null
    canary_chat_host=$(docker inspect -f '{{(index .NetworkSettings.Networks "zhangyuan_chat_proxy").IPAddress}}' "$canary_chat")
    [[ -n "$canary_chat_host" ]]
fi
dc run --no-deps --name "$canary_web" -d -e API_HOST="$canary_api" \
   -e CONTENT_HOST="$canary_content" -e CHAT_HOST="$canary_chat_host" \
   -p 127.0.0.1:18443:443 nginx >/dev/null
docker exec "$canary_web" nginx -t
probe 18443
restore() {
    trap - ERR
    if [[ $host_running -eq 0 && -n "$previous" ]]; then
        local previous_services=()
        if [[ -f "releases/$previous/services-enabled" ]]; then
            previous_services=(content chat)
        else
            dc stop content chat
        fi
        SITE_VERSION="$previous" NGINX_IMAGE="${previous_nginx:-zhangyuan-nginx:$previous}" start_production "${previous_services[@]}"
        rm -f "$write_lock"
        probe 443 "$previous"
    else
        dc stop nginx
        systemctl enable --now nginx
    fi
    exit 1
}
trap restore ERR
if [[ -f "releases/$v/services-enabled" && ! -f "releases/$previous/services-enabled" && -n "$previous" ]]; then
    if [[ -f "releases/$previous/blog-enabled" ]]; then
        umask 077
        mkdir -p migration-backups
        backup_dir=$(mktemp -d "migration-backups/blog-$v.XXXXXX")
        for kind in posts friends guestbook; do
            curl -fsS --max-time 8 --resolve zhangyuan.click:443:127.0.0.1 \
                "https://zhangyuan.click/api/blog/$kind" > "$backup_dir/$kind.json"
        done
        docker stop zhangyuan-api-1 >/dev/null
        dc exec -T mongo sh -eu -c '
            credentials=$(mktemp)
            chmod 600 "$credentials"
            trap "rm -f -- \"\$credentials\"" EXIT
            printf "password: %s\n" "$MONGO_INITDB_ROOT_PASSWORD" > "$credentials"
            mongodump --quiet --archive --gzip --db personal_hub_blog \
                --username "$MONGO_INITDB_ROOT_USERNAME" --authenticationDatabase admin --config "$credentials"
        ' > "$backup_dir/mongo.archive.gz"
        test -s "$backup_dir/mongo.archive.gz"
        dc run --rm --no-deps content migrate-mongo
        for kind in posts friends guestbook; do
            curl -fsS --max-time 8 --resolve zhangyuan.click:18443:127.0.0.1 \
                "https://zhangyuan.click:18443/api/blog/$kind" > "$backup_dir/$kind.after.json"
            python3 - "$backup_dir/$kind.json" "$backup_dir/$kind.after.json" <<'PY_COMPARE'
import json
import sys
with open(sys.argv[1]) as before, open(sys.argv[2]) as after:
    if json.load(before) != json.load(after):
        raise SystemExit("Content response changed after migration: " + sys.argv[1])
PY_COMPARE
        done
    fi
fi
if [[ -f "releases/$v/services-enabled" ]]; then
    touch "$write_lock"
    chmod 644 "$write_lock"
fi
if systemctl is-active --quiet nginx; then systemctl stop nginx; fi
start_production "${services[@]}"
probe 443
if [[ -f "releases/$v/requirement-history.sql" ]]; then
    dc exec -T postgres psql -X -v ON_ERROR_STOP=1 -U website_chat -d website_chat < "releases/$v/requirement-history.sql"
fi
if systemctl is-enabled --quiet nginx; then systemctl disable nginx; fi
sed -i '/^SITE_VERSION=/d; /^NGINX_IMAGE=/d' .env
printf 'SITE_VERSION=%s\n' "$v" >> .env
rm -f "$write_lock"
trap - ERR
if [[ -s "releases/$v/release-note.json" ]]; then
    # Verify the public version filter after writes reopen. Older releases have no note.
    curl -fsS --retry 4 --retry-all-errors --max-time 8 --resolve zhangyuan.click:443:127.0.0.1 \
        --get --data-urlencode "version=$v" --data "state=finished&limit=1" \
        https://zhangyuan.click/chat/api/requirements | python3 -c '
import json, sys
page = json.load(sys.stdin)
version = sys.argv[1]
if version not in page["versions"] or not any(row["version"] == version and row["state"] == "finished" for row in page["items"]):
    sys.exit("发布已激活，书架版本筛选未返回本次更新: " + version)
' "$v"
fi
dc ps
