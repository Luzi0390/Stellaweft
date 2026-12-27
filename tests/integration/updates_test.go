package integration

import (
	"net/http/httptest"
	"testing"
	"time"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
)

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
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	device := f.Second(g)
	// v2 already has credential-specific read positions.
	if _, err := f.DB.Exec(downgradeToV3 + `ALTER TABLE credentials DROP COLUMN notification_mode;
 ALTER TABLE credentials DROP COLUMN last_hook_check; PRAGMA user_version=2;`); err != nil {
		t.Fatal(err)
	}
	if err := server.UpgradeStore(f.DB); err != nil {
		t.Fatal(err)
	}
	prefs := func(token string) data {
		return f.OK(token, "get_workspace_info", data{})["notifications"].(data)
	}
	set := func(mode string) {
		out := f.OK(g, "set_notification_mode", data{"mode": mode})
		if out["mode"] != mode || prefs(g)["mode"] != mode {
			t.Fatal(out)
		}
	}
	if prefs(g)["mode"] != "unset" || prefs(g)["last_hook_check"] != nil {
		t.Fatal("migration")
	}
	f.denied(f.Admin, "set_notification_mode", data{"mode": "hook"})
	f.denied(g, "set_notification_mode", data{"mode": "auto"})
	f.denied(g, "set_notification_mode", data{"mode": "silent", "credential_id": 1})
	f.denied(g, "set_publish_mode", data{"space_id": sid, "mode": "hook"})
	scope := data{"space_id": sid}
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "preferences"})["topic_id"]
	f.OK(f.Owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "question", "content": "test", "target": "Bob", "confirmed": true})
	check := func(source, suffix string, code int) {
		req := httptest.NewRequest("GET", "http://127.0.0.1/v1/notifications/summary"+suffix, nil)
		req.Header.Set("Authorization", "Bearer "+g)
		req.Header.Set("X-Stellaweft-Client", source)
		w := httptest.NewRecorder()
		server.Handler(f.DB, []string{"127.0.0.1"}, "", server.DefaultUpdatesPageSize).ServeHTTP(w, req)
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
		out := f.OK(g, tool, scope)
		for _, key := range []string{"update_summary", "updates", "mentions", "total_unread", "other_spaces_attention"} {
			if _, ok := out[key]; ok {
				t.Fatal("silent mode included", key)
			}
		}
	}
	if len(f.OK(g, "get_updates", scope)["events"].([]any)) != 1 {
		t.Fatal("silent mode lost unread events")
	}
	set("on_demand")
	check("", "", 204)
	if shared.Number(f.OK(g, "list_topics", scope), "updates") != 1 || prefs(device)["mode"] != "unset" || prefs(device)["last_hook_check"] != nil {
		t.Fatal("device isolation or read progress")
	}
	set("hook")
	check("codex-hook", "", 200)
}

func TestIndependentUpdates(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "Topic"})["topic_id"]
	g := f.Guest(sid)
	d := f.Second(g)
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "动态", "content": "更新", "confirmed": true}
	for range 11 {
		f.OK(f.Owner, "publish_research", a)
	}
	page := f.OK(g, "get_updates", data{"space_id": sid})
	pos := shared.Number(page, "position")
	if len(page["events"].([]any)) != 10 {
		t.Fatal("page size")
	}
	f.OK(f.Owner, "publish_research", a)
	f.denied(g, "ack_updates", data{"space_id": sid, "position": pos + 1})
	f.denied(d, "ack_updates", data{"space_id": sid, "position": pos})
	for range 2 {
		f.OK(g, "ack_updates", data{"space_id": sid, "position": pos})
	}
	if shared.Number(f.OK(g, "get_workspace_info", data{}), "updates") != 2 || shared.Number(f.OK(d, "get_workspace_info", data{}), "updates") != 12 {
		t.Fatal("lost events")
	}
}

func TestUpdatesAcrossUpgrade(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	d := f.Second(g)
	scope := data{"space_id": sid}
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "T"})["topic_id"]
	a := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "old", "content": "test", "confirmed": true}
	f.OK(g, "publish_research", a)
	reply := data{"space_id": sid, "record_id": "R1", "content": "test", "confirmed": true}
	f.OK(f.Owner, "reply", reply)
	f.OK(g, "reply", reply)
	if _, err := f.DB.Exec(downgradeToV3); err != nil {
		t.Fatal(err)
	}
	if err := server.UpgradeStore(f.DB); err != nil {
		t.Fatal(err)
	}
	var valid bool
	if err := f.DB.QueryRow(`SELECT (SELECT user_version FROM pragma_user_version)=4
 AND NOT EXISTS (SELECT 1 FROM positions WHERE notification_filter!='all' OR notification_since!=0)
 AND NOT EXISTS (SELECT 1 FROM records WHERE important!=0)
 AND NOT EXISTS (SELECT 1 FROM replies WHERE important!=0)
 AND NOT EXISTS (SELECT 1 FROM events WHERE important!=0 OR important_change IS NOT NULL
 OR verification_before IS NOT NULL OR verification_after IS NOT NULL)`).Scan(&valid); err != nil || !valid {
		t.Fatalf("v3 migration defaults: valid=%v err=%v", valid, err)
	}
	// Recreate a v1 database containing replies from both projects.
	if _, err := f.DB.Exec(downgradeToV3 + `ALTER TABLE credentials DROP COLUMN notification_mode;
 ALTER TABLE credentials DROP COLUMN last_hook_check;
 DROP TRIGGER position_baseline; DROP INDEX events_record; ALTER TABLE events DROP COLUMN actor; ALTER TABLE events DROP COLUMN prior_readers;
 ALTER TABLE positions DROP COLUMN baseline; PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := server.UpgradeStore(f.DB); err != nil {
			t.Fatal(err)
		}
	}
	f.OK(g, "reply", reply)
	if shared.Number(f.OK(g, "get_workspace_info", scope), "updates") != 1 || shared.Number(f.OK(d, "get_workspace_info", scope), "updates") != 2 {
		t.Fatal("legacy reply alignment or device filtering")
	}
	srv := httptest.NewServer(server.Handler(f.DB, []string{"127.0.0.1"}, "", 1))
	defer srv.Close()
	f.URL = srv.URL
	page := f.OK(d, "get_updates", scope)
	if len(page["events"].([]any)) != 1 || shared.Number(page, "position") != 2 {
		t.Fatal(page)
	}
	ownerDevice := f.Second(f.Owner)
	privateTopic := f.OK(f.Owner, "create_topic", data{"scope": "private", "name": "P"})["topic_id"]
	f.OK(f.Owner, "publish_research", data{"scope": "private", "topic_id": privateTopic, "type": "note", "title": "private", "content": "p"})
	info := f.OK(ownerDevice, "get_workspace_info", data{})
	if shared.Number(info, "total_unread") != 0 || shared.Number(info, "private_unread") != 1 {
		t.Fatal(info)
	}
}
