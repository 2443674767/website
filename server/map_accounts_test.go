package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuestsCannotChangeMapAssets(t *testing.T) {
	api := routes(nil, "test", modelResolver{}, nil)
	for _, op := range []struct{ method, path string }{{"POST", "maps/mine"}, {"PATCH", "maps/invalid"}, {"PUT", "maps/invalid/layout"}, {"PUT", "map-visit"}, {"POST", "build-models"}, {"PATCH", "build-models/invalid"}, {"POST", "maps/claim"}} {
		req := httptest.NewRequest(op.method, "/api/world/"+op.path, nil)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("%s %s = %d", op.method, op.path, w.Code)
		}
	}
}

// Two different chat sessions may resolve to the same durable account.
func testMapAccounts(t *testing.T) (alice, otherAlice, bob *http.Cookie) {
	t.Helper()
	sessions := map[string]string{}
	newCookie := func(account string) *http.Cookie {
		var token [24]byte
		rand.Read(token[:])
		value := hex.EncodeToString(token[:])
		sessions[value] = account
		return &http.Cookie{Name: "hub_map_session", Value: value}
	}
	var a, b [24]byte
	rand.Read(a[:])
	rand.Read(b[:])
	alice = newCookie(hex.EncodeToString(a[:]))
	otherAlice = newCookie(hex.EncodeToString(a[:]))
	bob = newCookie(hex.EncodeToString(b[:]))
	chat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := r.Cookie("lan_chat_session")
		if err != nil || sessions[token.Value] == "" {
			w.WriteHeader(401)
			return
		}
		if len(r.Cookies()) != 1 || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credential forwarded to account service")
		}
		json.NewEncoder(w).Encode(map[string]string{"account_id": sessions[token.Value], "username": "车友"})
	}))
	t.Cleanup(chat.Close)
	t.Setenv("MAP_ACCOUNT_URL", chat.URL)
	return
}

func TestOldCookieCannotWriteModel(t *testing.T) {
	req := httptest.NewRequest("PATCH", catalogPath+"/missing", strings.NewReader("{}"))
	req.AddCookie(&http.Cookie{Name: modelOwnerCookie, Value: strings.Repeat("ab", 32)})
	w := httptest.NewRecorder()
	routes(nil, "test", modelResolver{}, nil).ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("old cookie granted mutation access: %d", w.Code)
	}
}

func TestClaimPreservesAccountAndLegacyAssets(t *testing.T) {
	db := chatTestDB(t)
	if err := importRelease(t.Context(), db, profile{}, manifest{Version: "test-map-claims", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	alice, otherAlice, bob := testMapAccounts(t)
	api := routes(db, "test", modelResolver{}, nil)
	call := func(method, path, body string, status int, cookies ...*http.Cookie) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/world/"+path, strings.NewReader(body))
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w.Body.String()
	}
	for _, existing := range []bool{true, false} {
		who, device, other := alice, otherAlice, bob
		if !existing {
			who, device, other = bob, bob, alice
		}
		var key [32]byte
		rand.Read(key[:])
		oldMap := hex.EncodeToString(key[:16])
		oldModel := hex.EncodeToString(key[16:])
		old := &http.Cookie{Name: modelOwnerCookie, Value: hex.EncodeToString(key[:])}
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(old)
		legacy := legacyMapOwner(r)
		seed := func(query string, args ...any) {
			t.Helper()
			if _, err := db.Exec(query, args...); err != nil {
				t.Fatal(err)
			}
		}
		seed("INSERT INTO personal_world_maps(id,owner_hash,name,revision) VALUES($1,$2,'旧图',4)", oldMap, legacy)
		seed("INSERT INTO world_build_models(id,owner_hash,name,kind,width,length,height) VALUES($1,$2,'旧模型','box',1,1,1)", oldModel, legacy)
		seed("INSERT INTO personal_map_visits VALUES($1,$2,'[9,4,0]','[0,0,0,1]',gen_random_uuid(),1)", legacy, oldMap)
		var primary personalMapSummary
		checkpointX := 9.0
		if existing {
			if err := json.Unmarshal([]byte(call("POST", "maps/mine", "", 200, who)), &primary); err != nil {
				t.Fatal(err)
			}
			call("PUT", "map-visit", `{"mapId":"default","position":[3,4,0],"quaternion":[0,0,0,1],"lease":"","seq":0}`, 200, who)
			checkpointX = 3
		} else {
			primary.ID = oldMap
		}
		call("GET", "maps/"+oldMap, "", 404, old)
		call("GET", "build-models/"+oldModel, "", 404, old)
		before := call("GET", "maps", "", 200, who, old)
		var beforeList struct {
			Legacy    *mapLegacySummary
			OwnedMaps []personalMapSummary
		}
		json.Unmarshal([]byte(before), &beforeList)
		if beforeList.Legacy == nil || !beforeList.Legacy.Map || !beforeList.Legacy.Visit || beforeList.Legacy.Models != 1 {
			t.Fatal(before)
		}
		for _, m := range beforeList.OwnedMaps {
			if m.ID == oldMap {
				t.Fatal("implicit claim")
			}
		}
		call("POST", "maps/claim", "", 401, old)
		call("POST", "maps/claim", "", 400, who)
		for i := 0; i < 2; i++ {
			var claimed struct {
				MapID string `json:"mapId"`
			}
			json.Unmarshal([]byte(call("POST", "maps/claim", "", 200, who, old)), &claimed)
			if claimed.MapID != oldMap {
				t.Fatalf("claim returned %q", claimed.MapID)
			}
		}
		call("POST", "maps/claim", "", 409, other, old)
		var directory struct {
			Mine      personalMapSummary
			Visit     mapVisit
			Legacy    *mapLegacySummary
			OwnedMaps []personalMapSummary
		}
		body := call("GET", "maps", "", 200, device, old)
		json.Unmarshal([]byte(body), &directory)
		if directory.Legacy != nil || directory.Mine.ID != primary.ID || len(directory.Visit.Position) != 3 || directory.Visit.Position[0] != checkpointX {
			t.Fatal(body)
		}
		found := false
		for _, m := range directory.OwnedMaps {
			if m.ID == oldMap && m.Owned && m.Revision == 4 {
				found = true
			}
		}
		if !found {
			t.Fatal(body)
		}
		call("PATCH", "maps/"+oldMap, `{"name":"已认领"}`, 200, device)
		call("GET", "maps/"+oldMap, "", 404, other)
		call("GET", "build-models/"+oldModel, "", 200, device)
		call("GET", "build-models/"+oldModel, "", 404, other)
		call("PUT", "maps/"+oldMap+"/layout", `{"revision":4,"items":[{"id":"box","modelId":"`+oldModel+`","position":[0,0,0],"rotation":[0,0,0],"scale":[1,1,1],"fixed":true}]}`, 200, device)
		call("PATCH", "maps/"+oldMap, `{"public":true}`, 200, device)
		if !strings.Contains(call("GET", "maps/"+oldMap, "", 200), oldModel) {
			t.Fatal("claimed public map lost placed private model")
		}
		call("GET", "build-models/"+oldModel+"?map_id="+oldMap, "", 200)
		r.AddCookie(who)
		account, err := resolveMapAccount(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			db.Exec("DELETE FROM world_build_models WHERE id=$1", oldModel)
			db.Exec("DELETE FROM personal_world_maps WHERE id=$1 OR id=$2", oldMap, primary.ID)
			db.Exec("DELETE FROM personal_map_visits WHERE owner_hash IN ($1,$2)", legacy, account.owner())
			db.Exec("DELETE FROM personal_map_claims WHERE legacy_owner=$1", legacy)
		})
	}
}
