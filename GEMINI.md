## 公开需求评审交接

当站长安排 Gemini 评审本网站的公开需求时，评审完成后把结论写入云端权威队列。
从 website Git 仓库根目录调用现有 SSH 包装器，向以下命令的标准输入传入一份 UTF-8 JSON：

```sh
deploy/ssh root@47.113.218.74 'cd /opt/personal_hub/website && python3 deploy/submit_gemini_review.py'
```

字段为整数 `requirement_id`、`decision`（`approve` 或 `reject`）、给访客的中文 `reply`，
以及通过项的 `brief`（开发目标、范围和验收要点，最多 2000 字）。仅提交 Gemini 已实际评审的需求。
通过项以云端返回的 `applied: true` 和 `handoff_id` 为交接凭据。若返回 `applied: false`，
先按原需求编号核对已有交接。完整接收与回执流程见 `deploy/README.md` 的「Gemini 评审交接与按日开发会话」。
