package chat

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

const browserMemoryCookie = "assistant_memory"

func aiOwnerScope(owner webmasterOwner) string {
	if owner.account == "" {
		return "browser"
	}
	if owner.session != "" {
		return "session"
	}
	return "account"
}

// This fingerprint detects a changed login between reading history and sending.
// It is never accepted as a credential.
func aiOwnerKey(owner webmasterOwner) string {
	sum := sha256.Sum256([]byte(owner.account + "\x00" + owner.session))
	return hex.EncodeToString(sum[:])
}

func (api *aiConversationAPI) aiOwner(w http.ResponseWriter, r *http.Request, user Session) (webmasterOwner, bool) {
	var owner webmasterOwner
	if expected := r.Header.Values("X-Expected-Session"); len(expected) > 0 && (len(expected) != 1 || expected[0] != user.ID) {
		aiSessionChanged(w)
		return owner, false
	}
	if api.db == nil {
		api.problem(w, errAIUnavailable)
		return owner, false
	}
	if user.AccountID != "" {
		protected, err := api.db.accountHasPassword(r.Context(), user.AccountID)
		if err != nil {
			api.problem(w, err)
			return owner, false
		}
		owner.account = user.AccountID
		if !protected {
			owner.session = user.ID
		}
		return owner, true
	}
	cookie, err := r.Cookie(browserMemoryCookie)
	var secret string
	if err == nil && len(cookie.Value) == 48 {
		if _, err = hex.DecodeString(cookie.Value); err == nil {
			secret = cookie.Value
		}
	}
	if secret == "" {
		// First establish the HttpOnly cookie on a read. A failed cookie write
		// must not create private history which the browser can never recover.
		if r.Method != http.MethodGet {
			aiSessionChanged(w)
			return owner, false
		}
		secret = randomID()
		http.SetCookie(w, &http.Cookie{Name: browserMemoryCookie, Value: secret, Path: "/", HttpOnly: true, Secure: requestHTTPS(r), SameSite: http.SameSiteStrictMode, MaxAge: 365 * 24 * 60 * 60})
	}
	digest := sha256.Sum256([]byte(secret))
	owner.session = hex.EncodeToString(digest[:])
	return owner, true
}

func aiSessionChanged(w http.ResponseWriter) {
	writeJSON(w, 409, map[string]string{"code": "session_changed", "error": "私聊身份已变化，请重新打开对话。"})
}

func (api *aiConversationAPI) aiSession(next func(http.ResponseWriter, *http.Request, webmasterOwner)) http.HandlerFunc {
	return api.server.auth(func(w http.ResponseWriter, r *http.Request, u Session) {
		if owner, ok := api.aiOwner(w, r, u); ok {
			next(w, r, owner)
		}
	})
}

var errAIReplyInterrupted = errors.New("模型回复中断，请重试")

// Private callers supply owner-scoped memory. Public callers supply only verified channel turns.
func (api *aiConversationAPI) generateAnswer(ctx context.Context, instructions string, history, memory []aiTurn, text string, emit func(string) error) (string, error) {
	var answer strings.Builder
	err := api.model.stream(ctx, api.siteMessages(ctx, instructions, history, memory, text), func(delta string) error {
		answer.WriteString(delta)
		if emit != nil {
			return emit(delta)
		}
		return nil
	})
	return answer.String(), err
}

// Both entry points admit, recall, generate and commit through this harness.
// The HTTP adapter chooses streamed events or a single JSON answer.
func (api *aiConversationAPI) runTurn(ctx context.Context, owner webmasterOwner, id int64, clientID, text, requiredMode string, observation *mapObservation, emit func(aiStreamEvent) error) error {
	var capacity bool
	select {
	case api.slots <- struct{}{}:
		capacity = true
		defer func() { <-api.slots }()
	default:
	}
	ctx, cancel := context.WithTimeout(ctx, aiModelTimeout)
	defer cancel()
	turn, err := api.db.beginAITurn(ctx, owner, id, clientID, text, requiredMode, capacity, api.model != nil)
	if err != nil {
		return err
	}
	err = emit(aiStreamEvent{Type: "start", TurnID: turn.ID})
	if turn.Status == "completed" {
		if err != nil {
			return err
		}
		if err = emit(aiStreamEvent{Type: "delta", Text: turn.AssistantText}); err != nil {
			return err
		}
		return emit(aiStreamEvent{Type: "done", TurnID: turn.ID})
	}
	var answer string
	if err == nil {
		var history, memory []aiTurn
		history, memory, err = api.db.privateContext(ctx, owner, id, turn.ID, text)
		if err == nil {
			instructions := aiInstructions
			if turn.mode == "general" {
				instructions = mapAIInstructions + observation.instructions()
			}
			answer, err = api.generateAnswer(ctx, instructions, history, memory, text, func(delta string) error {
				return emit(aiStreamEvent{Type: "delta", Text: delta})
			})
		}
	}
	status := "completed"
	if err != nil {
		status = "failed"
	}
	saveCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
	defer done()
	if saveErr := api.db.finishAITurn(saveCtx, turn.ID, answer, status); saveErr != nil {
		log.Printf("AI turn %d could not persist final status", turn.ID)
		return saveErr
	}
	if err != nil {
		return errAIReplyInterrupted
	}
	return emit(aiStreamEvent{Type: "done", TurnID: turn.ID})
}
