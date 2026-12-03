package main

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
)

var browserKey = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")

func (s *blogStore) registerActivity(mux *http.ServeMux) {
	for _, kind := range []string{"posts", "guestbook", "friends"} {
		bind := func(method, suffix string, admin bool, action func(http.ResponseWriter, *http.Request, bson.ObjectID)) {
			prefix := "/api/blog/"
			if admin {
				prefix += "admin/"
			}
			mux.HandleFunc(method+" "+prefix+kind+"/{id}/"+suffix, blogHandler(s, admin, func(w http.ResponseWriter, r *http.Request) {
				id, ok := readEntryID(w, r)
				if !ok {
					return
				}
				var exists bool
				err := s.db.QueryRowContext(r.Context(), `SELECT EXISTS (
					SELECT 1 FROM content_entries WHERE id = $1 AND kind = $2 AND (kind = 'guestbook' OR approved))`,
					id.Hex(), kind).Scan(&exists)
				if err != nil {
					blogUnavailable(w)
					return
				}
				if !exists {
					blogError(w, 404, "内容不存在。")
					return
				}
				action(w, r, id)
			}))
		}
		bind("POST", "views", false, s.recordVisit)
		bind("POST", "likes", false, s.like)
		for _, admin := range []bool{false, true} {
			bind("POST", "replies", admin, func(w http.ResponseWriter, r *http.Request, entry bson.ObjectID) {
				s.reply(w, r, entry, admin)
			})
		}
		bind("GET", "replies", false, s.replies)
		bind("PUT", "replies/{replyId}/pin", true, s.pinReply)
	}
}

func (s *blogStore) record(w http.ResponseWriter, r *http.Request, entry bson.ObjectID, kind, key string) bool {
	if !browserKey.MatchString(key) {
		blogError(w, 400, "访客标识无效，请刷新重试。")
		return false
	}
	id := entry.Hex() + "/" + kind + "/" + key
	_, err := s.insertActivity(r.Context(), s.db, id, entry, kind, blogReply{Position: bson.NewObjectID()})
	if err != nil {
		blogUnavailable(w)
		return false
	}
	return true
}

func (s *blogStore) recordVisit(w http.ResponseWriter, r *http.Request, entry bson.ObjectID) {
	var input struct {
		Visitor string `json:"visitor"`
		Visit   string `json:"visit"`
	}
	if !decodeBlogJSON(w, r, &input, 1024) {
		return
	}
	if !browserKey.MatchString(input.Visitor) {
		blogError(w, 400, "访客标识无效。")
		return
	}
	if s.record(w, r, entry, "view", input.Visit) {
		s.stats(w, r, entry, input.Visitor)
	}
}

func (s *blogStore) like(w http.ResponseWriter, r *http.Request, entry bson.ObjectID) {
	var input struct {
		Visitor string `json:"visitor"`
	}
	if !decodeBlogJSON(w, r, &input, 1024) {
		return
	}
	if s.record(w, r, entry, "like", input.Visitor) {
		s.stats(w, r, entry, input.Visitor)
	}
}

func (s *blogStore) stats(w http.ResponseWriter, r *http.Request, entry bson.ObjectID, visitor string) {
	var views, likes, replies int64
	var liked, authorReplied bool
	err := s.db.QueryRowContext(r.Context(), `SELECT count(*) FILTER (WHERE kind = 'view'),
		count(*) FILTER (WHERE kind = 'like'), count(*) FILTER (WHERE kind = 'reply'),
		coalesce(bool_or(id = $2), false), coalesce(bool_or(kind = 'reply' AND author), false)
		FROM content_activity WHERE entry = $1`,
		entry.Hex(), entry.Hex()+"/like/"+visitor).Scan(&views, &likes, &replies, &liked, &authorReplied)
	if err != nil {
		blogUnavailable(w)
		return
	}
	blogJSON(w, 200, map[string]any{
		"views": views, "likes": likes, "replyCount": replies, "liked": liked, "authorReplied": authorReplied,
	})
}

type blogReply struct {
	Pinned        bool          `bson:"pinned,omitempty" json:"pinned"`
	Position      bson.ObjectID `bson:"position" json:"id"`
	Title         string        `bson:"title" json:"title"`
	Body          string        `bson:"body" json:"body"`
	CreatedAt     time.Time     `bson:"createdAt" json:"createdAt"`
	Author        bool          `bson:"author" json:"author"`
	ReplyToName   string        `bson:"replyToName,omitempty" json:"replyToName"`
	ParentID      bson.ObjectID `bson:"parentId,omitempty" json:"-"`
	RootID        bson.ObjectID `bson:"rootId,omitempty" json:"rootId"`
	ChildCount    int64         `bson:"-" json:"childCount"`
	AuthorReplied bool          `bson:"-" json:"authorReplied"`
}

func (s *blogStore) reply(w http.ResponseWriter, r *http.Request, entry bson.ObjectID, author bool) {
	var input struct {
		Title    string `json:"title"`
		Body     string `json:"body"`
		Key      string `json:"key"`
		ParentID string `json:"parentId"`
	}
	if !decodeBlogJSON(w, r, &input, 4096) {
		return
	}
	if !browserKey.MatchString(input.Key) {
		blogError(w, 400, "提交标识无效，请刷新重试。")
		return
	}
	title, body := strings.TrimSpace(input.Title), strings.TrimSpace(input.Body)
	if author {
		title = "张源"
	}
	if title == "" || body == "" || utf8.RuneCountInString(title) > 30 || utf8.RuneCountInString(body) > 500 {
		blogError(w, 400, "请填写昵称和最多 500 字的内容。")
		return
	}
	id := entry.Hex() + "/reply/" + input.Key
	reply := blogReply{Position: bson.NewObjectID(), Title: title, Body: body, CreatedAt: time.Now().UTC(), Author: author}
	if input.ParentID != "" {
		parentID, err := bson.ObjectIDFromHex(input.ParentID)
		if err != nil {
			blogError(w, 400, "回复对象无效。")
			return
		}
		parent, err := scanReply(s.db.QueryRowContext(r.Context(), `SELECT `+replyColumns+`
			FROM content_activity WHERE entry = $1 AND kind = 'reply' AND position = $2`, entry.Hex(), parentID.Hex()))
		if errors.Is(err, sql.ErrNoRows) {
			blogError(w, 404, "回复对象不存在。")
			return
		}
		if err != nil {
			blogUnavailable(w)
			return
		}
		reply.ParentID, reply.RootID, reply.ReplyToName = parentID, parent.RootID, parent.Title
		if reply.RootID.IsZero() {
			reply.RootID = parent.Position
		}
	}
	inserted, err := s.insertActivity(r.Context(), s.db, id, entry, "reply", reply)
	if err != nil {
		blogUnavailable(w)
		return
	}
	if !inserted {
		existing, err := scanReply(s.db.QueryRowContext(r.Context(), `SELECT `+replyColumns+` FROM content_activity WHERE id = $1`, id))
		if err != nil {
			blogUnavailable(w)
			return
		}
		if existing.Title != title || existing.Body != body || existing.Author != author || existing.ParentID != reply.ParentID {
			blogError(w, 409, "提交内容已更改，请重新提交。")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *blogStore) replies(w http.ResponseWriter, r *http.Request, entry bson.ObjectID) {
	var rootID *bson.ObjectID
	if raw := r.URL.Query().Get("root"); raw != "" {
		root, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			blogError(w, 400, "评论位置无效。")
			return
		}
		rootID = &root
	}
	cursor, ok := readPageCursor(w, r, rootID == nil)
	if !ok {
		return
	}
	items, err := s.listReplies(r.Context(), entry, rootID, cursor)
	if err != nil {
		blogUnavailable(w)
		return
	}
	var next string
	if len(items) > blogPageSize {
		items = items[:blogPageSize]
		last := items[len(items)-1]
		next = last.Position.Hex()
		if rootID == nil && last.Pinned {
			next = "p." + next
		}
	}
	blogJSON(w, 200, map[string]any{"items": items, "next": next})
}

func readPageCursor(w http.ResponseWriter, r *http.Request, pinnable bool) (pageCursor, bool) {
	raw := r.URL.Query().Get("before")
	if raw == "" {
		return pageCursor{}, true
	}
	value, pinned := strings.CutPrefix(raw, "p.")
	id, err := bson.ObjectIDFromHex(value)
	if err != nil || (pinned && !pinnable) {
		blogError(w, 400, "分页位置无效。")
		return pageCursor{}, false
	}
	return pageCursor{id.Hex(), pinned}, true
}

func readBlogPinUpdate(w http.ResponseWriter, r *http.Request) (bool, bool) {
	var input struct {
		Pinned *bool `json:"pinned"`
	}
	if !decodeBlogJSON(w, r, &input, 1024) {
		return false, false
	}
	if input.Pinned == nil {
		blogError(w, 400, "请指定置顶状态。")
		return false, false
	}
	return *input.Pinned, true
}

func (s *blogStore) pinReply(w http.ResponseWriter, r *http.Request, entry bson.ObjectID) {
	id, err := bson.ObjectIDFromHex(r.PathValue("replyId"))
	if err != nil {
		blogError(w, 404, "评论不存在。")
		return
	}
	pinned, ok := readBlogPinUpdate(w, r)
	if !ok {
		return
	}
	found, err := affected(s.db.ExecContext(r.Context(), `UPDATE content_activity SET pinned = $1
		WHERE entry = $2 AND kind = 'reply' AND root_id IS NULL AND position = $3`, pinned, entry.Hex(), id.Hex()))
	blogMutationResult(w, found, err)
}
