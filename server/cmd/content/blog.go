package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

const blogPageSize = 20

type BlogInput struct {
	Title    string `json:"title" bson:"title"`
	Category string `json:"category,omitempty" bson:"category,omitempty"`
	Body     string `json:"body,omitempty" bson:"body,omitempty"`
	URL      string `json:"url,omitempty" bson:"url,omitempty"`
	Avatar   string `json:"avatar,omitempty" bson:"avatar,omitempty"`
}

type blogEntry struct {
	ID            bson.ObjectID `json:"id" bson:"_id"`
	Pinned        bool          `json:"pinned" bson:"pinned,omitempty"`
	AuthorReplied bool          `json:"authorReplied" bson:"-"`
	Kind          string        `json:"-" bson:"kind"`
	Approved      bool          `json:"-" bson:"approved"`
	RequestKey    string        `json:"-" bson:"requestKey,omitempty"`
	Revision      int64         `json:"revision" bson:"revision"`
	CreatedAt     time.Time     `json:"createdAt" bson:"createdAt"`
	BlogInput     `bson:",inline"`
}

func registerBlog(mux *http.ServeMux, store *blogStore, admin blogAdmin) {
	registerAIAdmin(mux, store, admin.username)
	mux.HandleFunc("POST /api/blog/admin/session", blogHandler(store, false, func(w http.ResponseWriter, r *http.Request) {
		store.login(w, r, admin)
	}))
	mux.HandleFunc("GET /api/blog/admin/session", blogHandler(store, true, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE /api/blog/admin/session", blogHandler(store, true, store.logout))

	handle := func(pattern string, private bool, action func(http.ResponseWriter, *http.Request, string)) {
		mux.HandleFunc(pattern, blogHandler(store, private, func(w http.ResponseWriter, r *http.Request) {
			kind := r.PathValue("kind")
			switch kind {
			case "posts", "friends", "guestbook":
				action(w, r, kind)
			default:
				blogError(w, http.StatusNotFound, "栏目不存在。")
			}
		}))
	}
	handle("GET /api/blog/{kind}", false, func(w http.ResponseWriter, r *http.Request, kind string) {
		store.list(w, r, kind, false)
	})
	mux.HandleFunc("POST /api/blog/guestbook", blogHandler(store, false, func(w http.ResponseWriter, r *http.Request) {
		store.create(w, r, "guestbook")
	}))

	mux.HandleFunc("POST /api/blog/friends", blogHandler(store, false, func(w http.ResponseWriter, r *http.Request) {
		store.create(w, r, "friends")
	}))
	store.registerActivity(mux)

	handle("GET /api/blog/admin/{kind}", true, func(w http.ResponseWriter, r *http.Request, kind string) {
		store.list(w, r, kind, r.URL.Query().Get("pending") == "true")
	})
	handle("POST /api/blog/admin/{kind}", true, func(w http.ResponseWriter, r *http.Request, kind string) {
		if kind == "guestbook" {
			blogError(w, http.StatusMethodNotAllowed, "请使用访客留言入口。")
			return
		}
		store.create(w, r, kind)
	})
	handle("PUT /api/blog/admin/{kind}/{id}/pin", true, store.pin)
	handle("PUT /api/blog/admin/{kind}/{id}", true, store.update)
	handle("DELETE /api/blog/admin/{kind}/{id}", true, store.remove)
	handle("POST /api/blog/admin/{kind}/{id}/approve", true, store.approve)
}

func (s *blogStore) list(w http.ResponseWriter, r *http.Request, kind string, pending bool) {
	if kind == "guestbook" && pending {
		blogJSON(w, http.StatusOK, map[string]any{"items": []blogEntry{}})
		return
	}
	pinnable := !pending && (kind == "posts" || kind == "guestbook")
	cursor, ok := readPageCursor(w, r, pinnable)
	if !ok {
		return
	}
	items, err := s.listEntries(r.Context(), kind, pending, pinnable, cursor)
	if err != nil {
		blogUnavailable(w)
		return
	}
	var next string
	if len(items) > blogPageSize {
		items = items[:blogPageSize]
		last := items[len(items)-1]
		next = last.ID.Hex()
		if pinnable && last.Pinned {
			next = "p." + next
		}
	}
	blogJSON(w, http.StatusOK, struct {
		Items []blogEntry `json:"items"`
		Next  string      `json:"next,omitempty"`
	}{items, next})
}

func (s *blogStore) create(w http.ResponseWriter, r *http.Request, kind string) {
	input, ok := readBlogInput(w, r, kind)
	if !ok {
		return
	}
	entry := blogEntry{
		ID: bson.NewObjectID(), Kind: kind, Approved: kind == "guestbook",
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond), BlogInput: input,
	}
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		if !browserKey.MatchString(key) {
			blogError(w, 400, "提交标识无效。")
			return
		}
		entry.RequestKey = kind + "/" + key
	}
	if err := s.insertEntry(r.Context(), s.db, entry); err != nil {
		if entry.RequestKey == "" || !isDuplicate(err) {
			blogUnavailable(w)
			return
		}
		existing, err := scanEntry(s.db.QueryRowContext(r.Context(), `SELECT `+entryColumns+` FROM content_entries WHERE request_key = $1`, entry.RequestKey))
		if err != nil {
			blogUnavailable(w)
			return
		}
		if existing.BlogInput != entry.BlogInput {
			blogError(w, 409, "提交内容已更改，请重新提交。")
			return
		}
		entry = existing
	}
	blogJSON(w, http.StatusCreated, entry)
}

func (s *blogStore) pin(w http.ResponseWriter, r *http.Request, kind string) {
	if kind != "posts" && kind != "guestbook" {
		blogError(w, http.StatusMethodNotAllowed, "仅文章和留言支持置顶。")
		return
	}
	id, ok := readEntryID(w, r)
	if !ok {
		return
	}
	pinned, ok := readBlogPinUpdate(w, r)
	if !ok {
		return
	}
	found, err := affected(s.db.ExecContext(r.Context(), `UPDATE content_entries SET pinned = $1
		WHERE id = $2 AND kind = $3 AND (kind != 'posts' OR approved)`, pinned, id.Hex(), kind))
	blogMutationResult(w, found, err)
}

func (s *blogStore) update(w http.ResponseWriter, r *http.Request, kind string) {
	if kind == "guestbook" {
		blogError(w, http.StatusMethodNotAllowed, "访客留言支持删除。")
		return
	}
	id, ok := readEntryID(w, r)
	if !ok {
		return
	}
	input, ok := readBlogInput(w, r, kind)
	if !ok {
		return
	}
	found, err := affected(s.db.ExecContext(r.Context(), `UPDATE content_entries
		SET title = $1, body = $2, url = $3, category = $4, avatar = $5,
			approved = approved AND kind != 'friends', revision = revision + 1
		WHERE id = $6 AND kind = $7`,
		input.Title, input.Body, input.URL, input.Category, input.Avatar, id.Hex(), kind))
	blogMutationResult(w, found, err)
}

func (s *blogStore) remove(w http.ResponseWriter, r *http.Request, kind string) {
	id, ok := readEntryID(w, r)
	if !ok {
		return
	}
	found, err := affected(s.db.ExecContext(r.Context(), `DELETE FROM content_entries WHERE id = $1 AND kind = $2`, id.Hex(), kind))
	blogMutationResult(w, found, err)
}

func (s *blogStore) approve(w http.ResponseWriter, r *http.Request, kind string) {
	if kind == "guestbook" {
		blogError(w, http.StatusMethodNotAllowed, "访客留言已直接公开。")
		return
	}
	id, ok := readEntryID(w, r)
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if !decodeBlogJSON(w, r, &input, 2048) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 {
		blogError(w, http.StatusBadRequest, "审核版本无效。")
		return
	}
	found, err := affected(s.db.ExecContext(r.Context(), `UPDATE content_entries SET approved = true
		WHERE id = $1 AND kind = $2 AND NOT approved AND revision = $3`, id.Hex(), kind, *input.Revision))
	if err == nil && !found {
		blogError(w, http.StatusConflict, "内容已变化，请刷新后重新审核。")
		return
	}
	blogMutationResult(w, err == nil, err)
}

func readEntryID(w http.ResponseWriter, r *http.Request) (bson.ObjectID, bool) {
	id, err := bson.ObjectIDFromHex(r.PathValue("id"))
	if err != nil {
		blogError(w, http.StatusNotFound, "内容不存在。")
		return bson.NilObjectID, false
	}
	return id, true
}

func readBlogInput(w http.ResponseWriter, r *http.Request, kind string) (BlogInput, bool) {
	var input BlogInput
	if !decodeBlogJSON(w, r, &input, 64<<10) {
		return input, false
	}

	input.Title = strings.TrimSpace(input.Title)
	input.Body = strings.TrimSpace(input.Body)
	input.URL = strings.TrimSpace(input.URL)
	input.Category = strings.TrimSpace(input.Category)
	input.Avatar = strings.TrimSpace(input.Avatar)
	validLen := func(value string, min, max int) bool {
		n := utf8.RuneCountInString(value)
		return n >= min && n <= max
	}
	var valid bool
	switch kind {
	case "posts":
		valid = validLen(input.Title, 1, 80) && validLen(input.Body, 1, 8000) &&
			validLen(input.Category, 0, 24) && input.URL == "" && input.Avatar == ""
	case "friends":
		valid = validLen(input.Title, 1, 60) && validLen(input.Body, 1, 200) && input.Category == "" &&
			validLen(input.URL, 1, 500) && publicBlogURL(input.URL, false) &&
			validBlogAvatar(input.Avatar)
	case "guestbook":
		valid = validLen(input.Title, 1, 30) && validLen(input.Body, 1, 500) &&
			input.Category == "" && input.URL == "" && input.Avatar == ""
	}
	if !valid {
		blogError(w, http.StatusBadRequest, "请检查必填字段、长度和网址格式。")
	}
	return input, valid
}

func validBlogAvatar(value string) bool {
	if raw, upload := strings.CutPrefix(value, "data:image/jpeg;base64,"); upload {
		if len(raw) > base64.StdEncoding.EncodedLen(32<<10) {
			return false
		}
		data, err := base64.StdEncoding.DecodeString(raw)
		if err != nil || len(data) > 32<<10 {
			return false
		}
		image, err := jpeg.DecodeConfig(bytes.NewReader(data))
		return err == nil && image.Width > 0 && image.Height > 0 && image.Width <= 192 && image.Height <= 192
	}
	return utf8.RuneCountInString(value) <= 1000 && publicBlogURL(value, true)
}

func publicBlogURL(value string, httpsOnly bool) bool {
	target, err := url.Parse(value)
	return err == nil && target.User == nil && target.Hostname() != "" &&
		(target.Scheme == "https" || (!httpsOnly && target.Scheme == "http"))
}

func decodeBlogJSON(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		blogError(w, http.StatusUnsupportedMediaType, "请使用 JSON 提交。")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		if trailing := decoder.Decode(new(any)); trailing != io.EOF {
			err = errors.New("invalid trailing data")
		}
	}
	if err != nil {
		blogError(w, http.StatusBadRequest, "提交内容的格式无效或过长。")
		return false
	}

	return true
}

func blogMutationResult(w http.ResponseWriter, found bool, err error) {
	switch {
	case err != nil:
		blogUnavailable(w)
	case !found:
		blogError(w, http.StatusNotFound, "内容不存在。")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func blogUnavailable(w http.ResponseWriter) {
	blogError(w, http.StatusServiceUnavailable, "书屋暂时无法连接，请稍后重试。")
}

func blogError(w http.ResponseWriter, status int, message string) {
	blogJSON(w, status, map[string]string{"message": message})
}

func blogJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
