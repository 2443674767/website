package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDefaultMapCopiesPublicSnapshotAndKeepsModelAccess(t *testing.T) {
	db := chatTestDB(t)
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("test_default_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	if err := importRelease(t.Context(), db, profile{}, manifest{Version: "default", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "default", modelResolver{}, nil)
	t.Setenv("AI_CONTROL_TOKEN", "test-control")
	call := func(method, path, body string, admin bool, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-Site-Admin", "owner")
		if admin {
			r.Header.Set("Authorization", "Bearer test-control")
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	const publicPath = "/api/world/maps/default"
	const control = "/internal/ai/default-map/"
	type result struct {
		ID               string
		Revision         int
		Generation       int
		Items            []struct{ ModelID string }
		NativeTransforms []nativeTransform
		ChangedNativeIDs []string
	}
	decode := func(data []byte) result {
		t.Helper()
		var v result
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	first := decode(call("GET", publicPath, "", false, 200))
	if first.ID != "default" || first.Revision != 0 || first.Items == nil || nativeAxis(t, first.NativeTransforms, "arcade-building-1", 0) != -6.5 || first.ChangedNativeIDs == nil || len(first.ChangedNativeIDs) != 0 {
		t.Fatal(first)
	}
	const mapID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const modelID = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const deniedID = "cccccccccccccccccccccccccccccccc"
	const item = `{"id":"original","modelId":"` + modelID + `","position":[1,2,3],"rotation":[0,0,0],"scale":[1,1,1],"fixed":true}`
	const native = `[{"id":"shelf","position":[4,5,6],"rotation":[0,0,0],"scale":[1,1,1]}]`
	glb := catalogGLB(t, false, nil)
	if _, err := db.Exec(`INSERT INTO world_build_models(id,owner_hash,name,kind,width,length,height,file) VALUES ($1,'a','模型','glb',1,1,1,$3),($2,'b','其他','glb',1,1,1,$3)`, modelID, deniedID, glb); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO personal_world_maps(id,owner_hash,items,native_transforms) VALUES ($1,'a',$2::jsonb,$3::jsonb)`, mapID, "["+item+","+strings.ReplaceAll(strings.ReplaceAll(item, modelID, deniedID), "original", "denied")+"]", native); err != nil {
		t.Fatal(err)
	}
	copyBody := `{"mapId":"` + mapID + `","revision":0}`
	call("POST", control+"copy", copyBody, false, 403)
	call("POST", control+"copy", copyBody, true, 404)
	if _, err := db.Exec("UPDATE personal_world_maps SET public=true"); err != nil {
		t.Fatal(err)
	}
	c := decode(call("POST", control+"copy", copyBody, true, 200))
	if c.Generation != 1 || c.Revision != 1 || len(c.Items) != 1 || c.Items[0].ModelID != modelID || nativeAxis(t, c.NativeTransforms, "shelf", 1) != 5 || len(c.ChangedNativeIDs) != 1 || c.ChangedNativeIDs[0] != "shelf" {
		t.Fatal(c)
	}
	const siteID = "ccccddddccccddddccccddddccccdddd"
	const publishBody = `{"id":"` + siteID + `","mapId":"default","name":"林间试驾场"}`
	call("POST", control+"publish", publishBody, false, 403)
	for i := 0; i < 2; i++ {
		call("POST", control+"publish", publishBody, true, 200)
	}
	var directory struct{ SiteMaps []personalMapSummary }
	if err := json.Unmarshal(call("GET", "/api/world/maps", "", false, 200), &directory); err != nil {
		t.Fatal(err)
	}
	if len(directory.SiteMaps) != 2 {
		t.Fatalf("expected flight and copied map: %+v", directory.SiteMaps)
	}
	kinds := map[string]bool{}
	for _, m := range directory.SiteMaps {
		if !m.Public || m.Owned || !m.SiteMap {
			t.Fatal(m)
		}
		kinds[m.SceneKind] = true
	}
	if !kinds["drive"] || !kinds["flight"] {
		t.Fatal(kinds)
	}
	if b := call("GET", "/api/world/build-models/"+modelID+"/file?map_id="+siteID, "", false, 200); !bytes.Equal(b, glb) {
		t.Fatal("different published model")
	}
	call("GET", "/api/world/build-models/"+deniedID+"/file?map_id="+siteID, "", false, 404)
	call("POST", control+"copy", copyBody, true, 409)
	if _, err := db.Exec("UPDATE personal_world_maps SET public=false, items='[]', native_transforms='[]'"); err != nil {
		t.Fatal(err)
	}
	if d := decode(call("GET", publicPath, "", false, 200)); len(d.Items) != 1 || nativeAxis(t, d.NativeTransforms, "shelf", 1) != 5 {
		t.Fatal(d)
	}
	modelPath := "/api/world/build-models/" + modelID
	call("GET", modelPath+"/file?map_id="+mapID, "", false, 404)
	if b := call("GET", modelPath+"/file?map_id=default", "", false, 200); !bytes.Equal(b, glb) {
		t.Fatal("different default file")
	}
	call("GET", "/api/world/build-models/"+deniedID+"/file?map_id=default", "", false, 404)
	edit := `{"revision":1,"items":[` + item + `],"nativeTransforms":` + native + `}`
	call("PUT", control+"layout", edit, false, 403)
	call("PUT", control+"layout", strings.Replace(edit, modelID, deniedID, 1), true, 403)
	call("PUT", control+"layout", strings.Replace(edit, "[4,5,6]", "[null,5,6]", 1), true, 400)
	d := decode(call("PUT", control+"layout", strings.Replace(edit, "[4,5,6]", "[7,8,9]", 1), true, 200))
	if d.Generation != 1 || d.Revision != 2 || nativeAxis(t, d.NativeTransforms, "shelf", 1) != 8 {
		t.Fatal(d)
	}
	call("PUT", control+"layout", edit, true, 409)
	call("PUT", control+"layout", `{"revision":2,"items":[],"nativeTransforms":[]}`, true, 200)
	call("GET", modelPath+"/file?map_id=default", "", false, 404)
}

func TestPersonalMapRetainsNativeOverridesForOlderEditors(t *testing.T) {
	alice, _, _ := testMapAccounts(t)
	db := chatTestDB(t)
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("test_native_layout_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	if err := importRelease(t.Context(), db, profile{}, manifest{Version: "native", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "native", modelResolver{}, nil)
	call := func(method, path, body string) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.AddCookie(alice)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %s = %d: %s", method, path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	var m personalMapSummary
	if err := json.Unmarshal(call("POST", "/api/world/maps/mine", ""), &m); err != nil || m.ID == "" {
		t.Fatal("missing map", err)
	}
	path := "/api/world/maps/" + m.ID
	call("PUT", path+"/layout", `{"revision":0,"items":[],"nativeTransforms":[{"id":"tree","position":[-2,3,4],"rotation":[0,0,0],"scale":[1,1,1]}]}`)
	call("PUT", path+"/layout", `{"revision":1,"items":[]}`)
	var d struct {
		Revision         int
		NativeTransforms []nativeTransform
		ChangedNativeIDs []string
	}
	if err := json.Unmarshal(call("GET", path, ""), &d); err != nil || d.Revision != 2 || nativeAxis(t, d.NativeTransforms, "tree", 0) != -2 || len(d.ChangedNativeIDs) != 1 || d.ChangedNativeIDs[0] != "tree" {
		t.Fatal("lost original model position", d, err)
	}
}

func TestNativeSeedPreservesUntouchedModelsAndHistoricalOverrides(t *testing.T) {
	var base, overrides []nativeTransform
	for body, target := range map[string]*[]nativeTransform{
		`[{"id":"shelf","position":[1,2,3]},{"id":"oak","position":[3,4,5]}]`:    &base,
		`[{"id":"shelf","position":[4,5,6]},{"id":"legacy","position":[7,8,9]}]`: &overrides,
	} {
		if err := json.Unmarshal([]byte(body), target); err != nil {
			t.Fatal(err)
		}
	}
	result := mergeNativeTransforms(base, overrides)
	if len(result) != 3 || result[0].ID != "shelf" || *result[0].Position[0] != 4 || result[1].ID != "oak" || *result[1].Position[0] != 3 || result[2].ID != "legacy" || *result[2].Position[0] != 7 {
		t.Fatal(result)
	}
	if *base[0].Position[0] != 1 {
		t.Fatal("factory layout modified")
	}
}

func nativeAxis(t *testing.T, items []nativeTransform, id string, axis int) float64 {
	t.Helper()
	for _, item := range items {
		if item.ID == id && len(item.Position) == 3 && item.Position[axis] != nil {
			return *item.Position[axis]
		}
	}
	t.Fatalf("missing position for %s", id)
	return 0
}
