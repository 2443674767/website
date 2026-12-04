package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMapVisitOwnerLeaseAndPrivateFallback(t *testing.T) {
	db := chatTestDB(t)
	ctx := context.Background()
	if err := importRelease(ctx, db, profile{}, manifest{Version: "map-visit-test", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "test", modelResolver{}, nil)
	staleAccount := false
	call := func(method, path, body string, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://example.com"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		r.Header.Set("Origin", "https://example.com")
		if staleAccount {
			r.Header.Set("X-Map-Account", "previous-account")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s returned %d (want %d): %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	const directory = "/api/world/maps"
	const parking = "/api/world/map-visit"
	owner, _, guest := testMapAccounts(t)
	var mine struct{ ID string }
	if err := json.Unmarshal(call("POST", directory+"/mine", "{}", owner, 200).Body.Bytes(), &mine); err != nil || mine.ID == "" {
		t.Fatal(err, mine)
	}
	pose := func(id, x, seq, lease string) string {
		return `{"mapId":"` + id + `","position":[` + x + `,4,1],"quaternion":[0,0,0,1],"seq":` + seq + `,"lease":"` + lease + `"}`
	}
	start := func(id string, who *http.Cookie) string {
		t.Helper()
		var resp struct{ Lease string }
		if err := json.Unmarshal(call("PUT", parking, pose(id, "1", "0", ""), who, 200).Body.Bytes(), &resp); err != nil || resp.Lease == "" {
			t.Fatal(err, resp)
		}
		return resp.Lease
	}
	call("PUT", parking, pose(mine.ID, "1", "0", ""), guest, 404)
	call("PUT", parking, pose("default", "5000", "0", ""), owner, 400)
	call("PATCH", directory+"/"+mine.ID, `{"public":true}`, owner, 200)
	staleAccount = true
	call("PUT", parking, pose("default", "1", "0", ""), guest, 409)
	staleAccount = false
	old := start("default", guest)
	lease := start(mine.ID, guest)
	call("PUT", parking, pose(mine.ID, "7", "2", lease), guest, 200)
	call("PUT", parking, pose(mine.ID, "4", "1", lease), guest, 409)
	call("PUT", parking, pose("default", "9", "3", old), guest, 409)
	get := func(who *http.Cookie) *mapVisit {
		t.Helper()
		var result struct{ Visit *mapVisit }
		if err := json.Unmarshal(call("GET", directory, "", who, 200).Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Visit
	}
	if visit := get(guest); visit == nil || visit.MapID != mine.ID || visit.Position[0] != 7 {
		t.Fatal(visit)
	}
	if visit := get(owner); visit != nil {
		t.Fatal(visit)
	}
	call("PATCH", directory+"/"+mine.ID, `{"public":false}`, owner, 200)
	if visit := get(guest); visit != nil {
		t.Fatal(visit)
	}
	call("PUT", parking, pose(mine.ID, "8", "3", lease), guest, 404)
}
