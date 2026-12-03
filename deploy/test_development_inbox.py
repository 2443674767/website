import io
import json
import sys
import tempfile
import unittest
from pathlib import Path
from contextlib import closing, redirect_stderr, redirect_stdout
from unittest.mock import patch

import development_inbox as dev


def job(n):
    return dict(
        id=n,
        conversation_id=3,
        turn_id=4,
        brief="验证页面提示",
        approved_by="owner",
        approved_at="2026-12-03T08:00:00Z",
        user_text="访客原文",
        assistant_text="对话回复",
    )


class DevelopmentInboxTest(unittest.TestCase):
    def test_durable_before_ack_and_replay(self):
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "queue"

            def transport(action, body):
                if action == "development/claim":
                    return {"handoffs": [job(8)], "lease_token": "lease"}
                self.assertEqual(body, {"lease_token": "lease", "ids": [8]})
                with closing(dev.open_queue(path)) as again:
                    item = dev.next_job(again)
                    self.assertEqual(item["brief"], "验证页面提示")
                    self.assertNotIn("user_text", item)
                raise TimeoutError

            with closing(dev.open_queue(path)) as db:
                with self.assertRaises(TimeoutError):
                    dev.collect(db, transport)
                self.assertEqual(dev.next_job(db)["state"], "ready")
                first = dev.take(db)
                self.assertEqual(first["id"], 8)
                with closing(dev.open_queue(path)) as another:
                    self.assertIsNone(dev.take(another))
                    another.execute("UPDATE development SET expires=0").connection.commit()
                    second = dev.take(another)
                self.assertNotEqual(first["owner"], second["owner"])
                with self.assertRaises(ValueError):
                    dev.advance(db, 8, first["owner"], True)
                self.assertEqual(dev.next_job(db)["state"], "started")
                dev.advance(db, 8, second["owner"], False)
                dev.advance(db, 8, second["owner"], True)

                def replay(action, body):
                    return (
                        {"handoffs": [job(8)], "lease_token": "new"}
                        if action.endswith("claim")
                        else {"acknowledged": 1}
                    )

                self.assertEqual(dev.collect(db, replay), 1)
                self.assertIsNone(dev.next_job(db))

    def test_invalid_snapshot_never_acknowledged(self):
        with (
            tempfile.TemporaryDirectory() as work,
            closing(dev.open_queue(Path(work) / "queue")) as db,
        ):

            def bad(action, body):
                self.assertTrue(action.endswith("claim"))
                return {"lease_token": "one", "handoffs": [job(1), dict(job(2), brief="")]}

            with self.assertRaises(ValueError):
                dev.collect(db, bad)
            self.assertIsNone(dev.next_job(db))


class PublicProgressTest(unittest.TestCase):
    release = "0.0.9"
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.directory = Path(work.name) / "queue"
        version_file = Path(work.name) / "version"
        version_file.write_text(self.release)
        self.version_file = version_file
        version_patch = patch.object(dev, "VERSION_FILE", version_file)
        version_patch.start()
        self.addCleanup(version_patch.stop)
        self.claims = [dict(job(8), requirement_id=32)]
        self.progress = []
        self.reply = lambda payload: payload

    def transport(self, token, action, payload):
        self.assertEqual(token, "worker-token")
        if action == "development/claim":
            claims, self.claims = self.claims, []
            return {"handoffs": claims, "lease_token": "lease"}
        if action == "development/ack":
            return {"acknowledged": len(payload["ids"])}
        self.assertEqual(action, "development/progress")
        self.progress.append(dict(payload))
        return self.reply(payload)

    def command(self, *args):
        stdout = io.StringIO()
        with (
            patch.object(sys, "argv", ["development_inbox.py", *args]),
            patch.object(dev.inbox, "STATE_DIR", self.directory),
            patch.object(dev.inbox, "read_token", return_value="worker-token"),
            patch.object(dev.inbox, "post", self.transport),
            redirect_stdout(stdout),
            redirect_stderr(io.StringIO()),
        ):
            dev.main()
        return json.loads(stdout.getvalue())

    def test_lease_and_result_survive_offline_before_publication(self):
        def offline(payload):
            # A second connection sees the committed workflow state on every delivery.
            with closing(dev.open_queue(self.directory)) as disk:
                local = dev.next_job(disk)
                if len(self.progress) == 1:
                    self.assertEqual(local["state"], "started")
            raise TimeoutError("offline")

        self.reply = offline
        self.command("collect")
        self.assertEqual(self.progress, [])
        handoff = self.command("take")["handoff"]
        started = {"id": 8, "state": "started", "result": ""}
        self.assertEqual(self.progress, [started])
        self.assertEqual(handoff["requirement_id"], 32)
        result = "页面已支持键盘关闭，已验证。"
        self.command("finish", "8", handoff["owner"], "--result", result)
        self.assertIsNone(self.command("next")["handoff"])
        self.version_file.write_text("0.0.10")
        self.reply = lambda payload: payload
        self.progress.clear()
        self.command("collect")
        self.assertEqual(self.progress, [started, {"id": 8, "state": "finished", "version": self.release, "result": result}])
        self.progress.clear()
        self.command("collect")
        self.assertEqual(self.progress, [])

    def test_public_finish_requires_actual_result_and_current_owner(self):
        self.command("collect")
        owner = self.command("take")["handoff"]["owner"]
        for args in [[], ["--result", " \n"], ["--result", "字" * 2001]]:
            with self.assertRaisesRegex(ValueError, "结果"):
                self.command("finish", "8", owner, *args)
        with self.assertRaises(ValueError):
            self.command("finish", "8", "stale-owner", "--result", "已经交付")
        self.assertEqual(self.command("next")["handoff"]["state"], "started")
        self.assertEqual(self.progress, [{"id": 8, "state": "started", "result": ""}])
        self.command("finish", "8", owner, "--result", " 已经交付 ")
        self.assertEqual(self.progress[-1], {"id": 8, "state": "finished", "version": self.release, "result": "已经交付"})

    def test_mismatched_confirmation_is_retried_including_after_lost_finish_response(self):
        self.command("collect")
        self.reply = lambda payload: dict(payload, id=5)
        owner = self.command("take")["handoff"]["owner"]
        self.reply = lambda payload: payload
        self.command("collect")
        started = {"id": 8, "state": "started", "result": ""}
        self.assertEqual(self.progress, [started, started])
        self.reply = lambda payload: dict(payload, result="其他")
        self.command("finish", "8", owner, "--result", "修复了按钮")
        self.reply = lambda payload: payload
        self.command("collect")
        finished = {"id": 8, "state": "finished", "version": self.release, "result": "修复了按钮"}
        self.assertEqual(self.progress, [started, started, finished, finished])

    def test_replaying_same_finished_command_can_retry_pending_report(self):
        self.command("collect")
        owner = self.command("take")["handoff"]["owner"]
        self.reply = lambda payload: dict(payload, result="其他")
        self.command("finish", "8", owner, "--result", "修复了按钮")
        self.reply = lambda payload: payload
        self.command("finish", "8", owner, "--result", "修复了按钮")
        self.assertEqual(len(self.progress), 3)
        with self.assertRaises(ValueError):
            self.command("finish", "8", owner, "--result", "修改后的结果")
        with self.assertRaises(ValueError):
            self.command("finish", "8", "someone-else", "--result", "修复了按钮")

    def test_rejected_report_does_not_hide_another_jobs_progress(self):
        self.claims.append(dict(job(9), requirement_id=33))
        self.command("collect")

        def reject_first(payload):
            if payload["id"] == 8:
                raise RuntimeError("HTTP 409")
            return payload

        self.reply = reject_first
        first = self.command("take")["handoff"]
        self.command("finish", "8", first["owner"], "--result", "已修复")
        second = self.command("take")["handoff"]
        self.command("finish", "9", second["owner"], "--result", "已验证")
        self.assertEqual([p for p in self.progress if p["id"] == 9], [
            {"id": 9, "state": "started", "result": ""},
            {"id": 9, "state": "finished", "version": self.release, "result": "已验证"},
        ])
