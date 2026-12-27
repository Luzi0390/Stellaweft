package integration

import (
	"fmt"
	"strings"
	"testing"

	"stellaweft/internal/shared"
)

func TestIsolation(t *testing.T) {
	f := Setup(t)
	s1, s2 := f.Space(), f.Space()
	g := f.Guest(s1)
	other := f.Second(g)
	f.denied(g, "create_space", data{"name": "bad", "nickname": "bad"})
	f.denied(g, "create_invite", data{"space_id": s1})
	f.denied(g, "list_topics", data{"scope": "private"})
	f.denied(g, "list_topics", data{"space_id": s2})
	f.denied(g, "create_topic", data{"name": "unknown"})
	f.denied(f.Owner, "list_topics", data{"scope": "private", "space_id": s1})
	f.OK(f.Owner, "create_topic", data{"scope": "private", "name": "内部"})
	f.denied(f.Owner, "list_topics", data{"space_id": 1})
	f.Exchange(g, InvitePath, data{"nickname": "B2", "invite_code": f.Invite(s2)})
	f.OK(other, "list_topics", data{"space_id": s2})
	f.OK(g, "leave_space", data{"space_id": s1})
	for _, token := range []string{g, other} {
		f.denied(token, "list_topics", data{"space_id": s1})
		f.OK(token, "list_topics", data{"space_id": s2})
	}
	id := shared.Number(f.OK(g, "get_workspace_info", data{}), "credential_id")
	f.OK(f.Admin, "revoke_device", data{"credential_id": id})
	f.denied(g, "get_workspace_info", data{})
	f.OK(other, "get_workspace_info", data{})
}

func TestPersonalResearch(t *testing.T) {
	f := Setup(t)
	topic := f.OK(f.Owner, "create_topic", data{"scope": "private", "name": "战斗"})["topic_id"]
	device := f.Second(f.Owner)
	for _, v := range []string{"第一版", "第二版" + strings.Repeat("结论", 300)} {
		f.OK(f.Owner, "save_progress", data{"scope": "private", "topic_id": topic, "completed": v, "current": "测试", "next": "修正"})
	}
	context := f.OK(device, "get_research_context", data{"scope": "private", "topic_id": topic})
	if len(context["progress"].([]any)) != 1 || !strings.Contains(fmt.Sprint(context), "第二版") || !strings.Contains(fmt.Sprint(context), "下一步：修正") {
		t.Fatal(context)
	}
	history := f.OK(device, "search", data{"scope": "private", "type": "progress"})
	if len(history["items"].([]any)) != 2 {
		t.Fatal(history)
	}
}

func TestResearchFlow(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "战斗"})["topic_id"]
	body := "浮点精度" + strings.Repeat("星纬", 4500)
	a := data{"space_id": sid, "topic_id": topic, "type": "finding", "title": "ARM", "content": body, "verification": "verified"}
	f.denied(f.Owner, "publish_research", a)
	a["confirmed"] = true
	f.OK(f.Owner, "publish_research", a)
	for _, q := range []string{"浮点", "浮点精度"} {
		out := f.OK(g, "search", data{"space_id": sid, "author": "Alice", "query": q})
		if len(out["items"].([]any)) != 1 {
			t.Fatal(q)
		}
	}
	read := data{"space_id": sid, "record_id": "R1"}
	var parts strings.Builder
	for {
		page := f.OK(g, "read", read)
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
	f.OK(g, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "ARM", "content": "是否复现？", "references": []string{"R1"}, "target": "Alice", "confirmed": true})
	if shared.Number(f.OK(f.Owner, "get_workspace_info", data{}), "mentions") != 1 {
		t.Fatal("mention not delivered")
	}
	f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R2", "content": "已复现", "target": "Bob", "confirmed": true})
	if !strings.Contains(fmt.Sprint(f.OK(g, "read", data{"space_id": sid, "record_id": "R2"})), "已复现") {
		t.Fatal("missing reply")
	}
	a["supersedes"] = "R1"
	a["content"] = "修正结论"
	f.denied(g, "publish_research", a)
	f.OK(f.Owner, "publish_research", a)
	if f.OK(g, "read", read)["superseded_by"] != "R3" {
		t.Fatal("correction missing")
	}
	f.OK(f.Owner, "update_record_status", data{"space_id": sid, "record_id": "R1", "reason": "撤回", "status": "deleted"})
	if r := f.OK(g, "read", read); r["content"] != nil || r["status"] != "deleted" {
		t.Fatal("withdrawal")
	}
	if strings.Contains(fmt.Sprint(f.OK(g, "search", data{"space_id": sid, "history": true})), "浮点") {
		t.Fatal("withdrawn record leaked")
	}
}

func TestPublicationPolicy(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "A"})["topic_id"]
	item := data{"space_id": sid, "topic_id": topic, "title": "Note", "content": "短摘要", "type": "note"}
	f.OK(g, "set_publish_mode", data{"space_id": sid, "mode": "suggest"})
	f.denied(g, "publish_research", item)
	f.OK(g, "set_publish_mode", data{"space_id": sid, "mode": "auto"})
	f.OK(g, "publish_research", item)
	f.denied(f.Owner, "publish_research", item)
	item["type"] = "design"
	f.denied(g, "publish_research", item)
	item["confirmed"] = true
	item["content"] = "password=example-test-value"
	if f.call(g, "publish_research", item)["error"] != "sensitive_content" {
		t.Fatal("credential not blocked")
	}
	f.OK(f.Owner, "manage_topic", data{"space_id": sid, "topic_id": topic, "archive": true, "name": "Old"})
	if len(f.OK(g, "list_topics", data{"space_id": sid})["items"].([]any)) != 0 {
		t.Fatal("archive visible")
	}
	if len(f.OK(g, "search", data{"space_id": sid, "history": true})["items"].([]any)) != 1 {
		t.Fatal("archive lost")
	}
}

func TestPageAndWithdrawal(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	topic := f.OK(f.Owner, "create_topic", data{"name": "T", "space_id": sid})["topic_id"]
	for i := 1; i <= 12; i++ {
		f.OK(f.Owner, "publish_research", data{"space_id": sid, "topic_id": topic, "confirmed": true, "title": fmt.Sprintf("t%02d", i), "content": "summary", "type": "note"})
	}
	g := f.Guest(sid)
	if shared.Number(f.OK(g, "get_workspace_info", data{}), "updates") != 0 {
		t.Fatal("history counted unread")
	}
	first := f.OK(g, "search", data{"space_id": sid})
	next := data{"space_id": sid, "cursor": first["next_cursor"]}
	if len(f.OK(g, "search", next)["items"].([]any)) != 2 {
		t.Fatal("pagination")
	}
	next["author"] = "Bob"
	f.denied(g, "search", next)
	f.OK(g, "reply", data{"space_id": sid, "record_id": "R1", "target": "Alice", "content": "reply-secret", "confirmed": true})
	withdraw := data{"space_id": sid, "record_id": "R1", "status": "deleted", "reason": "withdraw"}
	f.denied(g, "update_record_status", withdraw)
	f.OK(f.Owner, "update_record_status", withdraw)
	if out := fmt.Sprint(f.OK(g, "read", data{"space_id": sid, "record_id": "R1"})); strings.Contains(out, "reply-secret") {
		t.Fatal("reply leak")
	}
	if strings.Contains(fmt.Sprint(f.OK(g, "get_updates", data{"space_id": sid})), "t01") {
		t.Fatal("old event leaked title")
	}
}
