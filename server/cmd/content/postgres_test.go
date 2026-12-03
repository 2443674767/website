package main

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func testContentStore(t *testing.T) *blogStore {
	t.Helper()
	raw := os.Getenv("CONTENT_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("set CONTENT_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	root, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	schema := "content_test_" + bson.NewObjectID().Hex()
	if _, err := root.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
		root.Close()
	})
	dsn, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	params := dsn.Query()
	params.Set("search_path", schema)
	dsn.RawQuery = params.Encode()
	store, err := openContent(context.Background(), dsn.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.db.Close() })
	return store
}
