package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestThreadedBlogActivity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store := testContentStore(t)
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{})
	cookie := &http.Cookie{Name: blogCookie, Value: strings.Repeat("a", 43)}
	if err := store.rotateSession(ctx, "", blogSessionDigest(cookie.Value), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	request := func(method, path, data string, authenticated bool, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/api/blog/"+path, strings.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if authenticated {
			req.AddCookie(cookie)
		}
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)
		if resp.Code != status {
			t.Fatalf("%s %s: got %d %s, want %d", method, path, resp.Code, resp.Body.String(), status)
		}
		return resp.Body.Bytes()
	}
	post, draft, guest, root := bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID()
	for _, entry := range []blogEntry{{ID: post, Kind: "posts", Approved: true}, {ID: draft, Kind: "posts"}, {ID: guest, Kind: "guestbook"}} {
		if err := store.insertEntry(ctx, store.db, entry); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.insertActivity(ctx, store.db, "legacy/"+root.Hex(), post, "reply", blogReply{
		Position: root, Title: "旧读者", Body: "旧评论", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	path := "posts/" + post.Hex() + "/replies"
	type item struct {
		ID, Title, Body, ReplyToName, RootID string
		Author, AuthorReplied, Pinned        bool
		ChildCount                           int
	}
	page := func(url string) ([]item, string) {
		t.Helper()
		var p struct {
			Items []item
			Next  string
		}
		if err := json.Unmarshal(request("GET", url, "", false, 200), &p); err != nil {
			t.Fatal(err)
		}
		return p.Items, p.Next
	}
	items, _ := page(path)
	if len(items) != 1 || items[0].RootID != root.Hex() || items[0].Author || items[0].AuthorReplied {
		t.Fatalf("legacy root: %+v", items)
	}
	const visitorKey = "00000000-0000-4000-8000-000000000001"
	payload := fmt.Sprintf(`{"key":"%s","body":"继续聊","parentId":"%s","title":"小夏"}`, visitorKey, root.Hex())
	request("POST", path, payload, false, 204)
	request("POST", path, payload, false, 204)
	request("POST", path, strings.Replace(payload, "继续聊", "其他内容", 1), false, 409)
	request("POST", path, strings.Replace(payload, `"title":"小夏"`, `"title":"小夏","author":true`, 1), false, 400)
	request("POST", "guestbook/"+guest.Hex()+"/replies", payload, false, 404)
	request("GET", "posts/"+draft.Hex()+"/replies", "", false, 404)
	request("GET", path+"?root=bad", "", false, 400)
	children := path + "?root=" + root.Hex()
	first, next := page(children)
	if len(first) != 1 || next != "" || first[0].ReplyToName != "旧读者" || first[0].RootID != root.Hex() || first[0].Author {
		t.Fatalf("first child: %+v, next %q", first, next)
	}
	owner := fmt.Sprintf(`{"body":"感谢交流","key":"00000000-0000-4000-8000-000000000002","parentId":"%s"}`, first[0].ID)
	request("POST", "admin/"+path, owner, false, 401)
	request("POST", "admin/"+path, owner, true, 204)
	request("POST", "admin/"+path, owner, true, 204)
	thread, _ := page(children)
	if len(thread) != 2 || !thread[0].Author || thread[0].Title != "张源" || thread[0].ReplyToName != "小夏" || thread[0].RootID != root.Hex() {
		t.Fatalf("nested author response: %+v", thread)
	}
	if !thread[1].AuthorReplied || thread[0].AuthorReplied {
		t.Fatalf("only the directly answered child should be marked: %+v", thread)
	}
	items, _ = page(path)
	if len(items) != 1 || !items[0].AuthorReplied || items[0].ChildCount != 2 {
		t.Fatalf("root summary: %+v", items)
	}
	var stats struct {
		AuthorReplied bool
		ReplyCount    int
	}
	data := request("POST", "posts/"+post.Hex()+"/likes", `{"visitor":"00000000-0000-4000-8000-000000000003"}`, false, 200)
	if err := json.Unmarshal(data, &stats); err != nil || !stats.AuthorReplied || stats.ReplyCount != 3 {
		t.Fatalf("stats: %s (%v)", data, err)
	}
	for i := 0; i < blogPageSize; i++ {
		data := fmt.Sprintf(`{"key":"00000000-1111-4000-8000-%012d","body":"页内回复","parentId":"%s","title":"访客"}`, i, root.Hex())
		request("POST", path, data, false, 204)
	}
	latest, next := page(children)
	older, _ := page(children + "&before=" + next)
	if len(latest) != blogPageSize || next != latest[len(latest)-1].ID || len(older) != 2 || older[1].ID != first[0].ID {
		t.Fatalf("thread pagination: %d recent, cursor %q, %d older", len(latest), next, len(older))
	}

	pinPath := "admin/" + path + "/" + root.Hex() + "/pin"
	request("PUT", pinPath, `{"pinned":true}`, false, 401)
	request("PUT", "admin/"+path+"/"+first[0].ID+"/pin", `{"pinned":true}`, true, 404)
	request("PUT", pinPath, `{}`, true, 400)
	request("PUT", pinPath, `{"pinned":true}`, true, 204)
	for i := 0; i < blogPageSize+1; i++ {
		doc := blogReply{Position: bson.NewObjectID(), Pinned: i < blogPageSize-1, Title: "分页读者", Body: "主楼"}
		if _, err := store.insertActivity(ctx, store.db, "legacy/"+doc.Position.Hex(), post, "reply", doc); err != nil {
			t.Fatal(err)
		}
	}
	pinned, next := page(path)
	if len(pinned) != blogPageSize || next != "p."+root.Hex() || !pinned[len(pinned)-1].Pinned {
		t.Fatalf("pinned first page: %d, cursor %q", len(pinned), next)
	}
	regular, next := page(path + "?before=" + next)
	if len(regular) != 2 || regular[0].Pinned || regular[1].Pinned || next != "" {
		t.Fatalf("after pinned cursor: %+v, cursor %q", regular, next)
	}
	request("GET", children+"&before=p."+root.Hex(), "", false, 400)
	request("PUT", pinPath, `{"pinned":false}`, true, 204)
	_, next = page(path)
	regular, _ = page(path + "?before=" + next)
	if len(regular) != 2 || regular[1].ID != root.Hex() || regular[1].Pinned || strings.HasPrefix(next, "p.") {
		t.Fatalf("after unpin: %+v, cursor %q", regular, next)
	}
}
