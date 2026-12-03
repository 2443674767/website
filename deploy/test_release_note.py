import unittest

import release


class ReleaseNoteTest(unittest.TestCase):
    def test_public_note_is_keyed_by_release_and_plain_text_is_quoted(self):
        note = {"version": "0.0.85", "title": "What's new?", "result": "书架显示此次更新。"}
        sql = release.shelf_release_sql("0.0.85", note)
        self.assertIn("'release:0.0.85'", sql)
        self.assertIn("What''s new?", sql)
        self.assertIn("ON CONFLICT (archive_key) DO NOTHING", sql)

    def test_old_version_or_missing_summary_cannot_be_published(self):
        for version, title, result in [("0.0.84", "旧版本", "旧说明"), ("0.0.85", " ", "说明"),
                                       ("0.0.85", "新版本", ""), ("0.0.85", "新版本", "第一行\n第二行")]:
            with self.subTest(version=version, title=title, result=result), self.assertRaises(ValueError):
                release.shelf_release_sql("0.0.85", dict(version=version, title=title, result=result))
