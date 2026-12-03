package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Only these operations are available to a validated, logged-in site administrator.
// Build the target from known path segments. Neither visitor headers nor cookies
// cross the service boundary.
func registerAIAdmin(mux *http.ServeMux, store *blogStore, username string) {
	base := strings.TrimRight(os.Getenv("AI_CONTROL_URL"), "/")
	token := os.Getenv("AI_CONTROL_TOKEN")
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	handle := func(method, path string) {
		mux.HandleFunc(method+" /api/blog/admin/ai/"+path, blogHandler(store, true, func(w http.ResponseWriter, r *http.Request) {
			if method != http.MethodGet {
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
			if base == "" || token == "" {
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
			if before := r.URL.Query().Get("before"); before != "" {
				target += "?before=" + url.QueryEscape(before)
			}
			req, err := http.NewRequestWithContext(r.Context(), method, base+"/internal/ai/"+target, http.MaxBytesReader(w, r.Body, 16<<10))
			if err != nil {
				blogUnavailable(w)
				return
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Site-Admin", username)
			req.Header.Set("Content-Type", r.Header.Get("Content-Type"))
			resp, err := client.Do(req)
			if err != nil {
				blogUnavailable(w)
				return
			}
			defer resp.Body.Close()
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
			w.WriteHeader(resp.StatusCode)
			io.Copy(w, resp.Body)
		}))
	}
	handle("GET", "settings")
	handle("PUT", "settings")
	handle("GET", "conversations")
	handle("GET", "conversations/{id}/turns")
	handle("POST", "conversations/{id}/handoffs")
	handle("POST", "requirements/{id}/approve")
}
