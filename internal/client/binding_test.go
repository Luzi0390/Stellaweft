package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"stellaweft/internal/server"
	"stellaweft/internal/shared"
	"stellaweft/tests/integration"
)

func run(args []string) error { return Run(args, "stellaweft-client", "", nil) }

func runBinding(t *testing.T, input string, args ...string) error {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	old := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = old }()
	fmt.Fprintln(writer, input)
	writer.Close()
	return run(append([]string{"bind"}, args...))
}

func TestBindingRecovery(t *testing.T) {
	f := integration.Setup(t)
	t.Chdir(t.TempDir())
	backend := server.Handler(f.DB, []string{"127.0.0.1"}, f.URL, server.DefaultUpdatesPageSize)
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/devices/activate" {
			attempts.Add(1)
			backend.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler)
		}
		backend.ServeHTTP(w, r)
	}))
	defer srv.Close()
	code := shared.Str(f.OK(f.Owner, "create_device_code", data{}), "device_code")
	if err := runBinding(t, code, "--url", srv.URL, "--device-code"); err == nil || strings.Contains(err.Error(), code) {
		t.Fatal("unexpected interrupted activation result")
	}
	p, err := readPending()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(pendingFile)
	if bytes.Contains(raw, []byte(code)) || p.Origin != srv.URL {
		t.Fatal("unsafe pending record")
	}
	if err := bindProject([]string{"--resume"}); err == nil {
		t.Fatal("implicit recovery origin")
	}
	if err := bindProject([]string{"--resume", "--url", f.URL}); err == nil {
		t.Fatal("changed origin")
	}
	if err := bindProject([]string{"--device-code", "--url", srv.URL}); err == nil {
		t.Fatal("existing pending binding overwritten")
	}
	p.Created = time.Now().UTC().Add(-25 * time.Hour)
	raw, _ = json.Marshal(p)
	if err = os.WriteFile(pendingFile, raw, 0600); err != nil {
		t.Fatal(err)
	}
	resume := []string{"--resume", "--url", srv.URL}
	if err = bindProject(resume); err == nil || !strings.Contains(err.Error(), "confirm-stale") {
		t.Fatal("stale binding not confirmed")
	}
	// Simulate interruption after the final token write but before configuration.
	if err = shared.WriteNew(".stellaweft/owner.token", p.Token+"\n"); err != nil {
		t.Fatal(err)
	}
	if err = bindProject(append(resume, "--confirm-stale")); err != nil {
		t.Fatal(err)
	}
	base, token, _, err := projectBinding(".stellaweft")
	if err != nil || token != p.Token || base != srv.URL || attempts.Load() != 1 {
		t.Fatal("wrong credential or duplicate activation")
	}
	if _, err = os.Stat(pendingDir); !os.IsNotExist(err) {
		t.Fatal("pending record left behind")
	}
}

func TestBindingPreflight(t *testing.T) {
	f := integration.Setup(t)
	t.Chdir(t.TempDir())
	code := shared.Str(f.OK(f.Owner, "create_device_code", data{}), "device_code")
	if err := shared.WriteNew(".stellaweft", "existing"); err != nil {
		t.Fatal(err)
	}
	if err := runBinding(t, code, "--url", f.URL, "--device-code"); err == nil {
		t.Fatal("overwrote a local file")
	}
	t.Chdir(t.TempDir())
	if err := runBinding(t, code, "--url", f.URL, "--device-code"); err != nil {
		t.Fatal(err)
	}
}

func TestBindInvite(t *testing.T) {
	t.Chdir(t.TempDir())
	f := integration.Setup(t)
	sid := f.Space()
	invite := f.Invite(sid)
	if err := runBinding(t, invite, "--invite", "--url", f.URL); err == nil {
		t.Fatal("accepted missing nickname")
	}
	args := []string{"--invite", "--url", f.URL, "--project", "Beta", "--nickname", "Alice"}
	if err := runBinding(t, invite, args...); err == nil || !strings.Contains(err.Error(), "nickname_taken") {
		t.Fatal("expected nickname conflict", err)
	}
	if _, err := os.Stat(pendingDir); !os.IsNotExist(err) {
		t.Fatal("rejected invitation blocked retry")
	}
	args[len(args)-1] = "李四"
	if err := runBinding(t, invite, args...); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := projectBinding(".stellaweft")
	if err != nil {
		t.Fatal(err)
	}
	info := f.OK(token, "get_workspace_info", data{"space_id": sid})
	if shared.Str(info, "role") != "guest" || shared.Str(info, "project_name") != "Beta" || !joinedSpaceIDs(info)[sid] {
		t.Fatal("unexpected guest identity")
	}
	if err := runBinding(t, invite, args...); err == nil {
		t.Fatal("overwrote bound project")
	}
}

func TestBindingCancel(t *testing.T) {
	f := integration.Setup(t)
	cases := []string{"active", "revoked", "offline", "unknown-files", "bound"}
	for _, mode := range cases {
		t.Run(mode, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := shared.LocalDir(".stellaweft"); err != nil {
				t.Fatal(err)
			}
			token := f.Second(f.Owner)
			origin := f.URL
			if mode == "offline" {
				srv := httptest.NewServer(http.NotFoundHandler())
				origin = srv.URL
				srv.Close()
			}
			if mode == "revoked" {
				if _, err := f.DB.Exec("UPDATE credentials SET revoked=1 WHERE digest=?", shared.Digest(token)); err != nil {
					t.Fatal(err)
				}
			}
			p := pendingBinding{Format: "stellaweft-binding-v1", Method: "device", Origin: origin, Created: time.Now().UTC(), Token: token}
			if err := stageBinding(p); err != nil {
				t.Fatal(err)
			}
			if mode == "unknown-files" {
				if err := shared.WriteNew(pendingDir+"/unknown", "preserve"); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "bound" {
				if err := shared.WriteNew(".stellaweft/config.yaml", "existing"); err != nil {
					t.Fatal(err)
				}
				if err := bindProject([]string{"--resume", "--url", origin}); err == nil {
					t.Fatal("overwrote existing config")
				}
				if _, err := os.Stat(".stellaweft/owner.token"); !os.IsNotExist(err) {
					t.Fatal("wrote token despite conflicting config")
				}
			}
			args := []string{"--cancel", "--url", origin}
			if mode == "offline" {
				if err := bindProject(args); err == nil {
					t.Fatal("cleared without explicit local consent")
				}
			}
			if mode != "revoked" {
				args = append(args, "--local-only")
			}
			err := bindProject(args)
			_, statErr := os.Stat(pendingFile)
			allowed := mode == "revoked" || mode == "offline"
			if (err == nil) != allowed || os.IsNotExist(statErr) != allowed {
				t.Fatalf("unexpected cancel result: %v", err)
			}
		})
	}
}

func TestGuestVerificationInterrupted(t *testing.T) {
	f := integration.Setup(t)
	t.Chdir(t.TempDir())
	sid := f.Space()
	invite := f.Invite(sid)
	backend := server.Handler(f.DB, []string{"127.0.0.1"}, f.URL, server.DefaultUpdatesPageSize)
	var activations, checks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/invitations/activate":
			activations.Add(1)
		case "/mcp":
			if checks.Add(1) == 1 {
				w.WriteHeader(http.StatusGatewayTimeout)
				return
			}
		}
		backend.ServeHTTP(w, r)
	}))
	defer srv.Close()
	err := runBinding(t, invite, "--invite", "--url", srv.URL, "--project", "Beta", "--nickname", "李四")
	if err == nil || !strings.Contains(err.Error(), "--resume") {
		t.Fatal("missing recovery guidance")
	}
	p, err := readPending()
	if err != nil || p.Method != "invitation" {
		t.Fatal("missing pending Guest credential")
	}
	if err = runBinding(t, "", "--resume", "--url", srv.URL); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := projectBinding(".stellaweft")
	if err != nil || token != p.Token || activations.Load() != 1 || checks.Load() != 2 {
		t.Fatal("lost or replayed Guest activation")
	}
	info := f.OK(token, "get_workspace_info", data{})
	if shared.Str(info, "role") != "guest" || !joinedSpaceIDs(info)[sid] {
		t.Fatal("wrong restored Guest project")
	}
}

func TestDoctorBindingStates(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(401) }))
	defer srv.Close()
	t.Chdir(t.TempDir())
	if err := shared.LocalDir(".stellaweft"); err != nil {
		t.Fatal(err)
	}
	p := pendingBinding{Format: "stellaweft-binding-v1", Method: "device", Origin: srv.URL, Created: time.Now().UTC().Add(-26 * time.Hour), Token: shared.Secret("sw")}
	check := func(want string) {
		t.Helper()
		var out bytes.Buffer
		err := doctor(&out, true)
		if err == nil || !strings.Contains(out.String(), want) || strings.Contains(out.String(), p.Token) || strings.Contains(out.String(), srv.URL) || requests.Load() != 0 {
			t.Fatal("unexpected diagnosis for", want)
		}
	}
	check("binding_missing")
	if err := shared.WriteNew(".stellaweft/owner.token", p.Token+"\n"); err != nil {
		t.Fatal(err)
	}
	check("binding_incomplete")
	if err := stageBinding(p); err != nil {
		t.Fatal(err)
	}
	check("binding_pending")
	check("--confirm-stale")
	if err := shared.WriteNew(".stellaweft/config.yaml", "role: owner\nserver_url: "+srv.URL+"\n"); err != nil {
		t.Fatal(err)
	}
	check("binding_pending")
	if _, _, _, err := projectBinding(".stellaweft"); err == nil {
		t.Fatal("exposed a pending credential")
	}
	if err := shared.WriteNew(".stellaweft/guest.token", shared.Secret("sw")); err != nil {
		t.Fatal(err)
	}
	check("binding_conflict")
	if current, err := readPending(); err != nil || current != p {
		t.Fatal("doctor changed the credential")
	}
}

func TestBindingLegacyOptIn(t *testing.T) {
	f := integration.Setup(t)
	backend := server.Handler(f.DB, []string{"127.0.0.1"}, f.URL, server.DefaultUpdatesPageSize)
	for _, status := range []int{404, 502, 200} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Chdir(t.TempDir())
			var posts atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/capabilities" && status != 200 {
					w.WriteHeader(status)
					return
				}
				if r.URL.Path == integration.DevicePath {
					posts.Add(1)
				}
				backend.ServeHTTP(w, r)
			}))
			defer srv.Close()
			code := shared.Str(f.OK(f.Owner, "create_device_code", data{}), "device_code")
			args := []string{"--url", srv.URL, "--device-code"}
			if status != 200 {
				if err := runBinding(t, code, args...); err == nil || posts.Load() != 0 {
					t.Fatal("automatic downgrade")
				}
			}
			err := runBinding(t, code, append(args, "--legacy")...)
			if status == 404 {
				if err != nil || posts.Load() != 1 {
					t.Fatal("explicit legacy redemption failed", err)
				}
				_, token, _, err := projectBinding(".stellaweft")
				if err != nil || token == f.Owner {
					t.Fatal("wrong legacy credential")
				}
			} else if err == nil || posts.Load() != 0 {
				t.Fatal("downgraded after proxy failure or on modern service")
			}
		})
	}
}

func TestLocalProjectBinding(t *testing.T) {
	f := integration.Setup(t)
	guest := f.Guest(f.Space())
	for _, item := range []struct{ role, token string }{{"owner", f.Owner}, {"guest", guest}} {
		t.Run(item.role, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if err := shared.WriteNew(".gitignore", "custom-rule"); err != nil {
				t.Fatal(err)
			}
			if err := shared.WriteNew("input.token", item.token); err != nil {
				t.Fatal(err)
			}
			if item.role == "guest" {
				if err := os.Mkdir(".stellaweft", 0700); err != nil {
					t.Fatal(err)
				}
				client := ".stellaweft/stellaweft"
				if runtime.GOOS == "windows" {
					client += ".exe"
				}
				if err := shared.WriteNew(client, "installed"); err != nil {
					t.Fatal(err)
				}
			}
			args := []string{"bind", "--url", f.URL, "--token-file", "input.token"}
			if err := run(args); err != nil {
				t.Fatal(err)
			}
			if run(args) == nil {
				t.Fatal("overwrote binding")
			}
			token, err := os.ReadFile(".stellaweft/" + item.role + ".token")
			if err != nil || strings.TrimSpace(string(token)) != item.token {
				t.Fatal("incorrect local token")
			}
			cfg, err := os.ReadFile(".stellaweft/config.yaml")
			if err != nil || !bytes.Contains(cfg, []byte(f.URL)) || bytes.Contains(cfg, []byte(item.token)) {
				t.Fatal("incorrect local config")
			}
			rules, _ := os.ReadFile(".gitignore")
			if string(rules) != "custom-rule\n/.stellaweft/\n" {
				t.Fatal("lost ignore rules")
			}
			if err := run([]string{"codex-setup"}); err != nil {
				t.Fatal(err)
			}
			settings, err := os.ReadFile(".codex/config.toml")
			if err != nil || !bytes.Contains(settings, []byte(f.URL+"/mcp")) || !bytes.Contains(settings, []byte("http_headers_helper")) || bytes.Contains(settings, []byte(item.token)) {
				t.Fatal("unsafe Codex configuration")
			}
			if run([]string{"codex-setup"}) == nil {
				t.Fatal("overwrote Codex configuration")
			}
		})
	}
	t.Chdir(t.TempDir())
	code := shared.Str(f.OK(f.Owner, "create_device_code", data{}), "device_code")
	if err := shared.WriteNew("device.code", code+"\n"); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open("device.code")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = old; input.Close() }()
	if err := bindProject([]string{"--url", f.URL, "--device-code"}); err != nil {
		t.Fatal(err)
	}
	base, newToken, _, err := projectBinding(".stellaweft")
	if err != nil || newToken == f.Owner || base != f.URL || shared.Str(f.OK(newToken, "get_workspace_info", data{}), "role") != "owner" {
		t.Fatal("wrong device identity")
	}
	if status, _ := f.Post("", integration.DevicePath, data{"device_code": code}); status == 200 {
		t.Fatal("device code reused")
	}
	t.Chdir(t.TempDir())
	redirect := httptest.NewServer(http.RedirectHandler(f.URL+"/mcp", http.StatusTemporaryRedirect))
	defer redirect.Close()
	if err := shared.WriteNew("device.token", f.Owner); err != nil {
		t.Fatal(err)
	}
	if err := shared.WriteNew("untrusted.token", f.Admin); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--url", f.URL, "--token-file", "untrusted.token"}, {"--url", redirect.URL, "--token-file", "device.token"}, {"--url", "http://example.org", "--token-file", "device.token"}} {
		if bindProject(args) == nil {
			t.Fatal("unsafe binding accepted")
		}
	}
	if _, err := os.Stat(".stellaweft"); !os.IsNotExist(err) {
		t.Fatal("persisted rejected token")
	}
}
