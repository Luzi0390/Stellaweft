package server

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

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
	case "GET records", "GET search":
		return webList(tx, u, sid, q, offset, cfg)
	case "GET graph":
		return webGraph(tx, u, sid, q, cfg)
	case "PUT seen":
		return webMarkAll(tx, u, sid)
	case "GET activity":
		return webActivity(tx, u, sid, q.Get("filter"), offset, cfg.Pagination.Records)
	}
	kind, tail, ok := strings.Cut(path, "/")
	if !ok || sid == 0 {
		return nil, problem("not_found")
	}
	number, sub, _ := strings.Cut(tail, "/")
	no, err := strconv.ParseInt(number, 10, 64)
	if err != nil || no <= 0 {
		return nil, problem("not_found")
	}
	if method == "GET" && kind == "records" && (sub == "" || sub == "replies") {
		return webDetail(tx, u, sid, no, q, offset, cfg.Pagination.Replies, sub == "replies")
	}
	if sub == "" && (kind == "favorites" || kind == "reading") {
		return webReading(tx, u, sid, no, method+" "+kind, body, cfg.Reading.HistoryLimit)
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
	join := webEvents + " LEFT JOIN replies p ON p.id=e.reply"
	order := "e.created DESC,e.reply DESC,e.record DESC"
	condition := ""
	switch filter {
	case "records":
		condition = " AND e.reply=0"
	case "replies":
		condition = " AND e.reply!=0"
	case "unread":
		condition = " AND v.reply IS NULL"
	case "":
		// Select one event per visible study before applying the page offset.
		join = ` LEFT JOIN replies p ON p.id=(SELECT id FROM replies
 WHERE record=r.id AND created>=r.created ORDER BY created DESC,id DESC LIMIT 1)`
		order = "coalesce(p.created,r.created) DESC,coalesce(p.id,0) DESC,r.id DESC"
	default:
		return nil, problem("invalid_params")
	}
	rows, err := webStudies(tx, "SELECT "+webFields+","+webReplyFields+webRecords+join+
		" WHERE "+webActive+condition+" ORDER BY "+order+" LIMIT ?4 OFFSET ?5", u.project, u.id, sid, limit+1, offset)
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
	if next, ok := activity["next_offset"]; ok {
		out["activity_next_offset"] = next
	}
	for key, clause := range map[string]string{
		"important": webActive + " AND r.important ORDER BY r.id DESC LIMIT 4",
		"open":      webActive + " AND r.kind='question' AND NOT r.resolved ORDER BY r.id DESC LIMIT 4",
		"resume":    "h.updated IS NOT NULL ORDER BY h.updated DESC,r.id DESC LIMIT 1",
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

func webTopics(tx *sql.Tx, u identity, sid int64) ([]data, error) {
	return query(tx, "SELECT t.id,t.name"+webScope+` JOIN topics t ON t.space=s.id ORDER BY t.name,t.id`, u.project, u.id, sid)
}

func webList(tx *sql.Tx, u identity, sid int64, q url.Values, offset int, cfg WebConfig) (data, error) {
	topics, err := webTopics(tx, u, sid)
	if err != nil {
		return nil, err
	}
	stmt := "SELECT " + webFields
	from := webRecords
	args := []any{u.project, u.id, sid}
	where := " WHERE 1"
	order := "r.id DESC"
	limit := cfg.Pagination.Records
	filter := q.Get("filter")
	status := q.Get("status")
	if word := strings.TrimSpace(q.Get("q")); word != "" {
		if len(word) > 1024 {
			return nil, problem("invalid_params")
		}
		args = append(args, word)
		where += ` AND (lower('R'||r.no)=lower(?4) OR `
		if utf8.RuneCountInString(word) >= 3 {
			args = append(args, `"`+strings.ReplaceAll(word, `"`, `""`)+`"`)
			where += `r.id IN (SELECT rowid FROM search_index WHERE search_index MATCH ?5)`
		} else {
			where += `instr(lower(r.title||' '||r.summary||' '||r.content||' '||r.evidence),lower(?4))`
		}
		if q.Get("replies") != "0" {
			// Attach a single matching reply to avoid repeating the parent on each page.
			stmt += "," + webReplyFields
			from += ` LEFT JOIN replies p ON p.id=(SELECT id FROM replies WHERE record=r.id
			 AND instr(lower(content),lower(?4)) ORDER BY id LIMIT 1) `
			where += " OR p.id IS NOT NULL"
		}
		where += ")"
	}

	if q.Get("history") != "1" && filter != "favorites" && filter != "recent" && status != "obsolete" && status != "refuted" {
		where += " AND " + webActive
	}
	switch filter {
	case "favorites":
		where += " AND f.record IS NOT NULL"
		order = "f.created DESC,r.id DESC"
	case "recent":
		where += " AND h.updated IS NOT NULL"
		order = "h.updated DESC,r.id DESC"
	case "questions":
		where += " AND r.kind='question' AND NOT r.resolved"
	case "resolved":
		where += " AND r.kind='question' AND r.resolved"
	case "", "important":
	default:
		return nil, problem("invalid_params")
	}
	if q.Get("important") == "1" || filter == "important" {
		where += " AND r.important"
	}
	if kind := q.Get("kind"); kind != "" {
		where += " AND r.kind=?"
		args = append(args, kind)
	}
	if status != "" {
		where += " AND (CASE WHEN r.status='obsolete' THEN r.status ELSE r.verification END)=?"
		args = append(args, status)
	}
	if author := q.Get("author"); author != "" {
		where += " AND m.nickname_key=?"
		args = append(args, strings.ToLower(author))
	}
	if topic := q.Get("topic"); topic != "" {
		where += " AND r.topic=?"
		args = append(args, topic)
	}
	for _, key := range []string{"from", "to"} {
		if value := q.Get(key); value != "" {
			date, err := time.Parse(time.DateOnly, value)
			if err != nil {
				return nil, problem("invalid_params")
			}
			if key == "from" {
				where += " AND r.created>=?"
				args = append(args, value)
			} else {
				where += " AND r.created<?"
				args = append(args, date.AddDate(0, 0, 1).Format(time.DateOnly))
			}
		}
	}
	fetch := limit + 1
	if filter == "recent" {
		fetch = min(fetch, max(0, cfg.Reading.HistoryLimit-offset))
	}
	args = append(args, fetch, offset)
	rows, err := webStudies(tx, stmt+from+where+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, err
	}
	out := webPage(rows, offset, limit)
	out["topics"] = topics
	return out, nil
}

func webGraph(tx *sql.Tx, u identity, sid int64, q url.Values, cfg WebConfig) (data, error) {
	if sid == 0 {
		return nil, problem("invalid_params")
	}
	limit := cfg.Graph.DefaultNodes
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 {
			return nil, problem("invalid_params")
		}
		limit = min(n, cfg.Graph.MaxNodes)
	}
	stmt := "SELECT " + webFields + webRecords
	args := []any{u.project, u.id, sid}
	order := "r.no DESC"
	if q.Has("focus") {
		focus, err := strconv.ParseInt(q.Get("focus"), 10, 64)
		if err != nil || focus < 1 {
			return nil, problem("invalid_params")
		}
		stmt += ` JOIN records origin ON origin.space=r.space AND origin.no=?4 AND origin.status!='deleted'
 WHERE (r.no=origin.no OR r.replaced_by=origin.no OR origin.replaced_by=r.no
 OR EXISTS (SELECT 1 FROM json_each(origin.refs) WHERE value='R'||r.no)
 OR EXISTS (SELECT 1 FROM json_each(r.refs) WHERE value='R'||origin.no))`
		args = append(args, focus)
		order = "(r.no=?4) DESC,r.no DESC"
	} else {
		stmt += " WHERE 1"
	}
	if topic := q.Get("topic"); topic != "" {
		stmt += " AND r.topic=?"
		args = append(args, topic)
	}
	rows, err := webStudies(tx, stmt+" ORDER BY "+order+" LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return nil, err
	}
	topics, err := webTopics(tx, u, sid)
	if err != nil {
		return nil, err
	}
	return data{"items": rows[:min(limit, len(rows))], "topics": topics, "truncated": len(rows) > limit, "max_nodes": cfg.Graph.MaxNodes}, nil
}

func webDetail(tx *sql.Tx, u identity, sid, no int64, q url.Values, offset, limit int, onlyReplies bool) (data, error) {
	rows, err := webStudies(tx, "SELECT "+webFields+",r.id row_id,r.content body,r.evidence,r.reason"+webRecords+" WHERE r.no=?4", u.project, u.id, sid, no)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, problem("not_found")
	}
	row := rows[0]
	id := row["row_id"]
	delete(row, "row_id")
	if q.Has("reply") {
		// A deep link opens the page containing this reply, not an arbitrary offset.
		var index int
		err = tx.QueryRow(`SELECT (SELECT count(*) FROM replies WHERE record=?1 AND id<?2)
 FROM replies WHERE record=?1 AND id=?2`, id, q.Get("reply")).Scan(&index)
		if err == sql.ErrNoRows {
			return nil, problem("not_found")
		}
		if err != nil {
			return nil, err
		}
		offset = index / limit * limit
	}
	replies, err := query(tx, "SELECT "+webReplyFields+` FROM replies p JOIN records r ON r.id=p.record
 WHERE p.record=?1 ORDER BY p.id LIMIT ?3 OFFSET ?4`, id, u.id, limit+1, offset)
	if err != nil {
		return nil, err
	}
	for i, r := range replies {
		replies[i] = unpackReply(r)
	}
	page := webPage(replies, offset, limit)
	if onlyReplies {
		return page, nil
	}
	row["replies"] = page["items"]
	row["offset"] = offset
	if next, ok := page["next_offset"]; ok {
		row["next_offset"] = next
	}
	marks, err := query(tx, "SELECT progress FROM web_bookmarks WHERE credential=? AND record=? ORDER BY progress", u.id, id)
	if err != nil {
		return nil, err
	}
	positions := make([]int64, len(marks))
	for i, m := range marks {
		positions[i] = m["progress"].(int64)
	}
	row["marks"] = positions
	return row, nil
}
