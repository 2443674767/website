package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const catalogPath = "/api/world/build-models"

func catalogForm(t *testing.T, kind, dim string, file []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range map[string]string{"name": "模型测试", "kind": kind} {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if kind != "glb" {
		for _, k := range []string{"width", "length", "height"} {
			if err := w.WriteField(k, dim); err != nil {
				t.Fatal(err)
			}
		}
	}
	if file != nil {
		p, err := w.CreateFormFile("file", "model.glb")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = p.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "https://example.com"+catalogPath, &body)
	r.Header.Set("Content-Type", w.FormDataContentType())
	return r
}

func catalogGLB(t *testing.T, indexed bool, edit func(map[string]any), tail ...[]byte) []byte {
	t.Helper()
	var doc map[string]any
	err := json.Unmarshal([]byte(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0,"scale":[2,1,1]}],"meshes":[{"primitives":[{"attributes":{"POSITION":0}}]}],"buffers":[{"byteLength":42}],"bufferViews":[{"buffer":0,"byteLength":36},{"buffer":0,"byteOffset":36,"byteLength":6}],"accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":3,"min":[0,0,0],"max":[2,3,4]},{"bufferView":1,"componentType":5123,"type":"SCALAR","count":3}]}`), &doc)
	if err != nil {
		t.Fatal(err)
	}
	if indexed {
		doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["indices"] = 1
	}
	if edit != nil {
		edit(doc)
	}
	header, _ := json.Marshal(doc)
	for len(header)%4 != 0 {
		header = append(header, ' ')
	}
	data := make([]byte, 44)
	for i, v := range []float32{0, 0, 0, 2, 0, 0, 0, 3, 4} {
		binary.LittleEndian.PutUint32(data[4*i:], math.Float32bits(v))
	}
	for i := 0; i < 3; i++ {
		binary.LittleEndian.PutUint16(data[36+2*i:], uint16(i))
	}
	for _, chunk := range tail {
		data = append(data, chunk...)
	}
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	var out bytes.Buffer
	out.WriteString("glTF")
	word := func(n int) { _ = binary.Write(&out, binary.LittleEndian, uint32(n)) }
	word(2)
	word(28 + len(header) + len(data))
	word(len(header))
	out.WriteString("JSON")
	out.Write(header)
	word(len(data))
	out.WriteString("BIN\x00")
	out.Write(data)
	return out.Bytes()
}

func TestBuildModelRejectsInvalidInput(t *testing.T) {
	api := routes(nil, "test", modelResolver{}, nil)
	cases := []*http.Request{catalogForm(t, "box", "NaN", nil), catalogForm(t, "ramp", "0", nil), catalogForm(t, "cylinder", "51", nil), catalogForm(t, "x", "1", nil), catalogForm(t, "glb", "", []byte("not a GLB"))}
	for _, edit := range []func(map[string]any){
		func(d map[string]any) {
			d["buffers"].([]any)[0].(map[string]any)["uri"] = "https://example.com/model.bin"
		},
		func(d map[string]any) { d["images"] = []any{map[string]any{"uri": "other.png"}} },
		func(d map[string]any) { d["animations"] = []any{map[string]any{}} },
		func(d map[string]any) { d["accessors"].([]any)[0].(map[string]any)["count"] = 99999999 },
		func(d map[string]any) { d["nodes"].([]any)[0].(map[string]any)["children"] = []int{0} },
		func(d map[string]any) {
			d["bufferViews"].([]any)[0].(map[string]any)["byteOffset"] = 9223372036854775807
		},
		func(d map[string]any) {
			d["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["extensions"] = map[string]any{"KHR_draco_mesh_compression": map[string]any{}}
		},
	} {
		cases = append(cases, catalogForm(t, "glb", "", catalogGLB(t, false, edit)))
	}
	for i, r := range cases {
		r.AddCookie(&http.Cookie{Name: modelOwnerCookie, Value: strings.Repeat("12", 32)})
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Errorf("case %d = %d %s", i, w.Code, w.Body.String())
		}
	}
	r := catalogForm(t, "glb", "", nil)
	r.ContentLength = 500_000_000 + (64 << 10) + 1
	r.AddCookie(&http.Cookie{Name: modelOwnerCookie, Value: strings.Repeat("12", 32)})
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 413 {
		t.Errorf("oversize = %d", w.Code)
	}
}

func TestBuildModelCatalogPrivacyAndPersistence(t *testing.T) {
	db := chatTestDB(t)
	if err := importRelease(context.Background(), db, profile{}, manifest{Version: "catalog-test", Assets: []asset{}}); err != nil {
		t.Fatal(err)
	}
	api := routes(db, "test", modelResolver{}, nil)
	call := func(r *http.Request, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", r.Method, r.URL.Path, w.Code, status, w.Body.String())
		}
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("cacheable private response")
		}
		return w
	}
	req := func(method, path, body string) *http.Request {
		return httptest.NewRequest(method, "https://example.com"+catalogPath+path, strings.NewReader(body))
	}
	first := call(req("GET", "", ""), nil, 200)
	cookies := first.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].MaxAge <= 0 || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("missing persistent secure owner cookie")
	}
	owner := cookies[0]
	call(catalogForm(t, "box", "1", nil), nil, 428)
	foreign := call(req("GET", "", ""), nil, 200).Result().Cookies()[0]
	for i, kind := range []string{"ramp", "box", "cylinder", "glb", "glb"} {
		var file []byte
		if kind == "glb" {
			file = catalogGLB(t, i%2 == 0, nil)
		}
		w := call(catalogForm(t, kind, "2.5", file), owner, 201)
		var m struct {
			ID, Name, Kind        string
			Public, Owned         bool
			Width, Length, Height float64
		}
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m.ID == "" || m.Kind != kind || m.Name != "模型测试" || m.Public || !m.Owned {
			t.Fatalf("metadata = %+v", m)
		}
		id := m.ID
		t.Cleanup(func() { _, _ = db.Exec("DELETE FROM world_build_models WHERE id=$1", id) })
		if kind != "glb" && (m.Width != 2.5 || m.Length != 2.5 || m.Height != 2.5) {
			t.Fatalf("dimensions = %+v", m)
		}
		if kind == "glb" && (m.Width != 4 || m.Height != 3 || m.Length != 4) {
			t.Fatalf("transformed dimensions = %+v", m)
		}
		path := "/" + id
		api = routes(db, "test", modelResolver{}, nil)
		call(req("GET", path, ""), owner, 200)
		call(req("GET", path, ""), foreign, 404)
		call(req("GET", path+"/file", ""), nil, 404)
		if strings.Contains(call(req("GET", "", ""), nil, 200).Body.String(), id) {
			t.Fatal("private item listed")
		}
		if !strings.Contains(call(req("GET", "", ""), owner, 200).Body.String(), id) {
			t.Fatal("owner item missing")
		}
		call(req("PATCH", path, `{"public":true}`), nil, 404)
		call(req("PATCH", path, `{}`), owner, 400)
		cross := req("PATCH", path, `{"public":true}`)
		cross.Header.Set("Origin", "https://elsewhere.example")
		call(cross, owner, 403)
		call(req("PATCH", path, `{"public":true}`), owner, 200)
		public := call(req("GET", path, ""), nil, 200)
		if !strings.Contains(public.Body.String(), `"owned":false`) {
			t.Fatal("foreign public model appears owned")
		}
		if !strings.Contains(call(req("GET", "", ""), nil, 200).Body.String(), id) {
			t.Fatal("public item missing")
		}
		call(req("PATCH", path, `{"public":false}`), nil, 404)
		if kind == "glb" {
			download := call(req("GET", path+"/file", ""), nil, 200)
			if download.Header().Get("Content-Type") != "model/gltf-binary" || !bytes.Equal(download.Body.Bytes(), file) {
				t.Fatal("incorrect GLB response")
			}
		} else {
			call(req("GET", path+"/file", ""), owner, 404)
		}
		call(req("PATCH", path, `{"public":false}`), owner, 200)
		call(req("GET", path, ""), foreign, 404)
		call(req("GET", path+"/file", ""), nil, 404)
	}

	secret, _ := hex.DecodeString(owner.Value)
	digest := sha256.Sum256(secret)
	_, err := db.Exec(`INSERT INTO world_build_models (id,owner_hash,name,kind,width,length,height)
        SELECT $2||g,$1,'quota','box',1,1,1 FROM generate_series(1,94) g`, digest[:], owner.Value)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("DELETE FROM world_build_models WHERE owner_hash=$1", digest[:]) })
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		r := catalogForm(t, "box", "1", nil)
		r.AddCookie(owner)
		go func() { w := httptest.NewRecorder(); api.ServeHTTP(w, r); codes <- w.Code }()
	}
	a, b := <-codes, <-codes
	if (a != 201 || b != 429) && (a != 429 || b != 201) {
		t.Fatalf("concurrent quota: %d,%d", a, b)
	}
}

func TestBuildGLBStorageAndMaterialChecks(t *testing.T) {
	cases := map[string]func(map[string]any){
		"noncanonical buffer offset": func(d map[string]any) {
			d["bufferViews"].([]any)[1].(map[string]any)["byteoffset"] = 36
			delete(d["bufferViews"].([]any)[1].(map[string]any), "byteOffset")
		},
		"missing buffer reference": func(d map[string]any) { delete(d["bufferViews"].([]any)[0].(map[string]any), "buffer") },
		"missing material texture": func(d map[string]any) {
			d["materials"] = []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 4}}}}
		},
		"invalid normal vector": func(d map[string]any) {
			attrs := d["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["attributes"].(map[string]any)
			attrs["NORMAL"] = 1
		},
		"disconnected cycle": func(d map[string]any) { d["nodes"] = append(d["nodes"].([]any), map[string]any{"children": []int{1}}) },
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := validateBuildGLB(catalogGLB(t, true, edit)); err == nil {
				t.Fatal("accepted invalid model")
			}
		})
	}
	data := catalogGLB(t, true, nil)
	binary.LittleEndian.PutUint16(data[len(data)-8:], 99)
	if _, err := validateBuildGLB(data); err == nil {
		t.Fatal("out-of-range index accepted")
	}
}

func TestBuildGLBEmbeddedTextureAndInstancedGeometryBudget(t *testing.T) {
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	textured := catalogGLB(t, true, func(d map[string]any) {
		d["buffers"] = []any{map[string]any{"byteLength": 44 + pngData.Len()}}
		d["bufferViews"] = append(d["bufferViews"].([]any), map[string]any{"buffer": 0, "byteOffset": 44, "byteLength": pngData.Len()})
		d["images"] = []any{map[string]any{"bufferView": 2, "mimeType": "image/png"}}
		d["textures"] = []any{map[string]any{"source": 0}}
		d["materials"] = []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}}}
		d["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["material"] = 0
	}, pngData.Bytes())
	if _, err := validateBuildGLB(textured); err != nil {
		t.Fatal(err)
	}
	repeated := catalogGLB(t, false, func(d map[string]any) {
		nodes := make([]any, 1000)
		roots := make([]int, len(nodes))
		for i := range nodes {
			nodes[i] = map[string]any{"mesh": 0}
			roots[i] = i
		}
		d["nodes"] = nodes
		d["scenes"] = []any{map[string]any{"nodes": roots}}
		mesh := d["meshes"].([]any)[0].(map[string]any)
		primitives := mesh["primitives"].([]any)
		mesh["primitives"] = append(primitives, primitives[0])
	})
	if _, err := validateBuildGLB(repeated); err != nil {
		t.Fatalf("ordinary 1000-node instanced scene rejected: %v", err)
	}
}

func TestBuildGLBBufferViewBudget(t *testing.T) {
	buffer := 0
	const viewSize = 125_000_000
	doc := buildDocument{bin: io.NewSectionReader(bytes.NewReader(nil), 0, viewSize)}
	for i := 0; i < 4; i++ {
		doc.BufferViews = append(doc.BufferViews, buildBufferView{Buffer: &buffer, ByteLength: viewSize})
	}
	if err := doc.checkStorage(); err != nil {
		t.Fatalf("at budget: %v", err)
	}
	doc.BufferViews = append(doc.BufferViews, buildBufferView{Buffer: &buffer, ByteLength: 1})
	if err := doc.checkStorage(); err == nil || !strings.Contains(err.Error(), "缓冲视图") || !strings.Contains(err.Error(), "500000001") || !strings.Contains(err.Error(), "500000000") {
		t.Fatalf("missing actual and maximum buffer view bytes: %v", err)
	}
}

func TestBuildGLBInterleavedStride(t *testing.T) {
	for _, tc := range []struct {
		name         string
		offset, size int
		want         error
	}{
		{"complete stride with prefix", 20, 64, nil},
		{"missing trailing padding", 16, 60, errBuildGLB},
		{"element crosses stride boundary", 8, 64, errBuildGLB},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := 0
			doc := buildDocument{bin: io.NewSectionReader(bytes.NewReader(make([]byte, tc.size)), 0, int64(tc.size)), BufferViews: []buildBufferView{{Buffer: &view, ByteLength: tc.size, ByteStride: 16}},
				Accessors: []buildAccessor{{BufferView: &view, ByteOffset: tc.offset, ComponentType: 5126, Type: "VEC3", Count: 3}}}
			if err := doc.checkStorage(); err != tc.want {
				t.Fatalf("checkStorage() = %v want %v", err, tc.want)
			}
		})
	}
}
