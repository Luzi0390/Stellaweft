package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
	"stellaweft/tests/integration"
)

func TestClientCompatibility(t *testing.T) {
	for _, tc := range []struct {
		current, minimum, recommended, status string
		required, optional                    bool
	}{
		{"0.2.9", "0.3.0", "0.4.0", "below_minimum", true, false},
		{"0.3.0", "0.3.0", "0.4.0", "compatible", false, true},
		{"0.4.0", "0.3.0", "0.4.0", "compatible", false, false},
		{"0.10.0", "0.3.0", "0.4.0", "compatible", false, false},
		{"0.4.0", "", "", "unknown", false, false},
		{"0.4.0", "0.5.0", "0.3.0", "unknown", false, false},
		{"0.4.0", "0.3.0", "untrusted message", "unknown", false, false},
	} {
		policy := data{"minimum_version": tc.minimum, "recommended_version": tc.recommended}
		got, hint := clientCompatibility(tc.current, data{"server": data{"version": "9.0.0", "client": policy}})
		if got["status"] != tc.status || got["upgrade_required"] != tc.required || got["upgrade_recommended"] != tc.optional ||
			(hint != "") != (tc.required || tc.optional) || strings.Contains(fmt.Sprint(got), "untrusted") {
			t.Errorf("version %s, policy %v: %v, %q", tc.current, policy, got, hint)
		}
	}
}

func TestHealthAndDoctor(t *testing.T) {
	f := integration.Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	f.OK(g, "set_notification_mode", data{"mode": "hook"})
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "secret topic"})["topic_id"]
	f.OK(f.Owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "private title", "content": "private body", "target": "Bob", "confirmed": true})
	t.Chdir(t.TempDir())
	var report bytes.Buffer
	if err := doctor(&report, true); err == nil || !strings.Contains(report.String(), "binding_missing") {
		t.Fatal("unbound doctor")
	}
	if err := shared.WriteNew("input.token", g); err != nil {
		t.Fatal(err)
	}
	if err := bindProject([]string{"--url", f.URL, "--token-file", "input.token"}); err != nil {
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
		if machine {
			policy, _ := result["compatibility"].(data)
			if policy["current"] != version || policy["status"] != "compatible" || policy["upgrade_required"] != false || policy["upgrade_recommended"] != false {
				t.Fatal("unexpected client diagnosis", policy)
			}
		}
		for _, want := range []string{"health", "notification_endpoint", "hook_missing", "mcp_auth", "plaintext_http", version} {
			if !strings.Contains(report.String(), want) {
				t.Fatal("missing check", want)
			}
		}
		for _, secret := range []string{g, "Bob", "private title", "private body", "secret topic", f.URL} {
			if strings.Contains(report.String(), secret) {
				t.Fatal("sensitive diagnostic output")
			}
		}
	}
	info := f.OK(g, "get_workspace_info", data{})
	if info["notifications"].(data)["last_hook_check"] != nil || shared.Number(info, "total_unread") != 1 {
		t.Fatal("diagnostic changed reminders")
	}
	if files, _ := filepath.Glob(".stellaweft/notice-*"); len(files) != 0 {
		t.Fatal("diagnostic wrote a cursor")
	}
	var offered int
	if err := f.DB.QueryRow("SELECT offered FROM positions WHERE credential=? AND space=?", info["credential_id"], sid).Scan(&offered); err != nil || offered != 0 {
		t.Fatal("diagnostic offered a page", err)
	}
	f.OK(f.Admin, "revoke_device", data{"credential_id": info["credential_id"]})
	var alert bytes.Buffer
	checkNotifications(".stellaweft", &alert, true)
	if !strings.Contains(alert.String(), "unauthorized") {
		t.Fatal("missing immediate credential alert")
	}
	cursor := filepath.Join(".stellaweft", noticeKey(f.URL, g))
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

	h := server.Handler(f.DB, []string{"127.0.0.1"}, "", 10)
	check := func(method string, status int, body string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "http://127.0.0.1/v1/health", nil))
		if w.Code != status || w.Body.String() != body {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check("GET", 200, `{"status":"ok","web":"disabled"}`+"\n")
	check("POST", 405, "GET required\n")
	if err := f.DB.Close(); err != nil {
		t.Fatal(err)
	}
	check("GET", 503, `{"status":"unavailable"}`)
}

func TestNotificationHook(t *testing.T) {
	f := integration.Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	for _, token := range []string{f.Owner, g} {
		info := f.OK(token, "get_workspace_info", data{})
		hint, ok := info["notification_hook"].(map[string]any)
		base := "https://github.com/Luzi0390/Stellaweft/blob/main/docs/"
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
	if f.OK(f.Admin, "get_workspace_info", data{})["notification_hook"] != nil {
		t.Fatal("admin should not be offered project reminders")
	}
	d := f.Second(g)
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "Topic"})["topic_id"]
	t.Chdir(t.TempDir())
	if err := shared.WriteNew("input.token", g); err != nil {
		t.Fatal(err)
	}
	if err := bindProject([]string{"--url", f.URL, "--token-file", "input.token"}); err != nil {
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
	f.OK(g, "publish_research", a)
	reply := data{"space_id": sid, "record_id": "R1", "content": "hidden-reply", "confirmed": true}
	f.OK(g, "reply", reply)
	if check() != "" {
		t.Fatal("self notification")
	}
	if info := f.OK(g, "get_workspace_info", data{})["notifications"].(data); info["mode"] != "unset" || info["last_hook_check"] == nil {
		t.Fatal("local setting changed remote mode or missing Hook header")
	}
	f.OK(f.Owner, "reply", reply)
	f.OK(g, "reply", reply)
	f.OK(f.Owner, "publish_research", a)
	f.OK(f.Owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "hidden-question", "content": "hidden-content", "target": "Bob", "confirmed": true})
	reply["target"] = "Bob"
	f.OK(f.Owner, "reply", reply)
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
	if err := f.DB.QueryRow("SELECT ack,offered FROM positions JOIN credentials ON credentials.id=credential WHERE space=? AND digest=?", sid, shared.Digest(g)).Scan(&ack, &offered); err != nil || ack != 0 || offered != 0 {
		t.Fatal("notification advanced a read cursor", err)
	}
	page := f.OK(g, "get_updates", data{"space_id": sid})
	summary := page["update_summary"].(data)
	if len(page["events"].([]any)) != 4 || shared.Number(summary, "unread") != 4 || shared.Number(summary, "unread_records") != 3 {
		t.Fatal("notifications changed unread state", summary)
	}
	for _, key := range []string{"questions", "mentions", "replies", "other"} {
		if shared.Number(summary, key) != 1 {
			t.Fatal(summary)
		}
	}
	f.OK(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	info := f.OK(g, "get_workspace_info", data{})
	if shared.Number(info, "total_unread") != 0 || shared.Number(info["spaces"].([]any)[0].(data), "unresolved") != 1 {
		t.Fatal("ack resolved a question")
	}
	f.OK(f.Owner, "reply", reply)
	expire()
	if !strings.Contains(check(), "1 new") {
		t.Fatal("missing new batch")
	}
	f.OK(f.Owner, "publish_research", a)
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R4", "status": "deleted", "reason": "withdraw"})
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
	f.OK(g, "leave_space", data{"space_id": sid})
	f.OK(f.Owner, "publish_research", a)
	req, _ := http.NewRequest("GET", f.URL+"/v1/notifications/summary", nil)
	for _, token := range []string{g, f.Admin, "invalid"} {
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
		http.Redirect(w, r, f.URL+"/v1/notifications/summary", 307)
	}))
	defer redirect.Close()
	if err := os.WriteFile(".stellaweft/config.yaml", []byte("server_url: "+redirect.URL+"\nrole: guest\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".stellaweft/guest.token", []byte(f.Owner), 0600); err != nil {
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
	f := integration.Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "Batch"})["topic_id"]
	dir := t.TempDir()
	if err := shared.WriteNew(filepath.Join(dir, "guest.token"), g); err != nil {
		t.Fatal(err)
	}
	config := "server_url: " + f.URL + "\nrole: guest\n"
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
	f.OK(g, "publish_research", data{"space_id": sid, "topic_id": topic, "type": "note", "title": "N", "content": "test", "confirmed": true})
	f.OK(f.Owner, "ask_question", question)
	f.OK(f.Owner, "ask_question", question)
	f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R1", "content": "test", "target": "Bob", "confirmed": true})
	if msg := check(); !strings.Contains(msg, "R3 question") || strings.Count(msg, "\nS") != 1 || !strings.Contains(msg, "2 more") {
		t.Fatal(msg)
	}
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R2", "status": "deleted", "reason": "withdraw"})
	f.OK(f.Owner, "ask_question", question)
	if msg := check(); !strings.Contains(msg, "Earlier alerts") || !strings.Contains(msg, "R1 mention") || strings.Contains(msg, "R2") {
		t.Fatal(msg)
	}
	if msg := check(); !strings.Contains(msg, "1 new") || !strings.Contains(msg, "R4 question") {
		t.Fatal(msg)
	}
	f.OK(f.Owner, "ask_question", question)
	f.OK(f.Owner, "ask_question", question)
	if msg := check(); !strings.Contains(msg, "R6 question") {
		t.Fatal(msg)
	}
	page := f.OK(g, "get_updates", data{"space_id": sid})
	f.OK(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	if msg := check(); msg != "" {
		t.Fatal("already read", msg)
	}
	f.OK(f.Owner, "ask_question", question)
	f.OK(f.Owner, "ask_question", question)
	check()
	f.OK(g, "leave_space", data{"space_id": sid})
	if msg := check(); msg != "" {
		t.Fatal("former member", msg)
	}
	// Same record numbers in different spaces must occupy separate preview slots.
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	var spaces []int64
	for range 2 {
		space := f.Space()
		spaces = append(spaces, space)
		f.Exchange(g, integration.InvitePath, data{"nickname": "Bob", "invite_code": f.Invite(space)})
		question["space_id"] = space
		question["topic_id"] = f.OK(g, "create_topic", data{"space_id": space, "name": "Topic"})["topic_id"]
		f.OK(f.Owner, "ask_question", question)
		for range 2 {
			f.OK(f.Owner, "reply", data{"space_id": space, "record_id": "R1", "target": "Bob", "content": "test", "confirmed": true})
		}
	}
	info := f.OK(g, "get_workspace_info", data{"space_id": spaces[0]})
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

func TestStatusUpdates(t *testing.T) {
	f := integration.Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	scope := data{"space_id": sid}
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "T"})["topic_id"]
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "old", "content": "test", "confirmed": true}
	f.OK(f.Owner, "publish_research", a)
	page := f.OK(g, "get_updates", scope)
	late := f.Second(g)
	withdraw := data{"space_id": sid, "record_id": "R1", "status": "deleted", "reason": "withdraw"}
	f.OK(f.Owner, "update_record_status", withdraw)
	f.OK(f.Owner, "publish_research", a)
	next := f.OK(g, "get_updates", scope)
	if len(next["events"].([]any)) != 1 || shared.Number(next, "position") <= shared.Number(page, "position") || shared.Number(next, "updates") != 1 {
		t.Fatal("withdrawal blocked the next page", next)
	}
	f.OK(g, "ack_updates", data{"space_id": sid, "position": next["position"]})
	a["supersedes"] = "R2"
	f.OK(f.Owner, "publish_research", a)
	for _, token := range []string{late, g} {
		page = f.OK(token, "get_updates", scope)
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
	if err := shared.WriteNew(filepath.Join(dir, "config.yaml"), "server_url: "+f.URL+"\nrole: guest\n"); err != nil {
		t.Fatal(err)
	}
	var msg bytes.Buffer
	checkNotifications(dir, &msg, true)
	if !strings.Contains(msg.String(), "R2 superseded by R3 (previously read)") || strings.Contains(msg.String(), "old") {
		t.Fatal(msg.String())
	}
	f.OK(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	withdraw["record_id"] = "R3"
	f.OK(f.Owner, "update_record_status", withdraw)
	page = f.OK(g, "get_updates", scope)
	events := page["events"].([]any)
	if len(events) != 1 || events[0].(data)["action"] != "withdrawn" || events[0].(data)["title"] != nil {
		t.Fatal(page)
	}
	if shared.Number(f.OK(late, "get_workspace_info", scope), "updates") != 1 {
		t.Fatal("unread withdrawal should be silent")
	}
	// A later ack crossing a hidden publication must not make it previously read.
	delete(a, "supersedes")
	f.OK(f.Owner, "publish_research", a)
	f.OK(f.Owner, "publish_research", a)
	withdraw["record_id"] = "R4"
	f.OK(f.Owner, "update_record_status", withdraw)
	for range 2 {
		page = f.OK(g, "get_updates", scope)
		f.OK(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	}
	if shared.Number(f.OK(g, "get_workspace_info", scope), "updates") != 0 {
		t.Fatal("withdrawal resurfaced")
	}
	f.OK(f.Owner, "publish_research", a)
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R6", "status": "obsolete", "reason": "correction"})
	events = f.OK(g, "get_updates", scope)["events"].([]any)
	if len(events) != 1 || events[0].(data)["action"] != "obsolete" || shared.Number(events[0].(data), "previously_read") != 0 {
		t.Fatal(events)
	}
}
