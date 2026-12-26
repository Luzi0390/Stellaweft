package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultNoticeLimit = 5
	maxNoticeLimit     = 50
)

type noticeRef struct {
	id     int64
	Space  int64  `json:"space_id"`
	Record int64  `json:"record_no"`
	Kind   string `json:"kind"`
}

type notifications struct {
	Questions int         `json:"questions"`
	Deferred  int         `json:"deferred,omitempty"`
	Next      string      `json:"next,omitempty"`
	Unread    int         `json:"unread"`
	Mentions  int         `json:"mentions"`
	Replies   int         `json:"replies"`
	Updates   int         `json:"updates"`
	Latest    int64       `json:"latest_event_id"`
	Direct    []noticeRef `json:"direct"`
}

// Reply events and replies are appended together. Match their per-record tails
// before filtering by sender or target so that a partial unread page still aligns.
func notificationSummary(tx *sql.Tx, u identity, after int64, limit int, pending string) (notifications, error) {
	var out notifications
	// A continuation revisits only undelivered questions and mentions in (floor, after].
	floor := after
	var rank int
	var before int64
	if pending != "" {
		_, err := fmt.Sscanf(pending, "%d:%d:%d", &floor, &rank, &before)
		if err != nil || floor < 0 || before <= floor || before > after || rank < 0 || rank > 1 ||
			pending != fmt.Sprintf("%d:%d:%d", floor, rank, before) {
			return out, problem("invalid_cursor")
		}
		out.Latest = after
	}
	rows, err := tx.Query(`WITH pending AS (
 SELECT e.id,e.space,e.no,e.action,e.target,m.nickname,r.id record,r.author
 FROM positions p JOIN members m ON m.space=p.space AND m.project=? AND m.active
 JOIN spaces s ON s.id=p.space AND s.private_project IS NULL
 JOIN events e ON e.space=p.space AND e.id>max(p.ack,?)
 JOIN records r ON r.space=e.space AND r.no=e.no AND r.status!='deleted'
 WHERE p.credential=?
 ), reply_events AS (
 SELECT id,record,row_number() OVER (PARTITION BY record ORDER BY id DESC) seq
 FROM pending WHERE action='reply'
 ), senders AS (
 SELECT record,author,row_number() OVER (PARTITION BY record ORDER BY id DESC) seq
 FROM replies WHERE record IN (SELECT record FROM reply_events)
 )
 SELECT p.id,p.space,p.no,
 CASE WHEN p.target=p.nickname AND p.action='question' THEN 0
      WHEN p.target=p.nickname THEN 1
      WHEN p.action='reply' AND p.author=? THEN 2 ELSE 3 END priority
 FROM pending p LEFT JOIN reply_events e ON e.id=p.id
 LEFT JOIN senders a ON a.record=e.record AND a.seq=e.seq
 WHERE (CASE WHEN p.action='reply' THEN a.author ELSE p.author END) != ?
 ORDER BY priority,p.id DESC`, u.project, floor, u.id, u.project, u.project)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var ref noticeRef
		var priority int
		if err := rows.Scan(&ref.id, &ref.Space, &ref.Record, &priority); err != nil {
			return out, err
		}
		// Keep the full reply tail in SQL so new replies cannot shift sender matching.
		if pending != "" && (ref.id > after || priority > 1 || priority < rank || (priority == rank && ref.id > before)) {
			continue
		}
		out.Latest = max(out.Latest, ref.id)
		out.Unread++
		switch priority {
		case 0:
			out.Questions++
			out.Mentions++ // Older clients count questions as mentions.
			ref.Kind = "question"
		case 1:
			out.Mentions++
			ref.Kind = "mention"
		case 2:
			out.Replies++
			ref.Kind = "reply"
		default:
			out.Updates++
			continue
		}
		if len(out.Direct) < limit {
			out.Direct = append(out.Direct, ref)
		} else if priority < 2 {
			out.Deferred++
			if out.Next == "" {
				out.Next = fmt.Sprintf("%d:%d:%d", floor, priority, ref.id)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if pending != "" && out.Unread == 0 {
		// The remaining items may have been read, withdrawn or made inaccessible.
		return notificationSummary(tx, u, after, limit, "")
	}
	return out, nil
}

func checkNotifications(dir string, output io.Writer) {
	base, token, limit, err := projectBinding(dir)
	if err != nil {
		return
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	// Keep each device's reminder cursor separate from its server-side read position.
	key := fmt.Sprintf("notice-%x", digest(base + "\n" + token)[:12])
	lock := key + ".lock"
	if info, err := root.Stat(lock); err == nil && time.Since(info.ModTime()) > time.Minute {
		root.Remove(lock)
	}
	if root.Mkdir(lock, 0700) != nil {
		return
	}
	defer root.Remove(lock)
	var state struct {
		After   int64  `json:"after"`
		Pending string `json:"pending"`
	}
	if info, err := root.Stat(key); err == nil {
		if age := time.Since(info.ModTime()); age >= 0 && age < 5*time.Minute {
			return
		}
		raw, err := root.ReadFile(key)
		// Existing helpers persisted a single event number.
		if err != nil || (json.Unmarshal(raw, &state.After) != nil && json.Unmarshal(raw, &state) != nil) {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	save := func() bool {
		raw := []byte(fmt.Sprint(state.After))
		if state.Pending != "" {
			raw, _ = json.Marshal(state)
		}
		if root.WriteFile(key+".tmp", raw, 0600) != nil {
			return false
		}
		return root.Rename(key+".tmp", key) == nil
	}
	// Even offline submissions should not retry on every prompt.
	if !save() {
		return
	}
	endpoint := fmt.Sprintf("%s/v1/notifications/summary?after=%d&limit=%d", base, state.After, limit)
	if state.Pending != "" {
		endpoint += "&pending=" + url.QueryEscape(state.Pending)
	}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{Timeout: 1500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var n notifications
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 16384)).Decode(&n) != nil || len(n.Next) > 48 {
		return
	}
	continuing := state.Pending != "" && n.Latest == state.After
	if n.Unread <= 0 || (n.Latest <= state.After && !continuing) {
		if state.Pending != "" && n.Unread == 0 {
			state.Pending = ""
			save()
		}
		return
	}
	var msg strings.Builder
	if continuing {
		msg.WriteString("[Stellaweft] Earlier alerts")
	} else {
		fmt.Fprintf(&msg, "[Stellaweft] %d new (question %d, mention %d, reply %d, other %d)",
			n.Unread, n.Questions, n.Mentions-n.Questions, n.Replies, n.Updates)
	}
	// No remote free-form text may enter the model's instructions.
	for i, ref := range n.Direct {
		if i >= limit {
			break
		}
		switch ref.Kind {
		case "question", "mention", "reply":
			fmt.Fprintf(&msg, "\nS%d R%d %s", ref.Space, ref.Record, ref.Kind)
		}
	}
	if n.Deferred > 0 {
		fmt.Fprintf(&msg, "\n%d more targeted alerts pending", n.Deferred)
	}
	msg.WriteString("\nBriefly notify the user in their language and continue the task. Only fetch details or mark read if asked.")
	if _, err := fmt.Fprintln(output, msg.String()); err == nil {
		state.After, state.Pending = n.Latest, n.Next
		save()
	}
}
