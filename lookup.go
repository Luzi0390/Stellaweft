//go:build !client

package main

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"stellaweft/internal/shared"
)

const recordFields = `'R'||r.no record_id,r.topic topic_id,m.nickname author,r.kind type,r.title,r.summary,r.status,r.verification,r.created,r.target,r.resolved,r.important`
const fromRecords = ` FROM records r JOIN members m ON r.space=m.space AND r.author=m.project JOIN topics t ON r.topic=t.id `

func cursorKey(sid int64, name string, a data) string {
	fields := data{}
	for k, v := range a {
		if k != "cursor" && k != "replies_cursor" {
			fields[k] = v
		}
	}
	buf, _ := json.Marshal(fields)
	return fmt.Sprintf("%x", shared.Digest(fmt.Sprint(sid, name, string(buf)))[:12])
}

func cursor(key string, pos int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%d", key, pos)))
}

func offset(key, s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	var pos int64
	if err == nil {
		_, err = fmt.Sscanf(string(raw), key+":%d", &pos)
	}
	if err != nil || pos <= 0 || s != cursor(key, pos) {
		return 0, problem("invalid_cursor")
	}
	return pos, nil
}

func lookup(tx *sql.Tx, sid int64, name string, a data) (data, error) {
	key := cursorKey(sid, name, a)
	pos, err := offset(key, shared.Str(a, "cursor"))
	if err != nil {
		return nil, err
	}
	if name == "read" {
		return readRecord(tx, sid, a, key, pos)
	}
	word := shared.Str(a, "query")
	history := a["history"] == true
	var rows []data
	if name == "list_topics" {
		rows, err = query(tx, `SELECT id topic_id,name,archived FROM topics WHERE space=? AND (NOT archived OR ?) AND instr(lower(name),lower(?)) AND id>? ORDER BY id LIMIT 11`, sid, history, word, pos)
	} else {
		sqlText := "SELECT " + recordFields + fromRecords + `WHERE r.space=? AND r.status!='deleted'
  AND (? OR (r.status='active' AND NOT t.archived AND r.verification!='refuted'))
  AND (?=0 OR r.no<?)`
		args := []any{sid, history, pos, pos}
		if a["important_only"] == true {
			sqlText += " AND r.important"
		}
		if topic := shared.Number(a, "topic_id"); topic > 0 {
			sqlText += " AND r.topic=?"
			args = append(args, topic)
		}
		if author := shared.Str(a, "author"); author != "" {
			sqlText += " AND m.nickname_key=?"
			args = append(args, strings.ToLower(author))
		}
		if kind := shared.Str(a, "type"); kind != "" {
			sqlText += " AND r.kind=?"
			args = append(args, kind)
		}
		if utf8.RuneCountInString(word) >= 3 {
			sqlText += " AND r.id IN (SELECT rowid FROM search_index WHERE search_index MATCH ?)"
			args = append(args, `"`+strings.ReplaceAll(word, `"`, `""`)+`"`)
		} else if word != "" {
			sqlText += " AND instr(lower(r.title||' '||r.summary||' '||r.content||' '||r.evidence),lower(?))>0"
			args = append(args, word)
		}
		rows, err = query(tx, sqlText+" ORDER BY r.no DESC LIMIT 11", args...)
	}
	if err != nil {
		return nil, err
	}
	out := data{"items": rows}
	if len(rows) > 10 {
		last := rows[9]
		n := last["topic_id"].(int64)
		if name == "search" {
			n = recordNo(shared.Str(last, "record_id"))
		}
		out["items"] = rows[:10]
		out["next_cursor"] = cursor(key, n)
	}
	return out, nil
}

func readRecord(tx *sql.Tx, sid int64, a data, key string, pos int64) (data, error) {
	no := recordNo(shared.Str(a, "record_id"))
	rows, err := query(tx, "SELECT "+recordFields+`,r.id,r.content,r.evidence,r.refs,r.reason,'R'||r.replaced_by superseded_by`+fromRecords+"WHERE r.space=? AND r.no=?", sid, no)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, problem("record_unavailable")
	}
	out := rows[0]
	if out["status"] == "deleted" {
		return data{"record_id": a["record_id"], "status": "deleted"}, nil
	}
	var refs []string
	if err = json.Unmarshal([]byte(shared.Str(out, "refs")), &refs); err != nil {
		return nil, err
	}
	out["references"] = refs
	delete(out, "refs")
	body := shared.Str(out, "content")
	if pos >= int64(len(body)) || !utf8.RuneStart(body[pos]) {
		return nil, problem("invalid_cursor")
	}
	end := min(int64(len(body)), pos+8192)
	if end < int64(len(body)) {
		for !utf8.RuneStart(body[end]) {
			end--
		}
		out["next_cursor"] = cursor(key, end)
	}
	out["content"] = body[pos:end]
	replyPos, err := offset(key+"r", shared.Str(a, "replies_cursor"))
	if err != nil {
		return nil, err
	}
	replies, err := query(tx, `SELECT p.id,m.nickname author,p.content,p.created,p.target,p.important FROM replies p
 JOIN members m ON m.space=? AND m.project=p.author WHERE p.record=? AND p.id>? ORDER BY p.id LIMIT 6`, sid, out["id"], replyPos)
	if err != nil {
		return nil, err
	}
	delete(out, "id")
	if len(replies) > 5 {
		out["next_replies_cursor"] = cursor(key+"r", replies[4]["id"].(int64))
		replies = replies[:5]
	}
	out["replies"] = replies
	return out, nil
}

func researchContext(tx *sql.Tx, sid, topic int64) (data, error) {
	var title string
	if err := tx.QueryRow("SELECT name FROM topics WHERE space=? AND id=?", sid, topic).Scan(&title); err != nil {
		return nil, err
	}
	out := data{"topic": title, "topic_id": topic}
	for label, condition := range map[string]string{
		"progress": `r.kind='progress' AND r.verification!='refuted' AND NOT EXISTS (
    SELECT 1 FROM records n WHERE n.space=r.space AND n.topic=r.topic AND n.author=r.author
    AND n.kind='progress' AND n.status='active' AND n.verification!='refuted' AND n.no>r.no)`,
		"findings":  "r.kind IN ('finding','note','design') AND r.verification!='refuted'",
		"decisions": "r.kind='decision' AND r.verification!='refuted'",
		"excluded":  "r.verification='refuted'",
		"questions": "r.kind='question' AND NOT r.resolved AND r.verification!='refuted'",
	} {
		rows, err := query(tx, "SELECT "+recordFields+fromRecords+" WHERE r.space=? AND r.topic=? AND r.status='active' AND "+condition+" ORDER BY r.no DESC LIMIT 7", sid, topic)
		if err != nil {
			return nil, err
		}
		if len(rows) > 6 {
			out["more"] = "search by topic_id, history=true for exclusions"
			rows = rows[:6]
		}
		out[label] = rows
	}
	recent, err := query(tx, `SELECT 'R'||e.no record_id,e.action,e.created,e.important FROM events e JOIN records r
 ON r.space=e.space AND r.no=e.no WHERE e.space=? AND r.topic=? AND r.status='active' ORDER BY e.id DESC LIMIT 5`, sid, topic)
	out["recent"] = recent
	return out, err
}
