package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestBuildModelStorageMigration(t *testing.T) {
	db := chatTestDB(t)
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("test_build_models_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	// The pre-500 MB schema, including the original unnamed constraints.
	_, err := db.Exec(`CREATE TABLE world_build_models (
		id text PRIMARY KEY, owner_hash bytea NOT NULL, name text NOT NULL,
		kind text NOT NULL CHECK (kind IN ('ramp','box','cylinder','glb')),
		width double precision NOT NULL, length double precision NOT NULL, height double precision NOT NULL,
		public boolean NOT NULL DEFAULT false, file bytea, created_at timestamptz NOT NULL DEFAULT now(),
		CHECK ((kind='glb')=(file IS NOT NULL)), CHECK (octet_length(file)<=8388608)
	)`)
	if err != nil {
		t.Fatal(err)
	}
	oldFile := catalogGLB(t, false, nil)
	if _, err := db.Exec(`INSERT INTO world_build_models (id,owner_hash,name,kind,width,length,height,public,file)
		VALUES ('old','x','old','glb',1,1,1,true,$1)`, oldFile); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(buildModelDDL); err != nil {
			t.Fatal(err)
		}
	}
	var oldSize int
	if err := db.QueryRow("SELECT COALESCE(file_size,octet_length(file)) FROM world_build_models WHERE id='old'").Scan(&oldSize); err != nil || oldSize != len(oldFile) {
		t.Fatalf("legacy size = %d, %v", oldSize, err)
	}
	w := httptest.NewRecorder()
	routes(db, "test", modelResolver{}, nil).ServeHTTP(w, httptest.NewRequest("GET", catalogPath+"/old/file", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), oldFile) {
		t.Fatalf("legacy download = %d (%d bytes)", w.Code, w.Body.Len())
	}

	catalog := buildModelCatalog{db: db}
	item := buildModel{ID: "interrupted", Kind: "glb", Width: 1, Length: 1, Height: 1}
	// Fail after the first successful chunk; neither the parent nor its chunks
	// may count against the owner or be visible to another connection.
	err = catalog.save(context.Background(), []byte("x"), item, bytes.NewReader(make([]byte, 1<<20)), 9<<20)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("short input = %v", err)
	}
	var models, chunks int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM world_build_models WHERE id='interrupted'),
		(SELECT count(*) FROM world_build_model_chunks WHERE model_id='interrupted')`).Scan(&models, &chunks); err != nil || models != 0 || chunks != 0 {
		t.Fatalf("interrupted upload left %d models and %d chunks: %v", models, chunks, err)
	}

	// Seed only the size metadata for already committed large files.
	_, err = db.Exec(`INSERT INTO world_build_models (id,owner_hash,name,kind,width,length,height,file_size)
		VALUES ('first','x','large','glb',1,1,1,500000000),('second','x','large','glb',1,1,1,$1)`, 500000000-2*len(oldFile))
	if err != nil {
		t.Fatal(err)
	}
	item.ID = "exact-owner-quota"
	if err := catalog.save(context.Background(), []byte("x"), item, bytes.NewReader(oldFile), int64(len(oldFile))); err != nil {
		t.Fatalf("exactly 1 GB = %v", err)
	}
	item.ID = "over-owner-quota"
	if err := catalog.save(context.Background(), []byte("x"), item, bytes.NewReader(oldFile), int64(len(oldFile))); !errors.Is(err, errCatalogOwnerQuota) {
		t.Fatalf("over 1 GB = %v", err)
	}
	_, err = db.Exec(`INSERT INTO world_build_models (id,owner_hash,name,kind,width,length,height,file_size)
		SELECT 'occupied-'||i, 'y','large','glb',1,1,1,CASE WHEN i=7 THEN 294967296 ELSE 500000000 END FROM generate_series(1,7) i`)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.save(context.Background(), []byte("z"), item, bytes.NewReader(oldFile), int64(len(oldFile))); !errors.Is(err, errCatalogFull) {
		t.Fatalf("over 4 GiB = %v", err)
	}

}

// Stream the GLB padding to exercise the production byte limits without a 500 MB test buffer.
type buildPadding struct{}

func (buildPadding) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestBuildModelLargeFileRoundTrip(t *testing.T) {
	db := chatTestDB(t)
	if err := importRelease(context.Background(), db, profile{}, manifest{Version: "catalog-test", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	size := 9 << 20
	if os.Getenv("TEST_WORLD_LARGE_GLB") == "1" {
		size = 500_000_000
	}
	server := httptest.NewUnstartedServer(routes(db, "test", modelResolver{}, nil))
	// The transfer endpoints extend the ordinary API deadlines.
	server.Config.ReadHeaderTimeout = 5 * time.Second
	server.Config.ReadTimeout = 100 * time.Millisecond
	server.Config.WriteTimeout = 100 * time.Millisecond
	server.Start()
	defer server.Close()
	var envelope bytes.Buffer
	m := multipart.NewWriter(&envelope)
	_ = m.WriteField("kind", "glb")
	_ = m.WriteField("name", "large")
	if _, err := m.CreateFormFile("file", "large.glb"); err != nil {
		t.Fatal(err)
	}
	split := envelope.Len()
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	owner := &http.Cookie{Name: modelOwnerCookie, Value: strings.Repeat("23", 32)}
	upload := func(file io.Reader, fileSize int64) *http.Response {
		t.Helper()
		body := io.MultiReader(bytes.NewReader(envelope.Bytes()[:split]), file, bytes.NewReader(envelope.Bytes()[split:]))
		req, err := http.NewRequest("POST", server.URL+catalogPath, body)
		if err != nil {
			t.Fatal(err)
		}
		req.ContentLength = fileSize + int64(envelope.Len())
		req.Header.Set("Content-Type", m.FormDataContentType())
		req.AddCookie(owner)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if size == 500_000_000 {
		// The form still fits the envelope allowance; the file itself is too big.
		oversize := upload(io.LimitReader(buildPadding{}, 500_000_001), 500_000_001)
		oversize.Body.Close()
		if oversize.StatusCode != http.StatusRequestEntityTooLarge {
			t.Fatalf("500,000,001 bytes = %d", oversize.StatusCode)
		}
	}
	expected := sha256.New()
	header := paddedBuildGLBHeader(t, size)
	file := io.MultiReader(bytes.NewReader(header), io.LimitReader(buildPadding{}, int64(size-len(header)-1)), strings.NewReader("z"))
	resp := upload(io.TeeReader(file, expected), int64(size))
	defer resp.Body.Close()
	if resp.StatusCode != 201 {
		detail, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload (%d bytes) = %d %s", size, resp.StatusCode, detail)
	}
	var item buildModel
	if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM world_build_models WHERE id=$1", item.ID) })
	path := server.URL + catalogPath + "/" + item.ID + "/file"
	private, err := http.Get(path)
	if err != nil {
		t.Fatal(err)
	}
	private.Body.Close()
	if private.StatusCode != 404 {
		t.Fatalf("private file = %d for stranger", private.StatusCode)
	}
	req, err := http.NewRequest("GET", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(owner)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, resp.Body)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Length") != strconv.Itoa(size) || n != int64(size) || !bytes.Equal(hash.Sum(nil), expected.Sum(nil)) {
		t.Fatalf("owner download = %d (%d bytes, %v)", resp.StatusCode, n, err)
	}
}
