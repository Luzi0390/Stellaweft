package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
)

func filterArgs(sid int64, filter string) data {
	return data{"preferences": []data{{"space_id": sid, "filter": filter}}}
}

func (f *Fixture) alerts(token, query string) shared.Notifications {
	f.Helper()
	req, _ := http.NewRequest("GET", f.URL+"/v1/notifications/summary"+query, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Stellaweft-Client", "codex-hook")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.Fatal(err)
	}
	defer resp.Body.Close()
	var n shared.Notifications
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&n) != nil {
		f.Fatal(resp.StatusCode)
	}
	return n
}

func TestSpaceFilterBatchAndRejoin(t *testing.T) {
	f := Setup(t)
	sid, other := f.Space(), f.Space()
	g := f.Guest(sid)
	const tool = "set_space_notification_filters"
	current := func(token string, id int64) data {
		return f.OK(token, "get_workspace_info", data{"space_id": id})["spaces"].([]any)[0].(data)
	}
	prefs := data{"preferences": []data{{"space_id": sid, "filter": "mute"}, {"space_id": other, "filter": "important"}}}
	f.denied(g, tool, prefs)
	f.denied(g, tool, data{"preferences": []data{{"space_id": sid, "filter": "mute"}, {"space_id": sid, "filter": "all"}}})
	f.denied(g, tool, filterArgs(sid, "unknown"))
	f.denied(g, tool, data{"preferences": []data{}})
	f.denied(f.Admin, tool, prefs)
	var private int64
	if err := f.DB.QueryRow("SELECT id FROM spaces WHERE private_project IS NOT NULL").Scan(&private); err != nil {
		t.Fatal(err)
	}
	f.denied(f.Owner, tool, filterArgs(private, "mute"))
	if current(g, sid)["notification_filter"] != "all" {
		t.Fatal("partial save")
	}
	f.Exchange(g, InvitePath, data{"nickname": "Bob", "invite_code": f.Invite(other)})
	f.OK(g, tool, prefs)
	second := f.Second(g)
	if current(g, sid)["notification_filter"] != "mute" || current(g, other)["notification_filter"] != "important" || current(second, sid)["notification_filter"] != "all" {
		t.Fatal("filter scope")
	}
	f.OK(g, "set_publish_mode", data{"space_id": sid, "mode": "auto"})
	f.OK(g, "leave_space", data{"space_id": sid})
	f.denied(g, tool, filterArgs(sid, "direct"))
	code := f.Invite(sid)
	if status, _ := f.Post(g, InvitePath, data{"nickname": "New", "invite_code": code}); status == 200 {
		t.Fatal("renamed historical author")
	}
	f.Exchange(g, InvitePath, data{"nickname": "Bob", "invite_code": code})
	for _, token := range []string{g, second} {
		if space := current(token, sid); space["notification_filter"] != "all" || space["mode"] != "manual" || space["nickname"] != "Bob" {
			t.Fatal(space)
		}
	}
	if current(g, other)["notification_filter"] != "important" {
		t.Fatal("lost unrelated preference")
	}
}

func TestSpaceFilterCountsAndHistory(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	scope := data{"space_id": sid}
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "filters"})["topic_id"]
	for _, kind := range []string{"note", "finding", "design", "decision"} {
		f.OK(f.Owner, "publish_research", data{"space_id": sid, "type": kind, "title": "test", "content": "test", "topic_id": topic, "confirmed": true})
	}
	for _, flag := range []bool{false, true} {
		f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R2", "content": "test", "confirmed": true, "important": flag})
	}
	for _, flag := range []bool{true, false, true} {
		f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R1", "reason": "test", "confirmed": true, "important": flag})
	}
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R2", "reason": "test", "verification": "verified"})
	f.OK(f.Owner, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "ask", "content": "ask", "target": "Bob", "confirmed": true})
	const tool = "set_space_notification_filters"
	for _, tc := range []struct {
		filter string
		count  int64
	}{{"all", 9}, {"important", 7}, {"direct", 1}, {"mute", 0}} {
		f.OK(g, tool, filterArgs(sid, tc.filter))
		normal := f.OK(g, "get_workspace_info", scope)
		full := f.OK(g, "get_workspace_info", data{"include_all_unread": true})
		hook := f.alerts(g, "")
		if shared.Number(normal, "total_unread") != tc.count || shared.Number(normal, "updates") != tc.count || shared.Number(full, "total_unread") != 11 || shared.Number(full, "notifiable_unread") != tc.count || int64(hook.Unread) != tc.count {
			t.Fatal(tc, normal, full, hook)
		}
	}
	page := f.OK(g, "get_updates", scope)
	if shared.Number(page, "updates") != 11 || len(page["events"].([]any)) != server.DefaultUpdatesPageSize || page["position"] == nil {
		t.Fatal(page)
	}
	restore := func() any {
		return f.OK(g, tool, filterArgs(sid, "all"))["preferences"].([]any)[0].(data)["restored_unread"]
	}
	if got := restore().(data); shared.Number(got, "unread") != 11 || shared.Number(got, "questions") != 1 || restore() != nil || f.alerts(g, "").Unread != 0 {
		t.Fatal(got)
	}
	f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R1", "confirmed": true, "content": "new"})
	if f.alerts(g, "").Unread != 1 || f.OK(g, "get_updates", scope)["position"] != page["position"] {
		t.Fatal("replayed or skipped events")
	}
	f.OK(g, "set_notification_mode", data{"mode": "silent"})
	f.OK(g, tool, filterArgs(sid, "important"))
	full := f.OK(g, "get_workspace_info", data{"include_all_unread": true})
	if shared.Number(full, "total_unread") != 12 || shared.Number(full, "notifiable_unread") != 0 || f.OK(g, "get_workspace_info", scope)["updates"] != nil {
		t.Fatal(full)
	}
}

func TestMutedContinuation(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "pending"})["topic_id"]
	ask := data{"space_id": sid, "topic_id": topic, "title": "ask", "content": "ask", "target": "Bob", "confirmed": true}
	f.OK(f.Owner, "ask_question", ask)
	f.OK(f.Owner, "ask_question", ask)
	n := f.alerts(g, "?limit=1")
	if n.Deferred != 1 || n.Next == "" {
		t.Fatal(n)
	}
	pending := fmt.Sprintf("?limit=1&after=%d&pending=%s", n.Latest, n.Next)
	f.OK(g, "set_space_notification_filters", filterArgs(sid, "mute"))
	if got := f.alerts(g, pending); got.Unread != 0 || got.Next != "" {
		t.Fatal(got)
	}
	f.OK(g, "set_space_notification_filters", filterArgs(sid, "direct"))
	f.OK(f.Owner, "ask_question", ask)
	if got := f.alerts(g, pending); got.Unread != 1 || len(got.Direct) != 1 || got.Direct[0].Record != 3 {
		t.Fatal(got)
	}
}

func TestDirectRefutation(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	other := f.Second(g)
	for _, token := range []string{g, other} {
		f.OK(token, "set_space_notification_filters", filterArgs(sid, "direct"))
	}
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "refute"})["topic_id"]
	f.OK(f.Owner, "publish_research", data{"space_id": sid, "type": "note", "title": "test", "content": "test", "topic_id": topic, "confirmed": true, "important": true})
	scope := data{"space_id": sid}
	page := f.OK(g, "get_updates", scope)
	f.OK(g, "ack_updates", data{"space_id": sid, "position": page["position"]})
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R1", "reason": "test", "verification": "refuted"})
	n := f.alerts(g, "")
	if n.Unread != 1 || len(n.Direct) != 1 || n.Direct[0].State != "refuted" || !n.Direct[0].PreviouslyRead || f.alerts(other, "").Unread != 0 {
		t.Fatal(n)
	}
	event := f.OK(g, "get_updates", scope)["events"].([]any)[0].(data)
	if event["verification_before"] != "hypothesis" || event["verification_after"] != "refuted" || event["important"] != true {
		t.Fatal(event)
	}
}
