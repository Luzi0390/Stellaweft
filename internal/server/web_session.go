package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"stellaweft/internal/shared"
)

const webCookie = "stellaweft_session"

// Expiry is enforced on every request. Cleanup also runs when no browser is open.
func expireWebSessions(db *sql.DB, done <-chan struct{}) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if _, err := db.Exec(`DELETE FROM web_codes WHERE expires<=unixepoch();
 DELETE FROM web_sessions WHERE expires<=unixepoch();`); err != nil {
			log.Print("Web session cleanup failed")
		}
		select {
		case <-done:
			return
		case <-ticker.C:
		}
	}
}

func webError(w http.ResponseWriter, err error) {
	code := message(err)
	status := http.StatusBadRequest
	switch code {
	case "unauthorized":
		status = 401
	case "forbidden", "invalid_origin":
		status = 403
	case "unavailable", "not_found", "record_unavailable":
		status = 404
	case "method_not_allowed":
		status = 405
	case "storage_error":
		status = 500
	}
	w.Header().Set("Stellaweft-Error", code)
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data{"error": code})
}

// A proxy must preserve Host and Origin and overwrite X-Forwarded-Proto.
// Never infer an HTTPS origin from an arbitrary forwarded host.
func webOrigin(r *http.Request, publicURL string) (origin string, secure, remoteHTTP bool) {
	host := strings.ToLower(r.Host)
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(peer)
	secure = r.TLS != nil || ((ip.IsLoopback() || ip.IsPrivate()) && strings.EqualFold(publicURL, "https://"+host) && r.Header.Get("X-Forwarded-Proto") == "https")
	if secure {
		return "https://" + host, true, false
	}
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	return "http://" + host, false, name != "localhost" && !net.ParseIP(name).IsLoopback()
}

func (c WebConfig) serveWeb(db *sql.DB, publicURL, path string, w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	origin, secure, remote := webOrigin(r, publicURL)
	method := r.Method
	if method != "GET" && method != "POST" && method != "PUT" && method != "DELETE" {
		webError(w, problem("method_not_allowed"))
		return
	}
	if method != "GET" && path != "login-code" && (r.Header.Get("X-Stellaweft-Web") != "1" || !strings.EqualFold(r.Header.Get("Origin"), origin)) {
		webError(w, problem("invalid_origin"))
		return
	}
	if remote && c.Auth.HTTPLogin == "disabled" && !(path == "session" && method == "GET") {
		webError(w, problem("forbidden"))
		return
	}
	cookie, _ := r.Cookie(webCookie)
	var digest []byte
	if cookie != nil {
		digest = shared.Digest(cookie.Value)
	}

	body := data{}
	if method != "GET" && r.ContentLength != 0 {
		dec := json.NewDecoder(r.Body)
		if dec.Decode(&body) != nil || body == nil || dec.Decode(new(any)) != io.EOF {
			webError(w, problem("invalid_params"))
			return
		}
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		webError(w, err)
		return
	}
	defer tx.Rollback()

	now := time.Now().Unix()
	tokenOK := c.Auth.TokenLogin && (!remote || c.Auth.HTTPLogin == "allow")
	cliOK := c.Auth.CLILogin && (!remote || c.Auth.HTTPLogin != "disabled")
	remember := c.Session.RememberEnabled && !remote
	var out data
	var set *http.Cookie
	switch {
	case path == "login-code" && method == "POST":
		if !cliOK {
			webError(w, problem("forbidden"))
			return
		}
		u, e := authenticate(tx, bearer(r.Header))
		if e != nil || u.project == 0 {
			webError(w, problem("unauthorized"))
			return
		}
		code := shared.Secret("web")
		expires := now + int64(c.Auth.LoginCodeSeconds)
		_, err = tx.Exec("INSERT INTO web_codes(digest,credential,expires,origin) VALUES(?,?,?,?)", shared.Digest(code), u.id, expires, origin)
		out = data{"code": code, "expires": expires}
	case path == "session" && method == "POST":
		token, code := shared.Str(body, "token"), shared.Str(body, "code")
		var cred int64
		switch {
		case tokenOK && token != "" && code == "":
			u, e := authenticate(tx, token)
			if e != nil || u.project == 0 {
				webError(w, problem("unauthorized"))
				return
			}
			cred = u.id
		case cliOK && code != "" && token == "":
			err = tx.QueryRow(`DELETE FROM web_codes WHERE digest=? AND expires>? AND origin=? AND credential IN
 (SELECT id FROM credentials WHERE project IS NOT NULL AND revoked=0) RETURNING credential`, shared.Digest(code), now, origin).Scan(&cred)
			if err != nil {
				webError(w, problem("unauthorized"))
				return
			}
		default:
			webError(w, problem("forbidden"))
			return
		}
		key := shared.Secret("ws")
		ttl := c.Session.LifetimeHours * 3600
		set = &http.Cookie{Name: webCookie, Value: key, Path: "/v1/web/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode}
		if remember && body["remember"] == true {
			ttl = c.Session.RememberDays * 86400
			set.MaxAge = ttl
		}
		browser, os := browserInfo(r.UserAgent())
		if _, err = tx.Exec("DELETE FROM web_sessions WHERE digest=? AND origin=?", digest, origin); err == nil {
			_, err = tx.Exec(`INSERT INTO web_sessions(digest,credential,origin,browser,os,created,active,expires)
 VALUES(?,?,?,?,?,?,?,?)`, shared.Digest(key), cred, origin, browser, os, now, now, now+int64(ttl))
		}
		out = data{"ok": true}
	default:
		u, sid, e := webIdentity(tx, digest, origin, now)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			webError(w, e)
			return
		}
		if path == "session" && method == "GET" {
			out = data{"authenticated": e == nil && (!remote || c.Auth.HTTPLogin != "disabled"), "credential_id": u.id, "token_login": tokenOK, "cli_login": cliOK, "remember_enabled": remember, "http_warning": remote, "article_read_seconds": c.Reading.ArticleReadSeconds, "reply_read_seconds": c.Reading.ReplyReadSeconds}
			break
		}
		if expected := r.Header.Get("X-Stellaweft-Credential"); e != nil || (expected != "" && expected != strconv.FormatInt(u.id, 10)) {
			webError(w, problem("unauthorized"))
			return
		}
		if _, err = tx.Exec("UPDATE web_sessions SET active=? WHERE id=? AND active<?", now, sid, now-60); err != nil {
			webError(w, err)
			return
		}
		out = data{"ok": true}
		switch {
		case path == "events" && method == "GET":
			if err = tx.Commit(); err != nil {
				webError(w, err)
				return
			}
			streamWebEvents(db, w, r, sid)
			return
		case path == "session" && method == "DELETE":
			_, err = tx.Exec("DELETE FROM web_sessions WHERE id=?", sid)
			set = &http.Cookie{Name: webCookie, Path: "/v1/web/", MaxAge: -1, HttpOnly: true, Secure: secure, SameSite: http.SameSiteStrictMode}
		case path == "sessions" && method == "GET":
			var rows []data
			rows, err = query(tx, `SELECT id,browser,os,created,active,expires FROM web_sessions WHERE credential=? AND expires>? ORDER BY active DESC,id DESC`, u.id, now)
			for _, row := range rows {
				row["current"] = row["id"] == sid
			}
			out = data{"items": rows}
		case path == "sessions/others" && method == "DELETE":
			_, err = tx.Exec("DELETE FROM web_sessions WHERE credential=? AND id!=?", u.id, sid)
		case strings.HasPrefix(path, "sessions/") && method == "DELETE":
			id, e := strconv.ParseInt(strings.TrimPrefix(path, "sessions/"), 10, 64)
			if e != nil || id <= 0 || id == sid {
				webError(w, problem("invalid_params"))
				return
			}
			err = change(tx, "DELETE FROM web_sessions WHERE credential=? AND id=?", u.id, id)
		default:
			out, err = webData(tx, u, method, path, r.URL.Query(), body, c)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		webError(w, err)
		return
	}
	if set != nil {
		http.SetCookie(w, set)
	}
	json.NewEncoder(w).Encode(out)
}
func webIdentity(tx *sql.Tx, digest []byte, origin string, now int64) (identity, int64, error) {
	var u identity
	var sid int64
	err := tx.QueryRow(`SELECT c.id,p.id,p.owner,s.id FROM web_sessions s JOIN credentials c ON c.id=s.credential
 JOIN projects p ON p.id=c.project WHERE s.digest=? AND s.origin=? AND s.expires>? AND c.revoked=0`, digest, origin, now).Scan(&u.id, &u.project, &u.owner, &sid)
	return u, sid, err
}

func browserInfo(ua string) (browser, system string) {
	browser, system = "Other", "Other"
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Firefox/"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	for _, name := range []string{"Android", "iPhone", "iPad", "Windows", "Macintosh", "Linux"} {
		if strings.Contains(ua, name) {
			system = name
			break
		}
	}
	return
}
