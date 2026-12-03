package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	blogCookie          = "blog_admin_session"
	blogSessionDuration = 12 * time.Hour
)

type blogAdmin struct {
	username string
	verifier []byte
}

func readBlogAdmin(username, encodedHash string) (blogAdmin, error) {
	verifier, err := base64.RawURLEncoding.DecodeString(encodedHash)
	if err != nil || username == "" {
		return blogAdmin{}, errors.New("invalid blog admin configuration")
	}
	if _, err := bcrypt.Cost(verifier); err != nil {
		return blogAdmin{}, errors.New("invalid BLOG_ADMIN_PASSWORD_HASH")
	}
	return blogAdmin{username, verifier}, nil
}

const blogRequestTimeout = 4 * time.Second

func blogHandler(store *blogStore, private bool, action http.HandlerFunc) http.HandlerFunc {
	return blogHandlerTimeout(store, private, blogRequestTimeout, action)
}

func blogHandlerTimeout(store *blogStore, private bool, timeout time.Duration, action http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				blogError(w, http.StatusForbidden, "请从本站提交。")
				return
			}
		}
		if store == nil {
			blogUnavailable(w)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		r = r.WithContext(ctx)
		if private && !store.checkSession(w, r) {
			return
		}
		action(w, r)
	}
}

func (s *blogStore) login(w http.ResponseWriter, r *http.Request, admin blogAdmin) {
	var credentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeBlogJSON(w, r, &credentials, 2048) {
		return
	}
	if bcrypt.CompareHashAndPassword(admin.verifier, []byte(credentials.Password)) != nil || credentials.Username != admin.username {
		blogError(w, http.StatusUnauthorized, "用户名或密码错误。")
		return
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		blogUnavailable(w)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(secret[:])
	expires := time.Now().Add(blogSessionDuration)
	if err := s.rotateSession(r.Context(), blogSessionID(r), blogSessionDigest(token), expires); err != nil {
		blogUnavailable(w)
		return
	}
	writeBlogCookie(w, r, token, int(blogSessionDuration/time.Second))
	w.WriteHeader(http.StatusNoContent)
}

func (s *blogStore) checkSession(w http.ResponseWriter, r *http.Request) bool {
	id := blogSessionID(r)
	if id != "" {
		var found string
		err := s.db.QueryRowContext(r.Context(), `SELECT id FROM content_sessions WHERE id = $1 AND expires_at > now()`, id).Scan(&found)
		if err == nil {
			return true
		}
		if !errors.Is(err, sql.ErrNoRows) {
			blogUnavailable(w)
			return false
		}
	}
	blogError(w, http.StatusUnauthorized, "请先登录后台。")
	return false
}

func (s *blogStore) logout(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM content_sessions WHERE id = $1`, blogSessionID(r)); err != nil {
		blogUnavailable(w)
		return
	}
	writeBlogCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func blogSessionID(r *http.Request) string {
	cookie, err := r.Cookie(blogCookie)
	if err != nil || len(cookie.Value) != 43 {
		return ""
	}
	return blogSessionDigest(cookie.Value)
}

func blogSessionDigest(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func writeBlogCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: blogCookie, Value: token, Path: "/api/blog/admin", MaxAge: maxAge,
		HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteStrictMode,
	})
}
