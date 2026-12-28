package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"stellaweft/internal/shared"
)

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
	no := recordNo(shared.Str(a, "record_id"))
	important := a["important"] == true
	if (important || (name == "update_record_status" && a["important"] != nil)) && a["confirmed"] != true {
		return nil, problem("confirmation_required")
	}
	if name == "update_record_status" {
		var author int64
		var kind, status, verification string
		var resolved, wasImportant bool
		if err := tx.QueryRow(`SELECT author,kind,status,verification,resolved,important FROM records
 WHERE space=? AND no=? AND status!='deleted'`, sid, no).Scan(&author, &kind, &status, &verification, &resolved, &wasImportant); err != nil {
			return nil, err
		}
		if author != u.project && (!(u.owner || u.project == 0) || a["status"] != "deleted" || a["verification"] != nil || a["resolved"] != nil || a["important"] != nil) {
			return nil, problem("forbidden")
		}
		if a["resolved"] != nil && kind != "question" {
			return nil, problem("not_question")
		}
		if a["status"] == nil && a["verification"] == nil && a["resolved"] == nil && a["important"] == nil {
			return nil, problem("missing_status")
		}
		var marker, before, after string
		if a["important"] == nil {
			important = wasImportant
		}
		if important != wasImportant {
			marker = "removed"
			if important {
				// Important replies don't count as a promotion of the record.
				if err := tx.QueryRow(`SELECT CASE WHEN EXISTS (
 SELECT 1 FROM events WHERE space=? AND no=? AND action!='reply' AND important
 ) THEN 'restored' ELSE 'promoted' END`, sid, no).Scan(&marker); err != nil {
					return nil, err
				}
			}
		}
		if v := shared.Str(a, "verification"); v != "" && v != verification {
			before, after = verification, v
		}
		statusChanged := a["status"] != nil && a["status"] != status
		resolvedChanged := a["resolved"] != nil && a["resolved"] != resolved
		if !statusChanged && !resolvedChanged && after == "" && marker == "" {
			return data{"record_id": fmt.Sprintf("R%d", no)}, nil
		}
		if err := change(tx, `UPDATE records SET status=coalesce(?,status),verification=coalesce(?,verification),
   resolved=coalesce(?,resolved),important=?,reason=? WHERE space=? AND no=?`, a["status"], a["verification"], a["resolved"], important, a["reason"], sid, no); err != nil {
			return nil, err
		}
		action := "status"
		switch {
		case a["status"] == "deleted":
			action = "withdrawn"
		case statusChanged:
			action = "obsolete"
		case !resolvedChanged && after == "":
			action = "importance"
		}
		return event(tx, u.id, sid, no, action, "", important, marker, before, after)
	}
	target := shared.Str(a, "target")
	if target != "" {
		if err := tx.QueryRow("SELECT nickname FROM members WHERE space=? AND nickname_key=? AND active", sid, strings.ToLower(target)).Scan(&target); err != nil {
			return nil, problem("unknown_member")
		}
	}
	topic := shared.Number(a, "topic_id")
	kind, title, body := shared.Str(a, "type"), shared.Str(a, "title"), shared.Str(a, "content")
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
		text := title + body + shared.Str(a, "summary")
		if mode != "auto" || (kind != "progress" && kind != "finding" && kind != "note") || utf8.RuneCountInString(text) > 300 || a["evidence"] != nil || a["supersedes"] != nil || strings.Contains(text, "```") {
			return nil, problem("confirmation_required")
		}
	}
	if kind == "reply" {
		result, err := tx.Exec(`INSERT INTO replies(record,author,content,target,important) SELECT r.id,?,?,?,?
   FROM records r JOIN topics t ON t.id=r.topic WHERE r.space=? AND r.no=? AND r.status!='deleted' AND NOT t.archived`, u.project, body, target, important, sid, no)
		if err != nil {
			return nil, err
		}
		if count, err := result.RowsAffected(); err != nil || count == 0 {
			return nil, problem("unavailable")
		}
		id, err := result.LastInsertId()
		if err != nil {
			return nil, err
		}
		out, err := event(tx, u.id, sid, no, "reply", target, important, "", "", "")
		if err == nil {
			out["reply_id"] = id
		}
		return out, err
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
	summary := shared.Str(a, "summary")
	if summary == "" {
		summary = body
	}
	if kind == "progress" {
		summary = fmt.Sprintf("已完成：%s 进行中：%s 下一步：%s", excerpt(shared.Str(a, "completed"), 60), excerpt(shared.Str(a, "current"), 60), excerpt(shared.Str(a, "next"), 60))
	}
	summary = excerpt(summary, 200)
	if err = tx.QueryRow("UPDATE spaces SET last_no=last_no+1 WHERE id=? RETURNING last_no", sid).Scan(&no); err != nil {
		return nil, err
	}
	_, err = tx.Exec(`INSERT INTO records(space,no,topic,author,kind,title,summary,content,evidence,refs,target,verification,important)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,coalesce(?,'hypothesis'),?)`, sid, no, topic, u.project, kind, title, summary, body, shared.Str(a, "evidence"), string(raw), target, a["verification"], important)
	if err != nil {
		return nil, err
	}
	if prev := recordNo(shared.Str(a, "supersedes")); prev > 0 {
		if prev >= no {
			return nil, problem("invalid_reference")
		}
		var prevImportant bool
		err = tx.QueryRow(`UPDATE records SET status='obsolete',replaced_by=?,reason='superseded'
 WHERE space=? AND no=? AND author=? AND topic=? AND status='active' RETURNING important`, no, sid, prev, u.project, topic).Scan(&prevImportant)
		if err != nil {
			return nil, err
		}
		if _, err = event(tx, u.id, sid, prev, "superseded", "", prevImportant, "", "", ""); err != nil {
			return nil, err
		}
	}
	return event(tx, u.id, sid, no, kind, target, important, "", "", "")
}

func event(tx *sql.Tx, actor, sid, no int64, action, target string, important bool, marker, before, after string) (data, error) {
	_, err := tx.Exec(`INSERT INTO events(actor,space,no,action,target,important,important_change,verification_before,verification_after)
 VALUES(?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''))`, actor, sid, no, action, target, important, marker, before, after)
	if err == nil && (action == "withdrawn" || action == "obsolete" || action == "superseded" || after == "refuted") {
		_, err = tx.Exec(snapshotReaders + "id=last_insert_rowid()")
	}
	return data{"record_id": fmt.Sprintf("R%d", no)}, err
}
