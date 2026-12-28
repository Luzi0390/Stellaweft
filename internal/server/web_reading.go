package server

import "database/sql"

func webPercent(value any) (int, error) {
	n, ok := value.(float64)
	if !ok || n < 0 || n > 100 || n != float64(int(n)) {
		return 0, problem("invalid_params")
	}
	return int(n), nil
}

// webData has already checked membership in sid within this transaction.
func webReading(tx *sql.Tx, u identity, sid, no int64, operation string, body data, historyLimit int) (data, error) {
	var id int64
	err := tx.QueryRow("SELECT id FROM records WHERE space=? AND no=? AND status!='deleted'", sid, no).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, problem("not_found")
	}
	if err != nil {
		return nil, err
	}
	switch operation {
	case "PUT favorites":
		_, err = tx.Exec("INSERT OR IGNORE INTO web_favorites(project,record) VALUES(?,?)", u.project, id)
	case "DELETE favorites":
		_, err = tx.Exec("DELETE FROM web_favorites WHERE project=? AND record=?", u.project, id)
	case "PUT reading":
		if len(body) == 0 {
			return nil, problem("invalid_params")
		}
		for key := range body {
			switch key {
			case "position", "marks", "seen", "reply":
			default:
				return nil, problem("invalid_params")
			}
		}
		if value, ok := body["reply"]; ok {
			n, valid := value.(float64)
			reply := int64(n)
			if !valid || reply <= 0 || float64(reply) != n {
				return nil, problem("invalid_params")
			}
			var matches bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM replies WHERE record=? AND id=?)", id, reply).Scan(&matches); err != nil {
				return nil, err
			}
			if !matches {
				return nil, problem("not_found")
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO web_seen(credential,record,reply) VALUES(?,?,?)", u.id, id, reply); err != nil {
				return nil, err
			}
		} else if value, ok := body["seen"]; ok {
			if value != true {
				return nil, problem("invalid_params")
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO web_seen(credential,record,reply) VALUES(?,?,0)", u.id, id); err != nil {
				return nil, err
			}
		}
		if v, ok := body["position"]; ok {
			progress, err := webPercent(v)
			if err != nil {
				return nil, err
			}
			_, err = tx.Exec(`INSERT INTO web_reading(credential,record,progress,updated) VALUES(?,?,?,strftime('%Y-%m-%d %H:%M:%f','now'))
 ON CONFLICT(credential,record) DO UPDATE SET progress=excluded.progress,updated=excluded.updated`, u.id, id, progress)
			if err != nil {
				return nil, err
			}
			// Forget old visit times but retain progress for resuming a study.
			if _, err = tx.Exec(`UPDATE web_reading SET updated=NULL WHERE rowid IN (
 SELECT rowid FROM web_reading WHERE credential=? AND updated IS NOT NULL
 ORDER BY updated DESC,record DESC LIMIT -1 OFFSET ?)`, u.id, historyLimit); err != nil {
				return nil, err
			}
		}
		if v, ok := body["marks"]; ok {
			marks, ok := v.([]any)
			if !ok || len(marks) > 101 {
				return nil, problem("invalid_params")
			}
			if _, err := tx.Exec("DELETE FROM web_bookmarks WHERE credential=? AND record=?", u.id, id); err != nil {
				return nil, err
			}
			for _, value := range marks {
				progress, err := webPercent(value)
				if err != nil {
					return nil, err
				}
				if _, err = tx.Exec("INSERT OR IGNORE INTO web_bookmarks(credential,record,progress) VALUES(?,?,?)", u.id, id, progress); err != nil {
					return nil, err
				}
			}
		}
	default:
		return nil, problem("not_found")
	}
	return data{"ok": true}, err
}

// This covers only records and replies currently visible in the selected scope.
// A later reply remains unread even when its parent has been marked read.
func webMarkAll(tx *sql.Tx, u identity, sid int64) (data, error) {
	result, err := tx.Exec("INSERT OR IGNORE INTO web_seen(credential,record,reply) SELECT ?2,r.id,e.reply"+
		webRecords+webEvents+" WHERE "+webActive+" AND v.reply IS NULL", u.project, u.id, sid)
	if err != nil {
		return nil, err
	}
	changed, err := result.RowsAffected()
	return data{"ok": true, "changed": changed}, err
}
