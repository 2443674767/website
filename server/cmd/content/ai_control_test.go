package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAIControlRequiresAdminAndExactOrigin(t *testing.T) {
	store := testContentStore(t)
	const admin = "test-owner"
	token := strings.Repeat("a", 43)
	if err := store.rotateSession(t.Context(), "", blogSessionDigest(token), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var calls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer control" || r.Header.Get("X-Site-Admin") != admin || r.Header.Get("Cookie") != "" || r.URL.Path != "/internal/ai/requirements/29/approve" && r.URL.Path != "/internal/ai/settings" {
			t.Errorf("invalid upstream request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"enabled":true}`))
	}))
	defer upstream.Close()
	t.Setenv("AI_CONTROL_URL", upstream.URL)
	t.Setenv("AI_CONTROL_TOKEN", "control")
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{username: admin})
	for _, path := range []string{"settings", "requirements/29/approve"} {
		method := "PUT"
		if path != "settings" {
			method = "POST"
		}
		for _, tc := range []struct {
			origin string
			signed bool
			want   int
		}{
			{"https://site.test", false, 401}, {"", true, 403}, {"https://evil.test", true, 403},
			{"http://site.test", true, 403}, {"https://site.test", true, 200},
		} {
			r := httptest.NewRequest(method, "https://site.test/api/blog/admin/ai/"+path, strings.NewReader(`{"enabled":true}`))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Authorization", "Bearer visitor")
			r.Header.Set("X-Site-Admin", "forged")
			r.Header.Set("Content-Type", "application/json")
			if tc.signed {
				r.AddCookie(&http.Cookie{Name: blogCookie, Value: token})
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("origin %q signed=%t: got %d, want %d", tc.origin, tc.signed, w.Code, tc.want)
			}
		}
	}
	if calls != 2 {
		t.Fatal("upstream call count", calls)
	}
}

func TestAdminHistoryReadRequiresSession(t *testing.T) {
	store := testContentStore(t)
	token := strings.Repeat("a", 43)
	if err := store.rotateSession(t.Context(), "", blogSessionDigest(token), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	ownerPath := "users/" + strings.Repeat("1a", 32) + "/turns"
	var expectedPath string
	upstream := func(world bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if world != (expectedPath == "map-messages") || r.URL.Path != "/internal/ai/"+expectedPath || r.URL.Query().Get("before") != "a+b" || r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("Cookie") != "" {
				t.Error("incorrect upstream history request")
			}
			if expectedPath == "messages" && r.URL.Query().Get("kind") != "direct" {
				t.Error("wrong history kind")
			}
			w.Write([]byte(`{"items":[]}`))
		}))
	}
	chat, world := upstream(false), upstream(true)
	defer chat.Close()
	defer world.Close()
	t.Setenv("AI_CONTROL_URL", chat.URL)
	t.Setenv("MAP_CONTROL_URL", world.URL)
	t.Setenv("AI_CONTROL_TOKEN", "secret")
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{username: "owner"})
	for _, path := range []string{"messages", "map-messages", "users", ownerPath} {
		expectedPath = path
		r := httptest.NewRequest("GET", "/api/blog/admin/ai/"+path+"?before=a%2Bb&kind=direct", nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
		r.AddCookie(&http.Cookie{Name: blogCookie, Value: token})
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestAdminMediaPreservesRangeAfterAuthentication(t *testing.T) {
	store := testContentStore(t)
	token := strings.Repeat("b", 43)
	if err := store.rotateSession(t.Context(), "", blogSessionDigest(token), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/internal/ai/messages/42/media" || r.Header.Get("Authorization") != "Bearer service-key" || r.Header.Get("Range") != "bytes=0-2" {
			t.Error("invalid media request")
		}
		w.Header().Set("Content-Type", "audio/webm")
		w.Header().Set("Content-Range", "bytes 0-2/25")
		w.WriteHeader(206)
		w.Write([]byte("abc"))
	}))
	defer upstream.Close()
	t.Setenv("AI_CONTROL_URL", upstream.URL)
	t.Setenv("AI_CONTROL_TOKEN", "service-key")
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{username: "owner"})
	req := httptest.NewRequest("GET", "/api/blog/admin/ai/messages/42/media", nil)
	req.Header.Set("Range", "bytes=0-2")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 401 || calls != 0 {
		t.Fatal("media reached without session")
	}
	req.AddCookie(&http.Cookie{Name: blogCookie, Value: token})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 206 || w.Header().Get("Content-Range") != "bytes 0-2/25" || w.Body.String() != "abc" {
		t.Fatal("incomplete media proxy response")
	}
}
