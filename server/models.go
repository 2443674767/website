package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/lib/pq"
	"github.com/minio/minio-go/v7/pkg/signer"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

const (
	modelRegion  = "us-east-1"
	linkLifetime = time.Hour
	headCacheTTL = 5 * time.Minute
	maxModels    = 128
)

var errModelMissing = errors.New("model not found")

type modelResolver struct {
	lookup func(context.Context, string, []string) (map[string]string, error)
	store  *modelStore
}

func modelLookup(db *sql.DB) func(context.Context, string, []string) (map[string]string, error) {
	return func(ctx context.Context, version string, names []string) (map[string]string, error) {
		rows, err := db.QueryContext(ctx, `
			SELECT asset->>'model', asset->>'path' FROM personal_hub_releases r
			CROSS JOIN LATERAL jsonb_array_elements(r.assets) asset
			WHERE r.version = $1 AND asset->>'model' = ANY($2::text[])`, version, pq.Array(names))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		paths := make(map[string]string, len(names))
		for rows.Next() {
			var name, path string
			if err := rows.Scan(&name, &path); err != nil {
				return nil, err
			}
			paths[name] = path
		}
		return paths, rows.Err()
	}
}

func (m modelResolver) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, reason string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": reason})
	}
	version := r.PathValue("version")
	if !versionTag.MatchString(version) || len(r.URL.RawQuery) > 32*1024 {
		fail(http.StatusBadRequest, "invalid request")
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	ids := query["name"]
	if err != nil || len(ids) == 0 {
		fail(http.StatusBadRequest, "model names required")
		return
	}
	names := make([]string, 0, len(ids))
	seen := make(map[string]bool)
	for _, id := range ids {
		if !modelID.MatchString(id) {
			fail(http.StatusBadRequest, "invalid model name")
			return
		}
		if !seen[id] {
			seen[id] = true
			names = append(names, id)
		}
	}
	if len(names) > maxModels {
		fail(http.StatusBadRequest, "too many model names")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	paths, err := m.lookup(ctx, version, names)
	if err != nil {
		fail(http.StatusServiceUnavailable, "catalog unavailable")
		return
	}
	if len(paths) != len(names) {
		fail(http.StatusNotFound, "model not found")
		return
	}
	if m.store == nil {
		fail(http.StatusServiceUnavailable, "storage unavailable")
		return
	}
	urls := make(map[string]string, len(names))
	var mu sync.Mutex
	group, work := errgroup.WithContext(ctx)
	group.SetLimit(8)
	for _, name := range names {
		group.Go(func() error {
			key := "/website/model-files/" + version + "/" + paths[name]
			u, err := m.store.resolve(work, key)
			if err != nil {
				return err
			}
			mu.Lock()
			urls[name] = u
			mu.Unlock()
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		if errors.Is(err, errModelMissing) {
			fail(http.StatusNotFound, "model not found")
		} else {
			fail(http.StatusServiceUnavailable, "storage unavailable")
		}
		return
	}
	json.NewEncoder(w).Encode(map[string]map[string]string{"urls": urls})
}

type modelStore struct {
	internal, public url.URL
	access, secret   string
	client           *http.Client
	inflight         singleflight.Group
	mu               sync.Mutex
	verified         map[string]time.Time
}

func modelStoreFromEnv() (*modelStore, error) {
	endpoint, origin := os.Getenv("MINIO_ENDPOINT"), os.Getenv("MODEL_PUBLIC_ORIGIN")
	access, secret := os.Getenv("MINIO_READER_ACCESS_KEY"), os.Getenv("MINIO_READER_SECRET_KEY")
	if endpoint == "" && origin == "" && access == "" && secret == "" {
		return nil, nil
	}
	parseOrigin := func(value string) (*url.URL, bool) {
		u, err := url.Parse(value)
		return u, err == nil && u.Hostname() != "" && u.User == nil &&
			(u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == ""
	}
	internal, ok := parseOrigin(endpoint)
	if !ok || (internal.Scheme != "http" && internal.Scheme != "https") {
		return nil, errors.New("invalid MINIO_ENDPOINT")
	}
	public, ok := parseOrigin(origin)
	if !ok || public.Scheme != "https" {
		return nil, errors.New("MODEL_PUBLIC_ORIGIN must be an HTTPS origin")
	}
	if access == "" || secret == "" {
		return nil, errors.New("MinIO reader credentials are required")
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.MaxConnsPerHost = 16
	tr.MaxIdleConnsPerHost = 8
	return &modelStore{
		internal: *internal, public: *public, access: access, secret: secret,
		client: &http.Client{Transport: tr, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		verified: make(map[string]time.Time),
	}, nil
}

func (s *modelStore) presign(origin url.URL, method, key string, ttl time.Duration) string {
	origin.Path = key
	req := http.Request{Method: method, URL: &origin, Host: origin.Host, Header: make(http.Header)}
	signed := signer.PreSignV4(req, s.access, s.secret, "", modelRegion, int64(ttl.Seconds()))
	return signed.URL.String()
}

func (s *modelStore) resolve(ctx context.Context, key string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	valid := time.Now().Before(s.verified[key])
	s.mu.Unlock()
	if !valid {
		// Multiple requests for one immutable object share a single bounded HEAD.
		// Cancellation of an individual visitor must not cancel the shared check.
		result := s.inflight.DoChan(key, func() (any, error) {
			s.mu.Lock()
			valid := time.Now().Before(s.verified[key])
			s.mu.Unlock()
			if valid {
				return nil, nil
			}
			req, err := http.NewRequest(http.MethodHead, s.presign(s.internal, http.MethodHead, key, time.Minute), nil)
			if err != nil {
				return nil, err
			}
			resp, err := s.client.Do(req)
			if err != nil {
				return nil, err
			}
			resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusOK:
			case http.StatusNotFound:
				return nil, errModelMissing
			default:
				return nil, errors.New("object store rejected HEAD")
			}
			s.mu.Lock()
			if len(s.verified) >= 512 {
				for old := range s.verified {
					delete(s.verified, old)
					break
				}
			}
			s.verified[key] = time.Now().Add(headCacheTTL)
			s.mu.Unlock()
			return nil, nil
		})
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case r := <-result:
			if r.Err != nil {
				return "", r.Err
			}
		}
	}
	return s.presign(s.public, http.MethodGet, key, linkLifetime), nil
}
