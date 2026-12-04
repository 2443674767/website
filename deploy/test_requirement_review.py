import json
from pathlib import Path
import tempfile
import unittest

import requirement_review as rr


class RequirementReviewTest(unittest.TestCase):
    def test_parse_env_file_and_model_resolution(self):
        with tempfile.TemporaryDirectory() as tmp:
            env_file = Path(tmp) / ".env"
            env_file.write_text(
                "# comment\n"
                "DEEPSEEK_API_KEY='sk-test-123'\n"
                "AI_MODEL_BASE_URL=http://172.30.83.1:18172/v1\n"
                "AI_MODEL_NAME=site-requirements\n",
                encoding="utf-8",
            )
            parsed = rr.parse_env_file(env_file)
            self.assertEqual(parsed["DEEPSEEK_API_KEY"], "sk-test-123")
            cfg = rr.resolve_model_config(parsed)
            self.assertTrue(cfg["deepseek"])
            self.assertEqual(cfg["endpoint"], rr.DEEPSEEK_ENDPOINT)
            self.assertEqual(cfg["model"], rr.DEEPSEEK_MODEL)
            self.assertEqual(cfg["api_key"], "sk-test-123")

        local_cfg = rr.resolve_model_config({
            "DEEPSEEK_API_KEY": "",
            "AI_MODEL_BASE_URL": "http://172.30.83.1:18172/v1/",
            "AI_MODEL_NAME": "site-requirements",
            "AI_MODEL_API_KEY": "local-secret",
        })
        self.assertFalse(local_cfg["deepseek"])
        self.assertEqual(local_cfg["endpoint"], "http://172.30.83.1:18172/v1/chat/completions")
        self.assertEqual(local_cfg["model"], "site-requirements")
        self.assertEqual(local_cfg["api_key"], "local-secret")

        custom_cfg = rr.resolve_model_config({
            "REVIEW_MODEL_URL": "https://example.com/v1/chat/completions",
            "REVIEW_MODEL_NAME": "custom-reviewer",
            "REVIEW_MODEL_API_KEY": "custom-key",
            "DEEPSEEK_API_KEY": "ignored",
        })
        self.assertEqual(custom_cfg["endpoint"], "https://example.com/v1/chat/completions")
        self.assertEqual(custom_cfg["model"], "custom-reviewer")
        self.assertEqual(custom_cfg["api_key"], "custom-key")

    def test_parse_review_response_approve_and_reject(self):
        approved = rr.parse_review_response(
            "```json\n"
            '{"decision":"approve","brief":"在 3D 地图起点广场增加指路牌并补充前端测试","reply":"需求已通过评审，已进入开发队列。"}'
            "\n```"
        )
        self.assertEqual(approved["decision"], "approve")
        self.assertIn("指路牌", approved["brief"])
        self.assertIn("开发队列", approved["reply"])

        rejected = rr.parse_review_response(
            '{"decision":"reject","brief":"should be cleared","reply":"需求描述较宽泛，请补充具体页面和预期效果。"}'
        )
        self.assertEqual(rejected["decision"], "reject")
        self.assertEqual(rejected["brief"], "")
        self.assertIn("请补充", rejected["reply"])

    def test_parse_review_response_rejects_invalid_payloads(self):
        with self.assertRaises(ValueError):
            rr.parse_review_response('{"decision":"maybe","brief":"","reply":"hi"}')
        with self.assertRaises(ValueError):
            rr.parse_review_response('{"decision":"approve","brief":"","reply":"ok"}')
        with self.assertRaises(ValueError):
            rr.parse_review_response('{"decision":"reject","brief":"","reply":""}')
        with self.assertRaises(ValueError):
            rr.parse_review_response("")

    def test_build_apply_sql_separates_approved_and_rejected_paths(self):
        item = {
            "requirement_id": 64,
            "title": "地图增加路标",
            "turn_id": 101,
            "conversation_id": 12,
            "latest_user_turn_id": 105,
        }
        approve_sql = rr.build_apply_sql(
            item,
            {"decision": "approve", "brief": "开发说明'带引号'", "reply": "已通过评审并进入开发队列"},
            reviewer="ai-reviewer",
        )
        self.assertIn("INSERT INTO ai_handoffs", approve_sql)
        self.assertIn("SET handoff_id = rh.id, state = 'queued'", approve_sql)
        self.assertIn("INSERT INTO ai_turns", approve_sql)
        self.assertIn("'开发说明''带引号'''", approve_sql)
        self.assertIn("'auto-review-64-105'", approve_sql)

        reject_sql = rr.build_apply_sql(
            item,
            {"decision": "reject", "brief": "", "reply": "暂未通过，请补充具体位置"},
            reviewer="ai-reviewer",
        )
        self.assertNotIn("INSERT INTO ai_handoffs", reject_sql)
        self.assertNotIn("state = 'queued'", reject_sql)
        self.assertIn("INSERT INTO ai_turns", reject_sql)
        self.assertIn("'rejected'", reject_sql)

    def test_process_pending_requirements_routes_decisions_and_fails_closed(self):
        pending_items = [
            {
                "requirement_id": 70,
                "title": "给小地图增加夜间配色",
                "turn_id": 201,
                "conversation_id": 31,
                "user_text": "提交需求 给小地图增加夜间配色",
                "assistant_text": "已提交需求 #70",
                "latest_user_turn_id": 201,
                "last_decision": "",
                "turns": [],
            },
            {
                "requirement_id": 71,
                "title": "随便改改",
                "turn_id": 202,
                "conversation_id": 32,
                "user_text": "提交需求 随便改改",
                "assistant_text": "已提交需求 #71",
                "latest_user_turn_id": 202,
                "last_decision": "",
                "turns": [],
            },
            {
                "requirement_id": 72,
                "title": "触发模型报错的需求",
                "turn_id": 203,
                "conversation_id": 33,
                "user_text": "提交需求 触发模型报错的需求",
                "assistant_text": "已提交需求 #72",
                "latest_user_turn_id": 203,
                "last_decision": "",
                "turns": [],
            },
        ]

        sql_calls = []

        def fake_psql(sql, read_only=False):
            sql_calls.append((read_only, sql))
            if "CREATE TABLE IF NOT EXISTS ai_requirement_reviews" in sql:
                return ""
            if "WITH candidates AS" in sql:
                return "\n".join(json.dumps(item, ensure_ascii=False) for item in pending_items) + "\n"
            if "INSERT INTO ai_handoffs" in sql:
                return json.dumps({
                    "applied": True,
                    "decision": "approved",
                    "requirement_id": 70,
                    "handoff_id": 501,
                    "reply_turn_id": 901,
                }) + "\n"
            return json.dumps({
                "applied": True,
                "decision": "rejected",
                "requirement_id": 71,
                "reply_turn_id": 902,
            }) + "\n"

        def fake_model(config, messages):
            prompt = messages[-1]["content"]
            if "#70" in prompt:
                return {
                    "decision": "approve",
                    "brief": "为小地图增加夜间主题配色并校验对比度",
                    "reply": "需求 #70 已通过评审并进入开发队列。",
                }
            if "#71" in prompt:
                return {
                    "decision": "reject",
                    "brief": "",
                    "reply": "需求 #71 描述过于笼统，请补充具体想改动的页面和效果。",
                }
            raise RuntimeError("模拟模型超时")

        summary = rr.process_pending_requirements(
            {"endpoint": "http://mock", "model": "mock", "api_key": "", "deepseek": False},
            limit=20,
            dry_run=False,
            psql=fake_psql,
            model_caller=fake_model,
        )
        self.assertEqual(summary["checked"], 3)
        self.assertEqual(summary["approved"], 1)
        self.assertEqual(summary["rejected"], 1)
        self.assertEqual(summary["failed"], 1)
        # Ensure failed item (#72) never triggered any DB write.
        write_sqls = [sql for read_only, sql in sql_calls if not read_only]
        self.assertEqual(len(write_sqls), 3)  # schema + #70 approve + #71 reject
        self.assertFalse(any("72" in sql for sql in write_sqls))

    def test_dry_run_performs_no_writes(self):
        sql_calls = []

        def fake_psql(sql, read_only=False):
            sql_calls.append((read_only, sql))
            if "to_regclass" in sql:
                return "f\n"
            return json.dumps({
                "requirement_id": 80,
                "title": "增加无人机电池指示",
                "turn_id": 301,
                "conversation_id": 41,
                "user_text": "提交需求 增加无人机电池指示",
                "assistant_text": "已提交需求 #80",
                "latest_user_turn_id": 301,
                "last_decision": "",
                "turns": [],
            }, ensure_ascii=False) + "\n"

        summary = rr.process_pending_requirements(
            {"endpoint": "http://mock", "model": "mock", "api_key": "", "deepseek": False},
            dry_run=True,
            psql=fake_psql,
            model_caller=lambda cfg, msgs: {
                "decision": "approve",
                "brief": "在飞行 HUD 中增加电量进度条",
                "reply": "需求 #80 已通过评审，已进入开发队列。",
            },
        )
        self.assertTrue(summary["dry_run"])
        self.assertEqual(summary["approved"], 1)
        self.assertTrue(all(read_only for read_only, _ in sql_calls))


if __name__ == "__main__":
    unittest.main()
