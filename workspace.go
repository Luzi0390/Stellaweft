package main

import (
	"database/sql"
	"strings"
)

func str(a data, k string) string   { v, _ := a[k].(string); return v }
func number(a data, k string) int64 { v, _ := a[k].(float64); return int64(v) }

func workspace(tx *sql.Tx, u identity, sid int64) (data, error) {
	if u.project == 0 {
		spaces, err := query(tx, "SELECT id space_id,name,description FROM spaces WHERE private_project IS NULL AND (?=0 OR id=?)", sid, sid)
		if err != nil {
			return nil, err
		}
		devices, err := query(tx, `SELECT c.id credential_id,c.project project_id,p.name,p.owner FROM credentials c JOIN projects p ON c.project=p.id WHERE revoked=0`)
		return data{"role": "admin", "spaces": spaces, "devices": devices}, err
	}
	var name string
	if err := tx.QueryRow("SELECT name FROM projects WHERE id=?", u.project).Scan(&name); err != nil {
		return nil, err
	}
	spaces, err := query(tx, `SELECT s.id space_id,s.name,s.description,m.nickname,m.mode,
 (SELECT count(*) FROM events WHERE space=s.id AND id>p.ack) unread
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
	out := data{"role": role, "project_id": u.project, "project_name": name, "credential_id": u.id, "spaces": spaces, "private": u.owner, "can_invite": u.owner}
	out["notification_hook"] = data{
		"client": "Codex", "event": "UserPromptSubmit", "cooldown_seconds": 300,
		"optional": true, "local_status": "unknown", "requires_user_consent": true,
		"default_mode": "on_demand", "on_demand_tool": "get_updates",
		"setup":  "stellaweft codex-setup --notifications",
		"guide":  "https://github.com/Luzi0390/Stellaweft/blob/main/docs/usage.md#notifications",
		"review": "/hooks",
	}
	if u.owner {
		var unread int64
		if err = tx.QueryRow(`SELECT count(*) FROM positions p JOIN spaces s ON p.space=s.id
 JOIN events e ON e.space=p.space AND e.id>p.ack WHERE p.credential=? AND s.private_project=?`, u.id, u.project).Scan(&unread); err != nil {
			return nil, err
		}
		out["private_unread"] = unread
	}
	if sid > 0 {
		out["members"], err = query(tx, `SELECT nickname FROM members WHERE space=? AND active ORDER BY nickname`, sid)
	}
	return out, err
}

func execute(tx *sql.Tx, u identity, name string, a data) (data, error) {
	sid := number(a, "space_id")
	for _, v := range a {
		if s, ok := v.(string); ok && sensitive.MatchString(s) {
			return nil, problem("sensitive_content")
		}
	}
	admin := u.project == 0
	manage := admin || u.owner
	out := data{"ok": true}
	switch name {
	case "get_workspace_info":
		return workspace(tx, u, sid)
	case "create_project":
		if !admin {
			return nil, problem("forbidden")
		}
		pid, err := createProject(tx, str(a, "name"), true)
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
		return out, change(tx, "UPDATE credentials SET revoked=1 WHERE id=? AND project IS NOT NULL AND revoked=0", number(a, "credential_id"))
	case "create_device_code":
		if admin {
			return nil, problem("forbidden")
		}
		return makeCode(tx, u, 0)
	case "create_space":
		if !manage {
			return nil, problem("forbidden")
		}
		pid := number(a, "project_id")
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
		id, err := newSpace(tx, pid, str(a, "name"), str(a, "description"), str(a, "nickname"), false)
		return data{"space_id": id}, err
	}
	private := str(a, "scope") == "private"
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
	topic := number(a, "topic_id")
	switch name {
	case "create_invite":
		if !manage || private {
			return nil, problem("forbidden")
		}
		if admin {
			nick = "服务管理员"
			if str(a, "lang") == "en" {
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
			nick = str(a, "nickname")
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
		if a["name"] != nil && !validName(str(a, "name")) {
			return nil, problem("invalid_name")
		}
		return out, change(tx, "UPDATE topics SET name=coalesce(?,name),archived=coalesce(?,archived) WHERE space=? AND id=?", a["name"], a["archive"], sid, topic)
	case "create_topic":
		if !validName(str(a, "name")) {
			return nil, problem("invalid_name")
		}
		err := tx.QueryRow("INSERT INTO topics(space,name) VALUES(?,?) RETURNING id", sid, strings.TrimSpace(str(a, "name"))).Scan(&topic)
		return data{"topic_id": topic}, err
	case "get_updates", "ack_updates":
		return updates(tx, u.id, sid, number(a, "position"))
	case "get_research_context":
		return researchContext(tx, sid, topic)
	case "search", "list_topics", "read":
		return lookup(tx, sid, name, a)
	default:
		return recordAction(tx, u, sid, mode, name, a)
	}
}

func updates(tx *sql.Tx, credential, sid, pos int64) (data, error) {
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
	rows, err := query(tx, `SELECT e.id position,'R'||r.no record_id,e.created,r.status,
 CASE WHEN r.status='deleted' THEN 'withdrawn' ELSE e.action END action,
 CASE WHEN r.status!='deleted' THEN e.target END target,
 CASE WHEN r.status!='deleted' THEN r.title END title
 FROM events e JOIN records r ON e.space=r.space AND e.no=r.no
 WHERE e.space=? AND e.id>? AND (?<=? OR e.id<=?) ORDER BY e.id LIMIT 10`, sid, ack, offered, ack, offered)
	if err != nil {
		return nil, err
	}
	out := data{"events": rows}
	if len(rows) > 0 {
		last := rows[len(rows)-1]["position"]
		out["position"] = last
		err = change(tx, "UPDATE positions SET offered=? WHERE credential=? AND space=?", last, credential, sid)
	}
	return out, err
}
