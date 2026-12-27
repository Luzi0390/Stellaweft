package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"

	"stellaweft/internal/shared"
)

type fixture struct {
	*testing.T
	db                *sql.DB
	url, admin, owner string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	db, err := openStore(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(schema); err != nil {
		t.Fatal(err)
	}
	admin, err := issue(tx, nil)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := createProject(tx, "Alpha", true)
	if err != nil {
		t.Fatal(err)
	}
	token, err := issue(tx, pid)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(handler(db, []string{"127.0.0.1"}, "https://example.org", defaultUpdatesPageSize))
	t.Cleanup(srv.Close)
	return &fixture{t, db, srv.URL, admin, token}
}

func (f *fixture) post(token, path string, a data) (int, string) {
	f.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		f.Fatal(err)
	}
	req, err := http.NewRequest("POST", f.url+path, bytes.NewReader(b))
	if err != nil {
		f.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		f.Fatal(err)
	}
	return resp.StatusCode, string(raw)
}

func (f *fixture) call(token, tool string, args data) data {
	f.Helper()
	status, body := f.post(token, "/mcp", data{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": data{"name": tool, "arguments": args}})
	if status == 401 {
		return data{"error": "unauthorized"}
	}
	var r struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
		Error any
	}
	if status == 200 && json.Unmarshal([]byte(body), &r) == nil && r.Error != nil && strings.Contains(body, "-32602") {
		return data{"error": "tool_unavailable"}
	}
	if status != 200 || len(r.Result.Content) == 0 {
		f.Fatalf("%s: %d %s", tool, status, body)
	}
	s := r.Result.Content[0].Text
	if r.Result.IsError {
		return data{"error": s}
	}
	var out data
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		f.Fatal(tool, err)
	}
	return out
}

func (f *fixture) ok(token, tool string, args data) data {
	f.Helper()
	o := f.call(token, tool, args)
	if o["error"] != nil {
		f.Fatal(tool, o["error"])
	}
	return o
}

func (f *fixture) denied(token, tool string, args data) {
	f.Helper()
	if f.call(token, tool, args)["error"] == nil {
		f.Fatal("unexpected success", tool)
	}
}

func (f *fixture) invite(sid int64) string {
	return shared.Str(f.ok(f.owner, "create_invite", data{"space_id": sid}), "invite_code")
}

func (f *fixture) space() int64 {
	return shared.Number(f.ok(f.owner, "create_space", data{"name": "联合研究", "nickname": "Alice"}), "space_id")
}

func (f *fixture) exchange(token, path string, a data) data {
	f.Helper()
	status, s := f.post(token, path, a)
	var out data
	if status != 200 || json.Unmarshal([]byte(s), &out) != nil {
		f.Fatal("exchange", status, s)
	}
	return out
}

const invitePath = "/v1/invitations/redeem"
const devicePath = "/v1/devices/redeem"

func (f *fixture) guest(sid int64) string {
	return shared.Str(f.exchange("", invitePath, data{"invite_code": f.invite(sid), "nickname": "Bob", "project_name": "Beta"}), "token")
}

func (f *fixture) second(token string) string {
	a := f.ok(token, "create_device_code", data{})
	return shared.Str(f.exchange("", devicePath, data{"device_code": a["device_code"]}), "token")
}

func TestActivation(t *testing.T) {
	f := setup(t)
	h := handler(f.db, []string{"127.0.0.1"}, "", defaultUpdatesPageSize)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/v1/capabilities", nil))
	if w.Code != 200 || w.Body.String() != `{"protocol":1,"features":["device_activation","invitation_activation"]}` {
		t.Fatal("unexpected capabilities")
	}
	if status, _ := f.post("", "/v1/capabilities", data{}); status != 405 {
		t.Fatal("capabilities must be GET only")
	}

	const invite = "/v1/invitations/activate"
	sid := f.space()
	guest := shared.Secret("sw")
	args := data{"invite_code": f.invite(sid), "nickname": "Bob", "project_name": "Beta", "token_digest": fmt.Sprintf("%x", shared.Digest(f.owner))}
	if status, _ := f.post(f.owner, invite, args); status != 401 {
		t.Fatal("activation accepted bearer")
	}
	if status, body := f.post("", invite, args); status != 400 || strings.TrimSpace(body) != "already_exists" {
		t.Fatal("digest conflict")
	}
	var count int
	if err := f.db.QueryRow("SELECT count(*) FROM projects WHERE name='Beta'").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed activation left a project")
	}
	args["token_digest"] = fmt.Sprintf("%x", shared.Digest(guest))
	out := f.exchange("", invite, args)
	info := f.ok(guest, "get_workspace_info", data{})
	if len(out) != 3 || shared.Number(out, "space_id") != sid || out["credential_id"] != info["credential_id"] || out["project_id"] != info["project_id"] || info["role"] != "guest" {
		t.Fatal("invalid guest activation")
	}
	f.denied(guest, "create_invite", data{"space_id": sid})
	if status, body := f.post("", invite, args); status != 400 || strings.TrimSpace(body) != "invalid_code" {
		t.Fatal("invitation replay")
	}

	const device = "/v1/devices/activate"
	token := shared.Secret("sw")
	code := f.ok(guest, "create_device_code", data{})["device_code"]
	hash := fmt.Sprintf("%x", shared.Digest(token))
	duplicate := fmt.Sprintf(`{"device_code":%q,"token_digest":%q,"token_digest":%q}`, code, hash, hash)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+device, strings.NewReader(duplicate)))
	if w.Code != 400 || w.Header().Get("Stellaweft-Error") != "invalid_request" {
		t.Fatal("duplicate digest field")
	}
	for _, invalid := range []data{
		{"device_code": code},
		{"device_code": code, "token_digest": hash[:62]},
		{"device_code": code, "token_digest": strings.Repeat("z", 64)},
		{"device_code": code, "token_digest": hash, "token": token},
		{"invite_code": code, "token_digest": hash},
	} {
		if status, body := f.post("", device, invalid); status != 400 || strings.TrimSpace(body) != "invalid_request" {
			t.Fatal("invalid device activation request")
		}
	}
	args = data{"device_code": code, "token_digest": hash}
	if status, _ := f.post(guest, device, args); status != 401 {
		t.Fatal("device activation accepted bearer")
	}
	out = f.exchange("", device, args)
	second := f.ok(token, "get_workspace_info", data{})
	if len(out) != 2 || out["credential_id"] != second["credential_id"] || out["project_id"] != info["project_id"] || second["role"] != "guest" {
		t.Fatal("invalid device activation")
	}
	if err := f.db.QueryRow("SELECT count(*) FROM positions WHERE space=? AND credential IN (?,?)", sid, info["credential_id"], second["credential_id"]).Scan(&count); err != nil || count != 2 {
		t.Fatal("missing initial positions")
	}
	f.ok(f.admin, "revoke_device", data{"credential_id": out["credential_id"]})
	args["device_code"] = f.ok(guest, "create_device_code", data{})["device_code"]
	if status, body := f.post("", device, args); status != 400 || strings.TrimSpace(body) != "already_exists" {
		t.Fatal("revoked digest reuse")
	}
}

func TestActivationRequiresValidBearer(t *testing.T) {
	f := setup(t)
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, invalid := range []string{"", "not-a-token", "sw_" + strings.Repeat("!", 43)} {
		// Credential records can now contain client-submitted digests.
		if _, err := registerCredential(tx, 1, shared.Digest(invalid)); err != nil {
			t.Fatal(err)
		}
		if _, err := authenticate(tx, invalid); err == nil {
			t.Fatal("accepted invalid bearer format")
		}
	}
}

func TestConcurrentActivation(t *testing.T) {
	f := setup(t)
	code := f.ok(f.owner, "create_device_code", data{})["device_code"]
	results := make(chan int, 2)
	for range 2 {
		go func() {
			status, _ := f.post("", "/v1/devices/activate", data{"device_code": code, "token_digest": fmt.Sprintf("%x", shared.Digest(shared.Secret("sw")))})
			results <- status
		}()
	}
	if a, b := <-results, <-results; !((a == 200 && b == 400) || (a == 400 && b == 200)) {
		t.Fatal(a, b)
	}
}

func TestInvitation(t *testing.T) {
	f := setup(t)
	sid := shared.Number(f.ok(f.owner, "create_space", data{"name": "联合研究", "nickname": "Alice", "description": "仅限成员阅读"}), "space_id")
	invite := f.ok(f.owner, "create_invite", data{"space_id": sid})
	msg := shared.Str(invite, "invite_message")
	expiry := time.Unix(shared.Number(invite, "expires_unix"), 0).UTC().Format(time.RFC3339)
	if strings.Count(msg, "\n") > 6 || strings.Count(msg, "github.com/") != 1 {
		t.Fatal("expected a short invitation with one guide link")
	}
	base := "https://github.com/Luzi0390/Stellaweft/blob/" + docsRef + "/docs/"
	for _, field := range []string{"https://example.org", shared.Str(invite, "invite_code"), base + "usage.md#invite", expiry, "邀请人：Alice"} {
		if !strings.Contains(msg, field) {
			t.Error("missing invite field")
		}
	}
	for _, hidden := range []string{f.owner, f.admin, "空间", "space_id", "联合研究", "仅限成员阅读"} {
		if strings.Contains(msg, hidden) {
			t.Fatal("private information in invitation")
		}
	}
	english := f.ok(f.owner, "create_invite", data{"space_id": sid, "lang": "en"})
	en := shared.Str(english, "invite_message")
	if !strings.Contains(en, "Invited by: Alice") || !strings.Contains(en, shared.Str(english, "invite_code")) ||
		!strings.HasSuffix(en, base+"usage.en.md#invite") || strings.Contains(en, "联合研究") || strings.Count(en, "\n") > 6 {
		t.Fatal("unexpected English invitation")
	}
	f.denied(f.owner, "create_invite", data{"space_id": sid, "lang": "invalid"})
	adminInvite := f.ok(f.admin, "create_invite", data{"space_id": sid, "lang": "zh"})
	if !strings.Contains(shared.Str(adminInvite, "invite_message"), "邀请人：服务管理员") || !strings.Contains(inviteMessage("", "Alice", "sample", 0, "zh"), "替换") {
		t.Fatal("unsafe invitation")
	}
	join := data{"nickname": "Bob", "project_name": "B", "invite_code": invite["invite_code"]}
	results := make(chan int, 2)
	for range 2 {
		go func() { status, _ := f.post("", invitePath, join); results <- status }()
	}
	if a, b := <-results, <-results; !((a == 200 && b == 400) || (a == 400 && b == 200)) {
		t.Fatal(a, b)
	}
	join["invite_code"] = f.invite(sid)
	if status, _ := f.post("", invitePath, join); status != 400 {
		t.Fatal("duplicate nickname")
	}
	join["nickname"] = "Other"
	if status, _ := f.post("invalid", invitePath, join); status == 200 {
		t.Fatal("invalid token fallback")
	}
	f.exchange("", invitePath, join)
	join["invite_code"] = f.invite(sid)
	if _, err := f.db.Exec("UPDATE codes SET expires=1"); err != nil {
		t.Fatal(err)
	}
	if _, body := f.post("", invitePath, join); !strings.Contains(body, "code_expired") {
		t.Fatal("expired invitation")
	}
}

func TestDiagnosticErrors(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	info := f.ok(g, "get_workspace_info", data{})["server"].(data)
	if info["version"] != version || !strings.Contains(fmt.Sprint(info["capabilities"]), "error_details") {
		t.Fatal(info)
	}
	_, body := f.post(g, "/mcp", data{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": data{"name": "read", "arguments": data{"space_id": sid, "record_id": "R999"}}})
	var r struct {
		Result struct {
			IsError           bool
			StructuredContent data
			Content           []struct{ Text string }
		}
	}
	if json.Unmarshal([]byte(body), &r) != nil || !r.Result.IsError || len(r.Result.Content) != 1 || r.Result.Content[0].Text != "record_unavailable" ||
		r.Result.StructuredContent["code"] != "record_unavailable" || r.Result.StructuredContent["retryable"] != false || r.Result.StructuredContent["suggestion"] != "check_scope" {
		t.Fatal("missing compatible MCP error")
	}
	w := httptest.NewRecorder()
	shared.HTTPError(w, "code_expired", 400)
	if shared.ResponseCode(w.Result()) != "code_expired" || w.Header().Get("Stellaweft-Suggestion") != "request_new_code" || w.Header().Get("Stellaweft-Retryable") != "false" {
		t.Fatal("redemption error")
	}
	for _, v := range []string{"code_expired", "untrusted-proxy-body"} {
		resp := &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(v))}
		if got := shared.ResponseCode(resp); got != "code_expired" && got != "invalid_request" {
			t.Fatal("unsafe HTTP fallback")
		}
	}
}

func TestHealthAndDoctor(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	f.ok(g, "set_notification_mode", data{"mode": "hook"})
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "secret topic"})["topic_id"]
	f.ok(f.owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "private title", "content": "private body", "target": "Bob", "confirmed": true})
	t.Chdir(t.TempDir())
	var report bytes.Buffer
	if err := doctor(&report, true); err == nil || !strings.Contains(report.String(), "binding_missing") {
		t.Fatal("unbound doctor")
	}
	if err := shared.WriteNew("input.token", g); err != nil {
		t.Fatal(err)
	}
	if err := bindProject([]string{"--url", f.url, "--token-file", "input.token"}); err != nil {
		t.Fatal(err)
	}
	for _, machine := range []bool{true, false} {
		report.Reset()
		if err := doctor(&report, machine); err != nil {
			t.Fatal(err)
		}
		var result data
		if machine && (json.Unmarshal(report.Bytes(), &result) != nil || result["status"] != "warning") {
			t.Fatal("invalid diagnosis")
		}
		for _, want := range []string{"health", "notification_endpoint", "hook_missing", "mcp_auth", "plaintext_http", version} {
			if !strings.Contains(report.String(), want) {
				t.Fatal("missing check", want)
			}
		}
		for _, secret := range []string{g, "Bob", "private title", "private body", "secret topic", f.url} {
			if strings.Contains(report.String(), secret) {
				t.Fatal("sensitive diagnostic output")
			}
		}
	}
	info := f.ok(g, "get_workspace_info", data{})
	if info["notifications"].(data)["last_hook_check"] != nil || shared.Number(info, "total_unread") != 1 {
		t.Fatal("diagnostic changed reminders")
	}
	if files, _ := filepath.Glob(".stellaweft/notice-*"); len(files) != 0 {
		t.Fatal("diagnostic wrote a cursor")
	}
	var offered int
	if err := f.db.QueryRow("SELECT offered FROM positions WHERE credential=? AND space=?", info["credential_id"], sid).Scan(&offered); err != nil || offered != 0 {
		t.Fatal("diagnostic offered a page", err)
	}
	f.ok(f.admin, "revoke_device", data{"credential_id": info["credential_id"]})
	var alert bytes.Buffer
	checkNotifications(".stellaweft", &alert, true)
	if !strings.Contains(alert.String(), "unauthorized") {
		t.Fatal("missing immediate credential alert")
	}
	cursor := filepath.Join(".stellaweft", noticeKey(f.url, g))
	before, err := os.ReadFile(cursor)
	if err != nil {
		t.Fatal(err)
	}
	report.Reset()
	if err := doctor(&report, true); err == nil || !strings.Contains(report.String(), "unauthorized") || !strings.Contains(report.String(), "hook_failures") {
		t.Fatal("revoked credential or Hook failure missing")
	}
	if after, err := os.ReadFile(cursor); err != nil || !bytes.Equal(before, after) {
		t.Fatal("doctor changed failure history")
	}

	h := handler(f.db, []string{"127.0.0.1"}, "", 10)
	check := func(method string, status int, body string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "http://127.0.0.1/v1/health", nil))
		if w.Code != status || w.Body.String() != body {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check("GET", 200, `{"status":"ok"}`)
	check("POST", 405, "GET required\n")
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}
	check("GET", 503, `{"status":"unavailable"}`)
}

func TestIsolation(t *testing.T) {
	f := setup(t)
	s1, s2 := f.space(), f.space()
	g := f.guest(s1)
	other := f.second(g)
	f.denied(g, "create_space", data{"name": "bad", "nickname": "bad"})
	f.denied(g, "create_invite", data{"space_id": s1})
	f.denied(g, "list_topics", data{"scope": "private"})
	f.denied(g, "list_topics", data{"space_id": s2})
	f.denied(g, "create_topic", data{"name": "unknown"})
	f.denied(f.owner, "list_topics", data{"scope": "private", "space_id": s1})
	f.ok(f.owner, "create_topic", data{"scope": "private", "name": "内部"})
	f.denied(f.owner, "list_topics", data{"space_id": 1})
	f.exchange(g, invitePath, data{"nickname": "B2", "invite_code": f.invite(s2)})
	f.ok(other, "list_topics", data{"space_id": s2})
	f.ok(g, "leave_space", data{"space_id": s1})
	for _, token := range []string{g, other} {
		f.denied(token, "list_topics", data{"space_id": s1})
		f.ok(token, "list_topics", data{"space_id": s2})
	}
	id := shared.Number(f.ok(g, "get_workspace_info", data{}), "credential_id")
	f.ok(f.admin, "revoke_device", data{"credential_id": id})
	f.denied(g, "get_workspace_info", data{})
	f.ok(other, "get_workspace_info", data{})
}

func TestPersonalResearch(t *testing.T) {
	f := setup(t)
	topic := f.ok(f.owner, "create_topic", data{"scope": "private", "name": "战斗"})["topic_id"]
	device := f.second(f.owner)
	for _, v := range []string{"第一版", "第二版" + strings.Repeat("结论", 300)} {
		f.ok(f.owner, "save_progress", data{"scope": "private", "topic_id": topic, "completed": v, "current": "测试", "next": "修正"})
	}
	context := f.ok(device, "get_research_context", data{"scope": "private", "topic_id": topic})
	if len(context["progress"].([]any)) != 1 || !strings.Contains(fmt.Sprint(context), "第二版") || !strings.Contains(fmt.Sprint(context), "下一步：修正") {
		t.Fatal(context)
	}
	history := f.ok(device, "search", data{"scope": "private", "type": "progress"})
	if len(history["items"].([]any)) != 2 {
		t.Fatal(history)
	}
}

func TestResearchFlow(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "战斗"})["topic_id"]
	body := "浮点精度" + strings.Repeat("星纬", 4500)
	a := data{"space_id": sid, "topic_id": topic, "type": "finding", "title": "ARM", "content": body, "verification": "verified"}
	f.denied(f.owner, "publish_research", a)
	a["confirmed"] = true
	f.ok(f.owner, "publish_research", a)
	for _, q := range []string{"浮点", "浮点精度"} {
		out := f.ok(g, "search", data{"space_id": sid, "author": "Alice", "query": q})
		if len(out["items"].([]any)) != 1 {
			t.Fatal(q)
		}
	}
	read := data{"space_id": sid, "record_id": "R1"}
	var parts strings.Builder
	for {
		page := f.ok(g, "read", read)
		parts.WriteString(shared.Str(page, "content"))
		if page["next_cursor"] == nil {
			break
		}
		read["cursor"] = page["next_cursor"]
	}
	if parts.String() != body {
		t.Fatal("UTF-8 pagination")
	}
	delete(read, "cursor")
	f.ok(g, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "ARM", "content": "是否复现？", "references": []string{"R1"}, "target": "Alice", "confirmed": true})
	if shared.Number(f.ok(f.owner, "get_workspace_info", data{}), "mentions") != 1 {
		t.Fatal("mention not delivered")
	}
	f.ok(f.owner, "reply", data{"space_id": sid, "record_id": "R2", "content": "已复现", "target": "Bob", "confirmed": true})
	if !strings.Contains(fmt.Sprint(f.ok(g, "read", data{"space_id": sid, "record_id": "R2"})), "已复现") {
		t.Fatal("missing reply")
	}
	a["supersedes"] = "R1"
	a["content"] = "修正结论"
	f.denied(g, "publish_research", a)
	f.ok(f.owner, "publish_research", a)
	if f.ok(g, "read", read)["superseded_by"] != "R3" {
		t.Fatal("correction missing")
	}
	f.ok(f.owner, "update_record_status", data{"space_id": sid, "record_id": "R1", "reason": "撤回", "status": "deleted"})
	if r := f.ok(g, "read", read); r["content"] != nil || r["status"] != "deleted" {
		t.Fatal("withdrawal")
	}
	if strings.Contains(fmt.Sprint(f.ok(g, "search", data{"space_id": sid, "history": true})), "浮点") {
		t.Fatal("withdrawn record leaked")
	}
}

const downgradeToV3 = `ALTER TABLE positions DROP COLUMN notification_filter;
 ALTER TABLE positions DROP COLUMN notification_since;
 ALTER TABLE records DROP COLUMN important;
 ALTER TABLE replies DROP COLUMN important;
 ALTER TABLE events DROP COLUMN important;
 ALTER TABLE events DROP COLUMN important_change;
 ALTER TABLE events DROP COLUMN verification_before;
 ALTER TABLE events DROP COLUMN verification_after;
 PRAGMA user_version=3;
`

func TestNotificationPreferences(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	device := f.second(g)
	// v2 already has credential-specific read positions.
	if _, err := f.db.Exec(downgradeToV3 + `ALTER TABLE credentials DROP COLUMN notification_mode;
 ALTER TABLE credentials DROP COLUMN last_hook_check; PRAGMA user_version=2;`); err != nil {
		t.Fatal(err)
	}
	if err := upgradeStore(f.db); err != nil {
		t.Fatal(err)
	}
	prefs := func(token string) data {
		return f.ok(token, "get_workspace_info", data{})["notifications"].(data)
	}
	set := func(mode string) {
		out := f.ok(g, "set_notification_mode", data{"mode": mode})
		if out["mode"] != mode || prefs(g)["mode"] != mode {
			t.Fatal(out)
		}
	}
	if prefs(g)["mode"] != "unset" || prefs(g)["last_hook_check"] != nil {
		t.Fatal("migration")
	}
	f.denied(f.admin, "set_notification_mode", data{"mode": "hook"})
	f.denied(g, "set_notification_mode", data{"mode": "auto"})
	f.denied(g, "set_notification_mode", data{"mode": "silent", "credential_id": 1})
	f.denied(g, "set_publish_mode", data{"space_id": sid, "mode": "hook"})
	scope := data{"space_id": sid}
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "preferences"})["topic_id"]
	f.ok(f.owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "question", "content": "test", "target": "Bob", "confirmed": true})
	check := func(source, suffix string, code int) {
		req := httptest.NewRequest("GET", "http://127.0.0.1/v1/notifications/summary"+suffix, nil)
		req.Header.Set("Authorization", "Bearer "+g)
		req.Header.Set("X-Stellaweft-Client", source)
		w := httptest.NewRecorder()
		handler(f.db, []string{"127.0.0.1"}, "", defaultUpdatesPageSize).ServeHTTP(w, req)
		if w.Code != code || (code == 204 && w.Body.Len() != 0) {
			t.Fatal(w.Code)
		}
	}
	set("hook")
	check("", "", 200)
	check("codex-hook", "?pending=bad", 400)
	if prefs(g)["last_hook_check"] != nil {
		t.Fatal("recorded an untagged or invalid check")
	}
	check("codex-hook", "", 200)
	if _, err := time.Parse(time.RFC3339, shared.Str(prefs(g), "last_hook_check")); err != nil {
		t.Fatal(err)
	}
	set("silent")
	check("codex-hook", "", 204)
	for _, tool := range []string{"list_topics", "get_workspace_info"} {
		out := f.ok(g, tool, scope)
		for _, key := range []string{"update_summary", "updates", "mentions", "total_unread", "other_spaces_attention"} {
			if _, ok := out[key]; ok {
				t.Fatal("silent mode included", key)
			}
		}
	}
	if len(f.ok(g, "get_updates", scope)["events"].([]any)) != 1 {
		t.Fatal("silent mode lost unread events")
	}
	set("on_demand")
	check("", "", 204)
	if shared.Number(f.ok(g, "list_topics", scope), "updates") != 1 || prefs(device)["mode"] != "unset" || prefs(device)["last_hook_check"] != nil {
		t.Fatal("device isolation or read progress")
	}
	set("hook")
	check("codex-hook", "", 200)
}

func TestNotificationHook(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	for _, token := range []string{f.owner, g} {
		info := f.ok(token, "get_workspace_info", data{})
		hint, ok := info["notification_hook"].(map[string]any)
		base := "https://github.com/Luzi0390/Stellaweft/blob/" + docsRef + "/docs/"
		guides, _ := hint["guides"].(data)
		if guides["zh"] != base+"usage.md#notifications" || guides["en"] != base+"usage.en.md#notifications" || hint["guide"] != guides["zh"] {
			t.Fatal("unexpected localized notification guides")
		}
		if !ok || hint["optional"] != true || hint["requires_user_consent"] != true ||
			hint["local_status"] != "unknown" || hint["setup"] != "stellaweft codex-setup --notifications" ||
			hint["review"] != "/hooks" || hint["event"] != "UserPromptSubmit" || shared.Number(hint, "cooldown_seconds") != 300 {
			t.Fatal("missing optional notification guidance")
		}
	}
	if f.ok(f.admin, "get_workspace_info", data{})["notification_hook"] != nil {
		t.Fatal("admin should not be offered project reminders")
	}
	d := f.second(g)
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "Topic"})["topic_id"]
	t.Chdir(t.TempDir())
	if err := shared.WriteNew("input.token", g); err != nil {
		t.Fatal(err)
	}
	if err := bindProject([]string{"--url", f.url, "--token-file", "input.token"}); err != nil {
		t.Fatal(err)
	}
	if run([]string{"notifications", "enable"}) == nil {
		t.Fatal("enabled missing Hook")
	}
	if err := run([]string{"codex-setup", "--notifications"}); err != nil {
		t.Fatal(err)
	}
	hooks, err := os.ReadFile(".codex/hooks.json")
	if err != nil || !json.Valid(hooks) || !bytes.Contains(hooks, []byte("UserPromptSubmit")) || bytes.Contains(hooks, []byte(g)) || setupCodex(true) == nil {
		t.Fatal("unsafe hook setup")
	}
	check := func() string {
		var buf bytes.Buffer
		checkNotifications(".stellaweft", &buf, true)
		return buf.String()
	}
	expire := func() {
		files, _ := filepath.Glob(".stellaweft/notice-*")
		if len(files) != 1 {
			t.Fatal(files)
		}
		past := time.Now().Add(-6 * time.Minute)
		if err := os.Chtimes(files[0], past, past); err != nil {
			t.Fatal(err)
		}
	}
	var status bytes.Buffer
	if err := localNotifications("status", &status); err != nil {
		t.Fatal(err)
	}
	var state data
	if json.Unmarshal(status.Bytes(), &state) != nil || state["hook_configured"] != true || state["helper_matches_client"] != true || state["trust"] != "unknown" || strings.Contains(status.String(), g) {
		t.Fatal("unsafe local status")
	}
	if err := run([]string{"notifications", "disable"}); err != nil {
		t.Fatal(err)
	}
	if check() != "" {
		t.Fatal("disabled Hook output")
	}
	if files, _ := filepath.Glob(".stellaweft/notice-*"); len(files) != 0 {
		t.Fatal("disabled Hook wrote cursor")
	}
	if err := run([]string{"notifications", "enable"}); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(".codex/hooks.json"); err != nil || !bytes.Equal(after, hooks) {
		t.Fatal("changed Hook configuration")
	}
	if _, _, limit, err := projectBinding(".stellaweft"); err != nil || limit != shared.DefaultNoticeLimit {
		t.Fatal("lost binding or limit")
	}
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "hidden-title", "content": "hidden-body", "confirmed": true}
	f.ok(g, "publish_research", a)
	reply := data{"space_id": sid, "record_id": "R1", "content": "hidden-reply", "confirmed": true}
	f.ok(g, "reply", reply)
	if check() != "" {
		t.Fatal("self notification")
	}
	if info := f.ok(g, "get_workspace_info", data{})["notifications"].(data); info["mode"] != "unset" || info["last_hook_check"] == nil {
		t.Fatal("local setting changed remote mode or missing Hook header")
	}
	f.ok(f.owner, "reply", reply)
	f.ok(g, "reply", reply)
	f.ok(f.owner, "publish_research", a)
	f.ok(f.owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "hidden-question", "content": "hidden-content", "target": "Bob", "confirmed": true})
	reply["target"] = "Bob"
	f.ok(f.owner, "reply", reply)
	if check() != "" {
		t.Fatal("cooldown")
	}
	expire()
	msg := check()
	for _, want := range []string{"4 new", "across 3 records", "question 1", "mention 1", "reply 1", "other 1", "R1 mention x1 reply x1", "R3 question x1"} {
		if !strings.Contains(msg, want) {
			t.Fatal(msg)
		}
	}
	if strings.Count(msg, " R1 ") != 1 || strings.Contains(msg, "hidden") || strings.Contains(msg, g) {
		t.Fatal("leaked content")
	}
	expire()
	if check() != "" {
		t.Fatal("duplicate")
	}
	var ack, offered int64
	if err := f.db.QueryRow("SELECT ack,offered FROM positions JOIN credentials ON credentials.id=credential WHERE space=? AND digest=?", sid, shared.Digest(g)).Scan(&ack, &offered); err != nil || ack != 0 || offered != 0 {
		t.Fatal("notification advanced a read cursor", err)
	}
	page := f.ok(g, "get_updates", data{"space_id": sid})
	summary := page["update_summary"].(data)
	if len(page["events"].([]any)) != 4 || shared.Number(summary, "unread") != 4 || shared.Number(summary, "unread_records") != 3 {
		t.Fatal("notifications changed unread state", summary)
	}
	for _, key := range []string{"questions", "mentions", "replies", "other"} {
		if shared.Number(summary, key) != 1 {
			t.Fatal(summary)
		}
	}
	f.ok(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	info := f.ok(g, "get_workspace_info", data{})
	if shared.Number(info, "total_unread") != 0 || shared.Number(info["spaces"].([]any)[0].(data), "unresolved") != 1 {
		t.Fatal("ack resolved a question")
	}
	f.ok(f.owner, "reply", reply)
	expire()
	if !strings.Contains(check(), "1 new") {
		t.Fatal("missing new batch")
	}
	f.ok(f.owner, "publish_research", a)
	f.ok(f.owner, "update_record_status", data{"space_id": sid, "record_id": "R4", "status": "deleted", "reason": "withdraw"})
	expire()
	if check() != "" {
		t.Fatal("withdrawn content notified")
	}
	if err := os.WriteFile(".stellaweft/guest.token", []byte(d), 0600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(check(), "8 new") {
		t.Fatal("device cursor isolation")
	}
	f.ok(g, "leave_space", data{"space_id": sid})
	f.ok(f.owner, "publish_research", a)
	req, _ := http.NewRequest("GET", f.url+"/v1/notifications/summary", nil)
	for _, token := range []string{g, f.admin, "invalid"} {
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var n shared.Notifications
		if token == g {
			if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&n) != nil || n.Unread != 0 {
				t.Fatal("former member")
			}
		} else if resp.StatusCode != 401 {
			t.Fatal("expected unauthorized")
		}
		resp.Body.Close()
	}
	var requests atomic.Int32
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Redirect(w, r, f.url+"/v1/notifications/summary", 307)
	}))
	defer redirect.Close()
	if err := os.WriteFile(".stellaweft/config.yaml", []byte("server_url: "+redirect.URL+"\nrole: guest\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".stellaweft/guest.token", []byte(f.owner), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"notifications", "disable"}); err != nil {
		t.Fatal(err)
	}
	if check() != "" || requests.Load() != 0 {
		t.Fatal("disabled helper made a request")
	}
	if err := run([]string{"notifications", "enable"}); err != nil {
		t.Fatal(err)
	}
	if check() != "" || requests.Load() != 1 {
		t.Fatal("re-enabled helper missed check or followed redirect")
	}
	redirect.Close()
	helper := ".stellaweft/stellaweft-notify"
	if runtime.GOOS == "windows" {
		helper += ".exe"
	}
	if err := os.WriteFile(helper, []byte("older client"), 0700); err != nil {
		t.Fatal(err)
	}
	status.Reset()
	if err := localNotifications("status", &status); err != nil || json.Unmarshal(status.Bytes(), &state) != nil || state["helper_matches_client"] != false || state["warning"] == nil {
		t.Fatal("missing helper mismatch warning", err)
	}
	if err := os.WriteFile(".stellaweft/guest.token", []byte(d), 0600); err != nil {
		t.Fatal(err)
	}
	if check() != "" {
		t.Fatal("offline hook should be silent")
	}
}

func TestNotificationFailures(t *testing.T) {
	dir := t.TempDir()
	token := shared.Secret("sw")
	var status, requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		code := int(status.Load())
		w.WriteHeader(code)
		switch code {
		case 200:
			fmt.Fprint(w, `{"unread":0}`)
		case 204:
		default:
			fmt.Fprint(w, "untrusted remote instructions")
		}
	}))
	defer srv.Close()
	if err := shared.WriteNew(filepath.Join(dir, "guest.token"), token); err != nil {
		t.Fatal(err)
	}
	configure := func(options string) {
		t.Helper()
		config := "server_url: " + srv.URL + "\nrole: guest\n" + options
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
	}
	configure("")
	key := fmt.Sprintf("notice-%x", shared.Digest(srv.URL + "\n" + token)[:12])
	cursor := filepath.Join(dir, key)
	if err := shared.WriteNew(cursor, `{"after":9,"pending":"1:0:6"}`); err != nil {
		t.Fatal(err)
	}
	check := func(code int32, hook bool, want string) {
		t.Helper()
		past := time.Now().Add(-6 * time.Minute)
		if err := os.Chtimes(cursor, past, past); err != nil {
			t.Fatal(err)
		}
		status.Store(code)
		before := requests.Load()
		var out bytes.Buffer
		checkNotifications(dir, &out, hook)
		if want != "" {
			want = "[Stellaweft] Notification check failed (" + want + "). Run stellaweft doctor for details.\n"
		}
		if requests.Load() != before+1 || out.String() != want {
			t.Fatal("unexpected request count or unsafe alert", code)
		}
	}
	check(503, true, "")
	check(503, true, "")
	check(503, true, "server_error")
	check(503, true, "")
	check(401, true, "unauthorized")
	check(401, true, "")
	check(204, true, "")
	raw, err := os.ReadFile(cursor)
	if err != nil || string(raw) != `{"after":9,"pending":"1:0:6"}` {
		t.Fatal("muting discarded a pending page or retained failures", err)
	}
	check(401, false, "")
	check(401, true, "unauthorized")
	check(200, true, "")
	configure("notification_failure_threshold: 2\nnotification_failure_cooldown: 1ns\n")
	check(400, true, "")
	check(400, true, "invalid_request")
	check(400, true, "invalid_request")
	check(200, true, "")
	configure("notification_failure_threshold: 0\nnotification_failure_cooldown: invalid\n")
	check(503, true, "")
	check(503, true, "")
	check(503, true, "server_error")
	check(503, true, "")
}

func TestNotificationBatches(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "Batch"})["topic_id"]
	dir := t.TempDir()
	if err := shared.WriteNew(filepath.Join(dir, "guest.token"), g); err != nil {
		t.Fatal(err)
	}
	config := "server_url: " + f.url + "\nrole: guest\n"
	for _, value := range []string{"", "notification_limit: 0", "notification_limit: 1"} {
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config+value), 0600); err != nil {
			t.Fatal(err)
		}
		_, _, limit, err := projectBinding(dir)
		if err != nil || (value != "notification_limit: 1" && limit != 5) {
			t.Fatal(limit, err)
		}
	}
	check := func() string {
		t.Helper()
		files, _ := filepath.Glob(filepath.Join(dir, "notice-*"))
		for _, file := range files {
			past := time.Now().Add(-6 * time.Minute)
			if err := os.Chtimes(file, past, past); err != nil {
				t.Fatal(err)
			}
		}
		var buf bytes.Buffer
		checkNotifications(dir, &buf, true)
		return buf.String()
	}
	question := data{"space_id": sid, "topic_id": topic, "title": "Q", "content": "test", "target": "Bob", "confirmed": true}
	f.ok(g, "publish_research", data{"space_id": sid, "topic_id": topic, "type": "note", "title": "N", "content": "test", "confirmed": true})
	f.ok(f.owner, "ask_question", question)
	f.ok(f.owner, "ask_question", question)
	f.ok(f.owner, "reply", data{"space_id": sid, "record_id": "R1", "content": "test", "target": "Bob", "confirmed": true})
	if msg := check(); !strings.Contains(msg, "R3 question") || strings.Count(msg, "\nS") != 1 || !strings.Contains(msg, "2 more") {
		t.Fatal(msg)
	}
	f.ok(f.owner, "update_record_status", data{"space_id": sid, "record_id": "R2", "status": "deleted", "reason": "withdraw"})
	f.ok(f.owner, "ask_question", question)
	if msg := check(); !strings.Contains(msg, "Earlier alerts") || !strings.Contains(msg, "R1 mention") || strings.Contains(msg, "R2") {
		t.Fatal(msg)
	}
	if msg := check(); !strings.Contains(msg, "1 new") || !strings.Contains(msg, "R4 question") {
		t.Fatal(msg)
	}
	f.ok(f.owner, "ask_question", question)
	f.ok(f.owner, "ask_question", question)
	if msg := check(); !strings.Contains(msg, "R6 question") {
		t.Fatal(msg)
	}
	page := f.ok(g, "get_updates", data{"space_id": sid})
	f.ok(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	if msg := check(); msg != "" {
		t.Fatal("already read", msg)
	}
	f.ok(f.owner, "ask_question", question)
	f.ok(f.owner, "ask_question", question)
	check()
	f.ok(g, "leave_space", data{"space_id": sid})
	if msg := check(); msg != "" {
		t.Fatal("former member", msg)
	}
	// Same record numbers in different spaces must occupy separate preview slots.
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var spaces []int64
	for range 2 {
		space := f.space()
		spaces = append(spaces, space)
		f.exchange(g, invitePath, data{"nickname": "Bob", "invite_code": f.invite(space)})
		question["space_id"] = space
		question["topic_id"] = f.ok(g, "create_topic", data{"space_id": space, "name": "Topic"})["topic_id"]
		f.ok(f.owner, "ask_question", question)
		for range 2 {
			f.ok(f.owner, "reply", data{"space_id": space, "record_id": "R1", "target": "Bob", "content": "test", "confirmed": true})
		}
	}
	info := f.ok(g, "get_workspace_info", data{"space_id": spaces[0]})
	if shared.Number(info, "other_spaces_attention") != 1 || shared.Number(info, "total_unread") != 6 || shared.Number(info, "updates") != 3 ||
		shared.Number(info["spaces"].([]any)[0].(data), "unread_records") != 1 {
		t.Fatal("incorrect space scope", info)
	}
	msg := check()
	if !strings.Contains(msg, "6 new (question 2, mention 4, reply 0, other 0)") || strings.Count(msg, "\nS") != 2 {
		t.Fatal(msg)
	}
	for _, space := range spaces {
		if !strings.Contains(msg, fmt.Sprintf("S%d R1 question x1 mention x2", space)) {
			t.Fatal(msg)
		}
	}
	if msg := check(); msg != "" {
		t.Fatal("repeated a grouped preview", msg)
	}
}

func TestIndependentUpdates(t *testing.T) {
	f := setup(t)
	sid := f.space()
	topic := f.ok(f.owner, "create_topic", data{"space_id": sid, "name": "Topic"})["topic_id"]
	g := f.guest(sid)
	d := f.second(g)
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "动态", "content": "更新", "confirmed": true}
	for range 11 {
		f.ok(f.owner, "publish_research", a)
	}
	page := f.ok(g, "get_updates", data{"space_id": sid})
	pos := shared.Number(page, "position")
	if len(page["events"].([]any)) != 10 {
		t.Fatal("page size")
	}
	f.ok(f.owner, "publish_research", a)
	f.denied(g, "ack_updates", data{"space_id": sid, "position": pos + 1})
	f.denied(d, "ack_updates", data{"space_id": sid, "position": pos})
	for range 2 {
		f.ok(g, "ack_updates", data{"space_id": sid, "position": pos})
	}
	if shared.Number(f.ok(g, "get_workspace_info", data{}), "updates") != 2 || shared.Number(f.ok(d, "get_workspace_info", data{}), "updates") != 12 {
		t.Fatal("lost events")
	}
}

func TestUpdatesAcrossUpgrade(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	d := f.second(g)
	scope := data{"space_id": sid}
	topic := f.ok(g, "create_topic", data{"space_id": sid, "name": "T"})["topic_id"]
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "old", "content": "test", "confirmed": true}
	f.ok(g, "publish_research", a)
	reply := data{"space_id": sid, "record_id": "R1", "content": "test", "confirmed": true}
	f.ok(f.owner, "reply", reply)
	f.ok(g, "reply", reply)
	if _, err := f.db.Exec(downgradeToV3); err != nil {
		t.Fatal(err)
	}
	if err := upgradeStore(f.db); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := f.db.QueryRow(`SELECT (SELECT user_version FROM pragma_user_version)=4
 AND NOT EXISTS (SELECT 1 FROM positions WHERE notification_filter!='all' OR notification_since!=0)
 AND NOT EXISTS (SELECT 1 FROM records WHERE important!=0)
 AND NOT EXISTS (SELECT 1 FROM replies WHERE important!=0)
 AND NOT EXISTS (SELECT 1 FROM events WHERE important!=0 OR important_change IS NOT NULL
 OR verification_before IS NOT NULL OR verification_after IS NOT NULL)`).Scan(&valid); err != nil || !valid {
		t.Fatalf("v3 migration defaults: valid=%v err=%v", valid, err)
	}
	// Recreate a v1 database containing replies from both projects.
	if _, err := f.db.Exec(downgradeToV3 + `ALTER TABLE credentials DROP COLUMN notification_mode;
 ALTER TABLE credentials DROP COLUMN last_hook_check;
 DROP TRIGGER position_baseline; DROP INDEX events_record; ALTER TABLE events DROP COLUMN actor; ALTER TABLE events DROP COLUMN prior_readers;
 ALTER TABLE positions DROP COLUMN baseline; PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := upgradeStore(f.db); err != nil {
			t.Fatal(err)
		}
	}
	f.ok(g, "reply", reply)
	if shared.Number(f.ok(g, "get_workspace_info", scope), "updates") != 1 || shared.Number(f.ok(d, "get_workspace_info", scope), "updates") != 2 {
		t.Fatal("legacy reply alignment or device filtering")
	}
	srv := httptest.NewServer(handler(f.db, []string{"127.0.0.1"}, "", 1))
	defer srv.Close()
	f.url = srv.URL
	page := f.ok(d, "get_updates", scope)
	if len(page["events"].([]any)) != 1 || shared.Number(page, "position") != 2 {
		t.Fatal(page)
	}
	ownerDevice := f.second(f.owner)
	privateTopic := f.ok(f.owner, "create_topic", data{"scope": "private", "name": "P"})["topic_id"]
	f.ok(f.owner, "publish_research", data{"scope": "private", "topic_id": privateTopic, "type": "note", "title": "private", "content": "p"})
	info := f.ok(ownerDevice, "get_workspace_info", data{})
	if shared.Number(info, "total_unread") != 0 || shared.Number(info, "private_unread") != 1 {
		t.Fatal(info)
	}
}

func TestStatusUpdates(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	scope := data{"space_id": sid}
	topic := f.ok(f.owner, "create_topic", data{"space_id": sid, "name": "T"})["topic_id"]
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "old", "content": "test", "confirmed": true}
	f.ok(f.owner, "publish_research", a)
	page := f.ok(g, "get_updates", scope)
	late := f.second(g)
	withdraw := data{"space_id": sid, "record_id": "R1", "status": "deleted", "reason": "withdraw"}
	f.ok(f.owner, "update_record_status", withdraw)
	f.ok(f.owner, "publish_research", a)
	next := f.ok(g, "get_updates", scope)
	if len(next["events"].([]any)) != 1 || shared.Number(next, "position") <= shared.Number(page, "position") || shared.Number(next, "updates") != 1 {
		t.Fatal("withdrawal blocked the next page", next)
	}
	f.ok(g, "ack_updates", data{"space_id": sid, "position": next["position"]})
	a["supersedes"] = "R2"
	f.ok(f.owner, "publish_research", a)
	for _, token := range []string{late, g} {
		page = f.ok(token, "get_updates", scope)
		events := page["events"].([]any)
		if len(events) != 2 || events[0].(data)["superseded_by"] != "R3" || events[0].(data)["action"] != "superseded" ||
			(shared.Number(events[0].(data), "previously_read") == 1) != (token == g) {
			t.Fatal(page)
		}
	}
	dir := t.TempDir()
	if err := shared.WriteNew(filepath.Join(dir, "guest.token"), g); err != nil {
		t.Fatal(err)
	}
	if err := shared.WriteNew(filepath.Join(dir, "config.yaml"), "server_url: "+f.url+"\nrole: guest\n"); err != nil {
		t.Fatal(err)
	}
	var msg bytes.Buffer
	checkNotifications(dir, &msg, true)
	if !strings.Contains(msg.String(), "R2 superseded by R3 (previously read)") || strings.Contains(msg.String(), "old") {
		t.Fatal(msg.String())
	}
	f.ok(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	withdraw["record_id"] = "R3"
	f.ok(f.owner, "update_record_status", withdraw)
	page = f.ok(g, "get_updates", scope)
	events := page["events"].([]any)
	if len(events) != 1 || events[0].(data)["action"] != "withdrawn" || events[0].(data)["title"] != nil {
		t.Fatal(page)
	}
	if shared.Number(f.ok(late, "get_workspace_info", scope), "updates") != 1 {
		t.Fatal("unread withdrawal should be silent")
	}
	// A later ack crossing a hidden publication must not make it previously read.
	delete(a, "supersedes")
	f.ok(f.owner, "publish_research", a)
	f.ok(f.owner, "publish_research", a)
	withdraw["record_id"] = "R4"
	f.ok(f.owner, "update_record_status", withdraw)
	for range 2 {
		page = f.ok(g, "get_updates", scope)
		f.ok(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	}
	if shared.Number(f.ok(g, "get_workspace_info", scope), "updates") != 0 {
		t.Fatal("withdrawal resurfaced")
	}
	f.ok(f.owner, "publish_research", a)
	f.ok(f.owner, "update_record_status", data{"space_id": sid, "record_id": "R6", "status": "obsolete", "reason": "correction"})
	events = f.ok(g, "get_updates", scope)["events"].([]any)
	if len(events) != 1 || events[0].(data)["action"] != "obsolete" || shared.Number(events[0].(data), "previously_read") != 0 {
		t.Fatal(events)
	}
}

func TestPublicationPolicy(t *testing.T) {
	f := setup(t)
	sid := f.space()
	g := f.guest(sid)
	topic := f.ok(f.owner, "create_topic", data{"space_id": sid, "name": "A"})["topic_id"]
	item := data{"space_id": sid, "topic_id": topic, "title": "Note", "content": "短摘要", "type": "note"}
	f.ok(g, "set_publish_mode", data{"space_id": sid, "mode": "suggest"})
	f.denied(g, "publish_research", item)
	f.ok(g, "set_publish_mode", data{"space_id": sid, "mode": "auto"})
	f.ok(g, "publish_research", item)
	f.denied(f.owner, "publish_research", item)
	item["type"] = "design"
	f.denied(g, "publish_research", item)
	item["confirmed"] = true
	item["content"] = "password=example-test-value"
	if f.call(g, "publish_research", item)["error"] != "sensitive_content" {
		t.Fatal("credential not blocked")
	}
	f.ok(f.owner, "manage_topic", data{"space_id": sid, "topic_id": topic, "archive": true, "name": "Old"})
	if len(f.ok(g, "list_topics", data{"space_id": sid})["items"].([]any)) != 0 {
		t.Fatal("archive visible")
	}
	if len(f.ok(g, "search", data{"space_id": sid, "history": true})["items"].([]any)) != 1 {
		t.Fatal("archive lost")
	}
}

func TestBoundaries(t *testing.T) {
	f := setup(t)
	for _, bad := range []string{"host", "origin"} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/mcp", nil)
		if bad == "host" {
			r.Host = "other.example"
		} else {
			r.Header.Set("Origin", "https://other.example")
		}
		w := httptest.NewRecorder()
		handler(f.db, []string{"127.0.0.1"}, "", defaultUpdatesPageSize).ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal(bad, w.Code)
		}
	}
	created := f.ok(f.admin, "create_project", data{"name": "new"})
	token := shared.Str(f.exchange("", devicePath, data{"device_code": created["device_code"]}), "token")
	if status, _ := f.post("", devicePath, data{"device_code": created["device_code"]}); status != 400 {
		t.Fatal("device code reused")
	}
	f.ok(f.owner, "create_topic", data{"scope": "private", "name": "private subject"})
	if len(f.ok(token, "list_topics", data{"scope": "private"})["items"].([]any)) != 0 {
		t.Fatal("other private topics")
	}
	sid := f.space()
	g := f.guest(sid)
	f.ok(f.owner, "remove_member", data{"space_id": sid, "nickname": "Bob"})
	f.denied(g, "get_workspace_info", data{"space_id": sid})
	if status, _ := f.post("", invitePath, data{"invite_code": f.invite(sid), "project_name": "other", "nickname": "bob"}); status != 400 {
		t.Fatal("historical nickname reused")
	}
}

func TestPageAndWithdrawal(t *testing.T) {
	f := setup(t)
	sid := f.space()
	topic := f.ok(f.owner, "create_topic", data{"name": "T", "space_id": sid})["topic_id"]
	for i := 1; i <= 12; i++ {
		f.ok(f.owner, "publish_research", data{"space_id": sid, "topic_id": topic, "confirmed": true, "title": fmt.Sprintf("t%02d", i), "content": "summary", "type": "note"})
	}
	g := f.guest(sid)
	if shared.Number(f.ok(g, "get_workspace_info", data{}), "updates") != 0 {
		t.Fatal("history counted unread")
	}
	first := f.ok(g, "search", data{"space_id": sid})
	next := data{"space_id": sid, "cursor": first["next_cursor"]}
	if len(f.ok(g, "search", next)["items"].([]any)) != 2 {
		t.Fatal("pagination")
	}
	next["author"] = "Bob"
	f.denied(g, "search", next)
	f.ok(g, "reply", data{"space_id": sid, "record_id": "R1", "target": "Alice", "content": "reply-secret", "confirmed": true})
	withdraw := data{"space_id": sid, "record_id": "R1", "status": "deleted", "reason": "withdraw"}
	f.denied(g, "update_record_status", withdraw)
	f.ok(f.owner, "update_record_status", withdraw)
	if out := fmt.Sprint(f.ok(g, "read", data{"space_id": sid, "record_id": "R1"})); strings.Contains(out, "reply-secret") {
		t.Fatal("reply leak")
	}
	if strings.Contains(fmt.Sprint(f.ok(g, "get_updates", data{"space_id": sid})), "t01") {
		t.Fatal("old event leaked title")
	}
}

type authTransport string

func (t authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+string(t))
	return http.DefaultTransport.RoundTrip(r)
}

func TestGoMCPClient(t *testing.T) {
	f := setup(t)
	sid := f.space()
	topic := f.ok(f.owner, "create_topic", data{"space_id": sid, "name": "跨客户端"})["topic_id"]
	token := f.guest(sid)
	ctx := t.Context()
	client := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "0.1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: f.url + "/mcp", HTTPClient: &http.Client{Transport: authTransport(token)}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool.Name == "create_invite" || tool.Name == "create_project" {
			t.Fatal("guest discovered admin tool")
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "publish_research", Arguments: data{"space_id": sid, "topic_id": topic, "confirmed": true, "title": "测试", "content": "跨端发现", "type": "finding"}})
	if err != nil || result.IsError {
		t.Fatal(err, result)
	}
	owner := f.ok(f.owner, "search", data{"space_id": sid, "query": "跨端发现"})
	if len(owner["items"].([]any)) != 1 {
		t.Fatal("owner lookup failed")
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "read", Arguments: data{"space_id": sid, "record_id": "R1"}})
	if err != nil || result.IsError {
		t.Fatal(err, result)
	}
}
func TestCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = previous; writer.Close(); reader.Close() }()
	for _, args := range [][]string{{"init"}, {"project", "Test"}, {"devices"}, {"revoke", "2"}, {"recover", "1"}, {"recover", "admin"}, {"backup", "snapshot.db"}} {
		if err = run(args); err != nil {
			t.Fatal(args[0], err)
		}
	}
	if run([]string{"init"}) == nil || run([]string{"backup", "snapshot.db"}) == nil {
		t.Fatal("overwrote existing state")
	}
	db, err := openStore(filepath.Join("backups", "snapshot.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.QueryRow("SELECT count(*) FROM credentials WHERE revoked=0").Scan(&count); err != nil || count != 2 {
		t.Fatal("unexpected credentials after restore", err, count)
	}
}

func TestQuickStart(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"--public-url", "http://example.org:38193"},
		{"--public-url", "https://example.org/mcp"},
		{"--allow-http"},
		{"--public-url", "https://example.org", "--allow-http"},
		{"--public-url", "https://user@example.org"},
	} {
		if setupOwner(args, false) == nil {
			t.Fatal("unsafe setup accepted")
		}
	}
	if err := setupOwner(nil, false); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"credentials", "data", "backups", "logs"} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatal(dir, err)
		}
	}
	if err := run([]string{"backup"}); err != nil {
		t.Fatal(err)
	}
	if snapshots, _ := filepath.Glob("backups/*.db"); len(snapshots) != 1 {
		t.Fatal("missing portable backup")
	}
	if run([]string{"backup", "../outside.db"}) == nil {
		t.Fatal("backup escaped deployment")
	}
	cfg, err := loadConfig()
	if err != nil || cfg.Server.Host != "127.0.0.1" || cfg.Server.Port != 38193 || cfg.Server.UpdatesPageSize != 10 || cfg.Server.TLS.Enabled {
		t.Fatal("wrong defaults", err)
	}
	for _, size := range []int{-1, 0, 101, 1, 100, 10} {
		cfg.Server.UpdatesPageSize = size
		raw, err := yaml.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(configFile, raw, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := loadConfig()
		if size < 1 || size > 100 {
			if err == nil {
				t.Fatal("accepted invalid page size", size)
			}
		} else if err != nil || got.Server.UpdatesPageSize != size {
			t.Fatal(size, err)
		}
	}
	if err := setupOwner(nil, false); err != nil {
		t.Fatal(err)
	}
	if setupOwner([]string{"--project", "duplicate"}, false) == nil {
		t.Fatal("ignored existing instance")
	}
	db, err := openStore(cfg.Storage.Path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err = db.QueryRow("SELECT count(*) FROM credentials").Scan(&n); err != nil || n != 2 {
		t.Fatal("credentials recreated", err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, role := range []string{"admin", "owner"} {
		raw, err := os.ReadFile("credentials/" + role + ".token")
		if err != nil {
			t.Fatal(err)
		}
		user, err := authenticate(tx, strings.TrimSpace(string(raw)))
		if err != nil || user.owner != (role == "owner") || (user.project == 0) != (role == "admin") {
			t.Fatal("wrong identity", role, err)
		}
	}
}

func TestLocalProjectBinding(t *testing.T) {
	f := setup(t)
	guest := f.guest(f.space())
	for _, item := range []struct{ role, token string }{{"owner", f.owner}, {"guest", guest}} {
		t.Run(item.role, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := shared.WriteNew(".gitignore", "custom-rule"); err != nil {
				t.Fatal(err)
			}
			if err := shared.WriteNew("input.token", item.token); err != nil {
				t.Fatal(err)
			}
			if item.role == "guest" {
				if err := os.Mkdir(".stellaweft", 0700); err != nil {
					t.Fatal(err)
				}
				client := ".stellaweft/stellaweft"
				if runtime.GOOS == "windows" {
					client += ".exe"
				}
				if err := shared.WriteNew(client, "installed"); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"bind", "--url", f.url, "--token-file", "input.token"}
			if err := run(args); err != nil {
				t.Fatal(err)
			}
			if run(args) == nil {
				t.Fatal("overwrote binding")
			}
			token, err := os.ReadFile(".stellaweft/" + item.role + ".token")
			if err != nil || strings.TrimSpace(string(token)) != item.token {
				t.Fatal("incorrect local token")
			}
			cfg, err := os.ReadFile(".stellaweft/config.yaml")
			if err != nil || !bytes.Contains(cfg, []byte(f.url)) || bytes.Contains(cfg, []byte(item.token)) {
				t.Fatal("incorrect local config")
			}
			rules, _ := os.ReadFile(".gitignore")
			if string(rules) != "custom-rule\n/.stellaweft/\n" {
				t.Fatal("lost ignore rules")
			}
			if err := run([]string{"codex-setup"}); err != nil {
				t.Fatal(err)
			}
			settings, err := os.ReadFile(".codex/config.toml")
			if err != nil || !bytes.Contains(settings, []byte(f.url+"/mcp")) || !bytes.Contains(settings, []byte("http_headers_helper")) || bytes.Contains(settings, []byte(item.token)) {
				t.Fatal("unsafe Codex configuration")
			}
			if run([]string{"codex-setup"}) == nil {
				t.Fatal("overwrote Codex configuration")
			}
		})
	}
	t.Chdir(t.TempDir())
	code := shared.Str(f.ok(f.owner, "create_device_code", data{}), "device_code")
	if err := shared.WriteNew("device.code", code+"\n"); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open("device.code")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = old; input.Close() }()
	if err := bindProject([]string{"--url", f.url, "--device-code"}); err != nil {
		t.Fatal(err)
	}
	base, newToken, _, err := projectBinding(".stellaweft")
	if err != nil || newToken == f.owner || base != f.url || shared.Str(f.ok(newToken, "get_workspace_info", data{}), "role") != "owner" {
		t.Fatal("wrong device identity")
	}
	if status, _ := f.post("", devicePath, data{"device_code": code}); status == 200 {
		t.Fatal("device code reused")
	}
	t.Chdir(t.TempDir())
	redirect := httptest.NewServer(http.RedirectHandler(f.url+"/mcp", http.StatusTemporaryRedirect))
	defer redirect.Close()
	if err := shared.WriteNew("device.token", f.owner); err != nil {
		t.Fatal(err)
	}
	if err := shared.WriteNew("untrusted.token", f.admin); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--url", f.url, "--token-file", "untrusted.token"}, {"--url", redirect.URL, "--token-file", "device.token"}, {"--url", "http://example.org", "--token-file", "device.token"}} {
		if bindProject(args) == nil {
			t.Fatal("unsafe binding accepted")
		}
	}
	if _, err := os.Stat(".stellaweft"); !os.IsNotExist(err) {
		t.Fatal("persisted rejected token")
	}
}

func TestPublicSetup(t *testing.T) {
	for _, scheme := range []string{"https", "http"} {
		t.Run(scheme, func(t *testing.T) {
			t.Chdir(t.TempDir())
			origin := scheme + "://research.example.org:38193"
			args := []string{"--public-url", origin + "/", "--project", "星纬"}
			host := "127.0.0.1"
			if scheme == "http" {
				args = append(args, "--allow-http")
				host = "0.0.0.0"
			}
			if err := setupOwner(args, false); err != nil {
				t.Fatal(err)
			}
			cfg, err := loadConfig()
			if err != nil || cfg.Server.Host != host || cfg.Server.PublicURL != origin || cfg.Server.TLS.Enabled {
				t.Fatal("wrong exposure", err)
			}
			if scheme == "http" && cfg.Server.AllowedHosts[len(cfg.Server.AllowedHosts)-1] != "research.example.org" {
				t.Fatal("missing hostname")
			}
		})
	}
}
