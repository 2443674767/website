package chat

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type requirementCommand struct {
	kind, summary string
	previous      bool
	id            int64
}

// Accept whole progress questions, with a public number before or after the question.
var progressQuestion = regexp.MustCompile(`^(?:请问|请|帮我)?(?:查询|查看|查一下|查查|看一下|看看)?` +
	`(?:我的|这个|这条|这项|最新的|上次的)?(?:需求)?(?:编号)?(?:[#＃]?([0-9]+))?(?:的)?(?:现在|目前)?` +
	`(?:(?:开发|实现)?(?:进度|状态|进展)(?:如何|怎样|怎么样|到哪了|到哪里了|是什么|呢|了吗)?(?:了)?` +
	`|(?:开始开发|在开发|开发|实现|完成|做好|开发好)(?:了吗|了没有|了没|没有|了么|了嘛)|(?:有没有|是否已|是否已经)(?:开始开发|实现|完成|做好)|做到哪了)` +
	`(?:[#＃]?([0-9]+))?$`)
var approvalCommand = regexp.MustCompile(`^(?:开始开发|确认开发)\s*[#＃]\s*[1-9][0-9]*(?:\s+[\s\S]+)?$`)

func parseRequirementCommand(text string) requirementCommand {
	text = strings.TrimSpace(text)
	if rest, ok := strings.CutPrefix(text, "提交需求"); ok {
		first, _ := utf8.DecodeRuneInString(rest)
		if rest == "" || unicode.IsSpace(first) || first == ':' || first == '：' {
			summary := strings.TrimSpace(rest)
			if strings.HasPrefix(summary, ":") || strings.HasPrefix(summary, "：") {
				_, width := utf8.DecodeRuneInString(summary)
				summary = strings.TrimSpace(summary[width:])
			}
			return requirementCommand{kind: "submit", summary: summary, previous: rest == ""}
		}
	}
	// Only a complete command can submit or fetch a public record.
	normalized := strings.TrimRight(strings.Join(strings.Fields(text), ""), "？?。！!")
	switch normalized {
	case "需求清单", "需求书架", "查看需求清单", "查看需求书架":
		return requirementCommand{kind: "list"}
	}
	if approvalCommand.MatchString(text) {
		return requirementCommand{kind: "admin"}
	}
	if m := progressQuestion.FindStringSubmatch(normalized); m != nil {
		idText := m[1] + m[2]
		cmd := requirementCommand{kind: "progress"}
		if idText != "" {
			id, err := strconv.ParseInt(idText, 10, 64)
			if err != nil || id < 1 || m[1] != "" && m[2] != "" {
				return requirementCommand{kind: "invalid_id"}
			}
			cmd.id = id
		}
		return cmd
	}
	return requirementCommand{}
}

func lastRequirementDescription(ctx context.Context, tx *sql.Tx, conversationID, before int64) (string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT user_text FROM ai_turns WHERE conversation_id=$1 AND id<$2 ORDER BY id DESC`, conversationID, before)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var text string
		if err = rows.Scan(&text); err != nil {
			return "", err
		}
		if parseRequirementCommand(text).kind != "" {
			continue
		}
		switch strings.TrimRight(strings.TrimSpace(text), "。！!？?～~") {
		case "", "好", "好的", "嗯", "嗯嗯", "确认", "收到", "可以", "谢谢", "感谢", "你好", "继续":
			continue
		}
		return text, nil
	}
	return "", rows.Err()
}

func requirementProgressText(id int64, title, state, result string) string {
	label := map[string]string{"pending": "待确认", "queued": "已确认·待领取", "started": "开发中", "finished": "已实现"}[state]
	text := fmt.Sprintf("#%d %s · %s", id, title, label)
	if result != "" {
		text += "\n" + result
	}
	return text
}

// The caller holds the owner and conversation locks. The request, stored
// receipt and originating turn commit together, including for browser guests.
func runRequirementCommand(ctx context.Context, tx *sql.Tx, owner webmasterOwner, conversationID, turnID int64, cmd requirementCommand) (string, error) {
	switch cmd.kind {
	case "submit":
		title := cmd.summary
		if cmd.previous {
			var err error
			title, err = lastRequirementDescription(ctx, tx, conversationID, turnID)
			if err != nil {
				return "", err
			}
		}
		if title == "" || utf8.RuneCountInString(title) > 160 {
			return "请发送「提交需求 公开摘要」，用 1–160 个字写下可展示在书架上的内容。", nil
		}
		var id int64
		if err := tx.QueryRowContext(ctx, "INSERT INTO ai_requirements(turn_id,title) VALUES($1,$2) RETURNING id", turnID, title).Scan(&id); err != nil {
			return "", err
		}
		return "已提交需求 " + requirementProgressText(id, title, "pending", "") + "。站长确认后进入开发队列。", nil
	case "invalid_id":
		return "请输入有效的需求编号，例如「查询进度 #12」。", nil
	case "admin":
		return "只有已登录管理后台的站长可以确认开发。", nil
	case "list":
		rows, err := tx.QueryContext(ctx, `SELECT id,title,state FROM ai_requirements ORDER BY id DESC LIMIT 10`)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		lines := []string{}
		for rows.Next() {
			var id int64
			var title, state string
			if err = rows.Scan(&id, &title, &state); err != nil {
				return "", err
			}
			lines = append(lines, requirementProgressText(id, title, state, ""))
		}
		if err = rows.Err(); err != nil {
			return "", err
		}
		if len(lines) == 0 {
			return "需求书架上还没有公开需求。", nil
		}
		return "最近公开的需求\n" + strings.Join(lines, "\n"), nil
	}
	// An unnumbered question in a shelf discussion refers to the book that opened it.
	if cmd.id == 0 {
		err := tx.QueryRowContext(ctx, "SELECT requirement_id FROM ai_requirement_conversations WHERE conversation_id=$1", conversationID).Scan(&cmd.id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	var row *sql.Row
	if cmd.id != 0 {
		row = tx.QueryRowContext(ctx, `SELECT id,title,state,result FROM ai_requirements WHERE id=$1`, cmd.id)
	} else {
		row = tx.QueryRowContext(ctx, `SELECT r.id,r.title,r.state,r.result FROM ai_requirements r
          JOIN ai_turns t ON t.id=r.turn_id JOIN ai_conversations c ON c.id=t.conversation_id
          WHERE c.account_id IS NOT DISTINCT FROM NULLIF($1,'') AND c.scope_session=$2
          ORDER BY (c.id=$3) DESC,r.id DESC LIMIT 1`, owner.account, owner.session, conversationID)
	}
	var id int64
	var title, state, result string
	err := row.Scan(&id, &title, &state, &result)
	if errors.Is(err, sql.ErrNoRows) {
		if cmd.id != 0 {
			return fmt.Sprintf("书架上没有找到需求 #%d。", cmd.id), nil
		}
		return "你还没有提交需求。也可以发送「查询进度 #编号」查看书架上的公开需求。", nil
	}
	if err != nil {
		return "", err
	}
	return requirementProgressText(id, title, state, result), nil
}
