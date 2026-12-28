package server

import (
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"stellaweft/internal/shared"
)

//go:embed schema.sql
var baseSchema string

//go:embed web_schema.sql
var webSchema string

var schema = baseSchema + "\n" + webSchema

type problem string

func (p problem) Error() string { return string(p) }
func message(err error) string {
	var p problem
	if errors.As(err, &p) {
		return string(p)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "unavailable"
	}
	if strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return "already_exists"
	}
	return "storage_error"
}

func OpenStore(path string, initDB bool) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	var version int
	err = db.QueryRow("PRAGMA user_version").Scan(&version)
	if err == nil && ((!initDB && (version < 1 || version > 5)) || (initDB && version != 0)) {
		err = fmt.Errorf("unexpected database version %d", version)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Freeze the acknowledgement boundary only on invalidation. Later page
// acknowledgements can skip hidden publications and must not revive them.
const snapshotReaders = `UPDATE events SET prior_readers=(
 SELECT json_group_array(p.credential) FROM positions p
 WHERE p.space=events.space AND
 (SELECT min(e.id) FROM events e WHERE e.space=events.space AND e.no=events.no)
 BETWEEN p.baseline+1 AND p.ack
 ) WHERE `

// Upgrade only when starting the service so backup can still copy an older database.
func UpgradeStore(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version == 5 {
		return err
	}
	if version < 1 || version > 4 {
		return fmt.Errorf("unexpected database version %d", version)
	}
	if version == 1 {
		_, err = tx.Exec(`ALTER TABLE events ADD COLUMN actor INTEGER REFERENCES credentials;
 ALTER TABLE events ADD COLUMN prior_readers TEXT;
 CREATE INDEX events_record ON events(space,no,id);
 ALTER TABLE positions ADD COLUMN baseline INTEGER NOT NULL DEFAULT 0;
 UPDATE positions SET baseline=ack WHERE offered=0;
CREATE TRIGGER position_baseline AFTER INSERT ON positions WHEN new.ack>0 BEGIN
 UPDATE positions SET baseline=new.ack WHERE credential=new.credential AND space=new.space;
END;
 ` + snapshotReaders + `action IN ('status','superseded') AND EXISTS (
 SELECT 1 FROM records r WHERE r.space=events.space AND r.no=events.no AND r.status!='active');`)
		if err != nil {
			return err
		}
	}
	if version <= 2 {
		_, err = tx.Exec(`ALTER TABLE credentials ADD COLUMN notification_mode TEXT NOT NULL DEFAULT 'unset'
 CHECK(notification_mode IN ('unset','on_demand','hook','silent'));
 ALTER TABLE credentials ADD COLUMN last_hook_check TEXT;`)
		if err != nil {
			return err
		}
	}
	if version <= 3 {
		_, err = tx.Exec(`ALTER TABLE positions ADD COLUMN notification_filter TEXT NOT NULL DEFAULT 'all' CHECK(notification_filter IN ('all','important','direct','mute'));
 ALTER TABLE positions ADD COLUMN notification_since INTEGER NOT NULL DEFAULT 0;
 ALTER TABLE records ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1));
 ALTER TABLE replies ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1));
 ALTER TABLE events ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK(important IN (0,1));
 ALTER TABLE events ADD COLUMN important_change TEXT CHECK(important_change IN ('promoted','removed','restored'));
 ALTER TABLE events ADD COLUMN verification_before TEXT;
 ALTER TABLE events ADD COLUMN verification_after TEXT;
 PRAGMA user_version = 4;`)
		if err != nil {
			return err
		}
	}
	if _, err = tx.Exec(webSchema); err != nil {
		return err
	}
	return tx.Commit()
}

func query(tx *sql.Tx, q string, args ...any) ([]data, error) {
	rows, err := tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []data{}
	for rows.Next() {
		values := make([]any, len(names))
		ptr := make([]any, len(names))
		for i := range values {
			ptr[i] = &values[i]
		}
		if err := rows.Scan(ptr...); err != nil {
			return nil, err
		}
		row := data{}
		for i, k := range names {
			row[k] = values[i]
			if n, ok := values[i].(int64); k == "important" && ok {
				row[k] = n != 0
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func change(tx *sql.Tx, q string, args ...any) error {
	res, err := tx.Exec(q, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return problem("unavailable")
	}
	return err
}

type identity struct {
	id, project int64
	owner       bool
}

func authenticate(tx *sql.Tx, token string) (identity, error) {
	var u identity
	if !shared.ValidBindingToken(token) {
		return u, problem("unauthorized")
	}
	err := tx.QueryRow(`SELECT c.id,coalesce(c.project,0),coalesce(p.owner,0) FROM credentials c
 LEFT JOIN projects p ON p.id=c.project WHERE c.digest=? AND c.revoked=0`, shared.Digest(token)).Scan(&u.id, &u.project, &u.owner)
	if err != nil {
		return u, problem("unauthorized")
	}
	return u, nil
}

func issue(tx *sql.Tx, project any) (string, error) {
	token := shared.Secret("sw")
	_, err := registerCredential(tx, project, shared.Digest(token))
	return token, err
}

func registerCredential(tx *sql.Tx, project any, tokenDigest []byte) (int64, error) {
	var id int64
	err := tx.QueryRow("INSERT INTO credentials(project,digest) VALUES (?,?) RETURNING id", project, tokenDigest).Scan(&id)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(`INSERT INTO positions(credential,space,ack)
 SELECT ?,m.space,coalesce((SELECT max(id) FROM events WHERE space=m.space),0)
 FROM members m WHERE m.project=? AND m.active=1`, id, project)
	return id, err
}

func createProject(tx *sql.Tx, name string, owner bool) (int64, error) {
	if !shared.ValidName(name) {
		return 0, problem("invalid_project")
	}
	var id int64
	if err := tx.QueryRow("INSERT INTO projects(name,owner) VALUES(?,?) RETURNING id", name, owner).Scan(&id); err != nil {
		return 0, err
	}
	if owner {
		if _, err := newSpace(tx, id, name, "", name, true); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func newSpace(tx *sql.Tx, project int64, name, desc, nick string, private bool) (int64, error) {
	if !shared.ValidName(name) || len(desc) > 2048 {
		return 0, problem("invalid_space")
	}
	var pid any
	if private {
		pid = project
	}
	var sid int64
	err := tx.QueryRow("INSERT INTO spaces(name,description,private_project) VALUES (?,?,?) RETURNING id", name, desc, pid).Scan(&sid)
	if err != nil {
		return 0, err
	}
	return sid, join(tx, sid, project, nick)
}

func join(tx *sql.Tx, sid, pid int64, nick string) error {
	nick = strings.TrimSpace(nick)
	if !shared.ValidName(nick) {
		return problem("invalid_nickname")
	}
	err := change(tx, `INSERT INTO members(space,project,nickname,nickname_key) VALUES(?,?,?,?)
 ON CONFLICT(space,project) DO UPDATE SET active=1,mode='manual'
 WHERE NOT members.active AND members.nickname_key=excluded.nickname_key`, sid, pid, nick, strings.ToLower(nick))
	if err != nil {
		if strings.Contains(err.Error(), "members.nickname_key") {
			return problem("nickname_taken")
		}
		return err
	}
	_, err = tx.Exec(`INSERT INTO positions(credential,space,ack)
 SELECT id,?,coalesce((SELECT max(id) FROM events WHERE space=?),0) FROM credentials WHERE project=? AND revoked=0`, sid, sid, pid)
	return err
}

func makeCode(tx *sql.Tx, u identity, sid int64) (data, error) {
	key, prefix, duration := "device_code", "dev", 10*time.Minute
	var space, project any
	project = u.project
	if sid > 0 {
		key, prefix, duration = "invite_code", "inv", 24*time.Hour
		space, project = sid, nil
	}
	code := shared.Secret(prefix)
	expires := time.Now().Add(duration).Unix()
	_, err := tx.Exec("INSERT INTO codes(digest,space,project,issuer,expires) VALUES(?,?,?,?,?)", shared.Digest(code), space, project, u.id, expires)
	return data{key: code, "expires_unix": expires}, err
}

func redeem(tx *sql.Tx, device bool, a map[string]string, bearer string, tokenDigest []byte) (data, error) {
	code := a["invite_code"]
	if device {
		code = a["device_code"]
	}
	var sid, pid, expires int64
	err := tx.QueryRow(`DELETE FROM codes WHERE digest=? AND (space IS NULL)=?
 AND issuer IN (SELECT id FROM credentials WHERE revoked=0)
 RETURNING coalesce(space,0),coalesce(project,0),expires`, shared.Digest(code), device).Scan(&sid, &pid, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, problem("invalid_code")
	}
	if err != nil {
		return nil, err
	}
	if expires <= time.Now().Unix() {
		return nil, problem("code_expired")
	}
	if !device {
		if bearer != "" {
			user, err := authenticate(tx, bearer)
			if err != nil || user.project == 0 {
				return nil, problem("unauthorized")
			}
			pid = user.project
		} else {
			pid, err = createProject(tx, strings.TrimSpace(a["project_name"]), false)
			if err != nil {
				return nil, err
			}
		}
		if err = join(tx, sid, pid, a["nickname"]); err != nil {
			return nil, err
		}
	}
	out := data{"project_id": pid}
	if !device {
		out["space_id"] = sid
	}
	if tokenDigest != nil {
		id, err := registerCredential(tx, pid, tokenDigest)
		if err != nil {
			return nil, err
		}
		out["credential_id"] = id
	} else if device || bearer == "" {
		token, err := issue(tx, pid)
		if err != nil {
			return nil, err
		}
		out["token"] = token
	}
	return out, nil
}

// InitOwner creates the schema and the first project in the caller's transaction.
func InitOwner(tx *sql.Tx, project string) (string, string, error) {
	if _, err := tx.Exec(schema); err != nil {
		return "", "", err
	}
	admin, err := issue(tx, nil)
	if err != nil {
		return "", "", err
	}
	pid, err := createProject(tx, project, true)
	if err != nil {
		return "", "", err
	}
	owner, err := issue(tx, pid)
	if err != nil {
		return "", "", err
	}
	return admin, owner, nil
}
