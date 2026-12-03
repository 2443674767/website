"""Record the reviewed guide, implementation and tests in a private release archive."""
import argparse
import hashlib
import json
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

ROOT = Path(__file__).resolve().parents[1]
GUIDES = Path("tcp_comm/internal/chat/小站知识库/全站导览")
CATALOG = ROOT / "deploy/knowledge-topics.json"


def inputs(root, title, topic):
    if not topic["source"] or not topic["tests"]:
        raise ValueError(f"{title} 缺少源码或测试关联")
    paths = [(GUIDES / (title + ".md")).as_posix(), *topic["source"], *topic["tests"]]
    content = {}
    for name in paths:
        path = root / name
        if Path(name).is_absolute() or path.resolve() != root.resolve() / name or ".." in Path(name).parts:
            raise ValueError(f"{title} 的定位超出仓库或经过符号链接: {name}")
        content[name] = path.read_bytes()
    for name, anchor in topic["tests"].items():
        if not anchor or anchor.encode() not in content[name]:
            raise ValueError(f"{title} 的测试已变更: {name} {anchor}")
    return content


def digest(content, topic):
    hashes = {name: hashlib.sha256(data).hexdigest() for name, data in content.items()}
    record = json.dumps([hashes, topic["source"], topic["tests"]], sort_keys=True).encode()
    return hashlib.sha256(record).hexdigest()


def fingerprint(root, title, topic):
    return digest(inputs(root, title, topic), topic)


def archive(root, topics, version, output):
    guides = {p.stem for p in (root / GUIDES).glob("*.md")}
    if guides != topics.keys():
        raise ValueError(f"导览与源码关联目录不一致: {sorted(guides ^ topics.keys())}")
    files = {}
    for title, topic in topics.items():
        content = inputs(root, title, topic)
        if digest(content, topic) != topic.get("reviewed"):
            raise ValueError(f"请核对「{title}」的说明、源码和测试，再更新 reviewed")
        files.update(content)
    index = {"version": version, "guides": GUIDES.as_posix(), "topics": topics}
    files["index.json"] = json.dumps(index, ensure_ascii=False, indent=2).encode()
    # Fixed metadata makes a retry for the same immutable release byte-identical.
    with ZipFile(output, "w") as bundle:
        for name, data in sorted(files.items()):
            bundle.writestr(ZipInfo(name), data, compress_type=ZIP_DEFLATED)


def load_topics():
    return json.loads(CATALOG.read_text())


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--review", metavar="主题", help="核对说明和关联文件后更新该主题指纹")
    args = parser.parse_args()
    topics = load_topics()
    if args.review:
        if args.review not in topics:
            parser.error("未知主题")
        topics[args.review]["reviewed"] = fingerprint(ROOT, args.review, topics[args.review])
        CATALOG.write_text(json.dumps(topics, ensure_ascii=False, indent=2) + "\n")
    else:
        from tempfile import TemporaryDirectory
        with TemporaryDirectory() as tmp:
            archive(ROOT, topics, (ROOT / "version").read_text().strip(), Path(tmp) / "knowledge.zip")
        print(f"已核对 {len(topics)} 篇功能导览")
