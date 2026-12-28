package server

import (
	"database/sql"
	"net/url"
	"testing"
)

func webFixture(t *testing.T) *sql.Tx {
	t.Helper()
	db, err := OpenStore(":memory:", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	_, err = tx.Exec(schema + `
 INSERT INTO projects VALUES(1,'Owner',1),(2,'Guest',0);
 INSERT INTO credentials(id,project,digest) VALUES(1,1,X'01'),(2,2,X'02'),(3,2,X'03');
 INSERT INTO spaces(id,name,private_project,description) VALUES(1,'Shared',NULL,''),(2,'Private',1,''),(3,'Other',NULL,'');
 INSERT INTO members(space,project,nickname,nickname_key) VALUES(1,1,'Zhang','zhang'),(1,2,'Li','li'),(2,1,'Owner','owner'),(3,1,'Owner','owner');
 INSERT INTO topics(id,space,name) VALUES(1,1,'Physics'),(2,2,'Hidden'),(3,3,'Other');
 INSERT INTO records(id,space,no,topic,author,kind,title,summary,content,evidence,refs,target,verification,important)
 VALUES(10,1,1,1,1,'question','Why?','Why?','A lab test','','[]','','hypothesis',0),
 (11,1,2,1,2,'finding','Finding','Finding','Results','','["R1"]','','verified',1),
 (12,2,1,2,1,'note','Secret','Secret','Secret','','[]','','hypothesis',1),
 (13,3,1,3,1,'note','Other','Other','Other','','[]','','hypothesis',1);
 INSERT INTO replies(id,record,author,content,target) VALUES(6,10,2,'Yes',''),(9,10,2,'奇偶分组','');
 INSERT INTO positions(credential,space,ack,offered) VALUES(2,1,5,8);`)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func TestWebDataScope(t *testing.T) {
	tx := webFixture(t)
	cfg := defaultWebConfig()
	owner := identity{id: 1, project: 1, owner: true}
	guest := identity{id: 2, project: 2}
	for _, u := range []identity{owner, guest} {
		got, err := webData(tx, u, "GET", "workspace", nil, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		want := int64(4)
		if u.owner {
			want = 5
		}
		if got["unread"] != want {
			t.Fatalf("unexpected workspace count %v", got)
		}
		got, err = webData(tx, u, "GET", "overview", nil, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got["unread"] != int(want) || got["count"] != int(want)-2 || got["questions"] != 1 || got["resume"] != nil {
			t.Fatalf("unexpected overview %v", got)
		}
		if len(got["activity"].([]data)) != got["count"] || got["activity_next_offset"] != nil {
			t.Fatal("expected one activity per visible study", got)
		}
		for _, a := range got["activity"].([]data) {
			if a["study"].(data)["space"] == int64(2) {
				t.Fatal("private content in shared activity")
			}
		}
	}
	for _, space := range []string{"2", "3"} {
		if _, err := webData(tx, guest, "GET", "activity", url.Values{"space": {space}}, nil, cfg); err == nil {
			t.Fatal("guest accessed restricted space")
		}
	}
}

func TestWebActivityPages(t *testing.T) {
	tx := webFixture(t)
	_, err := tx.Exec(`
 INSERT INTO records(space,no,topic,author,kind,title,summary,content,evidence,refs,target,verification)
 SELECT 1,n,1,1,'note','Note','Note','Note','','[]','','hypothesis'
 FROM (SELECT 3 n UNION ALL SELECT 4 UNION ALL SELECT 5 UNION ALL SELECT 6 UNION ALL SELECT 7 UNION ALL SELECT 8)
 ORDER BY n;
 UPDATE records SET created='2026-01-01 00:00:00';
 UPDATE replies SET created='2026-01-01 00:00:00';`)
	if err != nil {
		t.Fatal(err)
	}
	cfg := defaultWebConfig()
	guest := identity{id: 2, project: 2}
	get := func(path string, q url.Values) data {
		t.Helper()
		got, err := webData(tx, guest, "GET", path, q, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	overview := get("overview", nil)
	items := overview["activity"].([]data)
	if len(items) != 6 || overview["activity_next_offset"] != 6 || items[0]["reply"].(data)["id"] != int64(9) {
		t.Fatal("unexpected first page", overview)
	}
	for filter, want := range map[string]int{"records": 8, "replies": 2, "unread": 10} {
		page := get("activity", url.Values{"filter": {filter}})
		if len(page["items"].([]data)) != want {
			t.Fatal(filter, page)
		}
	}
	cfg.Pagination.Records = 1
	second := get("activity", url.Values{"offset": {"6"}})
	last := get("activity", url.Values{"offset": {"7"}})
	if second["next_offset"] != 7 || last["next_offset"] != nil {
		t.Fatal("unexpected continuation", second, last)
	}
	items = append(items, second["items"].([]data)...)
	items = append(items, last["items"].([]data)...)
	if len(items) != 8 {
		t.Fatal("unexpected study count", items)
	}
	for i, want := range []int64{1, 8, 7, 6, 5, 4, 3, 2} {
		if study := items[i]["study"].(data); study["space"] != int64(1) || study["id"] != want {
			t.Fatalf("item %d: want study %d, got %v", i, want, study)
		}
	}
}

func TestWebDataSearch(t *testing.T) {
	tx := webFixture(t)
	cfg := defaultWebConfig()
	cfg.Pagination.Replies = 1
	guest := identity{id: 2, project: 2}
	get := func(path, params string) data {
		t.Helper()
		q, err := url.ParseQuery(params)
		if err != nil {
			t.Fatal(err)
		}
		got, err := webData(tx, guest, "GET", path, q, nil, cfg)
		if err != nil {
			t.Fatal(path, params, err)
		}
		return got
	}
	for params, want := range map[string]int{"q=Secret": 0, "q=Other": 0, "q=lab": 1, "q=奇偶": 1, "q=奇偶分组&replies=0": 0,
		"topic=1&author=Li&status=verified&kind=finding&from=2000-01-01&to=2200-01-01&important=1&q=Finding": 1, "q=R1": 1, "status=verified": 1} {
		rows := get("search", params)["items"].([]data)
		if len(rows) != want {
			t.Fatalf("%s: got %d, want %d", params, len(rows), want)
		}
	}
	hit := get("search", "q=奇偶分组")["items"].([]data)[0]["hit"].(data)
	if hit["id"] != int64(9) {
		t.Fatal(hit)
	}
	study := get("records/1", "space=1")
	if study["next_offset"] != 1 || study["body"] != "A lab test" {
		t.Fatal(study)
	}
	page := get("records/1/replies", "space=1&reply=9")
	if page["offset"] != 1 || page["items"].([]data)[0]["id"] != int64(9) {
		t.Fatal(page)
	}
	graph := get("graph", "space=1&focus=1")
	if len(graph["items"].([]data)) != 2 || graph["items"].([]data)[0]["id"] != int64(1) {
		t.Fatal(graph)
	}
	if get("graph", "space=1&limit=1")["truncated"] != true {
		t.Fatal("missing graph truncation")
	}
	if _, err := tx.Exec("UPDATE records SET status='deleted' WHERE id=10"); err != nil {
		t.Fatal(err)
	}
	if len(get("search", "history=1&q=奇偶分组")["items"].([]data)) != 0 {
		t.Fatal("exposed deleted record")
	}
	if _, err := webData(tx, guest, "GET", "records/1", url.Values{"space": {"1"}}, nil, cfg); err == nil {
		t.Fatal("read deleted record")
	}
}

func TestWebDataReading(t *testing.T) {
	tx := webFixture(t)
	cfg := defaultWebConfig()
	cfg.Reading.HistoryLimit = 1
	guest := identity{id: 2, project: 2}
	other := identity{id: 3, project: 2}
	q := url.Values{"space": {"1"}}
	call := func(u identity, method, path string, body data) data {
		t.Helper()
		got, err := webData(tx, u, method, path, q, body, cfg)
		if err != nil {
			t.Fatal(path, err)
		}
		return got
	}
	call(guest, "PUT", "favorites/1", nil)
	call(guest, "PUT", "reading/1", data{"position": float64(54), "marks": []any{float64(43)}})
	row := call(other, "GET", "records/1", nil)
	if row["favorite"] != true || row["position"] != int64(0) || len(row["marks"].([]int64)) != 0 {
		t.Fatal("unexpected shared state", row)
	}
	row = call(guest, "GET", "records/1", nil)
	if row["position"] != int64(54) || row["marks"].([]int64)[0] != 43 {
		t.Fatal("missing progress", row)
	}
	if _, err := webData(tx, guest, "PUT", "reading/1", url.Values{"space": {"2"}}, data{"position": float64(77)}, cfg); err == nil {
		t.Fatal("private mutation allowed")
	}
	call(guest, "PUT", "reading/2", data{"position": float64(20)})
	page, err := webData(tx, guest, "GET", "records", url.Values{"filter": {"recent"}}, nil, cfg)
	if err != nil || len(page["items"].([]data)) != 1 || page["next_offset"] != nil {
		t.Fatal("unexpected history", page, err)
	}
	var timed, withProgress int
	if err := tx.QueryRow("SELECT count(updated),count(progress) FROM web_reading WHERE credential=2").Scan(&timed, &withProgress); err != nil || timed != 1 || withProgress != 2 {
		t.Fatal("history retention altered progress or retained surplus timestamps", timed, withProgress, err)
	}
	if _, err := tx.Exec("UPDATE members SET active=0 WHERE space=1 AND project=2"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := tx.QueryRow("SELECT (SELECT count(*) FROM web_reading)+(SELECT count(*) FROM web_favorites)+(SELECT count(*) FROM web_bookmarks)").Scan(&left); err != nil || left != 0 {
		t.Fatal("residual reading data", left, err)
	}
}

func TestWebDataSeen(t *testing.T) {
	tx := webFixture(t)
	cfg := defaultWebConfig()
	owner := identity{id: 1, project: 1, owner: true}
	guest := identity{id: 2, project: 2}
	q := url.Values{"space": {"1"}}
	if _, err := webData(tx, guest, "PUT", "reading/2", q, data{"reply": float64(9)}, cfg); err == nil {
		t.Fatal("cross-record reply accepted")
	}
	for _, payload := range []data{{"reply": float64(9)}, {"seen": true}} {
		if _, err := webData(tx, guest, "PUT", "reading/1", q, payload, cfg); err != nil {
			t.Fatal(err)
		}
	}
	study, err := webData(tx, guest, "GET", "records/1", q, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	replies := study["replies"].([]data)
	if study["seen"] != true || replies[0]["seen"] != false || replies[1]["seen"] != true {
		t.Fatal("incorrect individual read state", study)
	}
	for _, u := range []identity{owner, guest} {
		if _, err := webData(tx, u, "PUT", "seen", nil, nil, cfg); err != nil {
			t.Fatal(err)
		}
		out, err := webData(tx, u, "GET", "workspace", nil, nil, cfg)
		if err != nil || out["unread"] != int64(0) {
			t.Fatal("shared unread after mark all", out, err)
		}
		for _, space := range out["spaces"].([]data) {
			if space["private"] == true && space["unread"] != int64(1) {
				t.Fatal("private affected by shared mark all")
			}
		}
	}
	if _, err := tx.Exec("INSERT INTO replies(record,author,content,target) VALUES(10,1,'Later','')"); err != nil {
		t.Fatal(err)
	}
	out, err := webData(tx, guest, "GET", "activity", url.Values{"filter": {"unread"}}, nil, cfg)
	if err != nil || len(out["items"].([]data)) != 1 {
		t.Fatal("missing followup", out, err)
	}
	var ack, offered int
	if err := tx.QueryRow("SELECT ack,offered FROM positions WHERE credential=2 AND space=1").Scan(&ack, &offered); err != nil || ack != 5 || offered != 8 {
		t.Fatal("agent positions changed", ack, offered, err)
	}
}
