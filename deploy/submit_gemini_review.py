"""Record a completed Gemini review supplied on stdin on the production host."""
import json
import sys

import requirement_review as reviews


def submit(data):
    number = data["requirement_id"]
    if type(number) is not int or number < 1:
        raise ValueError("需要有效的公开需求编号")
    for field in ("decision", "reply", "brief"):
        if not isinstance(data.get(field, ""), str):
            raise ValueError("评审字段必须是文字")
    review = reviews.parse_review_response(json.dumps(data))
    snapshot = reviews.run_psql(f"""
        SELECT json_build_object('requirement_id',q.id,'turn_id',t.id,'conversation_id',t.conversation_id,
          'latest_user_turn_id',(SELECT max(id) FROM ai_turns WHERE conversation_id=t.conversation_id
             AND status='completed' AND client_id NOT LIKE 'auto-review-%'))
        FROM ai_requirements q JOIN ai_turns t ON t.id=q.turn_id
        JOIN ai_conversations c ON c.id=t.conversation_id AND c.mode='development'
        WHERE q.id={number} AND q.archive_key IS NULL AND t.status='completed';
    """, read_only=True).strip()
    if not snapshot:
        raise ValueError("未找到对应的公开开发需求")
    return reviews.apply_review(json.loads(snapshot), review, reviewer="gemini")


if __name__ == "__main__":
    try:
        print(json.dumps(submit(json.load(sys.stdin)), ensure_ascii=False))
    except (OSError, KeyError, ValueError, RuntimeError) as error:
        sys.exit(str(error))
