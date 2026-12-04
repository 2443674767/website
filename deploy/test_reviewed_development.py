from contextlib import closing
from datetime import datetime
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
import json

import reviewed_development as worker


class ReviewedDevelopmentTest(unittest.TestCase):
    def test_midnight_replay_and_persist_before_ack(self):
        with TemporaryDirectory() as tmp, closing(worker.database(Path(tmp) / "queue")) as db:
            def store(number, timestamp):
                worker.save(db, {"id": number, "requirement_id": number+10, "brief": "通过的功能"},
                            datetime.fromisoformat(timestamp))
            store(1, "2026-12-04T15:59:00+00:00")
            store(2, "2026-12-04T15:59:59+00:00")
            store(3, "2026-12-04T16:00:00+00:00")
            store(1, "2026-12-04T18:00:00+00:00")
            jobs = db.execute("SELECT * FROM jobs ORDER BY id").fetchall()
            self.assertEqual([j["day"] for j in jobs], ["2026-12-04", "2026-12-04", "2026-12-05"])
            ids = ["00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"]
            starts = []
            def start(args, **kwargs):
                resumed = "resume" in args
                thread = args[-2] if resumed else ids[0 if not starts else 1]
                starts.append((resumed, thread))
                from unittest.mock import MagicMock
                child = MagicMock()
                child.__enter__.return_value = child
                child.stdout = map(json.dumps, [
                    {"type":"thread.started","thread_id":thread},
                    {"type":"item.completed","item":{"type":"agent_message","text":json.dumps(
                        {"status":"finished","result":"已验证","version":"1.0"})}},
                    {"type":"turn.completed"}])
                child.wait.return_value = 0
                return child
            def post(action, data):
                with closing(worker.database(Path(tmp) / "queue")) as peer:
                    self.assertIsNotNone(peer.execute("SELECT id FROM jobs WHERE id=?", (data["id"],)).fetchone())
                return data
            with patch.object(worker.subprocess,"Popen",side_effect=start), patch.object(worker.subprocess,"run") as opened:
                for job in jobs:
                    worker.process_job(db, job, post=post)
                    saved = db.execute("SELECT * FROM jobs WHERE id=?", (job["id"],)).fetchone()
                    self.assertEqual(saved["state"], "report")
                    worker.process_job(db, saved, post=post)
            self.assertEqual(starts, [(False,ids[0]), (True,ids[0]), (False,ids[1])])
            self.assertEqual(opened.call_count,2)
            self.assertEqual(db.execute("SELECT count(*) FROM jobs WHERE state='finished'").fetchone()[0],3)
