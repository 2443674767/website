#!/usr/bin/env python3
"""Publish private website AI turns for the DSH archive reader."""

import argparse
import fcntl
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile


HEX = re.compile(r"[0-9a-f]{64}")

# This statement reads one MVCC snapshot. Polling touches turn IDs and revisions,
# but only reads the potentially large message bodies of changed owners.
QUERY = """
WITH owners AS MATERIALIZED (
  SELECT c.id, encode(sha256(convert_to(
    CASE WHEN a.id IS NOT NULL THEN 'account:' || a.id
         ELSE 'browser:' || c.scope_session END, 'UTF8')), 'hex') AS key,
    a.username
  FROM ai_conversations c LEFT JOIN accounts a ON a.id=c.account_id
  WHERE c.mode IN ('general', 'development')
    AND (a.id IS NOT NULL OR (c.account_id IS NULL AND c.scope_session ~ '^[0-9a-f]{64}$'))
), settled AS MATERIALIZED (
  SELECT o.key, o.username, t.id, t.xmin::text AS revision, t.status
  FROM owners o JOIN ai_turns t ON t.conversation_id=o.id
  WHERE t.status IN ('completed','failed')
), revisions AS (
  SELECT key, username, encode(sha256(convert_to(concat_ws(':', coalesce(username,''),
    count(*), bit_xor(hashtextextended(concat_ws(':', id, revision, status), 0))),
    'UTF8')), 'hex') AS revision
  FROM settled GROUP BY key, username
), known AS (
  SELECT key, value FROM jsonb_each_text('__KNOWN__'::jsonb)
)
SELECT json_build_object('key', r.key, 'revision', r.revision,
  'label', CASE WHEN r.username IS NULL THEN '游客' ELSE '账号 · ' || r.username END
           || ' · ' || left(r.key, 8),
  'turns', json_agg(json_build_object('id', t.id::text, 'question', t.user_text,
    'answer', t.assistant_text, 'status', s.status, 'at', t.created_at) ORDER BY t.id))
FROM revisions r LEFT JOIN known k ON k.key=r.key
JOIN settled s ON s.key=r.key JOIN ai_turns t ON t.id=s.id
WHERE k.value IS DISTINCT FROM r.revision
GROUP BY r.key, r.username, r.revision;
"""


def atomic_json(path, payload, mode):
    with tempfile.NamedTemporaryFile(dir=path.parent, prefix=".feed-", delete=False) as f:
        tmp = Path(f.name)
        try:
            f.write(json.dumps(payload, ensure_ascii=False, separators=(",", ":")).encode())
            f.flush()
            os.fchown(f.fileno(), -1, path.parent.stat().st_gid)
            os.fchmod(f.fileno(), mode)
            os.fsync(f.fileno())
            os.replace(tmp, path)
        finally:
            tmp.unlink(missing_ok=True)


def read_revisions(directory):
    try:
        index = json.loads((directory / ".revisions").read_bytes())
    except (FileNotFoundError, ValueError):
        return {}
    if not isinstance(index, dict):
        return {}
    return {key: rev for key, rev in index.items()
            if HEX.fullmatch(key) and isinstance(rev, str) and HEX.fullmatch(rev)
            and (directory / (key + ".json")).is_file()}


def export(directory):
    index = read_revisions(directory)
    # Only strictly validated hashes reach the literal, never usernames or message text.
    sql = QUERY.replace("__KNOWN__", json.dumps(index, separators=(",", ":")))
    command = ["docker", "exec", "-i", "-e",
               "PGOPTIONS=-c default_transaction_read_only=on -c timezone=UTC -c statement_timeout=60s",
               "zhangyuan-postgres-1", "psql", "-XAtqw", "-v", "ON_ERROR_STOP=1",
               "-U", "website_chat", "-d", "website_chat"]
    changed = False
    # Redirect stdin from a file so writing the index and reading results cannot deadlock.
    with tempfile.TemporaryFile() as query:
        query.write(sql.encode())
        query.seek(0)
        with subprocess.Popen(command, stdin=query, stdout=subprocess.PIPE) as proc:
            try:
                for line in proc.stdout:
                    snapshot = json.loads(line)
                    key = snapshot["key"]
                    revision = snapshot.pop("revision")
                    if not HEX.fullmatch(key) or not HEX.fullmatch(revision):
                        raise ValueError("Invalid archive key or revision")
                    atomic_json(directory / (key + ".json"), snapshot, 0o640)
                    index[key] = revision
                    changed = True
            except BaseException:
                proc.kill()
                raise
            if proc.wait() != 0:
                raise RuntimeError("Database export failed")
    if changed:
        atomic_json(directory / ".revisions", index, 0o600)
    return changed


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path, help="private root-owned feed directory")
    directory = parser.parse_args().directory
    fd = os.open(directory, os.O_RDONLY | os.O_DIRECTORY)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX)
        if export(directory):
            os.fsync(fd)
    finally:
        os.close(fd)


if __name__ == "__main__":
    main()
