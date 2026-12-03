package chat

import (
	"net/http"
	"sync"

	"github.com/pion/webrtc/v4"
	"lanchat/internal/invite"
	"lanchat/internal/voice"
)

type voiceHandler func(*voiceChannel, http.ResponseWriter, *http.Request, Session)

// Chat channels use the shared chat hub. All map channels share a second hub and invitation
// manager. Each channel has its own SFU room and membership stream.
type voiceChannel struct {
	channel   string
	room      *voice.Room
	hub       *hub
	invites   *invite.Manager
	publishMu sync.Mutex
	retired   bool
}

func newVoiceChannel(channel string, room *voice.Room, h *hub, invites *invite.Manager) *voiceChannel {
	v := &voiceChannel{channel: channel, room: room, hub: h, invites: invites}
	if room != nil {
		room.OnChange = v.changed
		room.OnMembership = func(action string, member voice.Member) {
			h.broadcastChannel(channel, map[string]any{"type": "voice_event", "action": action, "member": member})
		}
	}
	return v
}

func (v *voiceChannel) members() []voice.Member {
	if v.room == nil {
		return []voice.Member{}
	}
	return v.room.Members()
}

func (v *voiceChannel) broadcastVoice() {
	v.publishMu.Lock()
	defer v.publishMu.Unlock()
	v.hub.broadcastChannel(v.channel, map[string]any{"type": "voice", "members": v.members()})
}

// A late Pion callback from an empty, discarded map room must not update a
// newly opened room with the same channel ID or settle its invitations.
func (v *voiceChannel) retire() {
	v.publishMu.Lock()
	defer v.publishMu.Unlock()
	v.retired = true
}

func (v *voiceChannel) changed() {
	v.publishMu.Lock()
	defer v.publishMu.Unlock()
	if v.retired {
		return
	}
	members := v.members()
	v.hub.broadcastChannel(v.channel, map[string]any{"type": "voice", "members": members})
	inVoice := make(map[string]bool, len(members))
	for _, m := range members {
		inVoice[m.ID] = true
	}
	v.invites.Sync(v.channel, inVoice)
}

func (v *voiceChannel) list(w http.ResponseWriter, r *http.Request, u Session) {
	writeJSON(w, 200, v.members())
}
func (v *voiceChannel) leave(w http.ResponseWriter, r *http.Request, u Session) {
	if v.room != nil {
		v.room.LeaveCall(u.ID, r.URL.Query().Get("call_id"))
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *voiceChannel) joinVoice(w http.ResponseWriter, r *http.Request, u Session) {
	channel := s.channel
	room := s.room
	if room == nil {
		fail(w, 503, "语音服务未启用")
		return
	}
	if !s.hub.online(channel, u.ID) {
		fail(w, 409, "聊天连接尚未就绪，请稍后重试")
		return
	}
	var input struct {
		CallID string                    `json:"call_id"`
		Offer  webrtc.SessionDescription `json:"offer"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if !validClientID(input.CallID) {
		fail(w, 400, "缺少有效通话 ID")
		return
	}
	answer, err := room.Join(r.Context(), u.ID, u.Nickname, input.CallID, input.Offer)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if !s.hub.online(channel, u.ID) {
		room.LeaveCall(u.ID, input.CallID)
		fail(w, 409, "连接已断开，请重新加入语音")
		return
	}
	writeJSON(w, 200, answer)
}

// inviteVoice rings the chosen online users, whichever channel they are in,
// to join the voice room of the caller's channel. The caller must already be
// in that room, so an invitation always leads to a call somebody is in.
func (s *voiceChannel) inviteVoice(w http.ResponseWriter, r *http.Request, u Session) {
	if s.room == nil {
		fail(w, 503, "语音服务未启用")
		return
	}
	var input struct {
		InviteID string   `json:"invite_id"`
		Targets  []string `json:"targets"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if !validClientID(input.InviteID) || len(input.Targets) < 1 || len(input.Targets) > maxInviteTargets {
		fail(w, 400, "请选择 1–20 位要邀请的伙伴，并提供有效邀请 ID")
		return
	}
	result, problem := s.ring(u, input.InviteID, input.Targets)
	if problem != "" {
		fail(w, http.StatusConflict, problem)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Serialize the membership snapshot and invite creation with leave, join and
// final-disconnect notifications. A concurrent transition then settles the
// invitation regardless of which operation reaches the manager first.
func (s *voiceChannel) ring(u Session, id string, targetIDs []string) (map[string]any, string) {
	s.hub.lifecycle.Lock()
	defer s.hub.lifecycle.Unlock()
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	members := s.room.Members()
	inVoice := map[string]bool{}
	for _, member := range members {
		inVoice[member.ID] = true
	}
	if !inVoice[u.ID] {
		return nil, "请先加入群语音，再邀请其他人"
	}
	if len(members) >= voice.Capacity {
		return nil, "群语音人数已满，暂时无法邀请"
	}
	type skip struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	targets, skipped, seen := []invite.User{}, []skip{}, map[string]bool{u.ID: true}
	for _, id := range targetIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		target, online := s.hub.user(id)
		switch {
		case !online:
			skipped = append(skipped, skip{id, "offline"})
		case inVoice[id]:
			skipped = append(skipped, skip{id, "in_voice"})
		default:
			targets = append(targets, invite.User{ID: target.ID, Nickname: target.Nickname})
		}
	}
	rung, ok := s.invites.Create(id, s.channel, invite.User{ID: u.ID, Nickname: u.Nickname}, targets)
	if !ok {
		return nil, "这次邀请已经发出"
	}
	ringing := map[string]bool{}
	for _, target := range rung {
		ringing[target.ID] = true
	}
	for _, target := range targets {
		if !ringing[target.ID] {
			skipped = append(skipped, skip{target.ID, "ringing"})
		}
	}
	return map[string]any{"invited": rung, "skipped": skipped}, ""
}

// replyVoiceInvite records an invited user's own answer. Accepting needs no
// call here: joining the voice room is the acceptance.
func (s *voiceChannel) replyVoiceInvite(w http.ResponseWriter, r *http.Request, u Session) {
	var input struct {
		InviteID string `json:"invite_id"`
		Action   string `json:"action"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if !validClientID(input.InviteID) || (input.Action != "decline" && input.Action != "failed") {
		fail(w, 400, "无效的邀请应答")
		return
	}
	if !s.invites.Reply(input.InviteID, u.ID, input.Action) {
		fail(w, 410, "邀请已失效")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
