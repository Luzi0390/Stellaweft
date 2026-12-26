package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type noticeRef struct {
	Space  int64  `json:"space_id"`
	Record int64  `json:"record_no"`
	Kind   string `json:"kind"`
}

type notifications struct {
	Unread   int         `json:"unread"`
	Mentions int         `json:"mentions"`
	Replies  int         `json:"replies"`
	Updates  int         `json:"updates"`
	Latest   int64       `json:"latest_event_id"`
	Direct   []noticeRef `json:"direct"`
}

// Reply events and replies are appended together. Match their per-record tails
// before filtering by sender or target so that a partial unread page still aligns.
func notificationSummary(tx *sql.Tx, u identity, after int64) (notifications, error) {
	var out notifications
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
 SELECT p.id,p.space,p.no,p.action,p.target=p.nickname,p.author=?
 FROM pending p LEFT JOIN reply_events e ON e.id=p.id
 LEFT JOIN senders a ON a.record=e.record AND a.seq=e.seq
 WHERE (CASE WHEN p.action='reply' THEN a.author ELSE p.author END) != ?
 ORDER BY p.id DESC`, u.project, after, u.id, u.project, u.project)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, space, no int64
		var action string
		var targeted, mine bool
		if err := rows.Scan(&id, &space, &no, &action, &targeted, &mine); err != nil {
			return out, err
		}
		out.Latest = max(out.Latest, id)
		out.Unread++
		switch {
		case targeted:
			out.Mentions++
			if action != "question" {
				action = "mention"
			}
		case action == "reply" && mine:
			out.Replies++
		default:
			out.Updates++
			continue
		}
		if len(out.Direct) < 3 {
			out.Direct = append(out.Direct, noticeRef{space, no, action})
		}
	}
	return out, rows.Err()
}

func checkNotifications(dir string, output io.Writer) {
	base, token, err := projectBinding(dir)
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
	var last int64
	if info, err := root.Stat(key); err == nil {
		if age := time.Since(info.ModTime()); age >= 0 && age < 5*time.Minute {
			return
		}
		raw, err := root.ReadFile(key)
		if err != nil || json.Unmarshal(raw, &last) != nil {
			return
		}
	} else if !os.IsNotExist(err) {
		return
	}
	save := func(cursor int64) bool {
		if root.WriteFile(key+".tmp", []byte(fmt.Sprint(cursor)), 0600) != nil {
			return false
		}
		return root.Rename(key+".tmp", key) == nil
	}
	// Even offline submissions should not retry on every prompt.
	if !save(last) {
		return
	}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/v1/notifications/summary?after=%d", base, last), nil)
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
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&n) != nil || n.Latest <= last || n.Unread <= 0 {
		return
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "Stellaweft 有 %d 条新动态（定向 %d，回复 %d，其他 %d）。", n.Unread, n.Mentions, n.Replies, n.Updates)
	// No remote free-form text may enter the model's instructions.
	for i, ref := range n.Direct {
		if i >= 3 {
			break
		}
		label := map[string]string{"question": "定向提问", "reply": "回复你的记录", "mention": "提及你"}[ref.Kind]
		if label != "" {
			fmt.Fprintf(&msg, "空间 %d 的 R%d：%s。", ref.Space, ref.Record, label)
		}
	}
	msg.WriteString("请在本次回复中简短提醒用户，继续当前任务。仅在用户要求时查看详情或确认已读。")
	if _, err := fmt.Fprintln(output, msg.String()); err == nil {
		save(n.Latest)
	}
}
