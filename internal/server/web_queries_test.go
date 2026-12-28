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
