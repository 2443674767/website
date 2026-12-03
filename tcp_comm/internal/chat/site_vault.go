package chat

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Obsidian's Markdown is the source of truth. Only text enters the service
// binary; illustrations and the reader's local Obsidian settings stay outside.
//
//go:embed 小站知识库/*.md 小站知识库/*/*.md
var siteNotes embed.FS

type vaultIndex struct {
	guide     []siteEntry
	materials []siteEntry
	archived  map[string][]siteEntry
}

var bundledKnowledge = func() vaultIndex {
	index, err := readVault(siteNotes)
	if err != nil {
		panic(err)
	}
	return index
}()

// Readers use an immutable index throughout one answer. A half-written note
// leaves the most recent successfully parsed cloud index available.
type cloudVault struct {
	mu      sync.Mutex
	checked time.Time
	index   vaultIndex
}

var mountedVault cloudVault

func (v *cloudVault) load(dir string, now time.Time) vaultIndex {
	if dir == "" {
		return bundledKnowledge
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.checked.IsZero() && now.Before(v.checked.Add(30*time.Second)) {
		return v.index
	}
	v.checked = now
	root, err := os.OpenRoot(dir)
	if err == nil {
		defer root.Close()
		var index vaultIndex
		index, err = readVaultFiles(root.FS(), false)
		if err == nil {
			v.index = index
		}
	}
	if err != nil {
		log.Printf("refresh mounted site knowledge: %v", err)
	}
	return v.index
}

func readVault(files fs.FS) (vaultIndex, error) {
	return readVaultFiles(files, true)
}

func readVaultFiles(files fs.FS, includeGuide bool) (vaultIndex, error) {
	index := vaultIndex{archived: make(map[string][]siteEntry)}
	err := fs.WalkDir(files, ".", func(name string, file fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// The arcade coach reads one rules note by exact game ID.
		if file.IsDir() && file.Name() == "游戏规则" {
			return fs.SkipDir
		}
		// A draft guide must never enter a released answer, even as an ordinary material.
		if !includeGuide && name == "全站导览" && file.IsDir() {
			return fs.SkipDir
		}
		if name != "." && strings.HasPrefix(file.Name(), ".") {
			if file.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !file.Type().IsRegular() || path.Ext(name) != ".md" {
			return nil
		}
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		body := strings.ReplaceAll(string(raw), "\r\n", "\n")
		var meta struct {
			Title, Summary, Kind, Source, Collection, Captured string
			Keywords                                           []string
		}
		if stripped, ok := strings.CutPrefix(body, "---\n"); ok {
			front, rest, found := strings.Cut(stripped, "\n---\n")
			if !found {
				return fmt.Errorf("%s: unterminated note properties", name)
			}
			if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			body = rest
		}
		if meta.Title == "" {
			meta.Title = strings.TrimSuffix(path.Base(name), ".md")
		}
		body = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(body), "# "+meta.Title+"\n"))
		entry := siteEntry{Title: meta.Title, Summary: meta.Summary, Keywords: meta.Keywords}
		if meta.Kind == "主题" && path.Base(path.Dir(name)) == "全站导览" {
			entry.Detail = body
			index.guide = append(index.guide, entry)
			return nil
		}
		if meta.Kind == "公开摘录" {
			entry.Summary = fmt.Sprintf("%s归档（%s）", meta.Collection, meta.Captured)
		}
		if meta.Source != "" {
			entry.Summary += " " + meta.Source
		}
		heading := ""
		var paragraph strings.Builder
		flush := func() {
			runes := []rune(strings.TrimSpace(paragraph.String()))
			paragraph.Reset()
			for len(runes) > 0 {
				count := min(340, len(runes))
				part := entry
				if heading != "" {
					part.Title += " · " + heading
				}
				part.Detail = string(runes[:count])
				if meta.Kind == "公开摘录" {
					collection := meta.Collection
					if heading == "公开回复" {
						collection = "公开回复"
					}
					index.archived[collection] = append(index.archived[collection], part)
				} else {
					index.materials = append(index.materials, part)
				}
				runes = runes[count:]
			}
		}
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "#") {
				level := len(line) - len(strings.TrimLeft(line, "#"))
				if level <= 6 && strings.HasPrefix(line[level:], " ") {
					flush()
					heading = strings.TrimSpace(line[level:])
					continue
				}
			}
			paragraph.WriteString(line)
			paragraph.WriteByte('\n')
		}
		flush()
		return nil
	})
	return index, err
}
