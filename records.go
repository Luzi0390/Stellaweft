package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var sensitive = regexp.MustCompile(`(?i)\b(sw_|inv_|dev_)[a-z0-9_-]{40,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(bearer\s+|sk-)[a-z0-9._-]{12,}|(password|api[_-]?key|secret|token)\s*["']?\s*[:=]\s*["']?[^\s]{4,}`)

func recordNo(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimPrefix(s, "R"), 10, 64)
	return n
}

func excerpt(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit-1]) + "…"
}

func recordAction(tx *sql.Tx, u identity, sid int64, mode, name string, a data) (data, error) {
	no := recordNo(str(a, "record_id"))
	if name == "update_record_status" {
		var author int64
		var kind string
		if err := tx.QueryRow("SELECT author,kind FROM records WHERE space=? AND no=? AND status!='deleted'", sid, no).Scan(&author, &kind); err != nil {
			return nil, err
		}
		if author != u.project && (!(u.owner || u.project == 0) || a["status"] != "deleted" || a["verification"] != nil || a["resolved"] != nil) {
			return nil, problem("forbidden")
		}
		if a["resolved"] != nil && kind != "question" {
			return nil, problem("not_question")
		}
		if a["status"] == nil && a["verification"] == nil && a["resolved"] == nil {
			return nil, problem("missing_status")
		}
		if err := change(tx, `UPDATE records SET status=coalesce(?,status),verification=coalesce(?,verification),
   resolved=coalesce(?,resolved),reason=? WHERE space=? AND no=?`, a["status"], a["verification"], a["resolved"], a["reason"], sid, no); err != nil {
			return nil, err
		}
		action := "status"
		switch a["status"] {
		case "deleted":
			action = "withdrawn"
		case "obsolete":
			action = "obsolete"
		}
		return event(tx, u.id, sid, no, action, "")
	}
	target := str(a, "target")
	if target != "" {
		if err := tx.QueryRow("SELECT nickname FROM members WHERE space=? AND nickname_key=? AND active", sid, strings.ToLower(target)).Scan(&target); err != nil {
			return nil, problem("unknown_member")
		}
	}
	topic := number(a, "topic_id")
	kind, title, body := str(a, "type"), str(a, "title"), str(a, "content")
	switch name {
	case "reply":
		kind = "reply"
		if utf8.RuneCountInString(body) > 2048 {
			return nil, problem("reply_too_long")
		}
	case "save_progress":
		kind, title = "progress", "研究进度"
		body = fmt.Sprintf("已完成：%s\n进行中：%s\n下一步：%s", a["completed"], a["current"], a["next"])
	case "ask_question":
		kind = "question"
	case "publish_research":
		if !slices.Contains([]string{"finding", "design", "decision", "note"}, kind) {
			return nil, problem("invalid_type")
		}
	default:
		return nil, problem("unknown_action")
	}
	if mode != "private" && a["confirmed"] != true {
		text := title + body + str(a, "summary")
		if mode != "auto" || (kind != "progress" && kind != "finding" && kind != "note") || utf8.RuneCountInString(text) > 300 || a["evidence"] != nil || a["supersedes"] != nil || strings.Contains(text, "```") {
			return nil, problem("confirmation_required")
		}
	}
	if kind == "reply" {
		err := change(tx, `INSERT INTO replies(record,author,content,target) SELECT r.id,?,?,?
   FROM records r JOIN topics t ON t.id=r.topic WHERE r.space=? AND r.no=? AND r.status!='deleted' AND NOT t.archived`, u.project, body, target, sid, no)
		if err != nil {
			return nil, err
		}
		return event(tx, u.id, sid, no, "reply", target)
	}
	if tx.QueryRow("SELECT id FROM topics WHERE space=? AND id=? AND archived=0", sid, topic).Scan(&topic) != nil {
		return nil, problem("topic_unavailable")
	}
	refs := []string{}
	if list, ok := a["references"].([]any); ok {
		for _, item := range list {
			ref := item.(string)
			var id int64
			if err := tx.QueryRow("SELECT id FROM records WHERE space=? AND no=? AND status!='deleted'", sid, recordNo(ref)).Scan(&id); err != nil {
				return nil, problem("invalid_reference")
			}
			refs = append(refs, ref)
		}
	}
	raw, err := json.Marshal(refs)
	if err != nil {
		return nil, err
	}
	summary := str(a, "summary")
	if summary == "" {
		summary = body
	}
	if kind == "progress" {
		summary = fmt.Sprintf("已完成：%s 进行中：%s 下一步：%s", excerpt(str(a, "completed"), 60), excerpt(str(a, "current"), 60), excerpt(str(a, "next"), 60))
	}
	summary = excerpt(summary, 200)
	if err = tx.QueryRow("UPDATE spaces SET last_no=last_no+1 WHERE id=? RETURNING last_no", sid).Scan(&no); err != nil {
		return nil, err
	}
	_, err = tx.Exec(`INSERT INTO records(space,no,topic,author,kind,title,summary,content,evidence,refs,target,verification)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,coalesce(?,'hypothesis'))`, sid, no, topic, u.project, kind, title, summary, body, str(a, "evidence"), string(raw), target, a["verification"])
	if err != nil {
		return nil, err
	}
	if prev := recordNo(str(a, "supersedes")); prev > 0 {
		if prev >= no {
			return nil, problem("invalid_reference")
		}
		err = change(tx, "UPDATE records SET status='obsolete',replaced_by=?,reason='superseded' WHERE space=? AND no=? AND author=? AND topic=? AND status='active'", no, sid, prev, u.project, topic)
		if err != nil {
			return nil, err
		}
		if _, err = event(tx, u.id, sid, prev, "superseded", ""); err != nil {
			return nil, err
		}
	}
	return event(tx, u.id, sid, no, kind, target)
}

func event(tx *sql.Tx, actor, sid, no int64, action, target string) (data, error) {
	_, err := tx.Exec("INSERT INTO events(actor,space,no,action,target) VALUES(?,?,?,?,?)", actor, sid, no, action, target)
	if err == nil && (action == "withdrawn" || action == "obsolete" || action == "superseded") {
		_, err = tx.Exec(snapshotReaders + "id=last_insert_rowid()")
	}
	return data{"record_id": fmt.Sprintf("R%d", no)}, err
}
