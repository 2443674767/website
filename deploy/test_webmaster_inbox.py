"""Run from deploy with python3 -m unittest test_webmaster_inbox."""

from contextlib import closing
from pathlib import Path
import sqlite3
import tempfile
import unittest

import webmaster_inbox as inbox


def batch(ids, lease="one"):
    return {
        "lease_token": lease,
        "messages": [
            {"id": number, "text": f"反馈 {number}", "username": "visitor",
             "created_at": "2026-12-03T04:57:00Z"} for number in ids
        ],
    }


class InboxTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.directory = Path(temporary.name) / "inbox"

    def test_ack_failure_then_redelivery_before_or_after_reporting(self):
        def unavailable_ack(action, payload):
            if action == "claim":
                return batch([9, 3])
            # Open a second connection to prove both raw messages were committed.
            with closing(inbox.open_database(self.directory)) as disk:
                self.assertEqual(inbox.pending(disk), [
                    {"id": 3, "text": "反馈 3"}, {"id": 9, "text": "反馈 9"},
                ])
            raise TimeoutError("ack response lost")

        with closing(inbox.open_database(self.directory)) as db:
            with self.assertRaises(TimeoutError):
                inbox.collect(db, unavailable_ack)
            inbox.delivered(db, [3])

        def redelivery(action, payload):
            if action == "claim":
                return batch([3, 9], "renewed")
            self.assertEqual(payload["lease_token"], "renewed")
            self.assertCountEqual(payload["ids"], [3, 9])
            return {"acknowledged": 2}

        with closing(inbox.open_database(self.directory)) as db:
            self.assertEqual(inbox.collect(db, redelivery), 2)
            self.assertEqual(inbox.pending(db), [{"id": 9, "text": "反馈 9"}])
            inbox.delivered(db, [3, 9])
            self.assertEqual(inbox.pending(db), [])

    def test_bad_batch_or_failed_commit_never_acknowledged(self):
        def no_ack(action, payload):
            self.assertEqual(action, "claim")
            return batch([1, -2])

        with closing(inbox.open_database(self.directory)) as db:
            with self.assertRaises(ValueError):
                inbox.collect(db, no_ack)
            self.assertEqual(inbox.pending(db), [])
            db.execute("PRAGMA query_only=ON")

            def read_only(action, payload):
                self.assertEqual(action, "claim")
                return batch([1])

            with self.assertRaises(sqlite3.OperationalError):
                inbox.collect(db, read_only)

    def test_malformed_ack_preserves_feedback_and_reports_failure(self):
        def incomplete(action, payload):
            return batch([2]) if action == "claim" else {"acknowledged": 0}

        with closing(inbox.open_database(self.directory)) as db:
            with self.assertRaises(ValueError):
                inbox.collect(db, incomplete)
            self.assertEqual(inbox.pending(db), [{"id": 2, "text": "反馈 2"}])
            with self.assertRaises(ValueError):
                inbox.delivered(db, [2, 404])
            self.assertEqual(inbox.pending(db), [{"id": 2, "text": "反馈 2"}])

    def test_private_local_state_and_token(self):
        with closing(inbox.open_database(self.directory)):
            self.assertEqual(self.directory.stat().st_mode & 0o777, 0o700)
            for entry in self.directory.iterdir():
                self.assertEqual(entry.stat().st_mode & 0o777, 0o600)

        credential = self.directory / "token"
        credential.write_text("example\n")
        credential.chmod(0o644)
        with self.assertRaises(PermissionError):
            inbox.read_token(credential)
        credential.chmod(0o600)
        self.assertEqual(inbox.read_token(credential), "example")
