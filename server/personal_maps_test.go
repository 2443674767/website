package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPersonalMapPublishingAndLayouts(t *testing.T) {
	db := chatTestDB(t)
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("test_personal_maps_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE SCHEMA " + schema + "; SET search_path TO " + schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE") })
	if err := importRelease(context.Background(), db, profile{}, manifest{Version: "maps", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "maps", modelResolver{}, nil)
	call := func(req *http.Request, user *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		if user != nil {
			req.AddCookie(user)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s = %d, want %d: %s", req.Method, req.URL, w.Code, want, w.Body.String())
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("cacheable %s %s", req.Method, req.URL)
		}
		return w
	}
	const maps = "/api/world/maps"
	request := func(method, path, body string, user *http.Cookie, status int) string {
		t.Helper()
		return call(httptest.NewRequest(method, path, strings.NewReader(body)), user, status).Body.String()
	}
	directory := call(httptest.NewRequest("GET", maps, nil), nil, 200)
	if !strings.Contains(directory.Body.String(), `"mine":null`) || !strings.Contains(directory.Body.String(), `"maps":[]`) || !strings.Contains(directory.Body.String(), `"visit":null`) {
		t.Fatal(directory.Body.String())
	}
	alice := directory.Result().Cookies()[0]
	bob := call(httptest.NewRequest("GET", maps, nil), nil, 200).Result().Cookies()[0]
	if alice.Value == bob.Value || alice.Name != modelOwnerCookie {
		t.Fatal("expected separate persistent owners")
	}
	create := func(user *http.Cookie) string {
		t.Helper()
		var m struct {
			ID            string
			Public, Owned bool
			Revision      int
		}
		if err := json.Unmarshal([]byte(request("POST", maps+"/mine", "", user, 200)), &m); err != nil || m.ID == "" || m.Public || !m.Owned || m.Revision != 0 {
			t.Fatalf("created map = %+v, %v", m, err)
		}
		return m.ID
	}
	request("POST", maps+"/mine", "", nil, 428)
	id := create(alice)
	bobID := create(bob)
	if id != create(alice) || id == bobID {
		t.Fatal("map uniqueness")
	}
	path := maps + "/" + id
	if strings.Contains(request("GET", maps, "", bob, 200), id) {
		t.Fatal("private map listed")
	}
	request("GET", path, "", bob, 404)
	request("PATCH", path, `{"public":true}`, bob, 404)
	request("PUT", path+"/layout", `{"revision":0,"items":[]}`, bob, 404)
	glb := catalogGLB(t, false, nil)
	addModel := func(user *http.Cookie) string {
		t.Helper()
		var m buildModel
		resp := call(catalogForm(t, "glb", "1", glb), user, 201)
		if err := json.Unmarshal(resp.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	model := addModel(alice)
	foreignModel := addModel(bob)
	absentModel := addModel(alice)
	item := func(id, model string) string {
		return fmt.Sprintf(`{"id":%q,"modelId":%q,"name":"模型","position":[1,2,3],"rotation":[0,0,0],"scale":[1,1,1],"fixed":true}`, id, model)
	}
	a := item("a", model)
	b := item("b", foreignModel)
	put := func(revision int, items string, want int) string {
		t.Helper()
		return request("PUT", path+"/layout", fmt.Sprintf(`{"revision":%d,"items":[%s]}`, revision, items), alice, want)
	}
	for _, bad := range []string{a + "," + a, strings.Replace(a, "[1,2,3]", "[1,2]", 1), strings.Replace(a, "[1,1,1]", "[0,1,1]", 1), strings.Replace(a, "true", "null", 1), strings.Replace(a, "[1,2,3]", "[null,2,3]", 1)} {
		put(0, bad, 400)
	}
	put(0, b, 403)
	request("PATCH", catalogPath+"/"+foreignModel, `{"public":true}`, bob, 200)
	if !strings.Contains(put(0, a+","+b, 200), `"revision":1`) {
		t.Fatal("missing layout revision")
	}
	put(0, "", 409)
	if !strings.Contains(request("GET", path, "", alice, 200), model) {
		t.Fatal("stale write overwrote layout")
	}
	request("PATCH", path, `{"public":true,"name":"林间小屋"}`, alice, 200)
	if !strings.Contains(request("GET", maps, "", bob, 200), "林间小屋") {
		t.Fatal("published map missing")
	}
	if !strings.Contains(request("GET", path, "", bob, 200), foreignModel) {
		t.Fatal("public model missing")
	}
	scope := "?map_id=" + id
	for _, suffix := range []string{"", "/file"} {
		request("GET", catalogPath+"/"+model+suffix, "", bob, 404)
		request("GET", catalogPath+"/"+absentModel+suffix+scope, "", bob, 404)
		request("GET", catalogPath+"/"+model+suffix+"?map_id="+bobID, "", bob, 404)
		scoped := request("GET", catalogPath+"/"+model+suffix+scope, "", bob, 200)
		if suffix == "/file" && !bytes.Equal([]byte(scoped), glb) {
			t.Fatal("scoped GLB differs")
		}
	}
	if strings.Contains(request("GET", catalogPath+scope, "", bob, 200), model) {
		t.Fatal("scoped model listed in catalog")
	}
	request("PUT", maps+"/"+bobID+"/layout", `{"revision":0,"items":[`+a+`]}`, bob, 403)
	request("PATCH", catalogPath+"/"+foreignModel, `{"public":false}`, bob, 200)
	for _, suffix := range []string{"", "/file"} {
		request("GET", catalogPath+"/"+foreignModel+suffix+scope, "", nil, 404)
	}
	if strings.Contains(request("GET", path, "", nil, 200), foreignModel) {
		t.Fatal("revoked third-party model disclosed")
	}
	put(1, b+","+a, 200)
	put(2, b+","+a+","+item("c", foreignModel), 403)
	put(2, "", 200)
	request("GET", catalogPath+"/"+model+"/file"+scope, "", bob, 404)
	put(3, a, 200)
	request("PATCH", path, `{"public":false}`, alice, 200)
	request("GET", path, "", bob, 404)
	for _, suffix := range []string{"", "/file"} {
		request("GET", catalogPath+"/"+model+suffix+scope, "", bob, 404)
	}
}
