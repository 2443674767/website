package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type asset struct {
	Model       string `json:"model,omitempty"`
	Path        string `json:"path"`
	Size        *int64 `json:"size"`
	SHA256      string `json:"sha256"`
	ContentType string `json:"contentType"`
}

type manifest struct {
	Version string  `json:"version"`
	Assets  []asset `json:"assets"`
}

var (
	versionTag = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	modelID    = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	digest     = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func readManifest(filename string) (manifest, error) {
	var m manifest
	data, err := os.ReadFile(filename)
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	if !versionTag.MatchString(m.Version) || m.Assets == nil {
		return m, fmt.Errorf("release requires a valid version and an assets array")
	}
	sort.Slice(m.Assets, func(i, j int) bool { return m.Assets[i].Path < m.Assets[j].Path })
	names := make(map[string]bool)
	for i, a := range m.Assets {
		if !fs.ValidPath(a.Path) || a.Path == "." || strings.ContainsRune(a.Path, '\\') || strings.IndexFunc(a.Path, unicode.IsControl) != -1 {
			return m, fmt.Errorf("invalid asset path %q", a.Path)
		}
		if i > 0 && m.Assets[i-1].Path == a.Path {
			return m, fmt.Errorf("duplicate asset %q", a.Path)
		}
		if a.Model != "" {
			if !modelID.MatchString(a.Model) || !strings.HasPrefix(a.Path, "models/") {
				return m, fmt.Errorf("invalid model entry %q at %q", a.Model, a.Path)
			}
			if names[a.Model] {
				return m, fmt.Errorf("duplicate model name %q", a.Model)
			}
			names[a.Model] = true
		}
		if a.Size == nil || *a.Size < 0 || !digest.MatchString(a.SHA256) {
			return m, fmt.Errorf("invalid size or SHA-256 for %q", a.Path)
		}
		mediaType, _, err := mime.ParseMediaType(a.ContentType)
		if err != nil || !strings.Contains(mediaType, "/") {
			return m, fmt.Errorf("invalid contentType for %q", a.Path)
		}
	}
	return m, nil
}
