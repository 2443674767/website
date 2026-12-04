package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultMapProxyRequiresSiteAdminAndAcceptsLargeLayout(t *testing.T) {
	store := testContentStore(t)
	token := strings.Repeat("d", 43)
	if err := store.rotateSession(t.Context(), "", blogSessionDigest(token), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var forwarded string
	layout := strings.Repeat(" ", 32000) + "{}"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expectedCookie := ""
		if strings.HasSuffix(r.URL.Path, "/layout") {
			expectedCookie = "hub_map_session=test-account"
		}
		if r.Header.Get("Authorization") != "Bearer control" || r.Header.Get("X-Site-Admin") != "owner" || r.Header.Get("Cookie") != expectedCookie {
			t.Error("incorrect server credentials")
		}
		b, err := io.ReadAll(r.Body)
		if err != nil || string(b) != layout {
			t.Error("layout truncated", len(b), err)
		}
		forwarded = r.URL.Path
		w.Write([]byte("{}"))
	}))
	defer upstream.Close()
	t.Setenv("MAP_CONTROL_URL", upstream.URL)
	t.Setenv("AI_CONTROL_TOKEN", "control")
	mux := http.NewServeMux()
	registerBlog(mux, store, blogAdmin{username: "owner"})
	for _, op := range []struct{ method, path string }{{"POST", "copy"}, {"PUT", "layout"}} {
		for _, c := range []struct {
			admin  bool
			origin string
			status int
		}{{false, "https://site.test", 401}, {true, "https://other.test", 403}, {true, "https://site.test", 200}} {
			forwarded = ""
			req := httptest.NewRequest(op.method, "https://site.test/api/blog/admin/ai/default-map/"+op.path, strings.NewReader(layout))
			req.Header.Set("Origin", c.origin)
			req.AddCookie(&http.Cookie{Name: "hub_map_session", Value: "test-account"})
			if c.admin {
				req.AddCookie(&http.Cookie{Name: blogCookie, Value: token})
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != c.status || c.status == 200 && forwarded != "/internal/ai/default-map/"+op.path || c.status != 200 && forwarded != "" {
				t.Fatalf("%s status %d forward %q", op.path, w.Code, forwarded)
			}
		}
	}
}
