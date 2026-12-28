package server

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"stellaweft/internal/shared"
)

// An omitted space always means shared spaces. Private research requires an
// explicit space ID and a current membership belonging to the private project.
const webScope = ` FROM spaces s JOIN members viewer ON viewer.space=s.id AND viewer.active
 AND viewer.project=?1 AND ((?3=0 AND s.private_project IS NULL)
 OR (s.id=?3 AND (s.private_project IS NULL OR s.private_project=?1)))`
const webRecords = webScope + ` JOIN records r ON r.space=s.id AND r.status!='deleted'
 JOIN topics t ON t.id=r.topic JOIN members m ON m.space=r.space AND m.project=r.author
 LEFT JOIN web_favorites f ON f.project=?1 AND f.record=r.id
 LEFT JOIN web_reading h ON h.credential=?2 AND h.record=r.id `
const webActive = `r.status='active' AND NOT t.archived AND r.verification!='refuted'`
const webFields = `r.space,r.no id,r.kind,r.title,m.nickname author,r.summary,
 strftime('%Y-%m-%dT%H:%M:%SZ',r.created) date,r.topic topic_id,t.name topic,
 CASE WHEN r.status='obsolete' THEN r.status ELSE r.verification END status,
 r.important,r.resolved,r.refs,r.replaced_by replacedBy,f.record IS NOT NULL favorite,
 coalesce(h.progress,0) position,
 EXISTS(SELECT 1 FROM web_seen WHERE credential=?2 AND record=r.id AND reply=0) seen,
 (SELECT count(*) FROM replies WHERE record=r.id) reply_count`

const webReplyFields = `p.id reply_id,p.content reply_text,p.important reply_important,
 strftime('%Y-%m-%dT%H:%M:%SZ',p.created) reply_date,
 (SELECT nickname FROM members WHERE space=r.space AND project=p.author) reply_author,
 EXISTS(SELECT 1 FROM web_seen WHERE credential=?2 AND record=r.id AND reply=p.id) reply_seen`

func unpackReply(row data) data {
	if row["reply_id"] == nil {
		return nil
	}
	return data{"id": row["reply_id"], "text": row["reply_text"], "author": row["reply_author"],
		"date": row["reply_date"], "seen": row["reply_seen"] == int64(1), "important": row["reply_important"] == int64(1)}
}

func webStudies(tx *sql.Tx, stmt string, args ...any) ([]data, error) {
	rows, err := query(tx, stmt, args...)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		for _, field := range []string{"seen", "resolved", "favorite"} {
			row[field] = row[field] == int64(1)
		}
		if row["replacedBy"] == nil {
			delete(row, "replacedBy")
		}
		var refs []string
		if err = json.Unmarshal([]byte(shared.Str(row, "refs")), &refs); err != nil {
			return nil, err
		}
		ids := make([]int64, 0, len(refs))
		for _, ref := range refs {
			ids = append(ids, recordNo(ref))
		}
		row["refs"] = ids
		if _, ok := row["reply_id"]; ok {
			if reply := unpackReply(row); reply != nil {
				row["hit"] = reply
			}
			for k := range row {
				if strings.HasPrefix(k, "reply_") && k != "reply_count" {
					delete(row, k)
				}
			}
		}
	}
	return rows, nil
}

func webData(tx *sql.Tx, u identity, method, path string, q url.Values, body data, cfg WebConfig) (data, error) {
	if u.project == 0 || u.id == 0 {
		return nil, problem("forbidden")
	}
	var sid int64
	if q.Has("space") {
		n, err := strconv.ParseInt(q.Get("space"), 10, 64)
		if err != nil || n <= 0 {
			return nil, problem("invalid_params")
		}
		sid = n
		var ok bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM spaces s JOIN members m ON s.id=m.space
		  WHERE s.id=? AND m.project=? AND m.active AND (s.private_project IS NULL OR (s.private_project=? AND ?)))`,
			sid, u.project, u.project, u.owner).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, problem("not_found")
		}
	}
	offset := 0
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || n < 0 {
			return nil, problem("invalid_params")
		}
		offset = n
	}
	switch method + " " + path {
	case "GET workspace":
		return webWorkspace(tx, u, cfg)
	case "GET overview":
		return webOverview(tx, u)
	case "GET activity":
		return webActivity(tx, u, sid, q.Get("filter"), offset, cfg.Pagination.Records)
	}
	return nil, problem("not_found")
}

// Reading state belongs to this credential. Never consume the Agent's positions.
const webEvents = ` JOIN (SELECT id record,0 reply,created FROM records
 UNION ALL SELECT record,id,created FROM replies) e ON e.record=r.id
 LEFT JOIN web_seen v ON v.credential=?2 AND v.record=e.record AND v.reply=e.reply `

func webWorkspace(tx *sql.Tx, u identity, cfg WebConfig) (data, error) {
	var name string
	if err := tx.QueryRow("SELECT name FROM projects WHERE id=?", u.project).Scan(&name); err != nil {
		return nil, err
	}
	spaces, err := query(tx, `SELECT s.id,s.name,m.nickname,s.private_project IS NOT NULL private,
 (SELECT count(*) FROM records r JOIN topics t ON t.id=r.topic `+webEvents+`
 WHERE r.space=s.id AND `+webActive+` AND v.reply IS NULL) unread
 FROM spaces s JOIN members m ON m.space=s.id AND m.project=?1 AND m.active
 WHERE s.private_project IS NULL OR (s.private_project=?1 AND ?3)
 ORDER BY s.private_project IS NOT NULL,s.id`, u.project, u.id, u.owner)
	if err != nil {
		return nil, err
	}
	var unread int64
	for _, s := range spaces {
		s["private"] = s["private"] == int64(1)
		if s["private"] == false {
			unread += s["unread"].(int64)
		}
	}
	return data{"project_id": u.project, "project_name": name, "credential_id": u.id, "owner": u.owner, "spaces": spaces, "unread": unread,
		"article_read_seconds": cfg.Reading.ArticleReadSeconds, "reply_read_seconds": cfg.Reading.ReplyReadSeconds,
		"graph_default_nodes": cfg.Graph.DefaultNodes, "graph_max_nodes": cfg.Graph.MaxNodes}, nil
}

func webPage(items []data, offset, limit int) data {
	out := data{"items": items, "offset": offset}
	if len(items) > limit {
		out["items"] = items[:limit]
		out["next_offset"] = offset + limit
	}
	return out
}

func webActivity(tx *sql.Tx, u identity, sid int64, filter string, offset, limit int) (data, error) {
	condition := ""
	switch filter {
	case "records":
		condition = " AND e.reply=0"
	case "replies":
		condition = " AND e.reply!=0"
	case "unread":
		condition = " AND v.reply IS NULL"
	case "":
	default:
		return nil, problem("invalid_params")
	}
	rows, err := webStudies(tx, "SELECT "+webFields+","+webReplyFields+webRecords+webEvents+`
 LEFT JOIN replies p ON p.id=e.reply WHERE `+webActive+condition+`
 ORDER BY e.created DESC,e.reply DESC,e.record DESC LIMIT ?4 OFFSET ?5`, u.project, u.id, sid, limit+1, offset)
	if err != nil {
		return nil, err
	}
	for i, row := range rows {
		item := data{"study": row}
		if reply, ok := row["hit"]; ok {
			item["reply"] = reply
			delete(row, "hit")
		}
		rows[i] = item
	}
	return webPage(rows, offset, limit), nil
}

func webOverview(tx *sql.Tx, u identity) (data, error) {
	var count, questions, unread int
	err := tx.QueryRow(`SELECT count(*),count(*) FILTER(WHERE r.kind='question' AND NOT r.resolved)`+
		webRecords+" WHERE "+webActive, u.project, u.id, 0).Scan(&count, &questions)
	if err != nil {
		return nil, err
	}
	err = tx.QueryRow("SELECT count(*)"+webRecords+webEvents+" WHERE "+webActive+" AND v.reply IS NULL", u.project, u.id, 0).Scan(&unread)
	if err != nil {
		return nil, err
	}
	activity, err := webActivity(tx, u, 0, "", 0, 6)
	if err != nil {
		return nil, err
	}
	out := data{"count": count, "questions": questions, "unread": unread, "activity": activity["items"], "resume": nil}
	for key, clause := range map[string]string{
		"important": webActive + " AND r.important ORDER BY r.id DESC LIMIT 4",
		"open":      webActive + " AND r.kind='question' AND NOT r.resolved ORDER BY r.id DESC LIMIT 4",
		"resume":    "h.record IS NOT NULL ORDER BY h.updated DESC,r.id DESC LIMIT 1",
	} {
		items, err := webStudies(tx, "SELECT "+webFields+webRecords+" WHERE "+clause, u.project, u.id, 0)
		if err != nil {
			return nil, err
		}
		if key == "resume" {
			if len(items) > 0 {
				out[key] = items[0]
			}
		} else {
			out[key] = items
		}
	}
	return out, nil
}
