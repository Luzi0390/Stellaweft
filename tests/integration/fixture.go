package integration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
)

type data = shared.Data

type Fixture struct {
	*testing.T
	DB                *sql.DB
	URL, Admin, Owner string
}

func Setup(t *testing.T) *Fixture {
	t.Helper()
	db, err := server.OpenStore(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	admin, token, err := server.InitOwner(tx, "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(server.Handler(db, []string{"127.0.0.1"}, "https://example.org", server.DefaultUpdatesPageSize))
	t.Cleanup(srv.Close)
	return &Fixture{t, db, srv.URL, admin, token}
}

func (f *Fixture) Post(token, path string, a data) (int, string) {
	f.Helper()
	b, err := json.Marshal(a)
	if err != nil {
		f.Fatal(err)
	}
	req, err := http.NewRequest("POST", f.URL+path, bytes.NewReader(b))
	if err != nil {
		f.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		f.Fatal(err)
	}
	return resp.StatusCode, string(raw)
}

func (f *Fixture) call(token, tool string, args data) data {
	f.Helper()
	status, body := f.Post(token, "/mcp", data{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": data{"name": tool, "arguments": args}})
	if status == 401 {
		return data{"error": "unauthorized"}
	}
	var r struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
		Error any
	}
	if status == 200 && json.Unmarshal([]byte(body), &r) == nil && r.Error != nil && strings.Contains(body, "-32602") {
		return data{"error": "tool_unavailable"}
	}
	if status != 200 || len(r.Result.Content) == 0 {
		f.Fatalf("%s: %d %s", tool, status, body)
	}
	s := r.Result.Content[0].Text
	if r.Result.IsError {
		return data{"error": s}
	}
	var out data
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		f.Fatal(tool, err)
	}
	return out
}

func (f *Fixture) OK(token, tool string, args data) data {
	f.Helper()
	o := f.call(token, tool, args)
	if o["error"] != nil {
		f.Fatal(tool, o["error"])
	}
	return o
}

func (f *Fixture) denied(token, tool string, args data) {
	f.Helper()
	if f.call(token, tool, args)["error"] == nil {
		f.Fatal("unexpected success", tool)
	}
}

func (f *Fixture) Invite(sid int64) string {
	return shared.Str(f.OK(f.Owner, "create_invite", data{"space_id": sid}), "invite_code")
}

func (f *Fixture) Space() int64 {
	return shared.Number(f.OK(f.Owner, "create_space", data{"name": "联合研究", "nickname": "Alice"}), "space_id")
}

func (f *Fixture) Exchange(token, path string, a data) data {
	f.Helper()
	status, s := f.Post(token, path, a)
	var out data
	if status != 200 || json.Unmarshal([]byte(s), &out) != nil {
		f.Fatal("exchange", status, s)
	}
	return out
}

const InvitePath = "/v1/invitations/redeem"
const DevicePath = "/v1/devices/redeem"

func (f *Fixture) Guest(sid int64) string {
	return shared.Str(f.Exchange("", InvitePath, data{"invite_code": f.Invite(sid), "nickname": "Bob", "project_name": "Beta"}), "token")
}

func (f *Fixture) Second(token string) string {
	a := f.OK(token, "create_device_code", data{})
	return shared.Str(f.Exchange("", DevicePath, data{"device_code": a["device_code"]}), "token")
}
