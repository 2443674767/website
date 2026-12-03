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
