"""Receive only webmaster-approved development briefs for the development chat."""

import argparse
from contextlib import closing
import http.client
import json
import os
import sqlite3
import re
from pathlib import Path
import secrets
import sys

import webmaster_inbox as inbox

VERSION_FILE = Path(__file__).resolve().parents[1] / "version"


def open_queue(directory):
    db = inbox.open_private_database(directory, "development.sqlite3")
    db.row_factory = sqlite3.Row
    db.execute("""CREATE TABLE IF NOT EXISTS development (
        id INTEGER PRIMARY KEY, conversation_id INTEGER NOT NULL, turn_id INTEGER NOT NULL,
        approved_by TEXT NOT NULL, approved_at TEXT NOT NULL, brief TEXT NOT NULL,
        state TEXT NOT NULL DEFAULT 'ready' CHECK(state IN ('ready','started','finished')),
        owner TEXT, expires INTEGER
    )""")
    db.execute("""CREATE TABLE IF NOT EXISTS public_development (
        id INTEGER PRIMARY KEY REFERENCES development(id), requirement_id INTEGER NOT NULL,
        reported TEXT NOT NULL DEFAULT 'ready', result TEXT NOT NULL DEFAULT ''
    )""")
    with db:
        db.execute("BEGIN IMMEDIATE")
        if "version" not in {r["name"] for r in db.execute("PRAGMA table_info(public_development)")}:
            db.execute("ALTER TABLE public_development ADD COLUMN version TEXT NOT NULL DEFAULT ''")
    return db


def collect(db, request):
    result = request("development/claim", {"limit": 20})
    jobs = result.get("handoffs")
    if not isinstance(jobs, list) or len(jobs) > 20:
        raise ValueError("开发交接列表无效")
    if not jobs:
        return 0
    lease = result.get("lease_token")
    if not isinstance(lease, str) or not lease:
        raise ValueError("缺少交接租约")
    ids = []
    with db:
        for job in jobs:
            if not isinstance(job, dict) or not all(
                inbox.valid_id(job.get(k)) for k in ("id", "conversation_id", "turn_id")
            ):
                raise ValueError("开发交接编号无效")
            if not all(
                isinstance(job.get(k), str) and job[k].strip()
                for k in ("approved_by", "approved_at", "brief")
            ):
                raise ValueError("缺少站长审批信息")
            # The selected dialogue stays on the website. Only the admin-authored scope
            # enters the development workflow, even if other fields are present.
            db.execute(
                """INSERT INTO development(id,conversation_id,turn_id,approved_by,approved_at,brief)
                          VALUES(:id,:conversation_id,:turn_id,:approved_by,:approved_at,:brief)
                          ON CONFLICT(id) DO NOTHING""",
                job,
            )
            if "requirement_id" in job:
                if not inbox.valid_id(job["requirement_id"]):
                    raise ValueError("公开需求编号无效")
                db.execute(
                    """INSERT INTO public_development(id,requirement_id) VALUES(?,?)
                       ON CONFLICT(id) DO NOTHING""",
                    (job["id"], job["requirement_id"]),
                )
            ids.append(job["id"])
    ack = request("development/ack", {"lease_token": lease, "ids": ids})
    if type(ack.get("acknowledged")) is not int or ack["acknowledged"] != len(ids):
        raise ValueError("开发交接确认数量不符")
    return len(ids)


def next_job(db):
    row = db.execute(
        "SELECT id, conversation_id, turn_id, brief, state, approved_at, approved_by FROM development WHERE state!='finished' ORDER BY id LIMIT 1"
    ).fetchone()
    return dict(row) if row else None


def take(db):
    # At most one runnable handoff per chat; another worker must wait for this
    # claim to finish or expire. The owner token fences late finish/renew calls.
    owner = secrets.token_hex(16)
    with db:
        row = db.execute(
            """UPDATE development SET state='started', owner=?,
              expires=unixepoch()+7200
              WHERE id=(SELECT id FROM development WHERE state!='finished' ORDER BY id LIMIT 1)
              AND (state='ready' OR expires <= unixepoch())
              RETURNING *""",
            (owner,),
        ).fetchone()
        if row is None:
            return None
        handoff = dict(row)
        public = db.execute(
            "SELECT requirement_id FROM public_development WHERE id=?", (row["id"],)
        ).fetchone()
        if public:
            handoff["requirement_id"] = public["requirement_id"]
            handoff["finish_instruction"] = "验证完成后用 finish ID OWNER --result 提交可公开的实际改动和验证结果。"
        return handoff


def advance(db, number, owner, finish, public_result="", version=None):
    if not inbox.valid_id(number):
        raise ValueError("无效交接编号")
    summary = public_result.strip()
    with db:
        state = "finished" if finish else "started"
        result = db.execute(
            """UPDATE development SET state=?, expires=unixepoch()+7200
            WHERE id=? AND state='started' AND owner=? AND expires>unixepoch()""",
            (state, number, owner),
        )
        if result.rowcount != 1:
            if finish and db.execute(
                """SELECT 1 FROM development d JOIN public_development p ON p.id=d.id
                   WHERE d.id=? AND d.state='finished' AND d.owner=? AND p.result=? AND (? IS NULL OR p.version=?)""",
                (number, owner, summary, version, version),
            ).fetchone():
                return
            raise ValueError("开发任务的领取凭据已失效")
        if finish and db.execute("SELECT 1 FROM public_development WHERE id=?", (number,)).fetchone():
            if not 1 <= len(summary) <= 2000:
                raise ValueError("请用 --result 提供 1 至 2000 字的公开交付结果")
            if version is None:
                version = VERSION_FILE.read_text().strip()
            if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,63}", version):
                raise ValueError("请提供有效的交付版本")
            db.execute("UPDATE public_development SET result=?,version=? WHERE id=?", (summary, version, number))


def report_progress(db, request):
    # Both the local transition and its public result are committed before any
    # POST. Only advance the cursor for the exact transition the server confirmed.
    pending = db.execute(
        """SELECT p.id, p.reported, p.result, p.version, d.state FROM public_development p
           JOIN development d ON d.id=p.id WHERE p.reported!=d.state ORDER BY p.id"""
    ).fetchall()
    for row in pending:
        reported = row["reported"]
        states = ["started"] if reported == "ready" else []
        if row["state"] == "finished":
            states.append("finished")
        for state in states:
            result = row["result"] if state == "finished" else ""
            payload = {"id": row["id"], "state": state, "result": result}
            if state == "finished" and row["version"]:
                payload["version"] = row["version"]
            try:
                ack = request("development/progress", payload)
                # A concurrent reporter may already have sent the final result.
                already_finished = state == "started" and ack.get("state") == "finished"
                matching_state = (ack.get("state") == state and ack.get("result") == result
                                  and ("version" not in payload or ack.get("version") == payload["version"]))
                if (
                    not inbox.valid_id(ack.get("id"))
                    or ack["id"] != row["id"]
                    or not (already_finished or matching_state)
                ):
                    raise ValueError("开发进度回执与上报内容不符")
            except (ValueError, RuntimeError) as error:
                print(f"交接 {row['id']} 的开发进度待重试：{error}", file=sys.stderr)
                break
            with db:
                db.execute(
                    "UPDATE public_development SET reported=? WHERE id=? AND reported=?",
                    (state, row["id"], reported),
                )
            reported = state


def worker_request(action, payload):
    return inbox.post(inbox.read_token(inbox.TOKEN_PATH), action, payload)


def retry_reports(db):
    try:
        report_progress(db, worker_request)
    except (OSError, sqlite3.Error, http.client.HTTPException) as error:
        print(f"开发进度待重试：{error}", file=sys.stderr)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    commands.add_parser("collect")
    commands.add_parser("next")
    commands.add_parser("take")
    for action in ("renew", "finish"):
        command = commands.add_parser(action)
        command.add_argument("id", type=int)
        command.add_argument("owner")
        if action == "finish":
            command.add_argument("--version", help="实际交付版本，默认读取项目 version")
            command.add_argument("--result", default="", help="可公开的实际改动和验证结果，最多 2000 字")
    args = parser.parse_args()
    os.umask(0o077)
    with closing(open_queue(inbox.STATE_DIR)) as db:
        if args.action == "collect":
            retry_reports(db)
            output = {"received": collect(db, worker_request)}
        elif args.action == "next":
            output = {"handoff": next_job(db)}
        elif args.action == "take":
            output = {"handoff": take(db)}
            if output["handoff"]:
                retry_reports(db)
        else:
            state = {"renew": "started", "finish": "finished"}[args.action]
            advance(db, args.id, args.owner, args.action == "finish", getattr(args, "result", ""), getattr(args, "version", None))
            output = {"id": args.id, "state": state}
            retry_reports(db)
        print(json.dumps(output, ensure_ascii=False))


if __name__ == "__main__":
    try:
        main()
    except (OSError, sqlite3.Error, ValueError, RuntimeError, http.client.HTTPException) as error:
        sys.exit(f"开发交接失败：{error}")
