package server

import (
	"bufio"
	"bytes"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stellaweft/internal/shared"
)

func newWebService(t *testing.T) (*sql.DB, WebConfig, string, string) {
	t.Helper()
	dir := t.TempDir()
	db, e := OpenStore(filepath.Join(dir, "web.db"), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	admin, owner, e := InitOwner(tx, "Study")
	if e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	cfg := defaultWebConfig()
	cfg.Enabled = true
	cfg.StaticDir = dir
	if e = os.Mkdir(filepath.Join(dir, "assets"), 0700); e != nil {
		t.Fatal(e)
	}
	for name, content := range map[string]string{"index.html": `<script src="./assets/main.js"></script>`, "assets/main.js": "// test", "version.json": `{"version":"` + shared.Version + `"}`} {
		if e = os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return db, cfg, admin, owner
}

func TestWebLoginAndRevocation(t *testing.T) {
	db, cfg, admin, owner := newWebService(t)
	h := handler(db, []string{"localhost", "example.org"}, "", 10, cfg)
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	origin := "http://localhost"
	call := func(method, path string, body data, token string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		if body == nil {
			b = nil
		}
		r := httptest.NewRequest(method, origin+path, bytes.NewReader(b))
		r.Header.Set("X-Request-ID", "client-marker")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Stellaweft-Web", "1")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got %d expected %d", method, path, w.Code, status)
		}
		return w
	}
	const session = "/v1/web/session"
	call("GET", "/", nil, "", nil, 200)
	call("GET", "/v1/health", nil, "", nil, 200)
	if logs.Len() != 0 {
		t.Fatal("successful health and static requests should be quiet")
	}
	call("client-marker", "/client-marker", nil, "", nil, 404)
	call("GET", "/v1/web/activity?filter=client-marker", nil, "", nil, 401)
	call("GET", "/web.db", nil, "", nil, 404)
	call("GET", "/assets/../web.db", nil, "", nil, 404)
	loginID := call("POST", session, data{"token": admin}, "", nil, 401).Header().Get("X-Request-ID")
	if loginID == "" || !strings.Contains(logs.String(), "request_id="+loginID+" method=POST route=web.session status=401") {
		t.Fatal("missing correlated login failure")
	}
	call("POST", "/v1/web/login-code", nil, admin, nil, 401)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("DELETE", origin+session, nil))
	if w.Code != 403 {
		t.Fatal("missing origin and CSRF header accepted")
	}
	one := call("POST", session, data{"token": owner, "remember": true}, "", nil, 200).Result().Cookies()[0]
	if one.MaxAge != 30*86400 || !one.HttpOnly || one.SameSite != http.SameSiteStrictMode {
		t.Fatal("wrong cookie")
	}
	two := call("POST", session, data{"token": owner}, "", nil, 200).Result().Cookies()[0]
	call("DELETE", session+"s/others", nil, "", one, 200)
	call("GET", session+"s", nil, "", two, 401)
	call("GET", session+"s", nil, "", one, 200)
	call("GET", "/v1/web/workspace", nil, "", nil, 401)
	call("GET", "/v1/web/workspace", nil, "", one, 200)
	call("GET", "/v1/web/records?space=999", nil, "", one, 404)
	call("POST", "/v1/web/records", data{"title": "blocked"}, "", one, 404)
	origin = "http://example.org"
	call("POST", session, data{"token": owner}, "", nil, 403)
	call("GET", session+"s", nil, "", one, 401)
	body := call("POST", "/v1/web/login-code", nil, owner, nil, 200).Body
	var result data
	if json.Unmarshal(body.Bytes(), &result) != nil || !strings.HasPrefix(shared.Str(result, "code"), "web_") {
		t.Fatal("missing login code")
	}
	post := data{"code": result["code"], "remember": true}
	origin = "http://localhost"
	call("POST", session, post, "", nil, 401)
	origin = "http://example.org"
	three := call("POST", session, post, "", nil, 200).Result().Cookies()[0]
	if three.MaxAge != 0 {
		t.Fatal("persistent HTTP")
	}
	call("POST", session, post, "", nil, 401)
	if _, err := db.Exec("UPDATE credentials SET revoked=1 WHERE project IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	call("GET", session+"s", nil, "", three, 401)
	for _, value := range []string{"client-marker", admin, owner, one.Value, result["code"].(string), "192.0.2.1"} {
		if strings.Contains(logs.String(), value) {
			t.Fatal("request data exposed in logs")
		}
	}
	if !strings.Contains(logs.String(), "method=OTHER route=unknown status=404") || !strings.Contains(logs.String(), "route=web.activity status=401") {
		t.Fatal("missing sanitized request routes")
	}
}
func TestWebDisabledOrIncompatible(t *testing.T) {
	db, cfg, _, _ := newWebService(t)
	if err := os.WriteFile(filepath.Join(cfg.StaticDir, "version.json"), []byte(`{"version":"99.0.0"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, state := range []string{"version_mismatch", "assets_unavailable", "disabled"} {
		h := handler(db, []string{"localhost"}, "", 10, cfg)
		for _, path := range []string{"/", "/v1/web/session", "/v1/health"} {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost"+path, nil))
			if path == "/v1/health" {
				if w.Code != 200 || !strings.Contains(w.Body.String(), state) {
					t.Fatal(w.Body.String())
				}
			} else if w.Code != 404 {
				t.Fatal(path, w.Code)
			}
		}
		if state == "version_mismatch" {
			cfg.StaticDir = filepath.Join(cfg.StaticDir, "absent")
		} else {
			cfg.Enabled = false
		}
	}
}

func TestWebStreamRechecksSession(t *testing.T) {
	db, cfg, _, owner := newWebService(t)
	srv := httptest.NewServer(handler(db, []string{"127.0.0.1"}, "", 10, cfg))
	defer srv.Close()
	client := &http.Client{Timeout: 10 * time.Second}
	payload, _ := json.Marshal(data{"token": owner})
	req, _ := http.NewRequest("POST", srv.URL+"/v1/web/session", bytes.NewReader(payload))
	req.Header.Set("Origin", srv.URL)
	req.Header.Set("X-Stellaweft-Web", "1")
	login, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	login.Body.Close()
	if login.StatusCode != 200 {
		t.Fatal("login failed")
	}
	req, _ = http.NewRequest("GET", srv.URL+"/v1/web/events", nil)
	req.AddCookie(login.Cookies()[0])
	req.Header.Set("Last-Event-ID", "outdated")
	stream, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	lines := bufio.NewScanner(stream.Body)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "id: ") || !lines.Scan() || lines.Text() != `data: {"updates":true}` {
		t.Fatal("missing update")
	}
	if _, err = db.Exec("UPDATE credentials SET revoked=1 WHERE project IS NOT NULL"); err != nil {
		t.Fatal(err)
	}
	for lines.Scan() {
		if lines.Text() == "event: revoked" {
			return
		}
	}
	t.Fatal("stream did not end on revocation", lines.Err())
}
