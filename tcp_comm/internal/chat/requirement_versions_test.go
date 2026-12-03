package chat

import (
	"net/http/httptest"
	"reflect"
	"strconv"
	"testing"
)

func TestShelfReleaseDirectoryAndFilteredPagination(t *testing.T) {
	app, pg := postgresInbox(t, "worker")
	_, err := pg.db.Exec(`INSERT INTO ai_requirements(archive_key,title,state,result,release_version) VALUES
      ('old','旧需求','finished','已发布','0.0.9'),
      ('one','第一项','finished','已发布','0.0.10'),
      ('two','第二项','finished','已发布','0.0.10')`)
	if err != nil {
		t.Fatal(err)
	}
	type page struct {
		Items []struct {
			ID             int64
			Title, Version string
		}
		Versions []string
		Next     int64
	}
	get := func(query string) page {
		t.Helper()
		w := httptest.NewRecorder()
		app.ServeHTTP(w, httptest.NewRequest("GET", "/api/requirements?"+query, nil))
		return inboxResponse[page](t, w, 200)
	}
	first := get("version=0.0.10&limit=1")
	if len(first.Items) != 1 || first.Items[0].Title != "第二项" || first.Items[0].Version != "0.0.10" || first.Next != first.Items[0].ID || !reflect.DeepEqual(first.Versions, []string{"0.0.10", "0.0.9"}) {
		t.Fatal(first)
	}
	if next := get("version=0.0.10&limit=1&before=" + strconv.FormatInt(first.Next, 10)); len(next.Items) != 1 || next.Items[0].Title != "第一项" || next.Next != 0 {
		t.Fatal(next)
	}
	if old := get("version=0.0.9"); len(old.Items) != 1 || old.Items[0].Title != "旧需求" {
		t.Fatal(old)
	}
	if active := get("state=active"); len(active.Items) != 0 || len(active.Versions) != 2 {
		t.Fatal(active)
	}
}
