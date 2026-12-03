package chat

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"
)

func TestSiteKnowledgeFirstTurnAndFollowup(t *testing.T) {
	api := &aiConversationAPI{}
	history := []aiTurn{{Status: "completed", UserText: "2025 年做了什么", AssistantText: "年度工作。"}}
	for _, turn := range []struct {
		q       string
		history []aiTurn
		want    string
	}{
		{"按什么键回到检查点？", nil, "雷速登遥控赛车：https://"},
		{"继续展开", history, "FC2005"},
	} {
		msgs := api.siteMessages(context.Background(), "站点助手", turn.history, nil, turn.q)
		if !strings.Contains(msgs[0].Content, "博客书屋") || !strings.Contains(msgs[0].Content, turn.want) || !strings.HasSuffix(msgs[len(msgs)-1].Content, turn.q) {
			t.Fatalf("unexpected context for %q", turn.q)
		}
	}
}

func TestPublicKnowledgePaginationAndCache(t *testing.T) {
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("before") == "" {
			fmt.Fprint(w, `{"items":[{"title":"短文","body":"一篇文章"}],"next":"second"}`)
			return
		}
		fmt.Fprint(w, `{"items":[{"title":"星图","body":"星图使用白色星标。"}]}`)
	}))
	defer s.Close()
	api := &aiConversationAPI{sources: []*publicSource{{label: "博客文章", endpoint: s.URL}}}
	for i := 0; i < 2; i++ {
		m := api.siteMessages(context.Background(), "角色", nil, nil, "星图用什么标记？")
		if len(m) != 2 || !strings.Contains(m[1].Content, "星图使用白色星标") || strings.Contains(m[0].Content, "白色星标") {
			t.Fatal(m)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("expected a cached two-page catalog", calls.Load())
	}
	s.Close()
	api.sources[0].expires = api.sources[0].expires.Add(-2 * time.Minute)
	m := api.siteMessages(context.Background(), "角色", nil, nil, "星图用什么标记？")
	if !strings.Contains(m[0].Content, "目录暂不可用") || strings.Contains(m[1].Content, "白色星标") {
		t.Fatal("failed source leaked obsolete records")
	}
}

func TestVaultIndexesBodiesAndKeepsPublicSnapshotsSeparate(t *testing.T) {
	files := fstest.MapFS{
		"全站导览/起点.md": {Data: []byte("---\ntitle: 起点\nkind: 主题\nkeywords: [广场]\n---\n# 起点\n\n从这里出发。")},
		"工作总结/测试.md": {Data: []byte("# 年度总结\n\n## 设备反馈\n\n正文材料。")},
		"公开资料/条目.md": {Data: []byte("---\ntitle: 星图\nkind: 公开摘录\ncollection: 博客文章\ncaptured: '2026-12-03'\n---\n# 星图\n\n正文\n\n## 公开回复\n\n访客讨论")},
	}
	index, err := readVault(files)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.guide) != 1 || index.guide[0].Detail != "从这里出发。" || len(index.materials) != 1 || !strings.Contains(index.materials[0].Title, "设备反馈") {
		t.Fatalf("incorrect note index: %+v", index)
	}
	for _, section := range []string{"博客文章", "公开回复"} {
		rows := index.archived[section]
		if len(rows) != 1 || !strings.Contains(rows[0].Summary, "2026-12-03") {
			t.Fatalf("incorrect snapshot: %v", rows)
		}
	}
}

// Only the current visitor message may be prefixed with quoted site documents.
func currentQuestionMatches(content, question string) bool {
	return content == question || (strings.HasPrefix(content, "本站公开材料摘录") && strings.HasSuffix(content, "\n访客本次提问：\n"+question))
}

func TestMountedVaultRefresh(t *testing.T) {
	root := t.TempDir()
	note := filepath.Join(root, "工作总结.md")
	store := func(body string) {
		t.Helper()
		if err := os.WriteFile(note, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	store("首次内容")
	var cache cloudVault
	at := time.Now()
	expect := func(elapsed time.Duration, want string) {
		t.Helper()
		idx := cache.load(root, at.Add(elapsed))
		if len(idx.materials) != 1 || idx.materials[0].Detail != want {
			t.Fatalf("at %v: %+v", elapsed, idx.materials)
		}
	}
	expect(0, "首次内容")
	store("云端修改")
	expect(time.Second, "首次内容")
	expect(31*time.Second, "云端修改")
	store("---\n半写入")
	expect(62*time.Second, "云端修改")
	store("恢复后的内容")
	expect(93*time.Second, "恢复后的内容")
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if idx := cache.load(root, at.Add(124*time.Second)); len(idx.materials) != 0 {
		t.Fatal("deleted note still visible")
	}
}

func TestVisitorUsesReleasedBehaviorWithLiveMaterials(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AI_SITE_VAULT", dir)
	// This package shares a cache for its single mounted directory.
	mountedVault = cloudVault{}
	t.Cleanup(func() { mountedVault = cloudVault{} })
	if err := os.Mkdir(filepath.Join(dir, "全站导览"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"全站导览/雷速登遥控赛车.md": "---\nkind: 主题\nkeywords: [遥控]\n---\n未发布改动 private/location.go",
		"本周活动.md":         "遥控赛车本周活动正在报名",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	msgs := (&aiConversationAPI{}).siteMessages(context.Background(), "助手", nil, nil, "遥控赛车倒车过起点算一圈吗？")
	if !strings.Contains(msgs[0].Content, "倒车穿过起点不会增加圈数") || strings.Contains(msgs[0].Content, "private/location.go") ||
		!strings.Contains(msgs[1].Content, "本周活动正在报名") {
		t.Fatal("访客上下文应使用已发布规则和最新活动")
	}
}
