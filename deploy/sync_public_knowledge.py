"""Refresh the Obsidian vault's public database export from the site."""
import json
import os
import re
import tempfile
from datetime import datetime, timezone
from pathlib import Path
from urllib.parse import urlencode
from urllib.request import urlopen

SITE = "https://zhangyuan.click"
VAULT = Path(os.environ.get("AI_SITE_VAULT", Path(__file__).resolve().parents[1] / "tcp_comm/internal/chat/小站知识库"))
SOURCES = {
    "posts": ("博客文章", "/api/blog/posts"),
    "friends": ("公开友链", "/api/blog/friends"),
    "guestbook": ("公开留言", "/api/blog/guestbook"),
    "requirements": ("公开需求", "/chat/api/requirements"),
}
STATES = {"pending": "待确认", "queued": "已确认·待领取", "started": "开发中", "finished": "已实现"}


def note(title, summary, keywords, kind, source, body, **extra):
    properties = dict(title=title, summary=summary, keywords=keywords, kind=kind,
                      source=source, tags=["小站/" + kind], **extra)
    header = "\n".join(f"{key}: {json.dumps(value, ensure_ascii=False)}" for key, value in properties.items())
    return f"---\n{header}\n---\n\n# {title}\n\n{body.strip()}\n"


def pages(path, **query):
    seen = set()
    while True:
        with urlopen(SITE + path + "?" + urlencode(query), timeout=15) as response:
            data = json.load(response)
        yield from data["items"]
        cursor = data.get("next")
        if not cursor:
            return
        if cursor in seen:
            raise ValueError("Repeated pagination cursor on " + path)
        seen.add(cursor)
        query["before"] = cursor


def discussion(path):
    lines = []
    for root in pages(path):
        replies = pages(path, root=root["id"]) if root["childCount"] else ()
        for reply in (root, *replies):
            author = "站长" if reply["author"] else reply["title"]
            lines.append(f"**{author}** · {reply['createdAt']}\n\n{reply['body']}")
    return "\n\n".join(lines)


def collect():
    files = {}
    directory = []
    date = datetime.now(timezone.utc).date().isoformat()
    for key, (label, path) in SOURCES.items():
        directory.append(f"## {label}\n")
        for row in pages(path, **({"limit": 50} if key == "requirements" else {})):
            ident = str(row["id"])
            if not re.fullmatch(r"[a-f0-9]{24}|[1-9][0-9]*", ident):
                raise ValueError("Invalid public record ID")
            title = row["title"]
            keywords = [label]
            body = row.get("body", "")
            summary = " ".join(body.split())[:96] or title
            if key == "requirements":
                title = f"需求 #{ident} · {title}"
                version = row["version"] or "待交付"
                summary = f"{STATES.get(row['state'], row['state'])} · {version}"
                keywords += ["#" + ident, version]
                body = summary + "\n\n" + row["result"]
            else:
                keywords += [row["category"]] if row.get("category") else []
                if row.get("url"):
                    body += "\n\n友链地址 " + row["url"]
                if row.get("avatar"):
                    body += "\n\n头像来源 " + row["avatar"]
                if row.get("createdAt"):
                    body += "\n\n发表于 " + row["createdAt"]
                replies = discussion(path + "/" + ident + "/replies")
                if replies:
                    body += "\n\n## 公开回复\n\n" + replies
            stem = label + "-" + ident
            files[stem + ".md"] = note(title, summary, keywords, "公开摘录", SITE + path,
                body, collection=label, captured=date, related=["[[公开资料目录]]"])
            alias = title.replace("|", "｜").replace("]", "］").replace("\n", " ")
            directory.append(f"- [[{stem}|{alias}]]")
        directory.append("")
    files["公开资料目录.md"] = note("公开资料目录", "按栏目浏览已发布的内容。", [], "索引",
        SITE, "\n".join(directory), captured=date, related=["[[知识库首页]]"])
    return files


def main():
    files = collect()  # Fetch every page before touching the previous export.
    dest = VAULT / "公开资料"
    dest.mkdir(parents=True, exist_ok=True)
    for name, content in files.items():
        target = dest / name
        if target.exists() and target.read_text() == content:
            continue
        with tempfile.NamedTemporaryFile("w", dir=dest, delete=False, encoding="utf-8") as temp:
            temp.write(content)
            os.fchmod(temp.fileno(), 0o644)
        os.replace(temp.name, target)
    for old in dest.glob("*.md"):
        if old.name not in files and re.fullmatch(r"(博客文章|公开友链|公开留言|公开需求)-[a-f0-9]+\.md", old.name):
            old.unlink()
    print(f"Refreshed {len(files) - 1} public records.")


if __name__ == "__main__":
    main()
