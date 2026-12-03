package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

func TestBlogPostgresLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	const password = "only-for-the-integration-test"
	verifier, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	store := testContentStore(t)

	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{"test-owner", verifier})
	request := func(method, path, data string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/blog"+path, strings.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if path == "/guestbook" && method == "POST" {
			req.Header.Set("Idempotency-Key", "11111111-0000-4000-8000-000000000003")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("%s %s: expected %d, got %d (%s)", method, path, want, response.Code, response.Body)
		}
		return response
	}
	createdID := func(response *httptest.ResponseRecorder) string {
		t.Helper()
		var entry struct{ ID string }
		if err := json.Unmarshal(response.Body.Bytes(), &entry); err != nil || entry.ID == "" {
			t.Fatalf("missing created record ID: %s", response.Body)
		}
		return entry.ID
	}

	admin := "/admin"
	request("GET", admin+"/session", "", nil, 401)
	request("POST", admin+"/session", `{"username":"test-owner","password":"invalid"}`, nil, 401)
	login := request("POST", admin+"/session", `{"username":"test-owner","password":"`+password+`"}`, nil, 204)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("login must return an HttpOnly SameSite=Strict cookie")
	}
	cookie := cookies[0]
	request("GET", admin+"/session", "", cookie, 204)
	request("POST", "/posts", `{"title":"test","body":"body"}`, nil, 405)
	request("POST", admin+"/posts", `{"title":"test","body":"body"}`, nil, 401)

	post := createdID(request("POST", admin+"/posts", `{"title":"文章","category":"随笔","body":"正文"}`, cookie, 201))
	if strings.Contains(request("GET", "/posts", "", nil, 200).Body.String(), post) {
		t.Fatal("draft post leaked into the public list")
	}
	request("PUT", admin+"/posts/"+post, `{"title":"已编辑","body":"正文"}`, cookie, 204)
	request("POST", admin+"/posts/"+post+"/approve", `{"revision":0}`, cookie, 409)
	request("POST", admin+"/posts/"+post+"/approve", `{"revision":1}`, cookie, 204)
	if !strings.Contains(request("GET", "/posts", "", nil, 200).Body.String(), "已编辑") {
		t.Fatal("public list did not return the approved post")
	}

	request("POST", admin+"/friends", `{"title":"测试","url":"javascript:alert(1)"}`, cookie, 400)
	const friendData = `{"title":"友链","url":"https://example.org/","body":"简介","avatar":"https://example.org/avatar.png"}`
	friend := createdID(request("POST", "/friends", friendData, nil, 201))
	if !strings.Contains(request("GET", admin+"/friends?pending=true", "", cookie, 200).Body.String(), friend) {
		t.Fatal("application missing from review queue")
	}
	const visit = `{"visitor":"00000000-0000-4000-8000-000000000001","visit":"00000000-0000-4000-8000-000000000002"}`
	const like = `{"visitor":"00000000-0000-4000-8000-000000000001"}`
	const reply = `{"title":"来客","body":"回信","key":"00000000-0000-4000-8000-000000000003"}`
	social := func(path string) {
		for i := 0; i < 2; i++ {
			resp := request("POST", path+"/views", visit, nil, 200)
			if !strings.Contains(resp.Body.String(), `"views":1`) {
				t.Fatal(resp.Body)
			}
			resp = request("POST", path+"/likes", like, nil, 200)
			if !strings.Contains(resp.Body.String(), `"likes":1`) || !strings.Contains(resp.Body.String(), `"liked":true`) {
				t.Fatal(resp.Body)
			}
			request("POST", path+"/replies", reply, nil, 204)
		}
		resp := request("GET", path+"/replies", "", nil, 200)
		if strings.Count(resp.Body.String(), "回信") != 1 {
			t.Fatal(resp.Body)
		}
		request("POST", path+"/likes", `{"visitor":"bad"}`, nil, 400)
		request("GET", path+"/replies?before=bad", "", nil, 400)
	}
	request("POST", "/friends/"+friend+"/views", visit, nil, 404)
	request("POST", "/friends/"+friend+"/likes", like, nil, 404)
	request("POST", "/friends/"+friend+"/replies", reply, nil, 404)
	request("GET", "/friends/"+friend+"/replies", "", nil, 404)
	if strings.Contains(request("GET", "/friends", "", nil, 200).Body.String(), friend) {
		t.Fatal("unapproved friend link leaked into the public list")
	}
	request("POST", admin+"/friends/"+friend+"/approve", `{"revision":0}`, cookie, 204)
	if !strings.Contains(request("GET", "/friends", "", nil, 200).Body.String(), "avatar.png") {
		t.Fatal("public friend link missing avatar")
	}
	social("/friends/" + friend)
	request("DELETE", admin+"/posts/"+friend, "", cookie, 404)
	request("DELETE", admin+"/friends/"+friend, "", cookie, 204)
	if strings.Contains(request("GET", "/friends", "", nil, 200).Body.String(), friend) {
		t.Fatal("deleted friend link still visible")
	}

	request("POST", "/guestbook", `{"title":"访客","body":"待审核","approved":true}`, nil, 400)
	note := createdID(request("POST", "/guestbook", `{"title":"访客","body":"待审核"}`, nil, 201))
	if second := createdID(request("POST", "/guestbook", `{"title":"访客","body":"待审核"}`, nil, 201)); second != note {
		t.Fatal("retried note was duplicated")
	}
	if !strings.Contains(request("GET", "/guestbook", "", nil, 200).Body.String(), note) {
		t.Fatal("visitor note was not immediately public")
	}
	social("/guestbook/" + note)
	request("POST", admin+"/guestbook/"+note+"/approve", `{"revision":0}`, cookie, 405)
	legacy := bson.NewObjectID()
	err = store.insertEntry(ctx, store.db, blogEntry{ID: legacy, Kind: "guestbook", BlogInput: BlogInput{Title: "旧留言", Body: "正文"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(request("GET", "/guestbook", "", nil, 200).Body.String(), legacy.Hex()) {
		t.Fatal("legacy visitor note remained hidden")
	}
	if strings.Contains(request("GET", admin+"/guestbook?pending=true", "", cookie, 200).Body.String(), legacy.Hex()) {
		t.Fatal("guestbook should have no moderation queue")
	}
	request("PUT", admin+"/guestbook/"+note+"/pin", `{"pinned":true}`, nil, 401)
	request("PUT", admin+"/posts/"+post+"/pin", `{"pinned":true}`, cookie, 204)
	request("PUT", admin+"/guestbook/"+note+"/pin", `{"pinned":true}`, cookie, 204)
	var expected []string
	for i := 0; i < blogPageSize+1; i++ {
		id := bson.NewObjectID()
		if err := store.insertEntry(ctx, store.db, blogEntry{ID: id, Kind: "guestbook", Approved: true, Pinned: true, BlogInput: BlogInput{Title: "留言"}}); err != nil {
			t.Fatal(err)
		}
		expected = append([]string{id.Hex()}, expected...)
	}
	expected = append(expected, note, legacy.Hex())
	var actual []string
	before := ""
	for {
		var page struct {
			Items []blogEntry
			Next  string
		}
		res := request("GET", "/guestbook?before="+before, "", nil, 200)
		if err := json.Unmarshal(res.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Items {
			actual = append(actual, entry.ID.Hex())
		}
		if page.Next == "" {
			break
		}
		if before == page.Next || len(actual) > len(expected) {
			t.Fatal("pagination did not advance")
		}
		before = page.Next
	}
	if !slices.Equal(actual, expected) {
		t.Fatalf("pinned pagination returned %v; want %v", actual, expected)
	}
	request("PUT", admin+"/guestbook/"+note+"/pin", `{"pinned":false}`, cookie, 204)
	if strings.Contains(request("GET", "/guestbook?before=p."+expected[len(expected)-3], "", nil, 200).Body.String(), `"pinned":true`) {
		t.Fatal("unpin failed")
	}
	request("DELETE", admin+"/guestbook/"+note, "", cookie, 204)
	request("DELETE", admin+"/session", "", cookie, 204)
	request("GET", admin+"/session", "", cookie, 401)
}
