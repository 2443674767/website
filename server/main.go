package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

type profile struct {
	Name   string `json:"name"`
	Alias  string `json:"alias"`
	Handle string `json:"handle"`
}

func setting(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func importRelease(ctx context.Context, db *sql.DB, p profile, m manifest) error {
	payload, err := json.Marshal(m.Assets)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return errors.New("PostgreSQL connection failed (check DATABASE_URL and availability)")
	}
	defer tx.Rollback()
	// Serialize startup DDL when two instances bootstrap an empty database together.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(721564811390)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS personal_hub_releases (
		version text PRIMARY KEY,
		name text NOT NULL,
		alias text NOT NULL,
		handle text NOT NULL,
		assets jsonb NOT NULL CHECK (jsonb_typeof(assets) = 'array')
	)`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, buildModelDDL+personalMapDDL+personalMapVisitDDL+defaultMapDDL); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO personal_hub_releases (version, name, alias, handle, assets)
		VALUES ($1, $2, $3, $4, $5::jsonb)
		ON CONFLICT (version) DO UPDATE
		SET name = EXCLUDED.name, alias = EXCLUDED.alias, handle = EXCLUDED.handle
		WHERE personal_hub_releases.assets = EXCLUDED.assets`,
		m.Version, p.Name, p.Alias, p.Handle, string(payload))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("asset metadata changed for existing version %q", m.Version)
	}
	return tx.Commit()
}

func mapRoom() string { return setting("WORLD_ROOM", "personal_hub:world:v1") }

func routes(db *sql.DB, version string, models modelResolver, world *redis.Client) http.Handler {
	mux := http.NewServeMux()
	catalog := buildModelCatalog{db: db}
	for _, route := range []string{"GET /api/world/build-models", "POST /api/world/build-models", "GET /api/world/build-models/{id}", "PATCH /api/world/build-models/{id}", "GET /api/world/build-models/{id}/file"} {
		mux.Handle(route, catalog)
	}
	registerDefaultMap(mux, db)
	maps := personalMaps{db: db}
	for _, route := range []string{"GET /api/world/maps", "POST /api/world/maps/mine", "POST /api/world/maps/claim", "GET /api/world/maps/{id}", "PATCH /api/world/maps/{id}", "PUT /api/world/maps/{id}/layout"} {
		mux.Handle(route, maps)
	}
	mux.Handle("PUT /api/world/map-visit", personalMapVisitHandler(db))
	ranks := newArcadeRanks(db)
	arcade := &arcadeService{rooms: make(map[string]*arcadeRoom), ranks: ranks}
	mux.HandleFunc("GET /api/world/arcade/ranks", ranks.handler)
	mux.HandleFunc("POST /api/world/arcade/ranks", ranks.handler)
	mux.Handle("POST /api/world/arcade/advice", newArcadeAdvice(arcade, os.Getenv("ARCADE_ADVICE_URL"), os.Getenv("AI_CONTROL_TOKEN")))
	mux.Handle("POST /api/world/arcade/trials", newArcadeTrials(ranks))
	mux.Handle("POST /api/world/gomoku", arcade.handler("gomoku"))
	mux.Handle("POST /api/world/arcade", arcade.handler(""))
	mux.Handle("POST /api/world/race", &raceService{rooms: make(map[string]*raceRoom)})
	if world != nil {
		room := mapRoom()
		directory := &worldChannels{db: db, room: room, byID: make(map[string]cachedWorldChannel)}
		handler := worldHandler{
			assistant: &mapAssistant{endpoint: os.Getenv("MAP_ASSISTANT_URL"), slots: make(chan struct{}, 4)},
			trails:    &trailService{rooms: make(map[string]*trailRoom)},
			redis:     world, key: room, channels: directory, snapshots: &worldSnapshots{},
			chat: &worldChatArchive{db: db, room: room},
		}
		mux.Handle("POST /api/world/mountain", handler)
		mux.Handle("GET /api/world/channels", handler)
		mux.Handle("POST /api/world/channels", handler)
		mux.Handle("GET /api/world/identity", handler)
		mux.Handle("GET /api/world/ws", handler)
		mux.Handle("PUT /api/world/player", handler)
		mux.Handle("POST /api/world/message", handler)
		mux.Handle("POST /api/world/assistant", handler)
		mux.Handle("GET /api/world/messages", handler)
		mux.HandleFunc("GET /internal/ai/map-messages", handler.adminMessages)
		mux.Handle("DELETE /api/world/player", handler)
	}
	mux.HandleFunc("GET /api/releases/{version}/models", models.serveHTTP)
	get := func(path, query string) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			var payload []byte
			err := db.QueryRowContext(ctx, query, version).Scan(&payload)
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				w.Write([]byte(`{"status":"unavailable"}`))
				return
			}
			w.Write(payload)
		})
	}
	get("/api/health", `SELECT '{"status":"ok"}' FROM personal_hub_releases WHERE version = $1`)
	get("/api/site", `SELECT json_build_object('name', name, 'alias', alias, 'handle', handle)
		FROM personal_hub_releases WHERE version = $1`)
	get("/api/assets", `SELECT json_build_object('version', version, 'assets', assets)
		FROM personal_hub_releases WHERE version = $1`)
	return mux
}

func run() error {
	m, err := readManifest(setting("ASSET_MANIFEST", "/release/manifest.json"))
	if err != nil {
		return fmt.Errorf("read release manifest: %w", err)
	}
	store, err := modelStoreFromEnv()
	if err != nil {
		return err
	}
	if store == nil {
		for _, a := range m.Assets {
			if a.Model != "" {
				return errors.New("MinIO reader configuration is required for published models")
			}
		}
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return errors.New("invalid DATABASE_URL")
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p := profile{setting("SITE_NAME", "张源"), setting("SITE_ALIAS", "源大侠"), setting("SITE_HANDLE", "zhangyuan")}
	if err := importRelease(ctx, db, p, m); err != nil {
		return fmt.Errorf("import release: %w", err)
	}
	if err := prepareArcadeRanks(ctx, db); err != nil {
		return fmt.Errorf("prepare arcade rankings: %w", err)
	}
	var world *redis.Client
	if addr := os.Getenv("WORLD_REDIS_ADDR"); addr != "" {
		world = redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1,
			ContextTimeoutEnabled: true, DialTimeout: time.Second, PoolSize: 16})
		defer world.Close()
		room := mapRoom()
		if err := prepareWorldChat(ctx, db, world, room); err != nil {
			return fmt.Errorf("prepare world chat: %w", err)
		}
		maintenanceCtx, cancelMaintenance := context.WithCancel(context.Background())
		defer cancelMaintenance()
		go maintainWorldChat(maintenanceCtx, db, world, room)
	}
	log.Printf("loaded release %s (%d assets)", m.Version, len(m.Assets))
	return serve(setting("LISTEN_ADDR", ":8080"), routes(db, m.Version,
		modelResolver{lookup: modelLookup(db), store: store}, world))
}

func serve(addr string, handler http.Handler) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	stop, cancelSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelSignals()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	log.Printf("serving on %s", server.Addr)
	select {
	case err := <-done:
		return err
	case <-stop.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
