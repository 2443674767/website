"""Collect private feedback locally and track which IDs reached the webmaster."""

import argparse
from contextlib import closing
import http.client
import json
import os
from pathlib import Path
import sqlite3
import stat
import sys


BATCH_SIZE = 20
TOKEN_PATH = Path.home() / ".config/personal_hub/webmaster-inbox.token"
STATE_DIR = Path.home() / ".local/state/personal_hub/webmaster-inbox"


def require_private(file_stat, kind):
    if (not kind(file_stat.st_mode) or file_stat.st_uid != os.getuid()
            or file_stat.st_mode & 0o077):
        raise PermissionError("收件目录、数据库和令牌文件须为当前用户私有")


def read_token(path):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), "r", encoding="ascii") as stream:
        require_private(os.fstat(stream.fileno()), stat.S_ISREG)
        token = stream.read(4097).strip()
    if not token or len(token) > 4096 or not all(33 <= ord(char) < 127 for char in token):
        raise ValueError("令牌文件格式有误")
    return token


def open_private_database(directory, filename):
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    require_private(directory.lstat(), stat.S_ISDIR)
    path = directory / filename
    descriptor = os.open(path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        require_private(os.fstat(descriptor), stat.S_ISREG)
    finally:
        os.close(descriptor)
    db = sqlite3.connect(path, timeout=20)
    db.execute("PRAGMA synchronous=FULL")
    return db


def open_database(directory):
    db = open_private_database(directory, "inbox.sqlite3")
    db.execute("CREATE TABLE IF NOT EXISTS feedback (id INTEGER PRIMARY KEY, text TEXT)")
    return db


def post(token, action, payload):
    # A fixed TLS origin with no redirects prevents sending the token to another host.
    with closing(http.client.HTTPSConnection("zhangyuan.click", timeout=30)) as conn:
        conn.request("POST", "/chat/api/webmaster/" + action,
                     body=json.dumps(payload).encode("utf-8"),
                     headers={"Content-Type": "application/json", "Authorization": "Bearer " + token})
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError(f"收件接口 {action} 返回 HTTP {response.status}")
        body = response.read(2 * 1024 * 1024 + 1)
    if len(body) > 2 * 1024 * 1024:
        raise ValueError("收件接口响应过大")
    result = json.loads(body)
    if not isinstance(result, dict):
        raise ValueError("收件接口响应格式有误")
    return result


def valid_id(value):
    return type(value) is int and 0 < value <= 2**63 - 1


def collect(db, request):
    result = request("claim", {"limit": BATCH_SIZE})
    messages = result.get("messages")
    if not isinstance(messages, list) or len(messages) > BATCH_SIZE:
        raise ValueError("领取接口返回的留言列表有误")
    if not messages:
        return 0
    lease = result.get("lease_token")
    if not isinstance(lease, str) or not lease:
        raise ValueError("领取接口未返回租约")
    ids = []
    with db:
        for message in messages:
            if (not isinstance(message, dict) or not valid_id(message.get("id"))
                    or not isinstance(message.get("text"), str) or not message["text"]):
                raise ValueError("领取接口返回的留言格式有误")
            ids.append(message["id"])
            db.execute("INSERT INTO feedback(id,text) VALUES(?,?) ON CONFLICT(id) DO NOTHING",
                       (message["id"], message["text"]))

    # The queue can now acknowledge even if the chat/summary process is offline.
    # A failed ack will be delivered again after lease expiry and deduplicated by ID.
    response = request("ack", {"lease_token": lease, "ids": ids})
    if type(response.get("acknowledged")) is not int or response["acknowledged"] != len(ids):
        raise ValueError("确认接口返回的条数与本地记录不符")
    return len(ids)


def pending(db):
    rows = db.execute("SELECT id,text FROM feedback WHERE text IS NOT NULL ORDER BY id LIMIT ?",
                      (BATCH_SIZE,))
    return [{"id": number, "text": text} for number, text in rows]


def delivered(db, ids):
    with db:
        for number in ids:
            if not valid_id(number):
                raise ValueError("留言编号必须为正整数")
            # NULL retains just the deduplication key once feedback has reached the chat.
            result = db.execute("UPDATE feedback SET text=NULL WHERE id=?", (number,))
            if result.rowcount != 1:
                raise ValueError("待标记的编号没有本地记录")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("collect", help="持久化一批留言并确认服务器收件")
    commands.add_parser("pending", help="读取一批待汇报的访客数据")
    mark = commands.add_parser("delivered", help="标记已在聊天中发布摘要的编号")
    mark.add_argument("ids", type=int, nargs="+")

    args = parser.parse_args()
    os.umask(0o077)
    with closing(open_database(STATE_DIR)) as db:
        if args.command == "collect":
            token = read_token(TOKEN_PATH)
            count = collect(db, lambda action, payload: post(token, action, payload))
            output = {"received": count}
        elif args.command == "pending":
            output = {"feedback": pending(db)}
        else:
            delivered(db, args.ids)
            output = {"delivered": args.ids}
    print(json.dumps(output, ensure_ascii=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, sqlite3.Error, ValueError, RuntimeError, http.client.HTTPException) as err:
        sys.exit(f"收件失败：{err}")
