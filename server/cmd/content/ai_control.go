package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var aiOwnerID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Only these operations are available to a validated, logged-in site administrator.
// Build the target and service credentials here, independent of visitor headers.
func registerAIAdmin(mux *http.ServeMux, store *blogStore, username string) {
	base := strings.TrimRight(os.Getenv("AI_CONTROL_URL"), "/")
	mapBase := strings.TrimRight(os.Getenv("MAP_CONTROL_URL"), "/")
	token := os.Getenv("AI_CONTROL_TOKEN")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	handle := func(method, path string) {
		media := path == "messages/{id}/media"
		defaultMap := strings.HasPrefix(path, "default-map/")
		var bodyLimit int64 = 16 << 10
		if defaultMap {
			bodyLimit = 4 << 20
		}
		timeout := blogRequestTimeout
		if media {
			timeout = 2 * time.Minute
		}
		mux.HandleFunc(method+" /api/blog/admin/ai/"+path, blogHandlerTimeout(store, true, timeout, func(w http.ResponseWriter, r *http.Request) {
			if method != http.MethodGet && method != http.MethodHead {
				scheme := "http"
				if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
					scheme = "https"
				}
				origin := r.Header.Values("Origin")
				if len(origin) != 1 || origin[0] != scheme+"://"+r.Host {
					blogError(w, 403, "请从本站后台提交。")
					return
				}
			}
			upstream := base
			if path == "map-messages" || defaultMap {
				upstream = mapBase
			}
			if upstream == "" || token == "" {
				blogUnavailable(w)
				return
			}
			target := path
			if strings.Contains(path, "{id}") {
				id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
				if err != nil || id <= 0 {
					blogError(w, 400, "对话编号无效。")
					return
				}
				target = strings.Replace(path, "{id}", strconv.FormatInt(id, 10), 1)
			}
			if path == "users/{owner}/turns" {
				owner := r.PathValue("owner")
				if !aiOwnerID.MatchString(owner) {
					blogError(w, 400, "用户会话编号无效。")
					return
				}
				target = "users/" + owner + "/turns"
			}
			query := url.Values{}
			if before := r.URL.Query().Get("before"); before != "" {
				query.Set("before", before)
			}
			if path == "messages" {
				query.Set("kind", r.URL.Query().Get("kind"))
			}
			if len(query) > 0 {
				target += "?" + query.Encode()
			}
			req, err := http.NewRequestWithContext(r.Context(), method, upstream+"/internal/ai/"+target, http.MaxBytesReader(w, r.Body, bodyLimit))
			if err != nil {
				blogUnavailable(w)
				return
			}
			if path == "default-map/layout" {
				// This account grants access to the administrator's own catalog models.
				if cookie, err := r.Cookie("hub_map_session"); err == nil {
					req.AddCookie(cookie)
				}
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Site-Admin", username)
			req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
			if media {
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
				req.Header.Set("Range", r.Header.Get("Range"))
				req.Header.Set("If-Range", r.Header.Get("If-Range"))
			}
			resp, err := client.Do(req)
			if err != nil {
				blogUnavailable(w)
				return
			}
			defer resp.Body.Close()
			if media && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable || resp.StatusCode == http.StatusNotFound) {
				for _, name := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified"} {
					if value := resp.Header.Get(name); value != "" {
						w.Header().Set(name, value)
					}
				}
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "private, no-store")
				w.WriteHeader(resp.StatusCode)
				io.Copy(w, resp.Body)
				return
			}
			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != 401 {
					var detail struct{ Error string }
					if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&detail) == nil && detail.Error != "" {
						blogError(w, resp.StatusCode, detail.Error)
						return
					}
				}
				blogUnavailable(w)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(resp.StatusCode)
			io.Copy(w, resp.Body)
		}))
	}
	handle("GET", "messages/{id}/media")
	handle("HEAD", "messages/{id}/media")
	handle("GET", "messages")
	handle("GET", "map-messages")
	handle("POST", "default-map/copy")
	handle("POST", "default-map/publish")
	handle("PUT", "default-map/layout")
	handle("GET", "settings")
	handle("PUT", "settings")
	handle("GET", "users")
	handle("GET", "users/{owner}/turns")
	handle("GET", "conversations")
	handle("GET", "conversations/{id}/turns")
	handle("POST", "conversations/{id}/handoffs")
	handle("POST", "requirements/{id}/approve")
}
