import unittest
from pathlib import Path
from tempfile import TemporaryDirectory
from zipfile import ZipFile

import knowledge_release as knowledge


class KnowledgeReleaseTest(unittest.TestCase):
    def test_archived_files_match_reviewed_inputs(self):
        with TemporaryDirectory() as tmp:
            root = Path(tmp)
            note = root / knowledge.GUIDES / "驾驶.md"
            note.parent.mkdir(parents=True)
            note.write_text("按方向键驾驶")
            (root / "car.js").write_text("function steer() {}")
            (root / "car.test.js").write_text("test('steering works', () => {})")
            topic = {"source": ["car.js"], "tests": {"car.test.js": "steering works"}}
            topics = {"驾驶": topic}
            topic["reviewed"] = knowledge.fingerprint(root, "驾驶", topic)
            output = root / "private.zip"
            knowledge.archive(root, topics, "1.2.3", output)
            with ZipFile(output) as z:
                self.assertEqual(z.read("car.js"), b"function steer() {}")
                self.assertIn(b'1.2.3', z.read("index.json"))
            (root / "car.js").write_text("function steer(angle) {}")
            with self.assertRaisesRegex(ValueError, "驾驶"):
                knowledge.archive(root, topics, "1.2.4", output)
            (note.parent / "新功能.md").touch()
            with self.assertRaisesRegex(ValueError, "新功能"):
                knowledge.archive(root, topics, "1.2.4", output)

    def test_public_work_boards_and_contact_destinations(self):
        from html.parser import HTMLParser
        class Links(HTMLParser):
            def __init__(self):
                super().__init__()
                self.urls = set()

            def handle_starttag(self, tag, attrs):
                if tag == "a":
                    self.urls.add(dict(attrs).get("href", "").split("?")[0])

        html = Links()
        html.feed((knowledge.ROOT / "frontend/3d/src/index.html").read_text())
        self.assertTrue({"https://github.com/2443674767/", "mailto:yuan_zhang_daxia@163.com",
                         "https://blog.csdn.net/qq_52640808"} <= html.urls)
        boards = (knowledge.ROOT / "frontend/3d/src/javascript/World/Sections/ProjectsSection.js").read_text()
        for url in ("https://github.com/2443674767", "https://zhangyuan.click/work/2025work.html", "/work/2026work.html"):
            self.assertIn("href: '" + url + "'", boards)
