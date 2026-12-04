package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const buildModelDDL = `
CREATE TABLE IF NOT EXISTS world_build_models (
	id text PRIMARY KEY, owner_hash bytea NOT NULL, name text NOT NULL,
	kind text NOT NULL CHECK (kind IN ('ramp','box','cylinder','glb')),
	width double precision NOT NULL, length double precision NOT NULL, height double precision NOT NULL,
	public boolean NOT NULL DEFAULT false, file bytea, created_at timestamptz NOT NULL DEFAULT now(),
	CHECK ((kind='glb')=(file IS NOT NULL)), CHECK (octet_length(file)<=8388608)
);
CREATE INDEX IF NOT EXISTS world_build_models_owner ON world_build_models(owner_hash, created_at DESC);
CREATE INDEX IF NOT EXISTS world_build_models_public ON world_build_models(created_at DESC) WHERE public;
`

const modelOwnerCookie = "__Host-hub_model_owner"
const maxBuildModelBytes = 8 << 20

type buildModel struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Width  float64 `json:"width"`
	Length float64 `json:"length"`
	Height float64 `json:"height"`
	Public bool    `json:"public"`
	Owned  bool    `json:"owned"`
}

func buildModelOwner(w http.ResponseWriter, r *http.Request, issue bool) []byte {
	cookie, err := r.Cookie(modelOwnerCookie)
	var key []byte
	if err == nil && len(cookie.Value) == 64 {
		key, _ = hex.DecodeString(cookie.Value)
	}
	if len(key) != 32 {
		if !issue {
			return nil
		}
		key = make([]byte, 32)
		rand.Read(key)
		http.SetCookie(w, &http.Cookie{Name: modelOwnerCookie, Value: hex.EncodeToString(key), HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, Path: "/", MaxAge: 365 * 24 * 60 * 60})
	}
	digest := sha256.Sum256(key)
	return digest[:]
}

func catalogError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func catalogDBError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		catalogError(w, 404, "找不到这个模型")
		return
	}
	catalogError(w, 503, "模型库暂时无法访问，请稍后重试")
}

const buildModelColumns = "id,name,kind,width,length,height,public,COALESCE(owner_hash=$1,false)"

func scanBuildModel(row interface{ Scan(...any) error }) (buildModel, error) {
	var m buildModel
	err := row.Scan(&m.ID, &m.Name, &m.Kind, &m.Width, &m.Length, &m.Height, &m.Public, &m.Owned)
	return m, err
}

type buildModelCatalog struct{ db *sql.DB }

func (c buildModelCatalog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if r.Method == "POST" || r.Method == "PATCH" {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" || (r.Header.Get("Origin") != "" && !worldSocketOrigin(r)) {
			catalogError(w, 403, "请在本站操作模型")
			return
		}
	}
	id := r.PathValue("id")
	owner := buildModelOwner(w, r, id == "" && r.Method == "GET")
	switch {
	case r.Method == "POST":
		if owner == nil {
			catalogError(w, http.StatusPreconditionRequired, "请允许本站 Cookie 并刷新模型库后再保存")
			return
		}
		c.create(w, r, owner)
	case r.Method == "PATCH":
		var change struct {
			Public *bool `json:"public"`
		}
		if !readWorldJSON(w, r, 2048, &change) || change.Public == nil {
			catalogError(w, 400, "请指定模型是否公开")
			return
		}
		item, err := scanBuildModel(c.db.QueryRowContext(r.Context(), `UPDATE world_build_models SET public=$3 WHERE id=$2 AND owner_hash=$1 RETURNING `+buildModelColumns, owner, id, *change.Public))
		if err != nil {
			catalogDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(item)
	case id == "":
		rows, err := c.db.QueryContext(r.Context(), `SELECT `+buildModelColumns+` FROM world_build_models WHERE public OR owner_hash=$1 ORDER BY created_at DESC,id`, owner)
		if err != nil {
			catalogDBError(w, err)
			return
		}
		defer rows.Close()
		items := []buildModel{}
		for rows.Next() {
			m, err := scanBuildModel(rows)
			if err != nil {
				catalogDBError(w, err)
				return
			}
			items = append(items, m)
		}
		if err := rows.Err(); err != nil {
			catalogDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(map[string][]buildModel{"models": items})
	case strings.HasSuffix(r.Pattern, "/file"):
		var data []byte
		err := c.db.QueryRowContext(r.Context(), `SELECT file FROM world_build_models WHERE id=$2 AND (public OR owner_hash=$1) AND kind='glb'`, owner, id).Scan(&data)
		if err != nil {
			catalogDBError(w, err)
			return
		}
		w.Header().Set("Content-Type", "model/gltf-binary")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Write(data)
	default:
		item, err := scanBuildModel(c.db.QueryRowContext(r.Context(), `SELECT `+buildModelColumns+` FROM world_build_models WHERE id=$2 AND (public OR owner_hash=$1)`, owner, id))
		if err != nil {
			catalogDBError(w, err)
			return
		}
		json.NewEncoder(w).Encode(item)
	}
}

func (c buildModelCatalog) create(w http.ResponseWriter, r *http.Request, owner []byte) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBuildModelBytes+(64<<10))
	if err := r.ParseMultipartForm(maxBuildModelBytes + (64 << 10)); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			catalogError(w, 413, "GLB 文件上限为 8 MiB")
		} else {
			catalogError(w, 400, "请提交模型表单")
		}
		return
	}
	defer r.MultipartForm.RemoveAll()
	item := buildModel{Name: strings.TrimSpace(r.PostForm.Get("name")), Kind: r.PostForm.Get("kind"), Owned: true}
	if item.Name == "" || !utf8.ValidString(item.Name) || utf8.RuneCountInString(item.Name) > 48 || strings.ContainsFunc(item.Name, unicode.IsControl) {
		catalogError(w, 400, "名称须为 1 至 48 个可显示字符")
		return
	}
	var data []byte
	switch item.Kind {
	case "ramp", "box", "cylinder":
		if len(r.MultipartForm.File) > 0 {
			catalogError(w, 400, "生成模型只需填写尺寸")
			return
		}
		for key, dst := range map[string]*float64{"width": &item.Width, "length": &item.Length, "height": &item.Height} {
			v, err := strconv.ParseFloat(r.PostForm.Get(key), 64)
			if err != nil || math.IsNaN(v) || v < 0.1 || v > 50 {
				catalogError(w, 400, "长宽高须在 0.1 至 50 米之间")
				return
			}
			*dst = v
		}
	case "glb":
		files := r.MultipartForm.File["file"]
		if len(files) != 1 || len(r.MultipartForm.File) != 1 {
			catalogError(w, 400, "请选择一个 GLB 文件")
			return
		}
		if files[0].Size > maxBuildModelBytes {
			catalogError(w, 413, "GLB 文件上限为 8 MiB")
			return
		}
		file, err := files[0].Open()
		if err != nil {
			catalogError(w, 400, "文件读取失败")
			return
		}
		defer file.Close()
		data, err = io.ReadAll(file)
		if err != nil {
			catalogError(w, 400, "文件读取失败")
			return
		}
		dims, err := validateBuildGLB(data)
		if err != nil {
			catalogError(w, 400, err.Error())
			return
		}
		item.Width, item.Height, item.Length = dims[0], dims[1], dims[2]
	default:
		catalogError(w, 400, "模型类型无效")
		return
	}
	id := make([]byte, 16)
	rand.Read(id)
	item.ID = hex.EncodeToString(id)
	err := c.save(r.Context(), owner, item, data)
	if errors.Is(err, errCatalogOwnerQuota) || errors.Is(err, errCatalogFull) {
		catalogError(w, 429, err.Error())
		return
	}
	if err != nil {
		catalogDBError(w, err)
		return
	}
	w.WriteHeader(201)
	json.NewEncoder(w).Encode(item)
}

var (
	errCatalogOwnerQuota = errors.New("每个访客可保存 100 个模型，上传文件合计上限为 64 MiB")
	errCatalogFull       = errors.New("模型库已满，暂时无法保存新模型")
)

func (c buildModelCatalog) save(ctx context.Context, owner []byte, item buildModel, data []byte) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize the quota check with inserts across all API replicas. octet_length
	// reads Postgres' stored bytea length without fetching the full file.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(1869970505, 0)`); err != nil {
		return err
	}
	var total, own, used, ownBytes int64
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE owner_hash=$1),
        COALESCE(SUM(octet_length(file)),0),COALESCE(SUM(octet_length(file)) FILTER (WHERE owner_hash=$1),0)
        FROM world_build_models`, owner).Scan(&total, &own, &used, &ownBytes)
	if err != nil {
		return err
	}
	if own >= 100 || ownBytes+int64(len(data)) > 64<<20 {
		return errCatalogOwnerQuota
	}
	if total >= 10000 || used+int64(len(data)) > 4<<30 {
		return errCatalogFull
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO world_build_models (id,owner_hash,name,kind,width,length,height,file)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, item.ID, owner, item.Name, item.Kind, item.Width, item.Length, item.Height, data)
	if err != nil {
		return err
	}
	return tx.Commit()
}
