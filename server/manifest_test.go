package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	entry := func(path string) map[string]any {
		return map[string]any{"path": path, "size": 0, "sha256": strings.Repeat("a", 64), "contentType": "image/webp"}
	}
	cases := []struct {
		name   string
		change func(map[string]any, map[string]any)
		valid  bool
	}{
		{"sort", func(m, a map[string]any) {}, true},
		{"missing assets", func(m, a map[string]any) { delete(m, "assets") }, false},
		{"invalid version", func(m, a map[string]any) { m["version"] = "../outside" }, false},
		{"absolute", func(m, a map[string]any) { a["path"] = "/a.png" }, false},
		{"parent", func(m, a map[string]any) { a["path"] = "../a.png" }, false},
		{"duplicate", func(m, a map[string]any) { a["path"] = "z.webp" }, false},
		{"size omitted", func(m, a map[string]any) { delete(a, "size") }, false},
		{"negative size", func(m, a map[string]any) { a["size"] = -1 }, false},
		{"invalid hash", func(m, a map[string]any) { a["sha256"] = "ab" }, false},
		{"invalid MIME", func(m, a map[string]any) { a["contentType"] = "invalid" }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := entry("models/山.webp")
			m := map[string]any{"version": "v1.0.0", "assets": []any{entry("z.webp"), a}}
			c.change(m, a)
			data, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			got, err := readManifest(path)
			if (err == nil) != c.valid {
				t.Fatalf("unexpected validation result: %v", err)
			}
			if c.valid && got.Assets[0].Path != "models/山.webp" {
				t.Fatal("assets are out of order")
			}
		})
	}
}
