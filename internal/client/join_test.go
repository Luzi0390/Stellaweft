package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
	"stellaweft/tests/integration"
)

func TestJoinSpace(t *testing.T) {
	for _, mode := range []string{"success", "lost", "redirect", "wrong_project"} {
		t.Run(mode, func(t *testing.T) {
			t.Chdir(t.TempDir())
			f := integration.Setup(t)
			token := f.Guest(f.Space())
			sid := f.Space()
			invite := f.Invite(sid)
			backend := server.Handler(f.DB, []string{"127.0.0.1"}, f.URL, server.DefaultUpdatesPageSize)
			var attempts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer "+token {
					t.Error("wrong project credential")
				}
				switch r.URL.Path {
				case "/mcp":
					backend.ServeHTTP(w, r)
				case integration.InvitePath:
					attempts.Add(1)
					raw, _ := io.ReadAll(r.Body)
					var fields data
					if json.Unmarshal(raw, &fields) != nil || len(fields) != 2 || fields["nickname"] != "李四" || fields["invite_code"] != invite {
						t.Error("unexpected redemption payload")
					}
					r.Body = io.NopCloser(bytes.NewReader(raw))
					switch mode {
					case "lost":
						backend.ServeHTTP(httptest.NewRecorder(), r)
						panic(http.ErrAbortHandler)
					case "redirect":
						http.Redirect(w, r, "/blocked", 307)
					case "wrong_project":
						json.NewEncoder(w).Encode(data{"project_id": 999, "space_id": sid})
					default:
						backend.ServeHTTP(w, r)
					}
				default:
					t.Error("unexpected redirect")
				}
			}))
			defer srv.Close()
			if err := os.Mkdir(".stellaweft", 0700); err != nil {
				t.Fatal(err)
			}
			if err := shared.WriteNew(".stellaweft/guest.token", token); err != nil {
				t.Fatal(err)
			}
			if err := shared.WriteNew(".stellaweft/config.yaml", "role: guest\nserver_url: "+srv.URL+"\n"); err != nil {
				t.Fatal(err)
			}
			input, output, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer input.Close()
			old := os.Stdin
			os.Stdin = input
			defer func() { os.Stdin = old }()
			fmt.Fprintln(output, invite)
			output.Close()
			if err := joinSpace([]string{"--url", f.URL, "--nickname", "李四"}); err == nil || !strings.Contains(err.Error(), "bound server") {
				t.Fatal("accepted a different origin")
			}
			err = joinSpace([]string{"--url", srv.URL + "/", "--nickname", "李四"})
			if attempts.Load() != 1 {
				t.Fatal("expected exactly one redemption")
			}
			if err != nil && (strings.Contains(err.Error(), token) || strings.Contains(err.Error(), invite)) {
				t.Fatal("credential exposed")
			}
			switch mode {
			case "success":
				if err != nil {
					t.Fatal(err)
				}
				f.OK(token, "get_workspace_info", data{"space_id": sid})
			case "lost":
				if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("candidate space IDs [%d]", sid)) {
					t.Fatal("missing unconfirmed space", err)
				}
			case "redirect":
				if err == nil || !strings.Contains(err.Error(), "redirect_blocked") {
					t.Fatal(err)
				}
			case "wrong_project":
				if err == nil || !strings.Contains(err.Error(), "invalid_response") {
					t.Fatal(err)
				}
			}
		})
	}
}
