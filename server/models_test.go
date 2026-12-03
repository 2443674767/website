package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestModelResolver(t *testing.T) {
	var heads atomic.Int32
	objects := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heads.Add(1)
		if r.Method != http.MethodHead || r.URL.Query().Get("X-Amz-Signature") == "" {
			t.Error("expected signed HEAD")
		}
		if r.URL.Path == "/website/model-files/v1/models/未发布.glb" {
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer objects.Close()
	t.Setenv("MINIO_ENDPOINT", objects.URL)
	t.Setenv("MODEL_PUBLIC_ORIGIN", "https://example.test")
	t.Setenv("MINIO_READER_ACCESS_KEY", "test-reader")
	t.Setenv("MINIO_READER_SECRET_KEY", "test-secret")
	store, err := modelStoreFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	index := map[string]string{"mesh": "models/my scene.glb", "texture": "models/木纹.webp", "absent": "models/未发布.glb"}
	resolver := modelResolver{store: store, lookup: func(ctx context.Context, v string, names []string) (map[string]string, error) {
		found := make(map[string]string)
		for _, name := range names {
			if p, ok := index[name]; ok && v == "v1" {
				found[name] = p
			}
		}
		return found, nil
	}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/releases/{version}/models", resolver.serveHTTP)
	get := func(path string, want int) map[string]string {
		t.Helper()
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != want {
			t.Fatalf("%s: %d, want %d", path, response.Code, want)
		}
		var body struct {
			URLs map[string]string `json:"urls"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.URLs
	}
	target := "/api/releases/v1/models?name=mesh&name=texture&name=mesh"
	for range 2 {
		urls := get(target, 200)
		for _, id := range []string{"mesh", "texture"} {
			u, err := url.Parse(urls[id])
			if err != nil {
				t.Fatal(err)
			}
			if u.Host != "example.test" || u.Scheme != "https" || u.Path != "/website/model-files/v1/"+index[id] || u.Query().Get("X-Amz-Expires") != "3600" || u.Query().Get("X-Amz-SignedHeaders") != "host" || u.Query().Get("X-Amz-Signature") == "" {
				t.Fatalf("invalid public signature for %s", id)
			}
		}
	}
	get("/api/releases/v1/models?name=unknown", 404)
	get("/api/releases/missing/models?name=mesh", 404)
	get("/api/releases/v1/models?name=../x", 400)
	get("/api/releases/v1/models", 400)
	if heads.Load() != 2 {
		t.Fatalf("wanted 2 unique HEADs, got %d", heads.Load())
	}
	get("/api/releases/v1/models?name=absent", 404)
	store.mu.Lock()
	clear(store.verified)
	store.mu.Unlock()
	objects.Close()
	get(target, 503)
}

func TestModelManifest(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{
		{"texture", "models/sky.webp", true},
		{"out", "source/sky.blend", false},
		{"../bad", "models/sky.glb", false},
		{"duplicate", "models/sky.glb", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := map[string]any{"path": tc.path, "model": tc.name, "size": 0, "sha256": strings.Repeat("a", 64), "contentType": "application/octet-stream"}
			assets := []any{entry}
			if tc.name == "duplicate" {
				assets = append(assets, map[string]any{"path": "models/another.glb", "model": tc.name, "size": 0, "sha256": strings.Repeat("a", 64), "contentType": "model/gltf-binary"})
			}
			data, err := json.Marshal(map[string]any{"version": "v1", "assets": assets})
			if err != nil {
				t.Fatal(err)
			}
			p := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(p, data, 0600); err != nil {
				t.Fatal(err)
			}
			_, err = readManifest(p)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t, error=%v", tc.valid, err)
			}
		})
	}
}
