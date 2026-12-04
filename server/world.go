package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

//go:embed world.lua
var worldLua string

const skyFlightWorldID = "00000000000000000000000000009701"

var worldExchange = redis.NewScript(worldLua)
var worldLeave = redis.NewScript(`redis.call('HDEL', KEYS[1], ARGV[1])
for i = 2, 4 do redis.call('ZREM', KEYS[i], ARGV[1]) end
return 1`)
var streamID = regexp.MustCompile(`^[0-9]{1,15}-[0-9]{1,9}$`)

type worldHandler struct {
	assistant  *mapAssistant
	trails     *trailService
	redis      *redis.Client
	key        string
	snapshots  *worldSnapshots
	chat       *worldChatArchive
	channels   *worldChannels
	mapID      string
	mapSession string
}

type worldNickname string

func (n *worldNickname) UnmarshalJSON(raw []byte) error {
	var name string
	if err := json.Unmarshal(raw, &name); err != nil {
		return err
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return errors.New("nickname contains a control character")
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 24 {
		return errors.New("nickname must contain 1 to 24 characters")
	}
	*n = worldNickname(name)
	return nil
}

type worldInput struct {
	Nickname        worldNickname `json:"nickname,omitempty"`
	Compact         bool          `json:"compact,omitempty"`
	Nearby          bool          `json:"nearby,omitempty"`
	Overview        bool          `json:"overview,omitempty"`
	OverviewVersion string        `json:"overviewVersion,omitempty"`
	PeerCursor      string        `json:"peerCursor,omitempty"`
	After           string        `json:"after,omitempty"`
	Pose            []float64     `json:"pose,omitempty"`
	Steering        float64       `json:"steering,omitempty"`
	Teleport        bool          `json:"teleport,omitempty"`
	CyberTruck      bool          `json:"cyberTruck,omitempty"`
	Restore         bool          `json:"restore,omitempty"`
	Respawn         bool          `json:"respawn,omitempty"`
}

func (input *worldInput) valid() bool {
	if len(input.OverviewVersion) > 64 || len(input.PeerCursor) > 64 || (input.After != "" && !streamID.MatchString(input.After)) {
		return false
	}
	if math.Abs(input.Steering) > 1 || (input.Teleport && (input.Respawn || len(input.Pose) == 0)) {
		return false
	}
	if len(input.Pose) == 0 {
		return true
	}
	if len(input.Pose) != 7 || math.Abs(input.Pose[0]) > 4096 ||
		math.Abs(input.Pose[1]) > 4096 || math.Abs(input.Pose[2]) > 1024 {
		return false
	}
	length := 0.0
	for _, component := range input.Pose[3:] {
		length += component * component
	}
	if length < 0.95 || length > 1.05 {
		return false
	}
	for i := 3; i < len(input.Pose); i++ {
		input.Pose[i] /= math.Sqrt(length)
	}
	return true
}

func readWorldJSON(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	return decodeWorldJSON(http.MaxBytesReader(w, r.Body, limit), dst)
}

func decodeWorldJSON(reader io.Reader, dst any) bool {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst) == nil && decoder.Decode(new(any)) == io.EOF
}

func (world worldHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	isDirectory := r.URL.Path == "/api/world/channels"
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		http.Error(w, "查询参数无效", http.StatusBadRequest)
		return
	}
	mapID := "default"
	if values, given := query["map_id"]; given {
		if len(values) != 1 || (values[0] != "default" && !worldChannelID.MatchString(values[0])) {
			http.Error(w, "地图标识无效", 400)
			return
		}
		mapID = values[0]
	}
	if isDirectory && (r.Method == http.MethodGet || r.Method == http.MethodHead) && mapID == "default" {
		world.channels.list(ctx, w)
		return
	}
	// A separate random bearer token belongs to each browser tab. Only its hash
	// is shared with other drivers, so a peer ID cannot control that vehicle.
	token, hasToken := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	isWebSocket := r.URL.Path == "/api/world/ws"
	if isWebSocket {
		token, hasToken = worldSocketToken(r)
	}
	if !hasToken || len(token) != 64 {
		http.Error(w, "guest token required", http.StatusUnauthorized)
		return
	}
	secret, err := hex.DecodeString(token)
	if err != nil {
		http.Error(w, "invalid guest token", http.StatusUnauthorized)
		return
	}
	digest := sha256.Sum256(secret)
	id := hex.EncodeToString(digest[:16])

	session := mapSessionToken(r)
	if mapID != "default" {
		if failure := world.mapAccess(ctx, mapID, session); failure != nil {
			http.Error(w, failure.Message, failure.Status)
			return
		}
		switch {
		case isDirectory, r.URL.Path == "/api/world/assistant", mapID != skyFlightWorldID && (query.Has("trail_room") || r.URL.Path == "/api/world/mountain"):
			http.Error(w, "此功能仅在默认地图开放", http.StatusForbidden)
			return
		}
		world = world.channels.cachedRoom(world, world.channels.room+":map:"+mapID)
	}
	if values, given := query["channel_id"]; given {
		if len(values) != 1 || (values[0] != publicChannelID && !worldChannelID.MatchString(values[0])) {
			http.Error(w, "频道标识无效", http.StatusBadRequest)
			return
		}
		if mapID == "default" && values[0] != publicChannelID {
			world, err = world.channels.lookup(ctx, world, values[0])
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "频道不存在", http.StatusNotFound)
				return
			}
			if err != nil {
				http.Error(w, "暂时无法读取频道", http.StatusServiceUnavailable)
				return
			}
		}
	}
	// Only the request-local handler carries a visitor identity.
	world.mapID, world.mapSession = mapID, session
	if isWebSocket {
		if query.Has("trail_room") {
			world.trailSocket(w, r, id, query.Get("trail_room"))
			return
		}
		world.serveSocket(w, r, id, digest)
		return
	}
	if r.URL.Path == "/api/world/identity" {
		if query.Get("view") == "snapshot" {
			if identity, ok := world.playerIdentity(ctx, w, id, "snapshot"); ok {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				io.WriteString(w, identity)
			}
			return
		}
		name, ok := world.chatPlayer(ctx, w, id)
		if ok {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			json.NewEncoder(w).Encode(map[string]string{"id": id, "nickname": name})
		}
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		http.Error(w, "地图记录仅供站长查看", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodDelete {
		if err := worldLeave.Run(ctx, world.redis, world.keys(), id).Err(); err != nil {
			http.Error(w, "shared map unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		http.Error(w, "expected JSON", http.StatusUnsupportedMediaType)
		return
	}
	if r.URL.Path == "/api/world/mountain" {
		world.mountainAction(ctx, w, r, id)
		return
	}
	if isDirectory {
		if _, ok := world.chatPlayer(ctx, w, id); ok {
			world.channels.create(ctx, w, r)
		}
		return
	}
	if r.Method == http.MethodPost {
		world.postMessage(ctx, w, r, id)
		return
	}
	result, failure := world.exchange(ctx, http.MaxBytesReader(w, r.Body, 1024), id, digest)
	if failure != nil {
		http.Error(w, failure.Message, failure.Status)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	io.WriteString(w, result)
}

func (world worldHandler) mapAccess(ctx context.Context, mapID string, session string) *worldFrameError {
	if world.channels == nil || world.channels.db == nil {
		return &worldFrameError{"暂时无法读取地图", http.StatusServiceUnavailable}
	}
	account, err := lookupMapAccount(ctx, session)
	if err != nil {
		return &worldFrameError{"暂时无法核对账号", 503}
	}
	var allowed bool
	err = world.channels.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM personal_world_maps WHERE id=$1 AND (public OR COALESCE(secondary_owner,owner_hash)=$2))`, mapID, account.owner()).Scan(&allowed)
	if err != nil {
		return &worldFrameError{"暂时无法读取地图", http.StatusServiceUnavailable}
	}
	if !allowed {
		return &worldFrameError{"地图已关闭或不存在", http.StatusNotFound}
	}
	return nil
}

func (world worldHandler) keys() []string {
	return []string{world.key, world.key + ":leases", world.key + ":x", world.key + ":y"}
}

type worldFrameError struct {
	Message string `json:"error"`
	Status  int    `json:"status"`
}

func (world worldHandler) exchange(ctx context.Context, reader io.Reader, id string, digest [32]byte) (string, *worldFrameError) {
	var input *worldInput
	if !decodeWorldJSON(reader, &input) || input == nil || !input.valid() {
		return "", &worldFrameError{"invalid vehicle state", http.StatusBadRequest}
	}
	// Only movement fields are needed by the atomic Redis mutation.
	movement := *input
	movement.Nearby, movement.Overview, movement.Compact = false, false, false
	movement.PeerCursor, movement.After, movement.OverviewVersion = "", "", ""
	payload, err := json.Marshal(movement)
	if err != nil {
		return "", &worldFrameError{"invalid vehicle state", http.StatusBadRequest}
	}
	prefix := fmt.Sprintf("%06d", (uint32(digest[16])<<16|uint32(digest[17])<<8|uint32(digest[18]))%1000000)
	run := func(restore string) ([]string, error) {
		return worldExchange.Run(ctx, world.redis, world.keys(), id, payload, prefix,
			digest[19], digest[20], input.After, restore, world.mapID == skyFlightWorldID).StringSlice()
	}
	restore := ""
	if input.Restore && !input.Respawn && world.mapSession != "" && world.channels != nil && world.channels.db != nil {
		restore = "checkpoint"
	}
	exchange, err := run(restore)
	// Redis only requests a checkpoint for a missing vehicle. Normal movement
	// uses a single Redis exchange even when lease recovery is enabled.
	if err == nil && len(exchange) == 1 && exchange[0] == "checkpoint" {
		account, authErr := lookupMapAccount(ctx, world.mapSession)
		if authErr != nil {
			return "", &worldFrameError{"暂时无法核对账号", 503}
		}
		visit, readErr := readMapVisit(ctx, world.channels.db, account.owner())
		if readErr != nil {
			return "", &worldFrameError{"暂时无法读取停车位置", http.StatusServiceUnavailable}
		}
		var spawnPose []byte
		if visit != nil && visit.MapID == world.mapID && len(visit.Position) == 3 && len(visit.Quaternion) == 4 {
			saved := worldInput{Pose: append(visit.Position, visit.Quaternion...)}
			if saved.valid() {
				spawnPose, _ = json.Marshal(saved.Pose)
			}
		}
		exchange, err = run(string(spawnPose))
	}
	if errors.Is(err, redis.Nil) {
		return "", &worldFrameError{"shared map is full", http.StatusTooManyRequests}
	}
	if err != nil {
		return "", &worldFrameError{"shared map unavailable", http.StatusServiceUnavailable}
	}
	result, err := world.addPeers(ctx, exchange[0], *input)
	if err == nil && world.chat != nil && input.After != "" {
		if withChat, chatErr := world.appendLive(ctx, result, id, exchange[1]); chatErr == nil {
			result = withChat
		}
	}
	if err != nil {
		return "", &worldFrameError{"shared map unavailable", http.StatusServiceUnavailable}
	}
	return result, nil
}
