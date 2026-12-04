"""Stage a version, publish to MinIO, and build the application images."""
import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import mimetypes
import os
import re
import shlex
import socket
import subprocess
import tempfile
import time
from pathlib import Path

DEPLOY = Path(__file__).resolve().parent
ROOT = DEPLOY.parent
FRONT = ROOT / "frontend/3d"
CHAT = ROOT / "tcp_comm"
HOST = "root@47.113.218.74"
REMOTE = "/opt/zhangyuan-site"
BUCKET = "website"
SSH = str(DEPLOY / "ssh")


def remote(command, **kwargs):
    return subprocess.run([SSH, HOST, command], check=True, **kwargs)


def put(store, key, file, kind, immutable=False):
    from botocore.exceptions import ClientError

    data = file.read_bytes()
    digest = hashlib.sha256(data).hexdigest()
    try:
        prior = store.head_object(Bucket=BUCKET, Key=key)
    except ClientError as error:
        if error.response["ResponseMetadata"]["HTTPStatusCode"] != 404:
            raise
    else:
        if prior["Metadata"].get("sha256") == digest and prior["ContentLength"] == len(data):
            return digest
        raise ValueError(f"Existing object differs: {key}. Choose a new version.")
    store.put_object(Bucket=BUCKET, Key=key, Body=data, ContentType=kind, IfNoneMatch="*",
                     Metadata={"sha256": digest}, ContentMD5=base64.b64encode(hashlib.md5(data).digest()).decode(),
                     CacheControl="public,max-age=31536000,immutable" if immutable else "private")
    return digest


def publish(store, version, dist):
    from botocore.exceptions import ClientError

    if BUCKET not in [b["Name"] for b in store.list_buckets()["Buckets"]]:
        store.create_bucket(Bucket=BUCKET)
    policy = {"Version": "2012-10-17", "Statement": [
        {"Effect": "Allow", "Principal": {"AWS": ["*"]}, "Action": ["s3:GetObject"],
         "Resource": ["arn:aws:s3:::website/releases/*"]}]}
    store.put_bucket_policy(Bucket=BUCKET, Policy=json.dumps(policy))
    kinds = {".js": "application/javascript", ".glb": "model/gltf-binary", ".wasm": "application/wasm"}

    def public_file(f):
        path = f.relative_to(dist).as_posix()
        kind = kinds.get(f.suffix) or mimetypes.guess_type(path)[0] or "application/octet-stream"
        sha = put(store, f"releases/{version}/{path}", f, kind, immutable=True)
        return dict(path=path, size=f.stat().st_size, sha256=sha, contentType=kind)

    def visible_files(root):
        return sorted(f for f in root.rglob("*") if f.is_file()
                      and all(not part.startswith(".") for part in f.relative_to(root).parts))

    def private_file(item):
        name, file = item
        put(store, f"source/{version}/{name}", file, "application/octet-stream")

    static = FRONT / "static"
    catalog = json.loads((FRONT / "model-files.json").read_text())
    by_path = {path: name for name, path in catalog.items()}
    library = json.loads((DEPLOY / "model-library.json").read_text())
    if len(by_path) != len(catalog) or not by_path.keys() <= library.keys():
        raise ValueError("Duplicate or missing model file in catalog")
    if (dist / "models").exists() or any(dist.rglob("*.glb")):
        raise ValueError("Model binaries and textures must not ship in the static build")

    def head(key):
        try:
            return store.head_object(Bucket=BUCKET, Key=key)
        except ClientError as exc:
            if exc.response["ResponseMetadata"]["HTTPStatusCode"] == 404:
                return None
            raise

    def publish_model(entry):
        path, digest = entry
        if not re.fullmatch(r"[0-9a-f]{64}", digest):
            raise ValueError(f"Invalid model digest: {path}")
        kind = kinds.get(Path(path).suffix) or mimetypes.guess_type(path)[0] or "application/octet-stream"
        source_key = f"library/{digest}"
        source = head(source_key)
        if source is None:
            # Only the initial import of new artwork requires a local authoring file.
            file = (static if path.startswith("models/") else FRONT / "resources") / path
            if hashlib.sha256(file.read_bytes()).hexdigest() != digest:
                raise ValueError(f"Model source does not match pinned digest: {path}")
            try:
                put(store, source_key, file, kind)
            except ClientError as exc:
                if exc.response["ResponseMetadata"]["HTTPStatusCode"] != 412:
                    raise
            source = store.head_object(Bucket=BUCKET, Key=source_key)
        if source["Metadata"].get("sha256") != digest:
            raise ValueError(f"MinIO model library integrity mismatch: {path}")
        if path not in by_path:
            return None
        key = f"model-files/{version}/{path}"
        target = head(key)
        if target is None:
            store.copy_object(Bucket=BUCKET, Key=key, CopySource={"Bucket": BUCKET, "Key": source_key},
                              IfNoneMatch="*", MetadataDirective="REPLACE", Metadata={"sha256": digest},
                              ContentType=kind, CacheControl="private,max-age=3600")
            target = store.head_object(Bucket=BUCKET, Key=key)
        if target["Metadata"].get("sha256") != digest or target["ContentLength"] != source["ContentLength"]:
            raise ValueError(f"Published model differs: {path}. Use a new version.")
        return dict(path=path, size=target["ContentLength"], sha256=digest, contentType=kind, model=by_path[path])

    with ThreadPoolExecutor(max_workers=4) as pool:
        entries = list(pool.map(public_file, (f for f in visible_files(dist) if f.suffix != ".map")))
        entries.extend(entry for entry in pool.map(publish_model, library.items()) if entry)
        private = [(f.relative_to(static), f) for f in visible_files(static)
                   if f.relative_to(static).parts[0] != "models" and not (dist / f.relative_to(static)).exists()]
        list(pool.map(private_file, private))
    return {"version": version, "assets": entries}


def skip_expect_continue(request, **kwargs):
    # The SSH-forwarded S3 connection can stall waiting for an interim response.
    if "Expect" in request.headers:
        del request.headers["Expect"]


def stage_command(*args):
    script = (DEPLOY / "stage-images.sh").read_text()
    return shlex.join(["bash", "-c", script, "stage-images", REMOTE, *args])


def reuse_plan(tmp, inventory):
    plan = {}
    for line in inventory.splitlines():
        fields = line.split()
        if len(fields) != 6:
            continue
        name, old, image, binary_sha, mode, recipe_sha = fields
        if (name not in ("api", "content", "chat")
                or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", old)
                or not re.fullmatch(r"sha256:[0-9a-f]{64}", image)):
            continue
        binary = tmp / name
        if (hashlib.sha256(binary.read_bytes()).hexdigest() != binary_sha
                or format(binary.stat().st_mode & 0o7777, "o") != mode):
            continue
        recipe = tmp / ("Dockerfile.api" if name == "api" else "Dockerfile.service")
        data = recipe.read_bytes()
        # Only these scratch recipes have a single file as their complete build context.
        inputs = [line for line in data.decode().splitlines() if not line.startswith(("USER ", "ENTRYPOINT "))]
        expected = ["FROM scratch", "COPY api /api"] if name == "api" else [
            "FROM scratch", "ARG SERVICE", "COPY ${SERVICE} /service"]
        if hashlib.sha256(data).hexdigest() != recipe_sha or inputs != expected:
            image = "-"
        plan[name] = (old, binary_sha, image)
    return plan


def upload_stage(tmp, version, files, reuse):
    archive = tmp / "stage.tar.gz"
    while True:
        subprocess.run(["tar", "czf", str(archive), *(name for name in files if name not in reuse)],
                       cwd=tmp, check=True, env=dict(os.environ, COPYFILE_DISABLE="1"))
        args = ["install", version]
        for name, (old, digest, image) in reuse.items():
            args.extend([name, old, digest, format((tmp / name).stat().st_mode & 0o7777, "o"), image])
        try:
            with archive.open("rb") as payload:
                remote(stage_command(*args), stdin=payload)
            return
        except subprocess.CalledProcessError as error:
            if error.returncode != 75 or not reuse:
                raise
            print("Previous staged binary changed. Retrying with full release archive.", flush=True)
            reuse = {}


def shelf_release_sql(version, note):
    if not isinstance(note, dict) or note.get("version") != version or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", version):
        raise ValueError("deploy/release-note.json 必须对应本次发布版本")
    fields = []
    for key, limit in (("title", 160), ("result", 2000)):
        value = note.get(key)
        if not isinstance(value, str) or not value.strip() or len(value) > limit or not value.isprintable():
            raise ValueError(f"版本说明 {key} 须为 1–{limit} 字的单行公开文字")
        fields.append("'" + value.strip().replace("'", "''") + "'")
    title, result = fields
    return (
        "SET LOCAL standard_conforming_strings = on;\n"
        "INSERT INTO ai_requirements(archive_key,release_version,title,result,state)\n"
        f"VALUES ('release:{version}','{version}',{title},{result},'finished')\n"
        "ON CONFLICT (archive_key) DO NOTHING;"
    )


def stage(tmp, version):
    import boto3
    from botocore.config import Config

    import knowledge_release

    note = json.loads((DEPLOY / "release-note.json").read_text())
    history = (DEPLOY / "requirement-history.sql").read_text()
    marker = "-- Insert the current public release note here."
    if history.count(marker) != 1:
        raise ValueError("Missing release note insertion point")
    (tmp / "requirement-history.sql").write_text(history.replace(marker, shelf_release_sql(version, note)))
    (tmp / "release-note.json").write_text(json.dumps(note, ensure_ascii=False))
    evidence = tmp / "knowledge.zip"
    knowledge_release.archive(ROOT, knowledge_release.load_topics(), version, evidence)
    dist = tmp / "dist"
    subprocess.run(["npm", "ci", "--no-audit", "--no-fund"], cwd=FRONT, check=True)
    subprocess.run(["npm", "run", "build", "--", "--base", f"/releases/{version}/",
                    "--outDir", str(dist)], cwd=FRONT, check=True, env=dict(os.environ, MODEL_RELEASE_VERSION=version))
    html = dist / "index.html"
    content = html.read_text().replace("<head>", f'<head>\n    <base href="/releases/{version}/">')
    content = content.replace("https://zhangyuan.click/social/", f"https://zhangyuan.click/releases/{version}/social/")
    html.write_text(content)
    env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH="amd64")
    subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(tmp / "api"), "."],
                   env=env, cwd=ROOT / "server", check=True)
    for name, directory, package in (
        ("content", ROOT / "server", "./cmd/content"),
        ("chat", CHAT, "./cmd/lanchat"),
    ):
        subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o", str(tmp / name), package],
                       env=env, cwd=directory, check=True)
    subprocess.run(["npm", "ci", "--no-audit", "--no-fund"], cwd=CHAT / "frontend", check=True)
    subprocess.run(["npm", "run", "build", "--", "--base", "/chat/", "--outDir", str(tmp / "chat-web")],
                   cwd=CHAT / "frontend", check=True)
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]
    tunnel = subprocess.Popen([SSH, "-N", "-o", "ExitOnForwardFailure=yes", "-L",
                               f"127.0.0.1:{port}:127.0.0.1:19000", HOST])
    try:
        for _ in range(100):
            if tunnel.poll() is not None:
                raise RuntimeError("SSH tunnel failed")
            try:
                with socket.create_connection(("127.0.0.1", port), timeout=1):
                    break
            except OSError:
                time.sleep(0.1)
        secret = remote(f"cd {REMOTE} && . ./.env && printf %s \"$MINIO_ROOT_PASSWORD\"",
                        stdout=subprocess.PIPE).stdout.decode()
        store = boto3.client("s3", endpoint_url=f"http://127.0.0.1:{port}", region_name="us-east-1",
                             aws_access_key_id="website-store", aws_secret_access_key=secret,
                             config=Config(signature_version="s3v4", s3={"addressing_style":"path"}, proxies={}))
        store.meta.events.register("before-sign.s3.PutObject", skip_expect_continue)
        manifest = publish(store, version, dist)
    finally:
        tunnel.terminate()
        tunnel.wait()
    (tmp / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False))
    scripts = ("activate.sh", "init-blog.sh", "init-blog-user.js", "init-services.sh")
    configs = ("Dockerfile.api", "Dockerfile.service", "Dockerfile.nginx", "nginx.conf.template", "chat-security.conf")
    for name in (*configs, *scripts):
        (tmp / name).write_bytes((DEPLOY / name).read_bytes())
    (tmp / "blog-enabled").touch()
    (tmp / "blog-admin-enabled").touch()
    (tmp / "services-enabled").touch()
    (tmp / "world-enabled").touch()
    (tmp / "map-voice-enabled").touch()
    (tmp / "map-assistant-enabled").touch()
    (tmp / "world-ws-enabled").touch()
    (tmp / "account-maps-enabled").touch()
    (tmp / "flight-world-enabled").touch()
    (tmp / "flight-streaming-enabled").touch()
    (tmp / "webmaster-inbox-enabled").touch()
    files = ["api", "content", "chat", "chat-web", "manifest.json", "blog-enabled",
             "blog-admin-enabled", "services-enabled", "world-enabled", "map-voice-enabled", "map-assistant-enabled", "world-ws-enabled",
             "flight-streaming-enabled", "flight-world-enabled", "account-maps-enabled", "webmaster-inbox-enabled", "release-note.json", "requirement-history.sql", *configs, *scripts]
    # Recheck reviewed files after compilation and before transferring the release.
    knowledge_release.archive(ROOT, knowledge_release.load_topics(), version, tmp / "knowledge-check.zip")
    if evidence.read_bytes() != (tmp / "knowledge-check.zip").read_bytes():
        raise ValueError("Knowledge inputs changed during build")
    evidence.chmod(0o600)
    files.append(evidence.name)
    inventory = remote(stage_command("inventory"), capture_output=True, text=True).stdout
    upload_stage(tmp, version, files, reuse_plan(tmp, inventory))
    dest = f"{REMOTE}/releases/{version}"
    with (DEPLOY / "compose.yaml").open("rb") as config:
        remote(f"cat > {REMOTE}/compose.yaml.new && mv {REMOTE}/compose.yaml.new {REMOTE}/compose.yaml", stdin=config)
    remote(f"cd {REMOTE} && for script in {' '.join(scripts)}; do "
           f"install -m 644 {dest}/\"$script\" \"$script.new\" && mv \"$script.new\" \"$script\" || exit; done")
    print(f"Staged {version}: {len(manifest['assets'])} release entries", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.parse_args()
    file = ROOT.parent / "version"
    version = (file if file.is_file() else ROOT / "version").read_text().strip()
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", version):
        raise ValueError("Invalid version")
    with tempfile.TemporaryDirectory() as directory:
        stage(Path(directory), version)
