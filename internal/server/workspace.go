package server

import (
	"database/sql"
	"strings"

	"stellaweft/internal/shared"
)

// Client support is independent of the server build. Recommend only a published release.
const minimumClientVersion = "0.3.0"
const recommendedClientVersion = "0.4.0"

func serverInfo() data {
	return data{
		"version": shared.Version,
		"client": data{
			"minimum_version":     minimumClientVersion,
			"recommended_version": recommendedClientVersion,
			"check":               "stellaweft-client update --check",
		},
		"capabilities": []string{"notification_preferences", "notification_summary", "grouped_notifications", "error_details", "health", "research_importance", "space_notification_filters"},
	}
}

func workspace(tx *sql.Tx, u identity, sid int64) (data, error) {
	if u.project == 0 {
		spaces, err := query(tx, "SELECT id space_id,name,description FROM spaces WHERE private_project IS NULL AND (?=0 OR id=?)", sid, sid)
		if err != nil {
			return nil, err
		}
		devices, err := query(tx, `SELECT c.id credential_id,c.project project_id,p.name,p.owner FROM credentials c JOIN projects p ON c.project=p.id WHERE revoked=0`)
		return data{"server": serverInfo(), "role": "admin", "spaces": spaces, "devices": devices}, err
	}
	var name string
	if err := tx.QueryRow("SELECT name FROM projects WHERE id=?", u.project).Scan(&name); err != nil {
		return nil, err
	}
	spaces, err := query(tx, `SELECT s.id space_id,s.name,s.description,m.nickname,m.mode,p.notification_filter,
 (SELECT count(*) FROM records WHERE space=s.id AND kind='question' AND status='active' AND NOT resolved) unresolved
 FROM spaces s JOIN members m ON m.space=s.id JOIN positions p ON p.space=s.id
 WHERE p.credential=? AND m.project=? AND m.active AND s.private_project IS NULL AND (?=0 OR s.id=?)`, u.id, u.project, sid, sid)
	if err != nil {
		return nil, err
	}
	if sid != 0 && len(spaces) == 0 {
		return nil, problem("unavailable")
	}
	role := "guest"
	if u.owner {
		role = "owner"
	}
	out := data{"server": serverInfo(), "role": role, "project_id": u.project, "project_name": name, "credential_id": u.id, "spaces": spaces, "private": u.owner, "can_invite": u.owner}
	out["notification_hook"] = data{
		"client": "Codex", "event": "UserPromptSubmit", "cooldown_seconds": 300,
		"optional": true, "local_status": "unknown", "requires_user_consent": true,
		"default_mode": "on_demand", "on_demand_tool": "get_updates",
		"setup":        "stellaweft codex-setup --notifications",
		"client_setup": "stellaweft-client codex-setup --notifications",
		"guide":        usageURL("zh", "notifications"),
		"guides":       data{"zh": usageURL("zh", "notifications"), "en": usageURL("en", "notifications")},
		"review":       "/hooks",
	}
	if sid > 0 {
		out["members"], err = query(tx, `SELECT nickname FROM members WHERE space=? AND active ORDER BY nickname`, sid)
	}
	return out, err
}

// Scope the summary to the request. Keep numeric updates and inclusive mentions
// for older clients. Private events never contribute to shared totals.
func attachUpdates(tx *sql.Tx, u identity, sid int64, private bool, name string, includeAll bool, out data) error {
	var mode string
	var lastCheck *string
	if err := tx.QueryRow("SELECT notification_mode,last_hook_check FROM credentials WHERE id=?", u.id).Scan(&mode, &lastCheck); err != nil {
		return err
	}
	if name == "get_workspace_info" {
		out["notifications"] = data{"mode": mode, "last_hook_check": lastCheck, "cooldown_seconds": 300}
	}
	full := includeAll || name == "get_updates"
	if mode == "silent" && !full {
		return nil
	}
	rows, err := tx.Query(notificationEvents+`, counted AS (
 SELECT *, (?5 OR notify) AS counted_event FROM alerts
 )
 SELECT space,private,sum(counted_event),count(DISTINCT CASE WHEN counted_event THEN no END),
 sum(priority=0 AND counted_event),sum(priority=1 AND counted_event),
 sum(priority=2 AND counted_event),sum(priority=3 AND counted_event),
 max(is_direct AND notify),sum(notify)
 FROM counted GROUP BY space`, u.id, 0, 0, false, full)
	if err != nil {
		return err
	}
	defer rows.Close()
	spaces, workspace := out["spaces"].([]data)
	bySpace := make(map[int64]data, len(spaces))
	for _, space := range spaces {
		space["unread"], space["unread_records"] = 0, 0
		bySpace[space["space_id"].(int64)] = space
	}
	var total, notifiable, privateUnread, unread, records, questions, mentions, replies, other, attention int
	for rows.Next() {
		var space int64
		var secret, important bool
		var n, distinct, q, m, r, o, eligible int
		if err := rows.Scan(&space, &secret, &n, &distinct, &q, &m, &r, &o, &important, &eligible); err != nil {
			return err
		}
		if secret {
			privateUnread = n
		} else {
			total += n
			if mode != "silent" {
				notifiable += eligible
			}
			if item := bySpace[space]; item != nil {
				item["unread"], item["unread_records"] = n, distinct
			}
			if sid != 0 && sid != space && important && mode != "silent" {
				attention++
			}
		}
		if private != secret || (sid != 0 && sid != space) {
			continue
		}
		unread += n
		records += distinct
		questions += q
		mentions += m
		replies += r
		other += o
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if workspace {
		out["total_unread"] = total
		if includeAll {
			out["notifiable_unread"] = notifiable
		}
		if u.owner {
			out["private_unread"] = privateUnread
		}
	}
	summary := data{"unread": unread, "unread_records": records, "questions": questions, "mentions": mentions, "replies": replies, "other": other}
	if private {
		summary["scope"] = "private"
	} else if sid != 0 {
		summary["space_id"] = sid
		out["other_spaces_attention"] = attention
	} else {
		summary["scope"] = "shared"
	}
	out["update_summary"] = summary
	out["updates"], out["mentions"] = unread, questions+mentions
	return nil
}

func setSpaceFilters(tx *sql.Tx, u identity, preferences []any) (data, error) {
	seen := make(map[int64]bool, len(preferences))
	for _, item := range preferences {
		pref := item.(data)
		sid, filter := shared.Number(pref, "space_id"), shared.Str(pref, "filter")
		if seen[sid] {
			return nil, problem("invalid_request")
		}
		seen[sid] = true
		var previous string
		err := tx.QueryRow(`SELECT p.notification_filter FROM positions p
 JOIN members m ON m.space=p.space JOIN spaces s ON s.id=p.space
 WHERE p.credential=? AND p.space=? AND m.project=? AND m.active AND s.private_project IS NULL`,
			u.id, sid, u.project).Scan(&previous)
		if err != nil {
			return nil, err
		}
		if previous == filter {
			continue
		}
		if previous == "mute" {
			var unread, questions int
			err = tx.QueryRow(visibleEvents+` SELECT count(*),coalesce(sum(priority=0),0) FROM visible`,
				u.id, sid, 0, false).Scan(&unread, &questions)
			if err != nil {
				return nil, err
			}
			pref["restored_unread"] = data{"unread": unread, "questions": questions}
		}
		err = change(tx, `UPDATE positions SET notification_filter=?,
 notification_since=CASE WHEN notification_filter='mute' THEN
 (SELECT coalesce(max(id),0) FROM events WHERE space=positions.space) ELSE notification_since END
 WHERE credential=? AND space=?`, filter, u.id, sid)
		if err != nil {
			return nil, err
		}
	}
	return data{"ok": true, "preferences": preferences}, nil
}

func execute(tx *sql.Tx, u identity, name string, a data, pageSize int) (data, error) {
	sid := shared.Number(a, "space_id")
	for _, v := range a {
		if s, ok := v.(string); ok && shared.Sensitive.MatchString(s) {
			return nil, problem("sensitive_content")
		}
	}
	admin := u.project == 0
	manage := admin || u.owner
	out := data{"ok": true}
	switch name {
	case "get_workspace_info":
		return workspace(tx, u, sid)
	case "set_space_notification_filters":
		if admin {
			return nil, problem("forbidden")
		}
		return setSpaceFilters(tx, u, a["preferences"].([]any))
	case "set_notification_mode":
		if admin {
			return nil, problem("forbidden")
		}
		out["mode"] = a["mode"]
		out["local_status"] = "unknown"
		return out, change(tx, "UPDATE credentials SET notification_mode=? WHERE id=?", a["mode"], u.id)
	case "create_project":
		if !admin {
			return nil, problem("forbidden")
		}
		pid, err := createProject(tx, shared.Str(a, "name"), true)
		if err != nil {
			return nil, err
		}
		u.project = pid
		out, err = makeCode(tx, u, 0)
		out["project_id"] = pid
		return out, err
	case "revoke_device":
		if !admin {
			return nil, problem("forbidden")
		}
		return out, change(tx, "UPDATE credentials SET revoked=1 WHERE id=? AND project IS NOT NULL AND revoked=0", shared.Number(a, "credential_id"))
	case "create_device_code":
		if admin {
			return nil, problem("forbidden")
		}
		return makeCode(tx, u, 0)
	case "create_space":
		if !manage {
			return nil, problem("forbidden")
		}
		pid := shared.Number(a, "project_id")
		if admin {
			if tx.QueryRow("SELECT id FROM projects WHERE id=? AND owner=1", pid).Scan(&pid) != nil {
				return nil, problem("owner_project_required")
			}
		} else {
			if pid != 0 && pid != u.project {
				return nil, problem("forbidden")
			}
			pid = u.project
		}
		id, err := newSpace(tx, pid, shared.Str(a, "name"), shared.Str(a, "description"), shared.Str(a, "nickname"), false)
		return data{"space_id": id}, err
	}
	private := shared.Str(a, "scope") == "private"
	if private == (sid != 0) {
		return nil, problem("scope_required")
	}
	var nick, mode string
	if private {
		if !u.owner {
			return nil, problem("forbidden")
		}
		if err := tx.QueryRow("SELECT id FROM spaces WHERE private_project=?", u.project).Scan(&sid); err != nil {
			return nil, err
		}
		mode = "private"
	} else if admin {
		if err := tx.QueryRow("SELECT id FROM spaces WHERE id=? AND private_project IS NULL", sid).Scan(&sid); err != nil {
			return nil, err
		}
	} else {
		err := tx.QueryRow(`SELECT nickname,mode FROM members m JOIN spaces s ON s.id=m.space
  WHERE m.space=? AND m.project=? AND m.active AND s.private_project IS NULL`, sid, u.project).Scan(&nick, &mode)
		if err != nil {
			return nil, err
		}
	}
	topic := shared.Number(a, "topic_id")
	switch name {
	case "create_invite":
		if !manage || private {
			return nil, problem("forbidden")
		}
		if admin {
			nick = "服务管理员"
			if shared.Str(a, "lang") == "en" {
				nick = "Server administrator"
			}
		}
		out, err := makeCode(tx, u, sid)
		if err != nil {
			return nil, err
		}
		out["inviter"] = nick
		return out, nil
	case "set_publish_mode":
		return out, change(tx, "UPDATE members SET mode=? WHERE space=? AND project=?", a["mode"], sid, u.project)
	case "leave_space", "remove_member":
		if name == "remove_member" {
			if !manage {
				return nil, problem("forbidden")
			}
			nick = shared.Str(a, "nickname")
		}
		var pid int64
		err := tx.QueryRow("UPDATE members SET active=0 WHERE space=? AND nickname_key=? AND active=1 RETURNING project", sid, strings.ToLower(nick)).Scan(&pid)
		if err != nil {
			return nil, err
		}
		if _, err = tx.Exec("DELETE FROM positions WHERE space=? AND credential IN (SELECT id FROM credentials WHERE project=?)", sid, pid); err != nil {
			return nil, err
		}
		_, err = tx.Exec("DELETE FROM codes WHERE space=? AND issuer IN (SELECT id FROM credentials WHERE project=?)", sid, pid)
		return out, err
	case "manage_topic":
		if !manage {
			return nil, problem("forbidden")
		}
		if a["name"] != nil && !shared.ValidName(shared.Str(a, "name")) {
			return nil, problem("invalid_name")
		}
		return out, change(tx, "UPDATE topics SET name=coalesce(?,name),archived=coalesce(?,archived) WHERE space=? AND id=?", a["name"], a["archive"], sid, topic)
	case "create_topic":
		if !shared.ValidName(shared.Str(a, "name")) {
			return nil, problem("invalid_name")
		}
		err := tx.QueryRow("INSERT INTO topics(space,name) VALUES(?,?) RETURNING id", sid, strings.TrimSpace(shared.Str(a, "name"))).Scan(&topic)
		return data{"topic_id": topic}, err
	case "get_updates", "ack_updates":
		return updates(tx, u.id, sid, shared.Number(a, "position"), pageSize)
	case "get_research_context":
		return researchContext(tx, sid, topic)
	case "search", "list_topics", "read":
		return lookup(tx, sid, name, a)
	default:
		return recordAction(tx, u, sid, mode, name, a)
	}
}

func updates(tx *sql.Tx, credential, sid, pos int64, pageSize int) (data, error) {
	var ack, offered int64
	if err := tx.QueryRow("SELECT ack,offered FROM positions WHERE credential=? AND space=?", credential, sid).Scan(&ack, &offered); err != nil {
		return nil, err
	}
	if pos > 0 {
		if pos == ack {
			return data{"ack": ack}, nil
		}
		if pos != offered || pos < ack {
			return nil, problem("invalid_position")
		}
		return data{"ack": pos}, change(tx, "UPDATE positions SET ack=? WHERE credential=? AND space=?", pos, credential, sid)
	}
	rows, err := query(tx, visibleEvents+`
 SELECT e.id position,'R'||e.no record_id,e.created,e.status,e.display_action action,
 CASE WHEN e.status!='deleted' THEN e.target END target,
 CASE WHEN e.status!='deleted' THEN r.title END title,
 CASE WHEN e.status='obsolete' THEN 'R'||e.replaced_by END superseded_by,
 CASE WHEN e.status!='deleted' THEN e.important END important,
 CASE WHEN e.status!='deleted' THEN e.important_change END important_change,
 CASE WHEN e.status!='deleted' THEN e.verification_before END verification_before,
 CASE WHEN e.status!='deleted' THEN e.verification_after END verification_after,
 CASE WHEN e.status!='active' OR e.verification_after='refuted' THEN e.was_read END previously_read
 FROM visible e JOIN records r ON r.id=e.record
 ORDER BY e.id LIMIT ?5`, credential, sid, 0, false, pageSize)
	if err != nil {
		return nil, err
	}
	// Repeat the outstanding page, but don't get stuck when all of it was withdrawn.
	if offered > ack {
		for i, row := range rows {
			if row["position"].(int64) > offered {
				if i > 0 {
					rows = rows[:i]
				}
				break
			}
		}
	}
	out := data{"events": rows}
	if len(rows) > 0 {
		last := rows[len(rows)-1]["position"]
		out["position"] = last
		err = change(tx, "UPDATE positions SET offered=? WHERE credential=? AND space=?", last, credential, sid)
	}
	return out, err
}
