package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func TestMongoContentMigrationPreservesHistory(t *testing.T) {
	uri := os.Getenv("BLOG_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("set BLOG_TEST_MONGO_URI to run MongoDB migration tests")
	}
	store := testContentStore(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	source := client.Database("content_import_" + bson.NewObjectID().Hex())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := source.Drop(ctx); err != nil {
			t.Error(err)
		}
		client.Disconnect(ctx)
	})

	post, note, pos := bson.NewObjectID(), bson.NewObjectID(), bson.NewObjectID()
	date := time.Now().UTC().Truncate(time.Millisecond)
	if _, err := source.Collection("entries").InsertMany(ctx, []bson.M{
		{"_id": post, "kind": "posts", "approved": true, "title": "来稿", "pinned": true, "createdAt": date},
		{"_id": note, "kind": "guestbook", "approved": false, "title": "旧留言", "body": "正文", "requestKey": "guestbook/11111111-0000-4000-8000-000000000003"},
	}); err != nil {
		t.Fatal(err)
	}
	const visitor = "00000000-0000-4000-8000-000000000001"
	if _, err := source.Collection("activity").InsertMany(ctx, []bson.M{
		{"_id": post.Hex() + "/like/" + visitor, "entry": post, "type": "like", "position": bson.NewObjectID()},
		{"_id": bson.NewObjectID(), "entry": post, "type": "reply", "position": pos, "title": "站主", "body": "早期回复", "createdAt": date, "author": true},
	}); err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: blogCookie, Value: strings.Repeat("a", 43)}
	if _, err := source.Collection("admin_sessions").InsertOne(ctx, bson.M{
		"_id": blogSessionDigest(cookie.Value), "expiresAt": date.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	for attempt := 0; attempt < 2; attempt++ {
		report, err := store.importMongo(ctx, source)
		if err != nil {
			t.Fatal(err)
		}
		if report.Entries != 2 || report.Activity != 2 || report.Sessions != 1 || report.AlreadyImported != (attempt == 1) {
			t.Fatalf("unexpected migration report: %+v", report)
		}
	}
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{})
	do := func(method, path, body string, auth bool, expectedStatus int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/blog/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "11111111-0000-4000-8000-000000000003")
		if auth {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != expectedStatus {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	do("GET", "admin/session", "", true, 204)
	for _, check := range []struct{ result, want string }{
		{do("GET", "posts", "", false, 200), post.Hex()},
		{do("GET", "posts/"+post.Hex()+"/replies", "", false, 200), pos.Hex()},
		{do("POST", "posts/"+post.Hex()+"/likes", fmt.Sprintf(`{"visitor":%q}`, visitor), false, 200), `"likes":1`},
		{do("POST", "guestbook", `{"title":"旧留言","body":"正文"}`, false, 201), note.Hex()},
	} {
		if !strings.Contains(check.result, check.want) {
			t.Fatalf("missing %q in %q", check.want, check.result)
		}
	}
	if _, err := source.Collection("entries").UpdateByID(ctx, post, bson.M{"$set": bson.M{"title": "切换失败后修改"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.importMongo(ctx, source); err == nil {
		t.Fatal("changed source accepted as an already completed migration")
	}
	if strings.Contains(do("GET", "posts", "", false, 200), "切换失败后修改") {
		t.Fatal("changed source overwrote a previous import")
	}
}
