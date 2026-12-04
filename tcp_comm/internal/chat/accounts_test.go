package chat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

func TestAccountRegistrationAndSessionSwitch(t *testing.T) {
	if os.Getenv("COMM_TCP_TEST_STORAGE") != "1" {
		t.Skip("run using scripts/with-test-storage.py")
	}
	ctx := context.Background()
	store, err := OpenMongoStore(ctx, os.Getenv("MONGO_URI"), "comm_tcp_auth_"+randomID()[:12])
	if err != nil {
		t.Fatal(err)
	}
	m := store.metadata.(*mongoStore)
	defer store.Close()
	defer m.database.Drop(ctx)
	server := NewServer(store, t.TempDir(), nil, nil)
	ts := httptest.NewServer(server)
	defer ts.Close()
	defer server.Close()
	call := func(path, body string, cookie *http.Cookie, status int) (Session, *http.Cookie) {
		t.Helper()
		resp := request(t, ts, "POST", path, body, cookie)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != status {
			t.Fatalf("%s status=%v data=%s err=%v", path, resp.StatusCode, data, err)
		}
		if strings.Contains(string(data), "password") || strings.Contains(string(data), "\"token\"") {
			t.Fatal("auth response exposes credential fields")
		}
		if status != 200 {
			return Session{}, nil
		}
		var u Session
		if err = json.Unmarshal(data, &u); err != nil {
			t.Fatal(err)
		}
		for _, c := range resp.Cookies() {
			if c.Name == cookieName {
				return u, c
			}
		}
		return u, nil
	}
	guest, gCookie := call("/api/login", `{"nickname":"Alice"}`, nil, 200)
	if guest.AccountID != "" || gCookie == nil {
		t.Fatal("expected guest")
	}
	credentials := `{"username":" Alice ","password":"a secure pass"}`
	bad := `{"username":"ALICE","password":"wrong password"}`
	call("/api/accounts/register", `{"username":"bad name","password":"a secure pass"}`, nil, 400)
	intro, cookie := call("/api/accounts/register", credentials, gCookie, 200)
	if intro.Username != "Alice" || intro.Nickname != "Alice" || intro.AccountID == "" || intro.AccountID == intro.ID || intro.ID == guest.ID || cookie == nil || gCookie.Value == cookie.Value {
		t.Fatalf("registration state %+v", intro)
	}
	if _, err = store.Session(gCookie.Value); err == nil {
		t.Fatal("previous guest still active")
	}
	mapEntry, replacement := call("/api/login", `{"nickname":"车友","from_map":true}`, cookie, 200)
	if mapEntry.ID != intro.ID || mapEntry.AccountID != intro.AccountID || replacement != nil {
		t.Fatal("entering from the map replaced a signed-in account")
	}
	call("/api/accounts/register", `{"username":"aLiCe","password":"different pass"}`, nil, 409)
	call("/api/accounts/login", bad, cookie, 401)
	keep, err := store.Session(cookie.Value)
	if err != nil || keep.AccountID != intro.AccountID {
		t.Fatal("failed login changed the existing session")
	}
	retry, _ := call("/api/accounts/login", credentials, cookie, 200)
	if retry.ID != intro.ID {
		t.Fatal("same account login orphaned current session")
	}
	other, otherCookie := call("/api/accounts/login", `{"username":"ALICE","password":"a secure pass"}`, nil, 200)
	if other.ID == intro.ID || other.AccountID != intro.AccountID || otherCookie == nil {
		t.Fatal("account did not survive another login")
	}
	back, backCookie := call("/api/login", `{"nickname":"Alice"}`, cookie, 200)
	if back.AccountID != "" || back.ID == intro.ID || backCookie == nil {
		t.Fatal("guest regained account permissions")
	}
	if _, err = store.Session(cookie.Value); err == nil {
		t.Fatal("prior authenticated cookie still valid")
	}
	if _, err = store.Session(otherCookie.Value); err != nil {
		t.Fatal("switch revoked another device")
	}
	id, err := m.lookupAccount(ctx, "aLIce")
	if err != nil || id.ID != intro.AccountID || id.Username != "Alice" {
		t.Fatalf("lookup %+v %v", id, err)
	}
	// Legacy accounts stored a direct bcrypt hash and allowed at most 72 bytes.
	legacyPassword := strings.Repeat("x", 72)
	legacyHash, err := bcrypt.GenerateFromPassword([]byte(legacyPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.database.Collection("accounts").UpdateByID(ctx, id.ID, bson.M{"$set": bson.M{"password_hash": legacyHash}})
	if err != nil {
		t.Fatal(err)
	}
	authBody := func(name, password string) string {
		data, err := json.Marshal(map[string]string{"username": name, "password": password})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	call("/api/accounts/login", authBody("Alice", legacyPassword), nil, 200)
	call("/api/accounts/login", authBody("Alice", legacyPassword+"!"), nil, 401)
	call("/api/accounts/login", authBody("Alice", ""), nil, 401)
	for _, tc := range []struct{ name, password, wrong string }{
		{"empty", "", " "},
		{"short", "1", ""},
		{"spaces", "  ", " "},
		{"mixed", " 密碼🙂! ", "密碼🙂!"},
		{"long", strings.Repeat("密", 100) + "A", strings.Repeat("密", 100) + "B"},
	} {
		body := authBody(tc.name, tc.password)
		registered, _ := call("/api/accounts/register", body, nil, 200)
		loggedIn, _ := call("/api/accounts/login", body, nil, 200)
		if registered.AccountID == "" || loggedIn.AccountID != registered.AccountID {
			t.Fatal("login did not restore the registered account")
		}
		call("/api/accounts/login", authBody(tc.name, tc.wrong), nil, 401)
	}
	results := make(chan error, 2)
	for _, name := range []string{"NewName", "newNAME"} {
		go func() { _, err := m.registerAccount(ctx, name, "newname", "another password"); results <- err }()
	}
	first, second := <-results, <-results
	if !((first == nil && errors.Is(second, errAccountExists)) || (second == nil && errors.Is(first, errAccountExists))) {
		t.Fatalf("concurrent registrations: %v, %v", first, second)
	}

}

func TestAccountAttemptLimitsAreTargeted(t *testing.T) {
	gate := newAccountGate()
	now := time.Now()
	for i := 0; i < 8; i++ {
		if !gate.allow(now, "127.0.0.1", "alice", false) {
			t.Fatalf("attempt %d denied", i)
		}
	}
	if gate.allow(now, "127.0.0.1", "alice", false) {
		t.Fatal("repeated attempts accepted")
	}
	if !gate.allow(now, "127.0.0.1", "bob", false) || !gate.allow(now, "192.0.2.2", "alice", false) {
		t.Fatal("another user or source was blocked")
	}
	if !gate.allow(now.Add(time.Minute), "127.0.0.1", "alice", false) {
		t.Fatal("limit failed to expire")
	}
}

func TestUsernameBounds(t *testing.T) {
	if name, key, ok := accountName("  E\u0301té_1  "); !ok || name != "Été_1" || key != "été_1" {
		t.Fatalf("normalization %q %q", name, key)
	}
	for _, s := range []string{" x ", strings.Repeat("名", 25), "has space", "smile🙂", "/bad", "a.b"} {
		if _, _, ok := accountName(s); ok {
			t.Errorf("accepted %q", s)
		}
	}

}

func TestAccountGateUsesOnlyLoopbackProxySource(t *testing.T) {
	gate := newAccountGate()
	r := httptest.NewRequest("POST", "/api/accounts/login", nil)
	r.RemoteAddr = "192.0.2.1:24000"
	for i := 0; i < 8; i++ {
		r.Header.Set("X-Real-IP", "192.0.2.9")
		if !gate.acquire(r, "alice", false) {
			t.Fatal(i)
		}
		gate.release()
	}
	r.Header.Set("X-Real-IP", "192.0.2.8")
	if gate.acquire(r, "alice", false) {
		t.Fatal("trusted address from non-proxy peer")
	}
	r.RemoteAddr = "127.0.0.1:26000"
	if !gate.acquire(r, "alice", false) {
		t.Fatal("independent source blocked")
	}
	gate.release()
	for i := 0; i < 4; i++ {
		if !gate.acquire(r, "bob", false) {
			t.Fatalf("slot %d", i)
		}
	}
	if gate.acquire(r, "carol", false) {
		t.Fatal("unbounded password comparisons")
	}
	for i := 0; i < 4; i++ {
		gate.release()
	}
}

func TestMapAccountSessionCookieScope(t *testing.T) {
	r := httptest.NewRequest("GET", "https://example.com/api/me", nil)
	for _, u := range []Session{{AccountID: "account", Token: "token"}, {Token: "guest-token"}, {}} {
		w := httptest.NewRecorder()
		writeMapSessionCookie(w, r, u)
		c := w.Result().Cookies()[0]
		if c.Name != "hub_map_session" || c.Path != "/api/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			t.Fatalf("invalid map cookie scope: %+v", c)
		}
		if u.AccountID == "" && (c.MaxAge >= 0 || c.Value != "") {
			t.Fatal("guest retained account credential")
		}
		if u.AccountID != "" && (c.MaxAge <= 0 || c.Value != u.Token) {
			t.Fatal("account credential missing")
		}
	}
}

func TestMapSessionResolvesLiveAccountAcrossDevices(t *testing.T) {
	app := NewServer(isolatedPostgres(t), t.TempDir(), nil, nil)
	t.Cleanup(app.Close)
	request := func(method, path, body string, c *http.Cookie, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://example.com"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s = %d, wanted %d", method, path, w.Code, code)
		}
		return w
	}
	cookie := func(w *httptest.ResponseRecorder, name string) *http.Cookie {
		t.Helper()
		for _, c := range w.Result().Cookies() {
			if c.Name == name {
				return c
			}
		}
		t.Fatalf("missing %s", name)
		return nil
	}
	credentials := `{"username":"MapDriver","password":"account password"}`
	first := request("POST", "/api/accounts/register", credentials, nil, 200)
	original := cookie(first, cookieName)
	missing := request("GET", "/api/me", "", nil, 401)
	if cookie(missing, "hub_map_session").MaxAge >= 0 {
		t.Fatal("missing chat login failed to clear browser's map access")
	}
	migrated := request("GET", "/api/me", "", original, 200)
	if cookie(migrated, "hub_map_session").Value != original.Value {
		t.Fatal("existing chat login was not recognized")
	}
	second := request("POST", "/api/accounts/login", credentials, nil, 200)
	// Map service forwards only the signed-in opaque session under the native
	// chat cookie name. Both tokens resolve through the persistent session store.
	introspect := func(token string, status int) string {
		w := request("GET", "/internal/map/account", "", &http.Cookie{Name: cookieName, Value: token}, status)
		var a Session
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a.AccountID
	}
	device := cookie(second, "hub_map_session")
	id := introspect(original.Value, 200)
	if id == "" || device.Value == original.Value || introspect(device.Value, 200) != id {
		t.Fatal("map identity changed across accounts' sessions")
	}
	logout := request("POST", "/api/logout", "", original, 200)
	if cookie(logout, "hub_map_session").MaxAge >= 0 {
		t.Fatal("logout retained map cookie")
	}
	introspect(original.Value, 401)
	if introspect(device.Value, 200) != id {
		t.Fatal("logout affected second device")
	}
	guest := request("POST", "/api/login", `{"nickname":"MapDriver"}`, nil, 200)
	if introspect(cookie(guest, cookieName).Value, 200) != "" || cookie(guest, "hub_map_session").MaxAge >= 0 {
		t.Fatal("guest nickname granted account identity")
	}
}
