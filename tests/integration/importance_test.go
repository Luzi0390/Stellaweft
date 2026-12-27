package integration

import (
	"strings"
	"testing"
)

func TestImportancePublicationAndLookup(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	g := f.Guest(sid)
	topic := f.OK(g, "create_topic", data{"space_id": sid, "name": "Signals"})["topic_id"]
	f.OK(g, "set_publish_mode", data{"space_id": sid, "mode": "auto"})
	note := data{"space_id": sid, "topic_id": topic, "type": "note", "title": "n", "content": "plain"}
	f.OK(g, "publish_research", note)
	note["important"] = true
	f.denied(g, "publish_research", note)
	note["confirmed"] = true
	f.OK(g, "publish_research", note)
	f.OK(g, "save_progress", data{"space_id": sid, "topic_id": topic, "completed": "a", "current": "b", "next": "c", "important": true, "confirmed": true})
	f.OK(g, "ask_question", data{"space_id": sid, "topic_id": topic, "title": "q", "content": "why?", "target": "Alice", "important": true, "confirmed": true})
	f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R1", "content": "yes", "important": true, "confirmed": true})
	read := data{"space_id": sid, "record_id": "R1"}
	out := f.OK(g, "read", read)
	if out["important"] != false || out["replies"].([]any)[0].(data)["important"] != true {
		t.Fatal(out)
	}
	items := f.OK(g, "search", data{"space_id": sid, "important_only": true})["items"].([]any)
	if len(items) != 3 || items[2].(data)["record_id"] != "R2" || items[2].(data)["important"] != true {
		t.Fatal(items)
	}
	ctx := f.OK(g, "get_research_context", data{"space_id": sid, "topic_id": topic})
	for _, key := range []string{"findings", "questions", "progress", "recent"} {
		if ctx[key].([]any)[0].(data)["important"] != true {
			t.Fatal(key, ctx[key])
		}
	}
	update := data{"space_id": sid, "record_id": "R1", "reason": "correct", "important": true}
	f.denied(g, "update_record_status", update)
	update["confirmed"] = true
	f.denied(f.Owner, "update_record_status", update)
	update["status"] = "deleted"
	f.denied(f.Owner, "update_record_status", update)
	f.OK(g, "update_record_status", update)
	if withdrawn := f.OK(g, "read", read); withdrawn["status"] != "deleted" || withdrawn["important"] != nil || withdrawn["replies"] != nil {
		t.Fatal(withdrawn)
	}
}

func TestImportanceTransitions(t *testing.T) {
	f := Setup(t)
	sid := f.Space()
	topic := f.OK(f.Owner, "create_topic", data{"space_id": sid, "name": "History"})["topic_id"]
	note := data{"space_id": sid, "topic_id": topic, "type": "finding", "title": "f", "content": "test", "confirmed": true}
	f.OK(f.Owner, "publish_research", note)
	f.OK(f.Owner, "reply", data{"space_id": sid, "record_id": "R1", "content": "hint", "important": true, "confirmed": true})
	update := data{"space_id": sid, "record_id": "R1", "reason": "update", "important": true, "confirmed": true, "verification": "hypothesis"}
	f.OK(f.Owner, "update_record_status", update)
	f.OK(f.Owner, "update_record_status", update)
	update["important"], update["confirmed"] = false, false
	f.denied(f.Owner, "update_record_status", update)
	update["confirmed"] = true
	f.OK(f.Owner, "update_record_status", update)
	update["important"], update["verification"] = true, "verified"
	f.OK(f.Owner, "update_record_status", update)
	delete(update, "important")
	update["verification"] = "refuted"
	f.OK(f.Owner, "update_record_status", update)
	f.OK(f.Owner, "update_record_status", update)
	note["important"] = true
	f.OK(f.Owner, "publish_research", note)
	delete(update, "verification")
	update["record_id"], update["important"] = "R2", false
	f.OK(f.Owner, "update_record_status", update)
	update["important"] = true
	f.OK(f.Owner, "update_record_status", update)
	note["supersedes"], note["important"] = "R2", false
	f.OK(f.Owner, "publish_research", note)
	var got string
	err := f.DB.QueryRow(`SELECT group_concat(action||':'||important||':'||coalesce(important_change,'-')||':'||
 coalesce(verification_before,'-')||':'||coalesce(verification_after,'-')||':'||(prior_readers IS NOT NULL), ',' ORDER BY id)
 FROM events WHERE space=?`, sid).Scan(&got)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"finding:0:-:-:-:0", "reply:1:-:-:-:0", "importance:1:promoted:-:-:0",
		"importance:0:removed:-:-:0", "status:1:restored:hypothesis:verified:0", "status:1:-:verified:refuted:1",
		"finding:1:-:-:-:0", "importance:0:removed:-:-:0", "importance:1:restored:-:-:0",
		"superseded:1:-:-:-:1", "finding:0:-:-:-:0",
	}
	if got != strings.Join(want, ",") {
		t.Fatal(got)
	}
}
